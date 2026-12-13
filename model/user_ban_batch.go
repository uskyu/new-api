package model

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

const (
	UserBanBatchStatusApplied = "applied"
	UserBanBatchStatusRevoked = "revoked"

	RiskActionDisable = "disable"
	RiskActionEnable  = "enable"

	riskBatchChunkSize  = 500
	riskReasonMaxLength = 255
)

// UserBanBatch records one bulk risk-control status change and its filter snapshot.
// TargetIds is intentionally not exposed over JSON because it can hold thousands of ids.
// For an applied batch AffectedCount is the number of users disabled/enabled by the
// operation; for a revoked batch it is overwritten with the number of users restored
// to enabled by the revocation.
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

func recordRiskBatchAudit(operatorId int, result *BatchResult, reason string) {
	RecordLog(operatorId, LogTypeManage, fmt.Sprintf(
		"risk.batch_%s action=%s requested=%d matched=%d affected=%d skipped=%d batch_id=%d reason=%s",
		result.Action, result.Action, result.Requested, result.Matched, result.Affected, result.Skipped, result.BatchId, reason))
}

// BatchUpdateUserStatus disables or enables ordinary users in short 500-row batches.
// Agent accounts are skipped by design and are never included through an option.
func BatchUpdateUserStatus(operatorId, operatorRole int, action string, userIDs []int, reason, scope string, boundaryId int) (*BatchResult, error) {
	if action != RiskActionDisable && action != RiskActionEnable {
		return nil, errors.New("action must be disable or enable")
	}
	reason, err := ValidateRiskReason(reason)
	if err != nil {
		return nil, err
	}

	uniqueIds := UniquePositiveUserIDs(userIDs)
	requested := len(uniqueIds)
	targetStatus := common.UserStatusDisabled
	fromStatus := common.UserStatusEnabled
	alreadyReason := "already_disabled"
	if action == RiskActionEnable {
		targetStatus = common.UserStatusEnabled
		fromStatus = common.UserStatusDisabled
		alreadyReason = "already_enabled"
	}

	eligibleIds := make([]int, 0, requested)
	skipped := make([]RiskSkip, 0)

	for _, chunk := range chunkUserIDs(uniqueIds, riskBatchChunkSize) {
		var users []User
		if err := DB.Select("id", "username", "role", "status").
			Where("id IN ?", chunk).
			Order("id ASC").
			Find(&users).Error; err != nil {
			return nil, err
		}

		enabledAgentIds := make([]int, 0)
		if err := DB.Model(&AgentProfile{}).
			Where("user_id IN ? AND status = ?", chunk, AgentStatusEnabled).
			Pluck("user_id", &enabledAgentIds).Error; err != nil {
			return nil, err
		}
		agentMap := make(map[int]bool, len(enabledAgentIds))
		for _, userId := range enabledAgentIds {
			agentMap[userId] = true
		}

		userMap := make(map[int]User, len(users))
		for _, user := range users {
			userMap[user.Id] = user
		}
		for _, userId := range chunk {
			user, exists := userMap[userId]
			if !exists {
				skipped = append(skipped, RiskSkip{UserId: userId, Reason: "not_found"})
				continue
			}
			if user.Role == common.RoleRootUser {
				skipped = append(skipped, RiskSkip{UserId: userId, Username: user.Username, Reason: "root_user"})
				continue
			}
			if user.Role != common.RoleCommonUser {
				skipped = append(skipped, RiskSkip{UserId: userId, Username: user.Username, Reason: "not_common_user"})
				continue
			}
			if agentMap[userId] {
				skipped = append(skipped, RiskSkip{UserId: userId, Username: user.Username, Reason: "agent_account"})
				continue
			}
			if user.Status == targetStatus {
				skipped = append(skipped, RiskSkip{UserId: userId, Username: user.Username, Reason: alreadyReason})
				continue
			}
			if operatorRole != common.RoleRootUser && user.Role >= operatorRole {
				skipped = append(skipped, RiskSkip{UserId: userId, Username: user.Username, Reason: "insufficient_privilege"})
				continue
			}
			eligibleIds = append(eligibleIds, userId)
		}
	}

	affected := 0
	for _, chunk := range chunkUserIDs(eligibleIds, riskBatchChunkSize) {
		var chunkAffected int64
		err := DB.Transaction(func(tx *gorm.DB) error {
			result := tx.Model(&User{}).
				Where("id IN ? AND status = ? AND role = ?", chunk, fromStatus, common.RoleCommonUser).
				Update("status", targetStatus)
			if result.Error != nil {
				return result.Error
			}
			chunkAffected = result.RowsAffected
			return nil
		})
		if err != nil {
			return nil, err
		}
		affected += int(chunkAffected)
		InvalidateUserCaches(chunk)
	}

	targetIdsJson, err := common.Marshal(eligibleIds)
	if err != nil {
		return nil, err
	}
	batch := &UserBanBatch{
		OperatorId:    operatorId,
		Action:        action,
		Reason:        reason,
		Scope:         scope,
		BoundaryId:    boundaryId,
		MatchedCount:  len(eligibleIds),
		AffectedCount: affected,
		SkippedCount:  len(skipped),
		TargetIds:     string(targetIdsJson),
		Status:        UserBanBatchStatusApplied,
		CreatedAt:     common.GetTimestamp(),
	}
	if err := DB.Create(batch).Error; err != nil {
		return nil, err
	}

	result := &BatchResult{
		Action:       action,
		Requested:    requested,
		Matched:      len(eligibleIds),
		Affected:     affected,
		Skipped:      len(skipped),
		BatchId:      batch.Id,
		SkippedUsers: skipped,
	}
	recordRiskBatchAudit(operatorId, result, reason)
	return result, nil
}

// RevokeUserBanBatch re-enables the ordinary users targeted by an applied batch.
func RevokeUserBanBatch(operatorId, batchId int) (*BatchResult, error) {
	var batch UserBanBatch
	if err := DB.Where("id = ?", batchId).First(&batch).Error; err != nil {
		return nil, err
	}
	if batch.Status != UserBanBatchStatusApplied {
		return nil, errors.New("batch is not applied and cannot be revoked")
	}

	var targetIds []int
	if strings.TrimSpace(batch.TargetIds) != "" {
		if err := common.UnmarshalJsonStr(batch.TargetIds, &targetIds); err != nil {
			return nil, err
		}
	}
	targetIds = UniquePositiveUserIDs(targetIds)

	restored := 0
	for _, chunk := range chunkUserIDs(targetIds, riskBatchChunkSize) {
		var chunkAffected int64
		err := DB.Transaction(func(tx *gorm.DB) error {
			result := tx.Model(&User{}).
				Where("id IN ? AND status = ? AND role = ?", chunk, common.UserStatusDisabled, common.RoleCommonUser).
				Update("status", common.UserStatusEnabled)
			if result.Error != nil {
				return result.Error
			}
			chunkAffected = result.RowsAffected
			return nil
		})
		if err != nil {
			return nil, err
		}
		restored += int(chunkAffected)
		InvalidateUserCaches(chunk)
	}

	if err := DB.Model(&UserBanBatch{}).
		Where("id = ?", batch.Id).
		Updates(map[string]any{
			"status":         UserBanBatchStatusRevoked,
			"revoked_at":     common.GetTimestamp(),
			"revoked_by":     operatorId,
			"affected_count": restored,
		}).Error; err != nil {
		return nil, err
	}

	result := &BatchResult{
		Action:       "revoke",
		Requested:    len(targetIds),
		Matched:      len(targetIds),
		Affected:     restored,
		Skipped:      len(targetIds) - restored,
		BatchId:      batch.Id,
		SkippedUsers: make([]RiskSkip, 0),
	}
	recordRiskBatchAudit(operatorId, result, batch.Reason)
	return result, nil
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

// chunkUserIDs splits a list into fixed-size slices for queries and updates.
func chunkUserIDs(ids []int, size int) [][]int {
	if len(ids) == 0 {
		return nil
	}
	chunks := make([][]int, 0, (len(ids)+size-1)/size)
	for start := 0; start < len(ids); start += size {
		end := min(start+size, len(ids))
		chunks = append(chunks, ids[start:end])
	}
	return chunks
}
