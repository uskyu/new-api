package model

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	UserBanBatchStatusApplied = "applied"
	UserBanBatchStatusRevoked = "revoked"

	RiskActionDisable = "disable"
	RiskActionEnable  = "enable"

	riskBatchChunkSize    = 500
	riskReasonMaxLength   = 255
	riskBatchTextBytes    = 65535 // MySQL TEXT, including JSON punctuation.
	riskBatchHistoryLimit = 64    // No per-user ownership index; fail closed beyond this window.
)

// UserBanBatch records one bulk risk-control status change and its filter snapshot.
// TargetIds is intentionally not exposed over JSON because it can hold thousands of ids.
// It retains every originally changed ID. Once revocation starts (RevokedAt != 0),
// MatchedCount is the processed prefix, AffectedCount the restored prefix within it.
// The last chunk also sets revoked; SkippedCount retains the original apply skips.
type UserBanBatch struct {
	Id            int    `json:"id"`
	OperatorId    int    `json:"operator_id" gorm:"index"`
	Action        string `json:"action" gorm:"type:varchar(16)"`
	Reason        string `json:"reason" gorm:"type:varchar(255)"`
	Scope         string `json:"scope" gorm:"type:text"`
	BoundaryId    int    `json:"boundary_id"`
	MatchedCount  int    `json:"matched_count"`
	AffectedCount int    `json:"affected_count"`
	SkippedCount  int    `json:"skipped_count"`
	TargetIds     string `json:"-" gorm:"type:text"`
	Status        string `json:"status" gorm:"type:varchar(16);default:'applied'"`
	CreatedAt     int64  `json:"created_at"`
	RevokedAt     int64  `json:"revoked_at" gorm:"default:0"`
	RevokedBy     int    `json:"revoked_by" gorm:"default:0"`
}

// RiskSkip describes one requested user who was not changed and why.
type RiskSkip struct {
	UserId   int    `json:"user_id"`
	Username string `json:"username"`
	Reason   string `json:"reason"`
}

// BatchResult is the common response returned by batch status operations.
type BatchResult struct {
	Action       string     `json:"action"`
	Requested    int        `json:"requested"`
	Matched      int        `json:"matched"`
	Affected     int        `json:"affected"`
	Skipped      int        `json:"skipped"`
	BatchId      int        `json:"batch_id"`
	BatchIds     []int      `json:"batch_ids,omitempty"` // Only present for a split operation.
	Message      string     `json:"message,omitempty"`
	SkippedUsers []RiskSkip `json:"skipped_users"`
}

// UniquePositiveUserIDs drops non-positive ids and removes duplicates so
// request-count limits and audit records are based on real users only.
func UniquePositiveUserIDs(userIDs []int) []int {
	seen := make(map[int]struct{}, len(userIDs))
	result := make([]int, 0, len(userIDs))
	for _, userId := range userIDs {
		if userId <= 0 {
			continue
		}
		if _, exists := seen[userId]; exists {
			continue
		}
		seen[userId] = struct{}{}
		result = append(result, userId)
	}
	return result
}

// ValidateRiskReason trims the operator reason and enforces the stored column limit.
func ValidateRiskReason(reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return "", errors.New("reason is required")
	}
	if utf8.RuneCountInString(reason) > riskReasonMaxLength {
		return "", fmt.Errorf("reason must be at most %d characters", riskReasonMaxLength)
	}
	return reason, nil
}

// The durable audit is the batch row, not this best-effort log (LOG_DB may be separate).
func finishRiskBatch(operatorId int, result *BatchResult, reason string, err error) (*BatchResult, error) {
	if result.BatchId == 0 {
		return nil, err
	}
	location := fmt.Sprintf("batch_id=%d", result.BatchId)
	if len(result.BatchIds) > 1 {
		location += fmt.Sprintf(" batch_ids=%v", result.BatchIds)
		result.Message = fmt.Sprintf("split into separate audit batches: %v", result.BatchIds)
	}
	outcome := "success"
	if err != nil {
		outcome = "partial"
		err = fmt.Errorf("risk %s partially committed: %s affected=%d processed=%d/%d; check the batch records before retrying: %w",
			result.Action, location, result.Affected, result.Affected+result.Skipped, result.Requested, err)
	}
	RecordLog(operatorId, LogTypeManage, fmt.Sprintf(
		"risk.batch_%s action=%s requested=%d matched=%d affected=%d skipped=%d %s outcome=%s reason=%s",
		result.Action, result.Action, result.Requested, result.Matched, result.Affected, result.Skipped, location, outcome, reason))
	return result, err
}

// Read and mutate the same bounded set under row locks. The guarded UPDATE must
// change every selected ID, otherwise roll back rather than guessing which changed.
func changeRiskChunk(tx *gorm.DB, chunk []int, operatorRole int, action string, superseded map[int]bool) ([]int, []RiskSkip, error) {
	from, to, already := common.UserStatusEnabled, common.UserStatusDisabled, "already_disabled"
	if action == RiskActionEnable {
		from, to, already = to, from, "already_enabled"
	}
	var users []User
	lock := clause.Locking{Strength: "UPDATE"} // SQLite's dialect omits FOR UPDATE.
	if err := tx.Clauses(lock).Select("id", "username", "role", "status").
		Where("id IN ?", chunk).Order("id ASC").Find(&users).Error; err != nil {
		return nil, nil, err
	}
	var agents []AgentProfile
	if err := tx.Clauses(lock).Select("user_id", "status").Where("user_id IN ?", chunk).
		Order("user_id ASC").Find(&agents).Error; err != nil {
		return nil, nil, err
	}
	byID := make(map[int]User, len(users))
	for _, user := range users {
		byID[user.Id] = user
	}
	isAgent := make(map[int]bool, len(agents))
	for _, profile := range agents {
		isAgent[profile.UserId] = profile.Status == AgentStatusEnabled
	}
	changed := make([]int, 0, len(chunk))
	var skipped []RiskSkip
	for _, id := range chunk {
		user, exists := byID[id]
		var reason string
		switch {
		case !exists:
			reason = "not_found"
		case user.Role == common.RoleRootUser:
			reason = "root_user"
		case user.Role != common.RoleCommonUser:
			reason = "not_common_user"
		case isAgent[id]:
			reason = "agent_account"
		case user.Status == to:
			reason = already
		case user.Status != from:
			reason = "invalid_status"
		case operatorRole != common.RoleRootUser && user.Role >= operatorRole:
			reason = "insufficient_privilege"
		case superseded[id]:
			reason = "newer_batch"
		default:
			changed = append(changed, id)
			continue
		}
		skipped = append(skipped, RiskSkip{UserId: id, Username: user.Username, Reason: reason})
	}
	if len(changed) != 0 {
		update := tx.Model(&User{}).
			Where("id IN ? AND status = ? AND role = ?", changed, from, common.RoleCommonUser).
			Where("NOT EXISTS (SELECT 1 FROM agent_profiles ap WHERE ap.user_id = users.id AND ap.status = ?)", AgentStatusEnabled).
			Update("status", to)
		if update.Error != nil {
			return nil, nil, update.Error
		}
		if update.RowsAffected != int64(len(changed)) {
			return nil, nil, errors.New("risk targets changed during update; chunk rolled back")
		}
	}
	return changed, skipped, nil
}

// Compare-and-swap prevents a concurrent append or revoke from overwriting a
// committed checkpoint. A lost race rolls back the user changes in the same tx.
func saveRiskCheckpoint(tx *gorm.DB, previous UserBanBatch, next *UserBanBatch) error {
	var write *gorm.DB
	if next.Id == 0 {
		write = tx.Create(next)
	} else {
		write = tx.Model(&UserBanBatch{}).
			Where("id = ? AND action = ? AND status = ? AND revoked_at = ?", previous.Id, previous.Action, previous.Status, previous.RevokedAt).
			Where("matched_count = ? AND affected_count = ? AND skipped_count = ?", previous.MatchedCount, previous.AffectedCount, previous.SkippedCount).
			Select("matched_count", "affected_count", "skipped_count", "target_ids", "status", "revoked_at", "revoked_by").Updates(next)
	}
	if write.Error != nil {
		return write.Error
	}
	if write.RowsAffected != 1 || next.Id == 0 {
		return errors.New("risk batch changed concurrently; refresh the batch records")
	}
	return nil
}

// BatchUpdateUserStatus disables or enables ordinary users in short 500-row batches.
// Each commit includes exactly its changed IDs, even if a later commit fails.
func BatchUpdateUserStatus(operatorId, operatorRole int, action string, userIDs []int, reason, scope string, boundaryId int) (*BatchResult, error) {
	if action != RiskActionDisable && action != RiskActionEnable {
		return nil, errors.New("action must be disable or enable")
	}
	reason, err := ValidateRiskReason(reason)
	if err != nil {
		return nil, err
	}
	if len(scope) > riskBatchTextBytes {
		return nil, errors.New("risk batch scope exceeds the TEXT byte limit")
	}
	ids := UniquePositiveUserIDs(userIDs)
	result := &BatchResult{Action: action, Requested: len(ids), SkippedUsers: []RiskSkip{}}
	initial := UserBanBatch{OperatorId: operatorId, Action: action, Reason: reason, Scope: scope,
		BoundaryId: boundaryId, Status: UserBanBatchStatusApplied, CreatedAt: common.GetTimestamp()}
	batch := initial
	targets := []int{}
	for _, chunk := range chunkUserIDs(ids, riskBatchChunkSize) {
		next := batch
		var changed []int
		var skipped []RiskSkip
		err := DB.Transaction(func(tx *gorm.DB) error {
			var err error
			changed, skipped, err = changeRiskChunk(tx, chunk, operatorRole, action, nil)
			if err != nil {
				return err
			}
			targets = append(targets, changed...)
			raw, err := common.Marshal(targets)
			if err != nil {
				return err
			}
			// A later request may have committed between chunks. Never append
			// fresh changes behind that request's ID: revoke uses ID ordering.
			var newer []int
			if batch.Id != 0 && len(changed) != 0 {
				if err := laterRiskBatches(tx, batch.Id).Limit(1).Pluck("id", &newer).Error; err != nil {
					return err
				}
			}
			if len(raw) > riskBatchTextBytes || len(newer) != 0 {
				// A single 500-ID chunk always fits, even with 64-bit IDs.
				next, targets = initial, changed
				raw, err = common.Marshal(targets)
				if err != nil {
					return err
				}
			}
			next.TargetIds = string(raw)
			next.MatchedCount, next.AffectedCount = len(targets), len(targets)
			next.SkippedCount += len(skipped)
			return saveRiskCheckpoint(tx, batch, &next)
		})
		if err != nil {
			return finishRiskBatch(operatorId, result, reason, err)
		}
		InvalidateUserCaches(changed)
		if result.BatchId == 0 {
			result.BatchId = next.Id
		} else if batch.Id != next.Id {
			if len(result.BatchIds) == 0 {
				result.BatchIds = []int{result.BatchId}
			}
			result.BatchIds = append(result.BatchIds, next.Id)
		}
		batch = next
		result.Matched += len(changed)
		result.Affected += len(changed)
		result.Skipped += len(skipped)
		result.SkippedUsers = append(result.SkippedUsers, skipped...)
	}
	return finishRiskBatch(operatorId, result, reason, nil)
}

type riskBatchRevision struct {
	Id           int
	MatchedCount int
	RevokedAt    int64 // A revoke can reuse a previous matched_count as a progress offset.
}

func laterRiskBatches(db *gorm.DB, id int) *gorm.DB {
	return db.Model(&UserBanBatch{}).Where("id > ?", id).Order("id ASC").Limit(riskBatchHistoryLimit + 1)
}

// Read later target sets just once, outside user locks. Appends always increase
// matched_count when they add IDs; revocation never removes IDs from the set.
func riskRevokeHistory(batchId int, targets []int) (map[int]bool, []riskBatchRevision, error) {
	var later []UserBanBatch
	if err := laterRiskBatches(DB, batchId).Select("id", "matched_count", "revoked_at", "target_ids").Find(&later).Error; err != nil {
		return nil, nil, err
	}
	if len(later) > riskBatchHistoryLimit {
		return nil, nil, errors.New("too many later risk batches to verify ownership; manual review required")
	}
	superseded := make(map[int]bool, len(targets))
	for _, id := range targets {
		superseded[id] = false
	}
	versions := make([]riskBatchRevision, 0, len(later))
	for _, batch := range later {
		var ids []int
		if err := common.UnmarshalJsonStr(batch.TargetIds, &ids); err != nil {
			return nil, nil, fmt.Errorf("cannot verify later batch_id=%d: %w", batch.Id, err)
		}
		if len(ids) < batch.MatchedCount || (batch.RevokedAt == 0 && len(ids) != batch.MatchedCount) {
			return nil, nil, fmt.Errorf("incomplete targets for later batch_id=%d; manual review required", batch.Id)
		}
		for _, id := range ids {
			if _, tracked := superseded[id]; tracked {
				superseded[id] = true
			}
		}
		versions = append(versions, riskBatchRevision{batch.Id, batch.MatchedCount, batch.RevokedAt})
	}
	return superseded, versions, nil
}

// RevokeUserBanBatch restores a disable batch without replaying a committed prefix.
func RevokeUserBanBatch(operatorId, batchId int) (*BatchResult, error) {
	var batch UserBanBatch
	if err := DB.Where("id = ?", batchId).First(&batch).Error; err != nil {
		return nil, err
	}
	if batch.Status != UserBanBatchStatusApplied {
		return nil, errors.New("batch is not applied and cannot be revoked")
	}
	if batch.Action != RiskActionDisable {
		return nil, errors.New("only disable batches can be revoked")
	}
	var targets []int
	if err := common.UnmarshalJsonStr(batch.TargetIds, &targets); err != nil {
		return nil, fmt.Errorf("invalid targets for batch_id=%d: %w", batchId, err)
	}
	processed, restored := 0, 0
	if batch.RevokedAt != 0 {
		processed, restored = batch.MatchedCount, batch.AffectedCount
		if processed <= 0 || processed >= len(targets) || processed%riskBatchChunkSize != 0 || restored < 0 || restored > processed {
			return nil, fmt.Errorf("invalid revoke progress for batch_id=%d", batchId)
		}
	} else if batch.AffectedCount != len(targets) || batch.MatchedCount != len(targets) {
		// Older snapshots could include users never changed by the operation.
		return nil, fmt.Errorf("batch_id=%d has ambiguous affected IDs; manual review required", batchId)
	}
	if len(UniquePositiveUserIDs(targets)) != len(targets) {
		return nil, fmt.Errorf("invalid or duplicate targets for batch_id=%d", batchId)
	}
	superseded, versions, err := riskRevokeHistory(batchId, targets)
	if err != nil {
		return nil, fmt.Errorf("cannot revoke batch_id=%d: %w", batchId, err)
	}
	result := &BatchResult{Action: "revoke", BatchId: batchId, Requested: len(targets),
		Matched: processed, Affected: restored, Skipped: processed - restored, SkippedUsers: []RiskSkip{}}
	for _, chunk := range chunkUserIDs(targets[processed:], riskBatchChunkSize) {
		next := batch
		var changed []int
		err := DB.Transaction(func(tx *gorm.DB) error {
			var skipped []RiskSkip
			var err error
			changed, skipped, err = changeRiskChunk(tx, chunk, common.RoleRootUser, RiskActionEnable, superseded)
			if err != nil {
				return err
			}
			// Check for new or growing batches after locking these users. A race
			// aborts this chunk; a retry rebuilds the snapshot from the checkpoint.
			var current []riskBatchRevision
			if err := laterRiskBatches(tx, batchId).Select("id", "matched_count", "revoked_at").Find(&current).Error; err != nil {
				return err
			}
			if !slices.Equal(current, versions) {
				return errors.New("later risk batches changed; retry revocation")
			}
			next.MatchedCount = result.Matched + len(chunk)
			next.AffectedCount = result.Affected + len(changed)
			next.RevokedAt, next.RevokedBy = common.GetTimestamp(), operatorId
			if next.MatchedCount == len(targets) {
				next.Status = UserBanBatchStatusRevoked
			}
			// Preserve the full legacy []int snapshot, partitioning only the
			// processed prefix into actually restored IDs followed by skips.
			if len(skipped) > 0 || result.Skipped > 0 {
				copy(targets[next.AffectedCount:next.MatchedCount], targets[result.Affected:result.Matched])
				copy(targets[result.Affected:], changed)
				for i, skip := range skipped {
					targets[result.Matched+len(changed)+i] = skip.UserId
				}
				raw, err := common.Marshal(targets)
				if err != nil {
					return err
				}
				next.TargetIds = string(raw)
			}
			return saveRiskCheckpoint(tx, batch, &next)
		})
		if err != nil {
			if result.Matched == 0 {
				return nil, fmt.Errorf("cannot revoke batch_id=%d: %w", batchId, err)
			}
			return finishRiskBatch(operatorId, result, batch.Reason, err)
		}
		InvalidateUserCaches(changed)
		batch = next
		result.Matched, result.Affected = batch.MatchedCount, batch.AffectedCount
		result.Skipped = result.Matched - result.Affected
	}
	return finishRiskBatch(operatorId, result, batch.Reason, nil)
}

// ListUserBanBatches returns batch audit records newest first.
func ListUserBanBatches(page, pageSize int) ([]*UserBanBatch, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	var total int64
	if err := DB.Model(&UserBanBatch{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	batches := make([]*UserBanBatch, 0)
	if total == 0 {
		return batches, 0, nil
	}
	err := DB.Order("id DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&batches).Error
	return batches, total, err
}

// Even an empty apply/revoke must commit its audit transition once.
func chunkUserIDs(ids []int, size int) [][]int {
	if len(ids) == 0 {
		return [][]int{ids}
	}
	chunks := make([][]int, 0, (len(ids)+size-1)/size)
	for start := 0; start < len(ids); start += size {
		end := min(start+size, len(ids))
		chunks = append(chunks, ids[start:end])
	}
	return chunks
}
