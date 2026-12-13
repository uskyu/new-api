package model

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createRiskTestUser(t *testing.T, username string, role, status int) *User {
	t.Helper()
	user := &User{
		Username:    username,
		Password:    "hashed-password",
		DisplayName: username,
		Role:        role,
		Status:      status,
		AffCode:     "AF" + common.GetRandomString(8),
	}
	require.NoError(t, DB.Create(user).Error)
	return user
}

func createRiskTestIPRecord(t *testing.T, userId int, ip string, firstSeenAt, lastSeenAt int64) {
	t.Helper()
	require.NoError(t, DB.Create(&UserIPRecord{
		UserId:      userId,
		Ip:          ip,
		FirstSeenAt: firstSeenAt,
		LastSeenAt:  lastSeenAt,
	}).Error)
}

func TestRiskBatchInputValidation(t *testing.T) {
	assert.Equal(t, []int{3, 1, 2}, UniquePositiveUserIDs([]int{0, -1, 3, 1, 3, 2}))

	_, err := ValidateRiskReason("   ")
	require.Error(t, err)
	_, err = ValidateRiskReason(strings.Repeat("x", riskReasonMaxLength+1))
	require.Error(t, err)
	normalized, err := ValidateRiskReason("  manual review  ")
	require.NoError(t, err)
	require.Equal(t, "manual review", normalized)

	_, err = BatchUpdateUserStatus(1, common.RoleRootUser, RiskActionDisable, []int{1}, "   ", "", 0)
	require.Error(t, err)
	_, err = BatchUpdateUserStatus(1, common.RoleRootUser, RiskActionDisable, []int{1}, strings.Repeat("x", riskReasonMaxLength+1), "", 0)
	require.Error(t, err)
}

func TestRiskBatchResultJSONContract(t *testing.T) {
	result := &BatchResult{
		Action:       RiskActionDisable,
		Requested:    2,
		Matched:      1,
		Affected:     1,
		Skipped:      1,
		BatchId:      7,
		SkippedUsers: []RiskSkip{{UserId: 9, Username: "root", Reason: "root_user"}},
	}
	raw, err := common.Marshal(result)
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, common.Unmarshal(raw, &decoded))
	skipped, ok := decoded["skipped"].(float64)
	require.True(t, ok, "skipped must be a JSON number")
	require.EqualValues(t, 1, skipped)
	skippedUsers, ok := decoded["skipped_users"].([]any)
	require.True(t, ok, "skipped_users must be a JSON array")
	require.Len(t, skippedUsers, 1)

	emptyRaw, err := common.Marshal(&BatchResult{SkippedUsers: make([]RiskSkip, 0)})
	require.NoError(t, err)
	require.Contains(t, string(emptyRaw), `"skipped_users":[]`)
}

func TestRiskUserListAndIPSQLite(t *testing.T) {
	runRiskUserListAndIPTest(t, TestDBDialectSQLite)
}

func TestRiskUserListAndIPMySQL(t *testing.T) {
	if os.Getenv("TEST_MYSQL_DSN") == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	runRiskUserListAndIPTest(t, TestDBDialectMySQL)
}

func TestRiskUserListAndIPPostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES_DSN") == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	runRiskUserListAndIPTest(t, TestDBDialectPostgres)
}

func runRiskUserListAndIPTest(t *testing.T, dialect TestDBDialect) {
	t.Helper()
	setupAgentTestDB(t, dialect)

	suffix := common.GetRandomString(6)
	root := createRiskTestUser(t, "rr_root_"+suffix, common.RoleRootUser, common.UserStatusEnabled)
	admin := createRiskTestUser(t, "rr_admin_"+suffix, common.RoleAdminUser, common.UserStatusEnabled)
	commonA := createRiskTestUser(t, "rr_a_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	commonB := createRiskTestUser(t, "rr_b_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	agentUser := createRiskTestUser(t, "rr_agent_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	deletedUser := createRiskTestUser(t, "rr_del_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	require.NoError(t, DB.Create(&AgentProfile{
		UserId: agentUser.Id,
		Status: AgentStatusEnabled,
	}).Error)
	require.NoError(t, DB.Delete(deletedUser).Error)

	const targetIP = "203.0.113.10"
	now := time.Now().Unix()
	createRiskTestIPRecord(t, commonA.Id, targetIP, now-100, now-10)
	createRiskTestIPRecord(t, commonA.Id, "203.0.113.11", now-50, now-5)
	createRiskTestIPRecord(t, commonB.Id, targetIP, now-200, now-20)
	createRiskTestIPRecord(t, agentUser.Id, targetIP, now-300, now-30)
	createRiskTestIPRecord(t, root.Id, targetIP, now-400, now-40)
	createRiskTestIPRecord(t, admin.Id, targetIP, now-500, now-50)
	createRiskTestIPRecord(t, deletedUser.Id, targetIP, now-600, now-60)

	require.NoError(t, DB.Create(&TopUp{
		UserId:     commonA.Id,
		Amount:     100,
		Money:      100,
		TradeNo:    "risk-list-topup-" + suffix,
		CreateTime: now,
		Status:     common.TopUpStatusSuccess,
	}).Error)
	require.NoError(t, DB.Create(&Redemption{
		Key:        common.GetRandomString(32),
		Name:       "risk-list-" + suffix,
		Quota:      100,
		Status:     common.RedemptionCodeStatusUsed,
		UsedUserId: commonB.Id,
	}).Error)

	items, total, err := GetRiskUsers("", "", targetIP, 0, 0, 0, 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, items, 3)
	itemsById := make(map[int]*RiskUserItem, len(items))
	for _, item := range items {
		itemsById[item.Id] = item
	}
	require.Contains(t, itemsById, commonA.Id)
	require.Contains(t, itemsById, commonB.Id)
	require.Contains(t, itemsById, agentUser.Id)
	assert.False(t, itemsById[root.Id] != nil)
	assert.EqualValues(t, 2, itemsById[commonA.Id].IpCount)
	assert.EqualValues(t, 1, itemsById[commonB.Id].IpCount)
	assert.False(t, itemsById[commonA.Id].IsAgent)
	assert.True(t, itemsById[agentUser.Id].IsAgent)
	assert.EqualValues(t, 1, itemsById[commonA.Id].RechargeCount)
	assert.True(t, itemsById[commonA.Id].HasRecharged)
	assert.EqualValues(t, 1, itemsById[commonB.Id].RechargeCount)
	assert.EqualValues(t, 0, itemsById[agentUser.Id].RechargeCount)

	groupName := "risk_group_" + suffix
	require.NoError(t, DB.Model(&User{}).Where("id = ?", commonB.Id).Update("group", groupName).Error)
	keywordItems, keywordTotal, err := GetRiskUsers("rr_a_"+suffix, "", "", 0, 0, 0, 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, keywordTotal)
	require.Len(t, keywordItems, 1)
	require.Equal(t, commonA.Id, keywordItems[0].Id)

	groupItems, groupTotal, err := GetRiskUsers("", groupName, targetIP, 0, 0, 0, 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, groupTotal)
	require.Len(t, groupItems, 1)
	require.Equal(t, commonB.Id, groupItems[0].Id)

	require.NoError(t, DB.Model(&User{}).Where("id = ?", commonA.Id).Update("last_ip_at", now-10).Error)
	lastIPItems, lastIPTotal, err := GetRiskUsers("rr_a_"+suffix, "", "", 0, now-15, now-5, 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, lastIPTotal)
	require.Len(t, lastIPItems, 1)
	require.Equal(t, commonA.Id, lastIPItems[0].Id)

	summary, err := GetRiskIPSummary(targetIP)
	require.NoError(t, err)
	require.EqualValues(t, 6, summary.UserCount)
	require.EqualValues(t, 6, summary.RecordCount)
	require.EqualValues(t, now-600, summary.FirstSeenAt)
	require.EqualValues(t, now-10, summary.LastSeenAt)

	history, err := GetUserIPHistory(commonA.Id)
	require.NoError(t, err)
	require.Len(t, history, 2)
	require.Equal(t, "203.0.113.11", history[0].Ip)
	require.Equal(t, "203.0.113.10", history[1].Ip)

	ids, err := ResolveRiskUserIDsByIP(targetIP)
	require.NoError(t, err)
	require.Len(t, ids, 6)
	for i := 1; i < len(ids); i++ {
		assert.Less(t, ids[i-1], ids[i])
	}

	require.NoError(t, DB.Model(&User{}).Where("id = ?", commonB.Id).Update("status", common.UserStatusDisabled).Error)
	disabledItems, disabledTotal, err := GetRiskUsers("", "", targetIP, common.UserStatusDisabled, 0, 0, 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, disabledTotal)
	require.Len(t, disabledItems, 1)
	require.Equal(t, commonB.Id, disabledItems[0].Id)
}

func TestRiskBatchStatusSQLite(t *testing.T) {
	runRiskBatchStatusTest(t, TestDBDialectSQLite)
}

func TestRiskBatchStatusMySQL(t *testing.T) {
	if os.Getenv("TEST_MYSQL_DSN") == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	runRiskBatchStatusTest(t, TestDBDialectMySQL)
}

func TestRiskBatchStatusPostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES_DSN") == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	runRiskBatchStatusTest(t, TestDBDialectPostgres)
}

func runRiskBatchStatusTest(t *testing.T, dialect TestDBDialect) {
	t.Helper()
	setupAgentTestDB(t, dialect)

	suffix := common.GetRandomString(6)
	root := createRiskTestUser(t, "rb_root_"+suffix, common.RoleRootUser, common.UserStatusEnabled)
	admin := createRiskTestUser(t, "rb_admin_"+suffix, common.RoleAdminUser, common.UserStatusEnabled)
	commonA := createRiskTestUser(t, "rb_a_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	commonB := createRiskTestUser(t, "rb_b_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	alreadyDisabled := createRiskTestUser(t, "rb_c_"+suffix, common.RoleCommonUser, common.UserStatusDisabled)
	agentUser := createRiskTestUser(t, "rb_agent_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	deletedUser := createRiskTestUser(t, "rb_del_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	require.NoError(t, DB.Create(&AgentProfile{UserId: agentUser.Id, Status: AgentStatusEnabled}).Error)
	require.NoError(t, DB.Delete(deletedUser).Error)

	missingId := 99999999
	result, err := BatchUpdateUserStatus(
		root.Id,
		common.RoleRootUser,
		RiskActionDisable,
		[]int{0, -1, root.Id, admin.Id, commonA.Id, commonA.Id, commonB.Id, alreadyDisabled.Id, agentUser.Id, deletedUser.Id, missingId},
		"batch disable test",
		`{"source":"test"}`,
		0,
	)
	require.NoError(t, err)
	require.Equal(t, RiskActionDisable, result.Action)
	require.Equal(t, 8, result.Requested)
	require.Equal(t, 2, result.Matched)
	require.Equal(t, 2, result.Affected)
	require.Equal(t, 6, result.Skipped)
	require.NotZero(t, result.BatchId)

	skipReasons := make(map[int]string, len(result.SkippedUsers))
	for _, skip := range result.SkippedUsers {
		skipReasons[skip.UserId] = skip.Reason
	}
	require.Equal(t, "root_user", skipReasons[root.Id])
	require.Equal(t, "not_common_user", skipReasons[admin.Id])
	require.Equal(t, "already_disabled", skipReasons[alreadyDisabled.Id])
	require.Equal(t, "agent_account", skipReasons[agentUser.Id])
	require.Equal(t, "not_found", skipReasons[deletedUser.Id])
	require.Equal(t, "not_found", skipReasons[missingId])

	var statusA, statusB int
	require.NoError(t, DB.Model(&User{}).Where("id = ?", commonA.Id).Pluck("status", &statusA).Error)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", commonB.Id).Pluck("status", &statusB).Error)
	require.Equal(t, common.UserStatusDisabled, statusA)
	require.Equal(t, common.UserStatusDisabled, statusB)

	var batch UserBanBatch
	require.NoError(t, DB.Where("id = ?", result.BatchId).First(&batch).Error)
	require.Equal(t, UserBanBatchStatusApplied, batch.Status)
	require.Equal(t, 2, batch.MatchedCount)
	require.Equal(t, 2, batch.AffectedCount)
	require.Equal(t, 6, batch.SkippedCount)
	var targetIds []int
	require.NoError(t, common.UnmarshalJsonStr(batch.TargetIds, &targetIds))
	require.ElementsMatch(t, []int{commonA.Id, commonB.Id}, targetIds)

	repeat, err := BatchUpdateUserStatus(root.Id, common.RoleRootUser, RiskActionDisable, []int{commonA.Id, commonB.Id}, "repeat", "", 0)
	require.NoError(t, err)
	require.Equal(t, 2, repeat.Requested)
	require.Equal(t, 0, repeat.Matched)
	require.Equal(t, 0, repeat.Affected)
	require.Equal(t, 2, repeat.Skipped)
	for _, skip := range repeat.SkippedUsers {
		require.Equal(t, "already_disabled", skip.Reason)
	}

	revoked, err := RevokeUserBanBatch(root.Id, result.BatchId)
	require.NoError(t, err)
	require.Equal(t, "revoke", revoked.Action)
	require.Equal(t, 2, revoked.Affected)
	require.Equal(t, 0, revoked.Skipped)

	var restoredStatusA, restoredStatusB int
	require.NoError(t, DB.Model(&User{}).Where("id = ?", commonA.Id).Pluck("status", &restoredStatusA).Error)
	require.NoError(t, DB.Model(&User{}).Where("id = ?", commonB.Id).Pluck("status", &restoredStatusB).Error)
	require.Equal(t, common.UserStatusEnabled, restoredStatusA)
	require.Equal(t, common.UserStatusEnabled, restoredStatusB)

	require.NoError(t, DB.Where("id = ?", result.BatchId).First(&batch).Error)
	require.Equal(t, UserBanBatchStatusRevoked, batch.Status)
	require.NotZero(t, batch.RevokedAt)
	require.Equal(t, root.Id, batch.RevokedBy)
	require.Equal(t, 2, batch.AffectedCount)

	_, err = RevokeUserBanBatch(root.Id, result.BatchId)
	require.Error(t, err)

	disabledAgain, err := BatchUpdateUserStatus(root.Id, common.RoleRootUser, RiskActionDisable, []int{commonA.Id}, "disable once", "", 0)
	require.NoError(t, err)
	require.Equal(t, 1, disabledAgain.Affected)
	enabledAgain, err := BatchUpdateUserStatus(root.Id, common.RoleRootUser, RiskActionEnable, []int{commonA.Id}, "enable once", "", 0)
	require.NoError(t, err)
	require.Equal(t, 1, enabledAgain.Affected)

	batches, batchTotal, err := ListUserBanBatches(1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 4, batchTotal)
	require.Len(t, batches, 4)
	require.Equal(t, RiskActionEnable, batches[0].Action)
	require.Equal(t, RiskActionDisable, batches[3].Action)

	var auditLogs int64
	require.NoError(t, DB.Model(&Log{}).Where("content LIKE ?", "%risk.batch_disable%").Count(&auditLogs).Error)
	assert.GreaterOrEqual(t, auditLogs, int64(2))
}

func TestRiskFilterPreviewSQLite(t *testing.T) {
	runRiskFilterPreviewTest(t, TestDBDialectSQLite)
}

func TestRiskFilterPreviewMySQL(t *testing.T) {
	if os.Getenv("TEST_MYSQL_DSN") == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	runRiskFilterPreviewTest(t, TestDBDialectMySQL)
}

func TestRiskFilterPreviewPostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES_DSN") == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	runRiskFilterPreviewTest(t, TestDBDialectPostgres)
}

func runRiskFilterPreviewTest(t *testing.T, dialect TestDBDialect) {
	t.Helper()
	setupAgentTestDB(t, dialect)

	suffix := common.GetRandomString(6)
	quotas := []int{0, 50, 100, 500, 1000}
	users := make([]*User, 0, len(quotas))
	for i, quota := range quotas {
		user := createRiskTestUser(t, "rf_"+suffix+"_"+strconv.Itoa(i), common.RoleCommonUser, common.UserStatusEnabled)
		require.NoError(t, DB.Model(&User{}).Where("id = ?", user.Id).Update("quota", quota).Error)
		user.Quota = quota
		users = append(users, user)
	}

	now := common.GetTimestamp()
	require.NoError(t, DB.Create(&TopUp{
		UserId:     users[0].Id,
		Amount:     100,
		Money:      100,
		TradeNo:    "risk-filter-topup-" + suffix,
		CreateTime: now,
		Status:     common.TopUpStatusSuccess,
	}).Error)
	require.NoError(t, DB.Create(&TopUp{
		UserId:     users[3].Id,
		Amount:     100,
		Money:      100,
		TradeNo:    "risk-filter-pending-" + suffix,
		CreateTime: now,
		Status:     common.TopUpStatusPending,
	}).Error)
	require.NoError(t, DB.Create(&TopUp{
		UserId:     users[3].Id,
		Amount:     0,
		Money:      0,
		TradeNo:    "risk-filter-zero-" + suffix,
		CreateTime: now,
		Status:     common.TopUpStatusSuccess,
	}).Error)

	usedRedemption := &Redemption{
		Key:        common.GetRandomString(32),
		Name:       "risk-filter-used-" + suffix,
		Quota:      100,
		Status:     common.RedemptionCodeStatusUsed,
		UsedUserId: users[1].Id,
	}
	require.NoError(t, DB.Create(usedRedemption).Error)
	deletedRedemption := &Redemption{
		Key:        common.GetRandomString(32),
		Name:       "risk-filter-deleted-" + suffix,
		Quota:      100,
		Status:     common.RedemptionCodeStatusUsed,
		UsedUserId: users[2].Id,
	}
	require.NoError(t, DB.Create(deletedRedemption).Error)
	require.NoError(t, DB.Delete(deletedRedemption).Error)

	preview, err := PreviewRiskFilter(RiskFilter{
		WindowLimit: 5,
		Order:       "asc",
		BalanceOp:   "none",
		Recharge:    "all",
		Status:      common.UserStatusEnabled,
	})
	require.NoError(t, err)
	require.EqualValues(t, 5, preview.CandidateCount)
	require.EqualValues(t, 5, preview.MatchedCount)
	require.EqualValues(t, 1650, preview.BalanceSum)
	require.Equal(t, users[4].Id, preview.BoundaryId)
	require.Len(t, preview.Sample, 5)
	for i, item := range preview.Sample {
		require.Equal(t, users[i].Id, item.Id)
	}
	require.True(t, preview.Sample[0].HasRecharged)
	assert.EqualValues(t, 1, preview.Sample[0].RechargeCount)
	require.True(t, preview.Sample[1].HasRecharged)
	// users[2] used a redemption that was soft-deleted later; it is still a recharge.
	require.True(t, preview.Sample[2].HasRecharged)
	// users[3] only has a zero-money topup, which does not count as a recharge.
	require.False(t, preview.Sample[3].HasRecharged)
	require.Zero(t, preview.Sample[3].RechargeCount)
	require.False(t, preview.Sample[4].HasRecharged)

	windowPreview, err := PreviewRiskFilter(RiskFilter{
		WindowLimit: 3,
		Order:       "asc",
		BalanceOp:   "none",
		Recharge:    "all",
		Status:      common.UserStatusEnabled,
	})
	require.NoError(t, err)
	require.EqualValues(t, 3, windowPreview.CandidateCount)
	require.EqualValues(t, 3, windowPreview.MatchedCount)
	require.Equal(t, users[2].Id, windowPreview.BoundaryId)
	require.Len(t, windowPreview.Sample, 3)
	for i, item := range windowPreview.Sample {
		require.Equal(t, users[i].Id, item.Id)
	}

	balanceBelow, err := PreviewRiskFilter(RiskFilter{
		WindowLimit:  5,
		Order:        "asc",
		BalanceOp:    "lt",
		BalanceQuota: 100,
		Recharge:     "all",
		Status:       common.UserStatusEnabled,
	})
	require.NoError(t, err)
	require.EqualValues(t, 2, balanceBelow.MatchedCount)
	require.EqualValues(t, 50, balanceBelow.BalanceSum)

	balanceAbove, err := PreviewRiskFilter(RiskFilter{
		WindowLimit:  5,
		Order:        "asc",
		BalanceOp:    "gt",
		BalanceQuota: 100,
		Recharge:     "all",
		Status:       common.UserStatusEnabled,
	})
	require.NoError(t, err)
	require.EqualValues(t, 2, balanceAbove.MatchedCount)
	require.EqualValues(t, 1500, balanceAbove.BalanceSum)

	neverRecharged, err := PreviewRiskFilter(RiskFilter{
		WindowLimit: 5,
		Order:       "asc",
		BalanceOp:   "none",
		Recharge:    "never",
		Status:      common.UserStatusEnabled,
	})
	require.NoError(t, err)
	require.EqualValues(t, 2, neverRecharged.MatchedCount)
	require.EqualValues(t, 2, neverRecharged.NeverRechargedCount)

	hasRecharged, err := PreviewRiskFilter(RiskFilter{
		WindowLimit: 5,
		Order:       "asc",
		BalanceOp:   "none",
		Recharge:    "has",
		Status:      common.UserStatusEnabled,
	})
	require.NoError(t, err)
	require.EqualValues(t, 3, hasRecharged.MatchedCount)
	require.EqualValues(t, 0, hasRecharged.NeverRechargedCount)

	descending, err := PreviewRiskFilter(RiskFilter{
		WindowLimit: 2,
		Order:       "desc",
		BalanceOp:   "none",
		Recharge:    "all",
		Status:      common.UserStatusEnabled,
	})
	require.NoError(t, err)
	require.EqualValues(t, 2, descending.MatchedCount)
	require.Equal(t, users[3].Id, descending.BoundaryId)
	require.Len(t, descending.Sample, 2)
	require.Equal(t, users[4].Id, descending.Sample[0].Id)
	require.Equal(t, users[3].Id, descending.Sample[1].Id)

	ascFilter := RiskFilter{
		WindowLimit: 3,
		Order:       "asc",
		BalanceOp:   "none",
		Recharge:    "all",
		Status:      common.UserStatusEnabled,
	}
	batchIds, err := GetRiskFilterUserIDsBatch(ascFilter, users[2].Id, true, 0, 2)
	require.NoError(t, err)
	require.Equal(t, []int{users[0].Id, users[1].Id}, batchIds)
	batchIds, err = GetRiskFilterUserIDsBatch(ascFilter, users[2].Id, true, batchIds[len(batchIds)-1], 2)
	require.NoError(t, err)
	require.Equal(t, []int{users[2].Id}, batchIds)

	descFilter := RiskFilter{
		WindowLimit: 2,
		Order:       "desc",
		BalanceOp:   "none",
		Recharge:    "all",
		Status:      common.UserStatusEnabled,
	}
	descIds, err := GetRiskFilterUserIDsBatch(descFilter, users[3].Id, true, 0, 1)
	require.NoError(t, err)
	require.Equal(t, []int{users[4].Id}, descIds)
	descIds, err = GetRiskFilterUserIDsBatch(descFilter, users[3].Id, true, descIds[0], 1)
	require.NoError(t, err)
	require.Equal(t, []int{users[3].Id}, descIds)

	require.NoError(t, DB.Model(&User{}).Where("id = ?", users[4].Id).Update("status", common.UserStatusDisabled).Error)
	disabledPreview, err := PreviewRiskFilter(RiskFilter{
		WindowLimit: 5,
		Order:       "asc",
		BalanceOp:   "none",
		Recharge:    "all",
		Status:      common.UserStatusDisabled,
	})
	require.NoError(t, err)
	require.EqualValues(t, 5, disabledPreview.CandidateCount)
	require.EqualValues(t, 1, disabledPreview.MatchedCount)
	require.Equal(t, users[4].Id, disabledPreview.Sample[0].Id)
}

func TestRiskFilterPreviewSampleLimitSQLite(t *testing.T) {
	runRiskFilterPreviewSampleLimitTest(t, TestDBDialectSQLite)
}

func TestRiskFilterPreviewSampleLimitMySQL(t *testing.T) {
	if os.Getenv("TEST_MYSQL_DSN") == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	runRiskFilterPreviewSampleLimitTest(t, TestDBDialectMySQL)
}

func TestRiskFilterPreviewSampleLimitPostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES_DSN") == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	runRiskFilterPreviewSampleLimitTest(t, TestDBDialectPostgres)
}

func runRiskFilterPreviewSampleLimitTest(t *testing.T, dialect TestDBDialect) {
	t.Helper()
	setupAgentTestDB(t, dialect)

	const userCount = 105
	suffix := common.GetRandomString(6)
	for i := 0; i < userCount; i++ {
		createRiskTestUser(t, fmt.Sprintf("rs_%s_%d", suffix, i), common.RoleCommonUser, common.UserStatusEnabled)
	}

	preview, err := PreviewRiskFilter(RiskFilter{
		WindowLimit: 200,
		Order:       "asc",
		BalanceOp:   "none",
		Recharge:    "all",
		Status:      common.UserStatusEnabled,
	})
	require.NoError(t, err)
	require.EqualValues(t, userCount, preview.CandidateCount)
	require.EqualValues(t, userCount, preview.MatchedCount)
	require.Zero(t, preview.BoundaryId)
	require.Len(t, preview.Sample, 100)
	for i := 1; i < len(preview.Sample); i++ {
		assert.Less(t, preview.Sample[i-1].Id, preview.Sample[i].Id)
	}
}

func TestRiskSharedIPsSQLite(t *testing.T) {
	runRiskSharedIPsTest(t, TestDBDialectSQLite)
}

func TestRiskSharedIPsMySQL(t *testing.T) {
	if os.Getenv("TEST_MYSQL_DSN") == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	runRiskSharedIPsTest(t, TestDBDialectMySQL)
}

func TestRiskSharedIPsPostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES_DSN") == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	runRiskSharedIPsTest(t, TestDBDialectPostgres)
}

func runRiskSharedIPsTest(t *testing.T, dialect TestDBDialect) {
	t.Helper()
	setupAgentTestDB(t, dialect)

	suffix := common.GetRandomString(6)
	now := time.Now().Unix()
	const sharedIP = "198.51.100.7"
	const singleIP = "198.51.100.8"

	userA := createRiskTestUser(t, "si_a_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	userB := createRiskTestUser(t, "si_b_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	userC := createRiskTestUser(t, "si_c_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	userD := createRiskTestUser(t, "si_d_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)

	createRiskTestIPRecord(t, userA.Id, sharedIP, now-300, now-10)
	createRiskTestIPRecord(t, userB.Id, sharedIP, now-200, now-20)
	createRiskTestIPRecord(t, userC.Id, sharedIP, now-100, now-5)
	createRiskTestIPRecord(t, userD.Id, singleIP, now-50, now-1)

	require.NoError(t, DB.Model(&User{}).Where("id = ?", userB.Id).Update("status", common.UserStatusDisabled).Error)

	items, total, err := GetRiskSharedIPs("", "", "", 2, false, "", "", 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, items, 1)
	item := items[0]
	require.Equal(t, sharedIP, item.Ip)
	require.EqualValues(t, 3, item.UserCount)
	require.EqualValues(t, 3, item.RecordCount)
	require.EqualValues(t, 1, item.BannedCount)
	require.EqualValues(t, now-300, item.FirstSeenAt)
	require.EqualValues(t, now-5, item.LastSeenAt)
	require.Len(t, item.Users, 3)
	require.Equal(t, userA.Id, item.Users[0].Id)
	require.Equal(t, userB.Id, item.Users[1].Id)
	require.Equal(t, userC.Id, item.Users[2].Id)
	require.Equal(t, common.UserStatusDisabled, item.Users[1].Status)

	hasBanned, hasBannedTotal, err := GetRiskSharedIPs("", "", "has_banned", 2, false, "", "", 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, hasBannedTotal)
	require.Len(t, hasBanned, 1)

	allBanned, allBannedTotal, err := GetRiskSharedIPs("", "", "all_banned", 2, false, "", "", 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 0, allBannedTotal)
	require.Len(t, allBanned, 0)

	keywordItems, keywordTotal, err := GetRiskSharedIPs("", "si_b_"+suffix, "", 2, false, "", "", 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, keywordTotal)
	require.Len(t, keywordItems, 1)
	require.Equal(t, sharedIP, keywordItems[0].Ip)

	ipKeywordItems, ipKeywordTotal, err := GetRiskSharedIPs("", "100.7", "", 2, false, "", "", 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, ipKeywordTotal)
	require.Len(t, ipKeywordItems, 1)
	require.Equal(t, sharedIP, ipKeywordItems[0].Ip)

	missingItems, missingTotal, err := GetRiskSharedIPs("", "missing_"+suffix, "", 2, false, "", "", 1, 10)
	require.NoError(t, err)
	require.Zero(t, missingTotal)
	require.Len(t, missingItems, 0)

	uniqueIPItems, uniqueIPTotal, err := GetRiskSharedIPs(singleIP, "", "", 2, false, "", "", 1, 10)
	require.NoError(t, err)
	require.Zero(t, uniqueIPTotal)
	require.Len(t, uniqueIPItems, 0)

	fewerAllowed, fewerTotal, err := GetRiskSharedIPs("", "", "", 4, false, "", "", 1, 10)
	require.NoError(t, err)
	require.Zero(t, fewerTotal)
	require.Len(t, fewerAllowed, 0)

	require.NoError(t, DB.Model(&User{}).Where("id IN ?", []int{userA.Id, userC.Id}).Update("status", common.UserStatusDisabled).Error)
	allBannedAgain, allBannedAgainTotal, err := GetRiskSharedIPs("", "", "all_banned", 2, false, "", "", 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, allBannedAgainTotal)
	require.Len(t, allBannedAgain, 1)
	require.Equal(t, sharedIP, allBannedAgain[0].Ip)
}

func TestRiskInvitersSQLite(t *testing.T) {
	runRiskInvitersTest(t, TestDBDialectSQLite)
}

func TestRiskInvitersMySQL(t *testing.T) {
	if os.Getenv("TEST_MYSQL_DSN") == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	runRiskInvitersTest(t, TestDBDialectMySQL)
}

func TestRiskInvitersPostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES_DSN") == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	runRiskInvitersTest(t, TestDBDialectPostgres)
}

func runRiskInvitersTest(t *testing.T, dialect TestDBDialect) {
	t.Helper()
	setupAgentTestDB(t, dialect)

	suffix := common.GetRandomString(6)
	root := createRiskTestUser(t, "ri_root_"+suffix, common.RoleRootUser, common.UserStatusEnabled)
	inviter := createRiskTestUser(t, "ri_inv_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	inviteeA := createRiskTestUser(t, "ri_a_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	inviteeB := createRiskTestUser(t, "ri_b_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	inviteeC := createRiskTestUser(t, "ri_c_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	for _, invitee := range []*User{inviteeA, inviteeB, inviteeC} {
		require.NoError(t, DB.Model(&User{}).Where("id = ?", invitee.Id).Update("inviter_id", inviter.Id).Error)
	}
	require.NoError(t, DB.Model(&User{}).Where("id = ?", inviteeB.Id).Update("status", common.UserStatusDisabled).Error)

	items, total, err := GetRiskInviters("", "", 1, "", "", 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, items, 1)
	item := items[0]
	require.Equal(t, inviter.Id, item.InviterId)
	require.Equal(t, inviter.Username, item.Username)
	require.EqualValues(t, 3, item.InviteeCount)
	require.EqualValues(t, 1, item.BannedInviteeCount)
	require.Equal(t, inviteeC.CreatedAt, item.LastInviteAt)
	require.Equal(t, inviter.CreatedAt, item.CreatedAt)

	minItems, minTotal, err := GetRiskInviters("", "", 3, "", "", 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, minTotal)
	require.Len(t, minItems, 1)

	fewerItems, fewerTotal, err := GetRiskInviters("", "", 4, "", "", 1, 10)
	require.NoError(t, err)
	require.Zero(t, fewerTotal)
	require.Len(t, fewerItems, 0)

	keywordItems, keywordTotal, err := GetRiskInviters("ri_inv_"+suffix, "", 1, "", "", 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, keywordTotal)
	require.Len(t, keywordItems, 1)
	require.Equal(t, inviter.Id, keywordItems[0].InviterId)

	disabledItems, disabledTotal, err := GetRiskInviters("", "disabled", 1, "", "", 1, 10)
	require.NoError(t, err)
	require.Zero(t, disabledTotal)
	require.Len(t, disabledItems, 0)

	inviteeItems, inviteeTotal, err := GetRiskInviterInvitees(inviter.Id, 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 3, inviteeTotal)
	require.Len(t, inviteeItems, 3)
	require.Equal(t, inviteeC.Id, inviteeItems[0].Id)
	require.Equal(t, inviteeA.Id, inviteeItems[2].Id)

	batchIds, err := ResolveRiskInviterBatchUserIDs(inviter.Id, true)
	require.NoError(t, err)
	require.Equal(t, []int{inviter.Id, inviteeA.Id, inviteeB.Id, inviteeC.Id}, batchIds)

	result, err := BatchUpdateUserStatus(
		root.Id,
		common.RoleRootUser,
		RiskActionDisable,
		batchIds,
		"inviter batch test",
		`{"source":"test"}`,
		0,
	)
	require.NoError(t, err)
	require.Equal(t, 4, result.Requested)
	require.Equal(t, 3, result.Matched)
	require.Equal(t, 3, result.Affected)
	require.Equal(t, 1, result.Skipped)
	require.Equal(t, "already_disabled", result.SkippedUsers[0].Reason)
	require.Equal(t, inviteeB.Id, result.SkippedUsers[0].UserId)

	var inviterStatus int
	require.NoError(t, DB.Model(&User{}).Where("id = ?", inviter.Id).Pluck("status", &inviterStatus).Error)
	require.Equal(t, common.UserStatusDisabled, inviterStatus)

	disabledAfterBatch, disabledAfterTotal, err := GetRiskInviters("", "disabled", 1, "", "", 1, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, disabledAfterTotal)
	require.Len(t, disabledAfterBatch, 1)
	require.Equal(t, inviter.Id, disabledAfterBatch[0].InviterId)
}

func TestRiskOverviewSQLite(t *testing.T) {
	runRiskOverviewTest(t, TestDBDialectSQLite)
}

func TestRiskOverviewMySQL(t *testing.T) {
	if os.Getenv("TEST_MYSQL_DSN") == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	runRiskOverviewTest(t, TestDBDialectMySQL)
}

func TestRiskOverviewPostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES_DSN") == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	runRiskOverviewTest(t, TestDBDialectPostgres)
}

func runRiskOverviewTest(t *testing.T, dialect TestDBDialect) {
	t.Helper()
	setupAgentTestDB(t, dialect)

	suffix := common.GetRandomString(6)
	now := common.GetTimestamp()
	inviter := createRiskTestUser(t, "ro_inv_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	userA := createRiskTestUser(t, "ro_a_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	userB := createRiskTestUser(t, "ro_b_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)
	userC := createRiskTestUser(t, "ro_c_"+suffix, common.RoleCommonUser, common.UserStatusEnabled)

	require.NoError(t, DB.Model(&User{}).Where("id IN ?", []int{userA.Id, userB.Id}).Update("inviter_id", inviter.Id).Error)

	createRiskTestIPRecord(t, userA.Id, "10.10.0.1", now-100, now-10)
	createRiskTestIPRecord(t, userB.Id, "10.10.0.1", now-200, now-20)
	createRiskTestIPRecord(t, userC.Id, "10.10.0.2", now-300, now-100000)
	createRiskTestIPRecord(t, userA.Id, "10.10.0.3", now-50, now-30)

	overview, err := GetRiskOverview()
	require.NoError(t, err)
	require.EqualValues(t, 3, overview.TrackedUsers)
	require.EqualValues(t, 3, overview.TrackedIPs)
	require.EqualValues(t, 1, overview.SharedIPGroups)
	require.EqualValues(t, 1, overview.InviterCount)
	require.EqualValues(t, 3, overview.ActiveRecords24h)
}
