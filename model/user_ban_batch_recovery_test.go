package model

import (
	"fmt"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func setupRiskRecoveryUsers(t *testing.T, first, count int) (int, []int) {
	t.Helper()
	db := setupAgentTestDB(t, TestDBDialectSQLite)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	root := createRiskTestUser(t, "recovery_root", common.RoleRootUser, common.UserStatusEnabled)
	ids := make([]int, count)
	users := make([]User, count)
	for i := range users {
		ids[i] = first + i
		name := fmt.Sprintf("risk_%d", i)
		users[i] = User{Id: ids[i], Username: name, Password: "test", AffCode: name, Role: common.RoleCommonUser, Status: common.UserStatusEnabled}
	}
	require.NoError(t, db.Select("id", "username", "password", "aff_code", "role", "status").CreateInBatches(users, 100).Error)
	return root.Id, ids
}

func riskRecoveryBatch(t *testing.T, id int) (UserBanBatch, []int) {
	t.Helper()
	var batch UserBanBatch
	require.NoError(t, DB.First(&batch, id).Error)
	var targets []int
	require.NoError(t, common.UnmarshalJsonStr(batch.TargetIds, &targets))
	return batch, targets
}

func requireRiskDisabled(t *testing.T, ids []int) {
	t.Helper()
	var disabled []int
	require.NoError(t, DB.Model(&User{}).Where("status = ?", common.UserStatusDisabled).Order("id").Pluck("id", &disabled).Error)
	require.Equal(t, ids, disabled)
}

func TestRiskBatchCommitRecoverySQLite(t *testing.T) {
	root, ids := setupRiskRecoveryUsers(t, 10, riskBatchChunkSize+1)
	apply := func() (*BatchResult, error) {
		return BatchUpdateUserStatus(root, common.RoleRootUser, RiskActionDisable, ids, "review", `{"source":"test"}`, 12)
	}
	// No user changes can escape a failed audit insert, even in the first chunk.
	require.NoError(t, DB.Exec(`CREATE TRIGGER fail_insert BEFORE INSERT ON user_ban_batches
		BEGIN SELECT RAISE(ABORT, 'audit insert failed'); END`).Error)
	result, err := apply()
	require.ErrorContains(t, err, "audit insert failed")
	require.Nil(t, result)
	requireRiskDisabled(t, []int{})
	require.NoError(t, DB.Exec("DROP TRIGGER fail_insert").Error)

	// Fail the second checkpoint, after the corresponding user update.
	require.NoError(t, DB.Exec(`CREATE TRIGGER fail_checkpoint BEFORE UPDATE ON user_ban_batches
		BEGIN SELECT RAISE(ABORT, 'checkpoint failed'); END`).Error)
	partial, err := apply()
	require.ErrorContains(t, err, "partially committed")
	require.NotNil(t, partial)
	require.ErrorContains(t, err, fmt.Sprintf("batch_id=%d", partial.BatchId))
	require.Equal(t, 500, partial.Affected)
	requireRiskDisabled(t, ids[:500])
	batch, targets := riskRecoveryBatch(t, partial.BatchId)
	require.Equal(t, ids[:500], targets)
	require.Equal(t, UserBanBatchStatusApplied, batch.Status)
	require.Equal(t, 500, batch.AffectedCount)
	require.Equal(t, 500, batch.MatchedCount)
	require.Equal(t, 12, batch.BoundaryId)
	var logs int64
	require.NoError(t, DB.Model(&Log{}).Where("content LIKE ?", "%outcome=partial%").Count(&logs).Error)
	require.EqualValues(t, 1, logs)
	require.NoError(t, DB.Exec("DROP TRIGGER fail_checkpoint").Error)

	retry, err := apply()
	require.NoError(t, err)
	require.Equal(t, 1, retry.Affected)
	require.Equal(t, 500, retry.Skipped)
	_, targets = riskRecoveryBatch(t, retry.BatchId)
	require.Equal(t, ids[500:], targets)
	_, err = RevokeUserBanBatch(root, partial.BatchId)
	require.NoError(t, err)
	requireRiskDisabled(t, ids[500:])
}

func TestRiskBatchRevokeRecoverySQLite(t *testing.T) {
	root, ids := setupRiskRecoveryUsers(t, 10, riskBatchChunkSize+2)
	apply := func(action string, users []int) *BatchResult {
		result, err := BatchUpdateUserStatus(root, common.RoleRootUser, action, users, "review", "", 0)
		require.NoError(t, err)
		return result
	}
	original := apply(RiskActionDisable, ids)
	require.Empty(t, original.BatchIds)
	batches, total, err := ListUserBanBatches(1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, len(ids), batches[0].AffectedCount)
	// A later ban, a promotion, and an active agent must all survive revocation.
	enable := apply(RiskActionEnable, ids[:1])
	apply(RiskActionDisable, ids[:1])
	_, err = RevokeUserBanBatch(root, enable.BatchId)
	require.ErrorContains(t, err, "only disable")
	require.NoError(t, DB.Model(&User{}).Where("id = ?", ids[1]).Update("role", common.RoleAdminUser).Error)
	require.NoError(t, DB.Create(&AgentProfile{UserId: ids[2], Status: AgentStatusEnabled}).Error)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", ids[501]).Update("role", common.RoleRootUser).Error)
	require.NoError(t, DB.Exec(`CREATE TRIGGER fail_revoke BEFORE UPDATE ON user_ban_batches WHEN NEW.status = 'revoked'
		BEGIN SELECT RAISE(ABORT, 'revoke failed'); END`).Error)
	partial, err := RevokeUserBanBatch(root, original.BatchId)
	require.ErrorContains(t, err, "partially committed")
	require.Equal(t, 497, partial.Affected)
	require.Equal(t, 3, partial.Skipped)
	batch, targets := riskRecoveryBatch(t, original.BatchId)
	require.Equal(t, UserBanBatchStatusApplied, batch.Status)
	require.NotZero(t, batch.RevokedAt)
	require.Equal(t, 500, batch.MatchedCount)
	require.Equal(t, 497, batch.AffectedCount)
	require.Equal(t, ids[3:500], targets[:497])
	require.Equal(t, ids[500:], targets[500:])
	requireRiskDisabled(t, []int{ids[0], ids[1], ids[2], ids[500], ids[501]})

	// Changes after a committed chunk must not be replayed, including its skips.
	require.NoError(t, DB.Exec("DROP TRIGGER fail_revoke").Error)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", ids[3]).Update("status", common.UserStatusDisabled).Error)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", ids[1]).Update("role", common.RoleCommonUser).Error)
	resumed, err := RevokeUserBanBatch(root, original.BatchId)
	require.NoError(t, err)
	require.Equal(t, 502, resumed.Matched)
	require.Equal(t, 498, resumed.Affected)
	require.Equal(t, 4, resumed.Skipped)
	requireRiskDisabled(t, []int{ids[0], ids[1], ids[2], ids[3], ids[501]})
	batch, targets = riskRecoveryBatch(t, original.BatchId)
	require.Equal(t, UserBanBatchStatusRevoked, batch.Status)
	require.Equal(t, root, batch.RevokedBy)
	require.Equal(t, 498, batch.AffectedCount)
	require.Equal(t, ids[3:501], targets[:498])
	require.ElementsMatch(t, ids, targets)
	_, err = RevokeUserBanBatch(root, original.BatchId)
	require.Error(t, err)
}

func TestRiskBatchGuardsSQLite(t *testing.T) {
	root, ids := setupRiskRecoveryUsers(t, 10, 3)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", ids[2]).Update("status", 99).Error)
	// A statement with fewer affected rows than validated IDs cannot be audited safely.
	require.NoError(t, DB.Exec(`CREATE TRIGGER omit_update BEFORE UPDATE OF status ON users WHEN OLD.id = 11
		BEGIN SELECT RAISE(IGNORE); END`).Error)
	_, err := BatchUpdateUserStatus(root, common.RoleRootUser, RiskActionDisable, ids, "review", "", 0)
	require.ErrorContains(t, err, "chunk rolled back")
	requireRiskDisabled(t, []int{})
	require.NoError(t, DB.Exec("DROP TRIGGER omit_update").Error)
	result, err := BatchUpdateUserStatus(root, common.RoleRootUser, RiskActionDisable, ids, "review", "", 0)
	require.NoError(t, err)
	require.Equal(t, 2, result.Affected)
	require.Equal(t, "invalid_status", result.SkippedUsers[0].Reason)
	batch, targets := riskRecoveryBatch(t, result.BatchId)
	require.Equal(t, ids[:2], targets)
	// An old row listing more targets than actually changed cannot be guessed at.
	require.NoError(t, DB.Model(&batch).Update("affected_count", 1).Error)
	_, err = RevokeUserBanBatch(root, batch.Id)
	require.ErrorContains(t, err, "ambiguous")
	require.NoError(t, DB.Model(&batch).Update("affected_count", 2).Error)
	// A newer checkpoint appearing between the snapshot and the SQL write aborts the chunk.
	require.NoError(t, DB.Exec(`CREATE TRIGGER intervening_batch AFTER UPDATE OF status ON users WHEN OLD.id = 10
		BEGIN INSERT INTO user_ban_batches(action, target_ids, matched_count) VALUES ('disable', '[10]', 1); END`).Error)
	_, err = RevokeUserBanBatch(root, batch.Id)
	require.ErrorContains(t, err, "later risk batches changed")
	require.NoError(t, DB.Exec("DROP TRIGGER intervening_batch").Error)
	history := make([]UserBanBatch, riskBatchHistoryLimit+1)
	for i := range history {
		history[i] = UserBanBatch{Action: RiskActionDisable, TargetIds: "[]"}
	}
	require.NoError(t, DB.CreateInBatches(history, 25).Error)
	_, err = RevokeUserBanBatch(root, batch.Id)
	require.ErrorContains(t, err, "manual review required")
	requireRiskDisabled(t, ids[:2])
}

func TestRiskBatchInterleavedSQLite(t *testing.T) {
	root, ids := setupRiskRecoveryUsers(t, 10, riskBatchChunkSize+1)
	// Model a second ban and manual release before the long request reaches ID 510.
	// Appending the last user to the older row would make the second ban appear newer.
	require.NoError(t, DB.Exec(`CREATE TRIGGER other_batch AFTER INSERT ON user_ban_batches WHEN NEW.id = 1
		BEGIN
			UPDATE users SET status = 2 WHERE id = 510;
			INSERT INTO user_ban_batches(action, matched_count, affected_count, skipped_count, target_ids)
			VALUES ('disable', 1, 1, 0, '[510]');
			UPDATE users SET status = 1 WHERE id = 510;
		END`).Error)
	result, err := BatchUpdateUserStatus(root, common.RoleRootUser, RiskActionDisable, ids, "review", "", 0)
	require.NoError(t, err)
	require.Equal(t, []int{1, 3}, result.BatchIds)
	revoked, err := RevokeUserBanBatch(root, 2)
	require.NoError(t, err)
	require.Zero(t, revoked.Affected)
	require.Equal(t, 1, revoked.Skipped)
	requireRiskDisabled(t, ids)
}

func TestRiskBatchTextSplitSQLite(t *testing.T) {
	// 6,000 ten-digit IDs need 66,001 bytes in an ordinary JSON []int.
	root, ids := setupRiskRecoveryUsers(t, 1000000000, 6000)
	_, err := BatchUpdateUserStatus(root, common.RoleRootUser, RiskActionDisable, ids[:1], "review", strings.Repeat("界", riskBatchTextBytes/3+1), 0)
	require.ErrorContains(t, err, "scope")
	result, err := BatchUpdateUserStatus(root, common.RoleRootUser, RiskActionDisable, ids, "review", `{"source":"test"}`, 3)
	require.NoError(t, err)
	require.Equal(t, len(ids), result.Affected)
	require.Len(t, result.BatchIds, 2)
	require.Equal(t, result.BatchId, result.BatchIds[0])
	require.Contains(t, result.Message, fmt.Sprint(result.BatchIds))
	var all []int
	for _, id := range result.BatchIds {
		batch, targets := riskRecoveryBatch(t, id)
		require.LessOrEqual(t, len(batch.TargetIds), riskBatchTextBytes)
		require.Equal(t, len(targets), batch.AffectedCount)
		require.Equal(t, `{"source":"test"}`, batch.Scope)
		all = append(all, targets...)
		revoked, err := RevokeUserBanBatch(root, id)
		require.NoError(t, err)
		require.Equal(t, len(targets), revoked.Affected)
	}
	require.Equal(t, ids, all)
	requireRiskDisabled(t, []int{})
}
