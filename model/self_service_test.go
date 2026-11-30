/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package model

import (
	"errors"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func prepareSelfServiceModelTest(t *testing.T) {
	t.Helper()
	truncateTables(t)
	require.NoError(t, DB.AutoMigrate(
		&SelfServiceRefundHistory{}, &SelfServiceClaimAttempt{},
		&SelfServiceUpgradeRule{}, &SelfServiceUpgradeHistory{},
	))
	for _, table := range []string{
		"self_service_refund_histories", "self_service_claim_attempts",
		"self_service_upgrade_rules", "self_service_upgrade_histories",
	} {
		require.NoError(t, DB.Exec("DELETE FROM "+table).Error)
		t.Cleanup(func() { DB.Exec("DELETE FROM " + table) })
	}
}

func createSelfServiceTestUser(t *testing.T, quota int, usedQuota int, group string) User {
	t.Helper()
	user := User{
		Username: "self-service-" + common.GetRandomString(8),
		Password: "unused-password-hash", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: group, Quota: quota,
		UsedQuota: usedQuota, AuthVersion: 1,
		AffCode: "self-service-aff-" + common.GetRandomString(8),
	}
	require.NoError(t, DB.Create(&user).Error)
	return user
}

func TestApplySelfServiceRefundsCreditsOnceAndEnforcesWalletAndDailyLimits(t *testing.T) {
	prepareSelfServiceModelTest(t)
	user := createSelfServiceTestUser(t, 500, 0, "standard")
	logs := []*Log{
		{Id: 8101, UserId: user.Id, Quota: 100, ModelName: "model-a", RequestId: "request-a"},
		{Id: 8102, UserId: user.Id, Quota: 200, ModelName: "model-b", RequestId: "request-b"},
	}

	count, credited, remaining, err := ApplySelfServiceRefunds(user.Id, user.Username, logs, 50, 3)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
	assert.Equal(t, 150, credited)
	assert.Equal(t, 1, remaining)
	assert.Equal(t, 650, getUserQuotaFromDB(t, user.Id))

	_, _, _, err = ApplySelfServiceRefunds(user.Id, user.Username, logs[:1], 50, 3)
	require.Error(t, err, "the unique log ID must reject a concurrent duplicate claim")
	assert.Equal(t, 650, getUserQuotaFromDB(t, user.Id), "duplicate insertion must roll back the wallet update")

	third := []*Log{{Id: 8103, UserId: user.Id, Quota: 100, ModelName: "model-c"}}
	_, _, _, err = ApplySelfServiceRefunds(user.Id, user.Username, third, 100, 2)
	assert.ErrorIs(t, err, ErrSelfServiceDailyLimitReached)
	assert.Equal(t, 650, getUserQuotaFromDB(t, user.Id))

	fullWalletUser := createSelfServiceTestUser(t, common.MaxWalletQuota, 0, "standard")
	_, _, _, err = ApplySelfServiceRefunds(fullWalletUser.Id, fullWalletUser.Username, third, 100, 10)
	assert.ErrorIs(t, err, ErrSelfServiceWalletLimitExceeded)
}

func TestUpgradeSelfServiceUserGroupRechecksEligibleRuleTransactionally(t *testing.T) {
	prepareSelfServiceModelTest(t)
	user := createSelfServiceTestUser(t, 400, 600, "standard")
	rule := &SelfServiceUpgradeRule{
		ThresholdQuota: 500, TargetGroup: "premium", Enabled: true,
	}
	require.NoError(t, DB.Create(rule).Error)

	toGroup, totalQuota, err := UpgradeSelfServiceUserGroup(user.Id, user.Username, "standard", rule.Id, "premium")
	require.NoError(t, err)
	assert.Equal(t, "premium", toGroup)
	assert.Equal(t, 1000, totalQuota)

	updated, err := GetUserById(user.Id, false)
	require.NoError(t, err)
	assert.Equal(t, "premium", updated.Group)

	_, _, err = UpgradeSelfServiceUserGroup(user.Id, user.Username, "standard", rule.Id, "premium")
	assert.True(t, errors.Is(err, ErrSelfServiceUpgradeChanged))
	var history SelfServiceUpgradeHistory
	require.NoError(t, DB.Where("user_id = ?", user.Id).First(&history).Error)
	assert.Equal(t, SelfServiceUpgradeStatusSuccess, history.Status)
}

func TestCalculateSelfServiceRefundQuotaUsesBillingBounds(t *testing.T) {
	quota, err := CalculateSelfServiceRefundQuota(101, 50)
	require.NoError(t, err)
	assert.Equal(t, 50, quota)
	_, err = CalculateSelfServiceRefundQuota(common.MaxQuota+1, 100)
	assert.Error(t, err)
	_, err = CalculateSelfServiceRefundQuota(100, 0)
	assert.Error(t, err)
}
