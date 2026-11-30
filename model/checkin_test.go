package model

import (
	"testing"

	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/require"
)

func TestSelectCheckinTierUsesHighestMatchingValidTier(t *testing.T) {
	tiers := []operation_setting.CheckinBonusTier{
		{Threshold: 10, MinQuota: 100, MaxQuota: 150},
		{Threshold: 20, MinQuota: 200, MaxQuota: 250},
		{Threshold: 30, MinQuota: 300, MaxQuota: 200}, // invalid range
		{Threshold: -1, MinQuota: 1, MaxQuota: 1},
	}

	tier := SelectCheckinTier(tiers, 25)
	require.NotNil(t, tier)
	require.Equal(t, 20, tier.Threshold)
	require.Nil(t, SelectCheckinTier(tiers, 9))
}

func TestSelectCheckinRewardFallsBackToBaseRange(t *testing.T) {
	setting := &operation_setting.CheckinSetting{
		MinQuota:          50,
		MaxQuota:          50,
		BonusEnabled:      true,
		BonusMetric:       "request_count",
		RequestCountTiers: []operation_setting.CheckinBonusTier{{Threshold: 10, MinQuota: 100, MaxQuota: 100}},
	}
	require.Equal(t, 50, selectCheckinReward(setting, 9))
	require.Equal(t, 100, selectCheckinReward(setting, 10))
}
