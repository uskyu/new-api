package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

// AffiliateSetting configures invitee reward timing and inviter withdrawal
// unlocks. Defaults preserve the existing immediate reward and full withdrawal
// behavior.
type AffiliateSetting struct {
	InviteeRewardRequireRecharge          bool `json:"invitee_reward_require_recharge"`
	InviterWithdrawRequireInviteeRecharge bool `json:"inviter_withdraw_require_invitee_recharge"`
	UnrechargedWithdrawRatio              int  `json:"unrecharged_withdraw_ratio"`
	RechargedWithdrawRatio                int  `json:"recharged_withdraw_ratio"`
}

var affiliateSetting = AffiliateSetting{
	UnrechargedWithdrawRatio: 100,
	RechargedWithdrawRatio:   100,
}

func init() {
	config.GlobalConfig.Register("affiliate_setting", &affiliateSetting)
}

func GetAffiliateSetting() *AffiliateSetting {
	return &affiliateSetting
}

func clampAffiliateRatio(ratio int) int {
	if ratio < 0 {
		return 0
	}
	if ratio > 100 {
		return 100
	}
	return ratio
}

func (s *AffiliateSetting) UnlockedRatio() int {
	if s == nil || !s.InviterWithdrawRequireInviteeRecharge {
		return 100
	}
	return clampAffiliateRatio(s.RechargedWithdrawRatio)
}

func (s *AffiliateSetting) LockedRatio() int {
	if s == nil || !s.InviterWithdrawRequireInviteeRecharge {
		return 100
	}
	return clampAffiliateRatio(s.UnrechargedWithdrawRatio)
}
