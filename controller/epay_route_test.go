package controller

import (
	"testing"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/stretchr/testify/require"
)

func setupEpayChannelsForControllerTest(t *testing.T) {
	t.Helper()
	originalAddress, originalID, originalKey := operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey
	originalPayMethods := operation_setting.PayMethods
	t.Cleanup(func() {
		operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey = originalAddress, originalID, originalKey
		operation_setting.PayMethods = originalPayMethods
		require.NoError(t, operation_setting.UpdateEpayChannelsByJsonString(""))
		operation_setting.SetEpayChannelKey(operation_setting.EpayChannelIDA, "")
		operation_setting.SetEpayChannelKey(operation_setting.EpayChannelIDB, "")
	})

	operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey = "", "", ""
	operation_setting.PayMethods = []map[string]string{
		{"name": "支付宝", "type": "alipay"},
		{"name": "微信", "type": "wxpay"},
	}
	configs := []operation_setting.EpayChannelConfig{
		{
			ID:      operation_setting.EpayChannelIDA,
			Name:    "通道A",
			Address: "https://a.example.com",
			PID:     "pid-a",
			Methods: map[string]operation_setting.EpayMethodConfig{
				"wxpay": {Enabled: true, QRCodeWrap: true},
			},
		},
		{
			ID:      operation_setting.EpayChannelIDB,
			Name:    "通道B",
			Address: "https://b.example.com",
			PID:     "pid-b",
			Methods: map[string]operation_setting.EpayMethodConfig{
				"alipay": {Enabled: true, QRCodeWrap: true},
			},
		},
	}
	jsonBytes, err := common.Marshal(configs)
	require.NoError(t, err)
	require.NoError(t, operation_setting.UpdateEpayChannelsByJsonString(string(jsonBytes)))
	operation_setting.SetEpayChannelKey(operation_setting.EpayChannelIDA, "key-a")
	operation_setting.SetEpayChannelKey(operation_setting.EpayChannelIDB, "key-b")
}

func TestResolveEpayRouteSelectsChannelByMethod(t *testing.T) {
	setupEpayChannelsForControllerTest(t)

	route, err := resolveEpayRoute("wxpay")
	require.NoError(t, err)
	require.Equal(t, operation_setting.EpayChannelIDA, route.ChannelID)
	require.True(t, route.Method.QRCodeWrap)
	require.Equal(t, "pid-a", route.Client.Config.PartnerID)
	require.Equal(t, "https://a.example.com", route.Client.BaseUrl.String())

	route, err = resolveEpayRoute("alipay")
	require.NoError(t, err)
	require.Equal(t, operation_setting.EpayChannelIDB, route.ChannelID)
	require.True(t, route.Method.QRCodeWrap)
	require.Equal(t, "pid-b", route.Client.Config.PartnerID)

	_, err = resolveEpayRoute("custom1")
	require.Error(t, err)
}

func TestVerifyEpayCallbackUsesChannelSpecificKey(t *testing.T) {
	setupEpayChannelsForControllerTest(t)

	params := map[string]string{
		"pid":          "pid-b",
		"trade_no":     "gateway-b",
		"out_trade_no": "order-b",
		"type":         "alipay",
		"name":         "TUC1",
		"money":        "1.00",
		"trade_status": epay.StatusTradeSuccess,
	}
	signed := epay.GenerateParams(copyStringMap(params), "key-b")

	channels := operation_setting.GetEpayChannels()
	require.Len(t, channels, 2)
	require.Equal(t, "key-a", channels[0].Key)
	require.Equal(t, "key-b", channels[1].Key)
	directClient, err := buildEpayClient(channels[1])
	require.NoError(t, err)
	directInfo, err := directClient.Verify(signed)
	require.NoError(t, err)
	require.True(t, directInfo.VerifyStatus)

	info, channelID, err := verifyEpayCallback(signed, operation_setting.EpayChannelIDA)
	require.NoError(t, err)
	require.True(t, info.VerifyStatus)
	require.Equal(t, operation_setting.EpayChannelIDB, channelID)

	badSignature := epay.GenerateParams(copyStringMap(params), "wrong-key")
	_, _, err = verifyEpayCallback(badSignature, "")
	require.Error(t, err)
}

func TestFilterEpayPayMethodsHidesUnroutedMethods(t *testing.T) {
	setupEpayChannelsForControllerTest(t)

	require.Equal(t, []string{"alipay", "wxpay"}, methodTypes(filterEpayPayMethods(operation_setting.PayMethods)))

	configs := []operation_setting.EpayChannelConfig{
		{
			ID:      operation_setting.EpayChannelIDA,
			Address: "https://a.example.com",
			PID:     "pid-a",
			Methods: map[string]operation_setting.EpayMethodConfig{
				"wxpay": {Enabled: true},
			},
		},
		{
			ID:      operation_setting.EpayChannelIDB,
			Address: "https://b.example.com",
			PID:     "pid-b",
			Methods: map[string]operation_setting.EpayMethodConfig{},
		},
	}
	jsonBytes, err := common.Marshal(configs)
	require.NoError(t, err)
	require.NoError(t, operation_setting.UpdateEpayChannelsByJsonString(string(jsonBytes)))

	require.Equal(t, []string{"wxpay"}, methodTypes(filterEpayPayMethods(operation_setting.PayMethods)))
}

func TestFilterEpayPayMethodsAddsRoutedStandardMethods(t *testing.T) {
	setupEpayChannelsForControllerTest(t)
	operation_setting.PayMethods = []map[string]string{
		{"name": "微信", "type": "wxpay", "color": "green", "min_topup": "1"},
	}
	configs := []operation_setting.EpayChannelConfig{
		{
			ID:      operation_setting.EpayChannelIDA,
			Address: "https://a.example.com",
			PID:     "pid-a",
			Methods: map[string]operation_setting.EpayMethodConfig{
				"wxpay":  {Enabled: true, Name: "微信主通道"},
				"alipay": {Enabled: true, Name: "支付宝备用"},
			},
		},
		{
			ID:      operation_setting.EpayChannelIDB,
			Address: "https://b.example.com",
			PID:     "pid-b",
			Methods: map[string]operation_setting.EpayMethodConfig{},
		},
	}
	jsonBytes, err := common.Marshal(configs)
	require.NoError(t, err)
	require.NoError(t, operation_setting.UpdateEpayChannelsByJsonString(string(jsonBytes)))

	methods := filterEpayPayMethods(operation_setting.PayMethods)
	require.Equal(t, []string{"wxpay", "alipay"}, methodTypes(methods))
	require.Equal(t, "微信主通道", methods[0]["name"])
	require.Equal(t, "支付宝备用", methods[1]["name"])
	// 覆盖名称不能污染全局 PayMethods。
	require.Equal(t, "微信", operation_setting.PayMethods[0]["name"])
}

func methodTypes(methods []map[string]string) []string {
	result := make([]string, 0, len(methods))
	for _, method := range methods {
		result = append(result, method["type"])
	}
	return result
}

func copyStringMap(values map[string]string) map[string]string {
	result := make(map[string]string, len(values))
	for key, value := range values {
		result[key] = value
	}
	return result
}
