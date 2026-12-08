package model

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestDecreaseUserQuotaBySupport(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	support := createAgentTestUser(t, "support_quota", "SUPPORT1")
	require.NoError(t, DB.Model(support).Update("role", common.RoleSupportUser).Error)
	user := createAgentTestUser(t, "common_quota", "COMMON1")
	require.NoError(t, DB.Model(user).Update("quota", 1000).Error)

	result, err := DecreaseUserQuotaBySupport(support.Id, common.RoleSupportUser, user.Id, 300, "service adjustment")
	require.NoError(t, err)
	require.Equal(t, user.Id, result.UserId)
	require.Equal(t, 300, result.QuotaDelta)
	require.Equal(t, 1000, result.QuotaBefore)
	require.Equal(t, 700, result.QuotaAfter)

	var updated User
	require.NoError(t, DB.First(&updated, user.Id).Error)
	require.Equal(t, 700, updated.Quota)
}

func TestAdjustUserQuotaBySupportRejectsIncreaseAndAllowsDecrease(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	support := createAgentTestUser(t, "support_adjust", "SUPPORT4")
	require.NoError(t, DB.Model(support).Update("role", common.RoleSupportUser).Error)
	user := createAgentTestUser(t, "common_adjust", "COMMON4")
	require.NoError(t, DB.Model(user).Update("quota", 1000).Error)

	_, err := AdjustUserQuotaBySupport(support.Id, common.RoleSupportUser, user.Id, 500, "compensation")
	require.Error(t, err)

	result, err := AdjustUserQuotaBySupport(support.Id, common.RoleSupportUser, user.Id, -300, "correction")
	require.NoError(t, err)
	require.Equal(t, -300, result.QuotaDelta)
	require.Equal(t, 1000, result.QuotaBefore)
	require.Equal(t, 700, result.QuotaAfter)

	var updated User
	require.NoError(t, DB.First(&updated, user.Id).Error)
	require.Equal(t, 700, updated.Quota)
}

func TestDecreaseUserQuotaBySupportRejectsNonCommonUser(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	support := createAgentTestUser(t, "support_reject", "SUPPORT2")
	require.NoError(t, DB.Model(support).Update("role", common.RoleSupportUser).Error)
	admin := createAgentTestUser(t, "admin_reject", "ADMIN1")
	require.NoError(t, DB.Model(admin).Updates(map[string]interface{}{
		"role":  common.RoleAdminUser,
		"quota": 1000,
	}).Error)

	_, err := DecreaseUserQuotaBySupport(support.Id, common.RoleSupportUser, admin.Id, 100, "bad target")
	require.Error(t, err)

	var updated User
	require.NoError(t, DB.First(&updated, admin.Id).Error)
	require.Equal(t, 1000, updated.Quota)
}

func TestDecreaseUserQuotaBySupportRejectsInsufficientQuota(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	support := createAgentTestUser(t, "support_insufficient", "SUPPORT3")
	require.NoError(t, DB.Model(support).Update("role", common.RoleSupportUser).Error)
	user := createAgentTestUser(t, "common_insufficient", "COMMON3")
	require.NoError(t, DB.Model(user).Update("quota", 50).Error)

	_, err := DecreaseUserQuotaBySupport(support.Id, common.RoleSupportUser, user.Id, 100, "too much")
	require.Error(t, err)

	var updated User
	require.NoError(t, DB.First(&updated, user.Id).Error)
	require.Equal(t, 50, updated.Quota)
}

func TestDefaultSidebarConfigForRoleIncludesErrorLogs(t *testing.T) {
	for _, role := range []int{common.RoleSupportUser, common.RoleAdminUser, common.RoleRootUser} {
		var config map[string]interface{}
		require.NoError(t, common.UnmarshalJsonStr(generateDefaultSidebarConfigForRole(role), &config))
		admin, ok := config["admin"].(map[string]interface{})
		require.True(t, ok)
		require.Equal(t, true, admin["error_logs"])
	}
}

func TestGetSupportManageUserByIdReturnsExtendedFields(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	suffix := common.GetRandomString(6)
	inviter := createAgentTestUser(t, "support_inviter_"+suffix, "SI"+suffix)
	user := createAgentTestUser(t, "support_target_"+suffix, "ST"+suffix)
	accessToken := "support-secret-token-" + suffix
	require.NoError(t, DB.Model(user).Updates(map[string]interface{}{
		"email":                "target_" + suffix + "@example.com",
		"status":               common.UserStatusEnabled,
		"group":                "vip",
		"request_count":        42,
		"last_api_activity_at": int64(1700000000),
		"remark":               "support note " + suffix,
		"inviter_id":           inviter.Id,
		"access_token":         accessToken,
		"setting":              `{"record_ip_log":true}`,
	}).Error)

	detail, err := GetSupportManageUserById(user.Id)
	require.NoError(t, err)
	require.Equal(t, "target_"+suffix+"@example.com", detail.Email)
	require.Equal(t, common.UserStatusEnabled, detail.Status)
	require.Equal(t, "vip", detail.Group)
	require.Equal(t, 42, detail.RequestCount)
	require.NotZero(t, detail.CreatedAt)
	require.EqualValues(t, 1700000000, detail.LastAPIActivityAt)
	require.Equal(t, "support note "+suffix, detail.Remark)
	require.Equal(t, inviter.Id, detail.InviterId)
	require.Equal(t, inviter.Username, detail.InviterUsername)

	listed, total, err := GetSupportManageUsers(&common.PageInfo{Page: 1, PageSize: 10})
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	var listedTarget *SupportManagedUser
	for _, item := range listed {
		if item.Id == user.Id {
			listedTarget = item
			break
		}
	}
	require.NotNil(t, listedTarget)
	require.Equal(t, "target_"+suffix+"@example.com", listedTarget.Email)
	require.Equal(t, "vip", listedTarget.Group)

	searched, total, err := SearchSupportManageUsers(user.Username, 0, 10)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, searched, 1)
	require.Equal(t, "target_"+suffix+"@example.com", searched[0].Email)
	require.Equal(t, "vip", searched[0].Group)

	admin := createAgentTestUser(t, "support_admin_"+suffix, "SA"+suffix)
	require.NoError(t, DB.Model(admin).Update("role", common.RoleAdminUser).Error)
	_, err = GetSupportManageUserById(admin.Id)
	require.Error(t, err)
}
