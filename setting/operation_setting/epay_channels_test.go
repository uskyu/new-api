package operation_setting

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func resetEpayChannelStateForTest(t *testing.T) {
	t.Helper()
	originalAddress, originalID, originalKey := PayAddress, EpayId, EpayKey
	originalPayMethods := PayMethods
	t.Cleanup(func() {
		PayAddress, EpayId, EpayKey = originalAddress, originalID, originalKey
		PayMethods = originalPayMethods
		require.NoError(t, UpdateEpayChannelsByJsonString(""))
		SetEpayChannelKey(EpayChannelIDA, "")
		SetEpayChannelKey(EpayChannelIDB, "")
	})
	PayAddress, EpayId, EpayKey = "", "", ""
	PayMethods = nil
	require.NoError(t, UpdateEpayChannelsByJsonString(""))
	SetEpayChannelKey(EpayChannelIDA, "")
	SetEpayChannelKey(EpayChannelIDB, "")
}

func TestLegacyEpayChannelsAreDerivedFromSingleConfig(t *testing.T) {
	resetEpayChannelStateForTest(t)
	PayAddress = "https://pay.example.com/"
	EpayId = "4494"
	EpayKey = "legacy-key"
	PayMethods = []map[string]string{
		{"name": "支付宝", "type": "alipay"},
		{"name": "微信", "type": "wxpay"},
	}

	channels := GetEpayChannels()
	require.Len(t, channels, 2)
	require.Equal(t, EpayChannelIDA, channels[0].ID)
	require.Equal(t, "https://pay.example.com", channels[0].Address)
	require.Equal(t, "4494", channels[0].PID)
	require.Equal(t, "legacy-key", channels[0].Key)
	require.True(t, channels[0].Methods["wxpay"].Enabled)
	require.True(t, channels[0].Methods["wxpay"].QRCodeWrap)
	require.True(t, channels[0].Methods["alipay"].Enabled)
	require.False(t, channels[0].Methods["alipay"].QRCodeWrap)
	require.Empty(t, channels[1].Key)
	require.Empty(t, channels[1].Methods)

	channel, methodCfg, ok := ResolveEpayChannel("wxpay")
	require.True(t, ok)
	require.Equal(t, EpayChannelIDA, channel.ID)
	require.True(t, methodCfg.QRCodeWrap)

	channel, _, ok = ResolveEpayChannel("alipay")
	require.True(t, ok)
	require.Equal(t, EpayChannelIDA, channel.ID)
}

func TestEpayChannelsResolveByMethodAndChannelPriority(t *testing.T) {
	resetEpayChannelStateForTest(t)
	configs := []EpayChannelConfig{
		{
			ID:      "A",
			Name:    "通道A",
			Address: "https://a.example.com",
			PID:     "pid-a",
			Methods: map[string]EpayMethodConfig{
				"wxpay": {Enabled: true, QRCodeWrap: true},
			},
		},
		{
			ID:      "B",
			Name:    "通道B",
			Address: "https://b.example.com",
			PID:     "pid-b",
			Methods: map[string]EpayMethodConfig{
				"wxpay":  {Enabled: true, QRCodeWrap: false},
				"alipay": {Enabled: true, QRCodeWrap: true},
			},
		},
	}
	require.NoError(t, UpdateEpayChannelsByJsonString(mustJSON(t, configs)))
	SetEpayChannelKey(EpayChannelIDA, "key-a")
	SetEpayChannelKey(EpayChannelIDB, "key-b")

	channel, methodCfg, ok := ResolveEpayChannel("wxpay")
	require.True(t, ok)
	require.Equal(t, EpayChannelIDA, channel.ID)
	require.True(t, methodCfg.QRCodeWrap)

	channel, methodCfg, ok = ResolveEpayChannel("alipay")
	require.True(t, ok)
	require.Equal(t, EpayChannelIDB, channel.ID)
	require.True(t, methodCfg.QRCodeWrap)
}

func TestEpayChannelsSkipIncompleteOrDisabledChannels(t *testing.T) {
	resetEpayChannelStateForTest(t)
	configs := []EpayChannelConfig{
		{
			ID:      "A",
			Address: "https://a.example.com",
			PID:     "pid-a",
			Methods: map[string]EpayMethodConfig{
				"wxpay": {Enabled: true, QRCodeWrap: true},
			},
		},
		{
			ID:      "B",
			Address: "https://b.example.com",
			PID:     "pid-b",
			Methods: map[string]EpayMethodConfig{
				"wxpay": {Enabled: true, QRCodeWrap: false},
			},
		},
	}
	require.NoError(t, UpdateEpayChannelsByJsonString(mustJSON(t, configs)))
	SetEpayChannelKey(EpayChannelIDA, "")
	SetEpayChannelKey(EpayChannelIDB, "key-b")

	channel, _, ok := ResolveEpayChannel("wxpay")
	require.True(t, ok)
	require.Equal(t, EpayChannelIDB, channel.ID)

	configs[1].Methods["wxpay"] = EpayMethodConfig{Enabled: false}
	require.NoError(t, UpdateEpayChannelsByJsonString(mustJSON(t, configs)))
	_, _, ok = ResolveEpayChannel("wxpay")
	require.False(t, ok)
}

func TestEpayChannelsNormalizeToTwoSlots(t *testing.T) {
	resetEpayChannelStateForTest(t)
	configs := []EpayChannelConfig{
		{ID: "b", Name: "备用", Methods: map[string]EpayMethodConfig{"alipay": {Enabled: true}}},
	}
	normalized := NormalizeEpayChannelConfigs(configs)
	require.Len(t, normalized, 2)
	require.Equal(t, EpayChannelIDA, normalized[0].ID)
	require.Equal(t, EpayChannelIDB, normalized[1].ID)
	require.Equal(t, "备用", normalized[1].Name)
	require.True(t, normalized[1].Methods["alipay"].Enabled)
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	jsonBytes, err := common.Marshal(value)
	require.NoError(t, err)
	return string(jsonBytes)
}
