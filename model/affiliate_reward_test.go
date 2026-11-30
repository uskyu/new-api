package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func preserveAffiliateSetting(t *testing.T) {
	t.Helper()
	setting := operation_setting.GetAffiliateSetting()
	previous := *setting
	t.Cleanup(func() { *setting = previous })
}

func TestAffiliateWithdrawableKeepsLegacyQuotaFreeOfPendingLedger(t *testing.T) {
	preserveAffiliateSetting(t)
	setting := operation_setting.GetAffiliateSetting()
	setting.InviterWithdrawRequireInviteeRecharge = true
	setting.UnrechargedWithdrawRatio = 0

	withdrawable := computeAffiliateWithdrawable(1200, []AffiliateReward{{
		InviterQuota:          500,
		InviterRewardEligible: true,
		InviterRewardGranted:  false,
	}})
	require.Equal(t, 1200, withdrawable.Withdrawable)
	require.Zero(t, withdrawable.Locked)
	require.Equal(t, 1200, withdrawable.LegacyRemaining)
}

func TestAffiliateWithdrawableAppliesRechargeRatiosToGrantedRewards(t *testing.T) {
	preserveAffiliateSetting(t)
	setting := operation_setting.GetAffiliateSetting()
	setting.InviterWithdrawRequireInviteeRecharge = true
	setting.UnrechargedWithdrawRatio = 40
	setting.RechargedWithdrawRatio = 60

	withdrawable := computeAffiliateWithdrawable(1000, []AffiliateReward{
		{InviterQuota: 500, InviterRewardGranted: true},
		{InviterQuota: 500, InviterRewardGranted: true, UnlockedAt: 1},
	})
	require.Equal(t, 500, withdrawable.Withdrawable)
	require.Equal(t, 500, withdrawable.Locked)
	require.Equal(t, 200, withdrawable.LockedRemaining)
	require.Equal(t, 300, withdrawable.UnlockedRemaining)
}

func prepareAffiliateRewardDB(t *testing.T) {
	t.Helper()
	truncateTables(t)
	require.NoError(t, DB.AutoMigrate(&User{}, &AffiliateReward{}))
	require.NoError(t, DB.Exec("DELETE FROM affiliate_rewards").Error)
	t.Cleanup(func() { DB.Exec("DELETE FROM affiliate_rewards") })
}

func TestActivatePendingInviteRewardIsIdempotent(t *testing.T) {
	prepareAffiliateRewardDB(t)
	oldInviterQuota := common.QuotaForInviter
	common.QuotaForInviter = 120
	t.Cleanup(func() { common.QuotaForInviter = oldInviterQuota })

	inviter := User{Username: "first-call-inviter", Password: "test-password", AffCode: "first-call-inviter"}
	invitee := User{
		Username: "first-call-invitee", Password: "test-password", AffCode: "first-call-invitee",
		InviterId: 1, InviteRewardStatus: InviteRewardStatusPending,
	}
	require.NoError(t, DB.Create(&inviter).Error)
	invitee.InviterId = inviter.Id
	require.NoError(t, DB.Create(&invitee).Error)
	require.NoError(t, DB.Create(&AffiliateReward{
		InviterId: inviter.Id, InviteeId: invitee.Id, InviterQuota: 120,
		InviterRewardEligible: true,
	}).Error)

	firstCallAt := time.Now().Unix()
	gotInviterId, gotQuota, err := ActivatePendingInviteReward(invitee.Id, firstCallAt)
	require.NoError(t, err)
	assert.Equal(t, inviter.Id, gotInviterId)
	assert.Equal(t, 120, gotQuota)
	gotInviterId, gotQuota, err = ActivatePendingInviteReward(invitee.Id, firstCallAt+1)
	require.NoError(t, err)
	assert.Zero(t, gotInviterId)
	assert.Zero(t, gotQuota)

	var storedInviter User
	var storedInvitee User
	var reward AffiliateReward
	require.NoError(t, DB.First(&storedInviter, inviter.Id).Error)
	require.NoError(t, DB.First(&storedInvitee, invitee.Id).Error)
	require.NoError(t, DB.First(&reward, "invitee_id = ?", invitee.Id).Error)
	assert.Equal(t, 1, storedInviter.AffCount)
	assert.Equal(t, 120, storedInviter.AffQuota)
	assert.Equal(t, InviteRewardStatusRewarded, storedInvitee.InviteRewardStatus)
	assert.Equal(t, firstCallAt, storedInvitee.FirstModelCallAt)
	assert.True(t, reward.InviterRewardGranted)
}

func TestInviteeRechargeGateAndInviterQuotaLimit(t *testing.T) {
	prepareAffiliateRewardDB(t)
	preserveAffiliateSetting(t)
	setting := operation_setting.GetAffiliateSetting()
	setting.InviteeRewardRequireRecharge = true
	oldInviteeQuota, oldInviterQuota := common.QuotaForInvitee, common.QuotaForInviter
	common.QuotaForInvitee, common.QuotaForInviter = 300, 40
	t.Cleanup(func() { common.QuotaForInvitee, common.QuotaForInviter = oldInviteeQuota, oldInviterQuota })

	inviter := User{Username: "recharge-gate-inviter", Password: "test-password", AffCode: "recharge-gate-inviter", Quota: common.MaxWalletQuota - 10, AffQuota: common.MaxWalletQuota - 10, AffHistoryQuota: common.MaxWalletQuota - 10}
	invitee := User{Username: "recharge-gate-invitee", Password: "test-password", AffCode: "recharge-gate-invitee", Quota: 10}
	require.NoError(t, DB.Create(&inviter).Error)
	require.NoError(t, DB.Create(&invitee).Error)
	require.NoError(t, inviteUser(inviter.Id, invitee.Id, true))

	var storedInvitee User
	var reward AffiliateReward
	require.NoError(t, DB.First(&storedInvitee, invitee.Id).Error)
	require.NoError(t, DB.First(&reward, "invitee_id = ?", invitee.Id).Error)
	assert.Equal(t, 10, storedInvitee.Quota, "invitee reward waits for recharge")
	assert.False(t, reward.InviteeRewardGranted)
	require.NoError(t, SettleAffiliateRewards(invitee.Id))
	require.NoError(t, SettleAffiliateRewards(invitee.Id))
	require.NoError(t, DB.First(&storedInvitee, invitee.Id).Error)
	assert.Equal(t, 310, storedInvitee.Quota, "duplicate recharge settlement cannot double grant")

	pendingInvitee := User{Username: "cap-invitee", Password: "test-password", AffCode: "cap-invitee", InviterId: inviter.Id, InviteRewardStatus: InviteRewardStatusPending}
	require.NoError(t, DB.Create(&pendingInvitee).Error)
	require.NoError(t, DB.Create(&AffiliateReward{
		InviterId: inviter.Id, InviteeId: pendingInvitee.Id, InviterQuota: 40,
		InviterRewardEligible: true,
	}).Error)
	_, _, err := ActivatePendingInviteReward(pendingInvitee.Id, time.Now().Unix())
	require.ErrorIs(t, err, ErrWalletQuotaLimitExceeded)
	storedInvitee = User{}
	require.NoError(t, DB.First(&storedInvitee, pendingInvitee.Id).Error)
	reward = AffiliateReward{}
	require.NoError(t, DB.First(&reward, "invitee_id = ?", pendingInvitee.Id).Error)
	assert.Equal(t, InviteRewardStatusPending, storedInvitee.InviteRewardStatus)
	assert.False(t, reward.InviterRewardGranted, "quota-cap failure rolls ledger state back")
}
