package controller

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type blindBoxPurchaseTestResponse struct {
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
	URL     string          `json:"url"`
	TradeNo string          `json:"trade_no"`
}

type recordedBlindBoxEpayRequest struct {
	path string
	form url.Values
}

// setupBlindBoxPurchaseTest creates an in-memory blind box order store and
// configures two EPAY channels (A for wxpay, B for alipay).
func setupBlindBoxPurchaseTest(t *testing.T, channelAAddress, channelBAddress string, alipayQRCodeWrap bool) *model.BlindBox {
	t.Helper()
	gin.SetMode(gin.TestMode)

	originalDB := model.DB
	originalLogDB := model.LOG_DB
	originalUsingSQLite, originalUsingMySQL, originalUsingPostgreSQL := common.UsingSQLite, common.UsingMySQL, common.UsingPostgreSQL
	originalRedisEnabled := common.RedisEnabled

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	model.DB = db
	model.LOG_DB = db
	common.UsingSQLite = true
	common.UsingMySQL = false
	common.UsingPostgreSQL = false
	common.RedisEnabled = false
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		model.DB = originalDB
		model.LOG_DB = originalLogDB
		common.UsingSQLite = originalUsingSQLite
		common.UsingMySQL = originalUsingMySQL
		common.UsingPostgreSQL = originalUsingPostgreSQL
		common.RedisEnabled = originalRedisEnabled
	})
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.BlindBox{}, &model.BlindBoxOrder{}))

	blindingSetting := operation_setting.GetBlindBoxSetting()
	originalEnabled, originalCycleId := blindingSetting.Enabled, blindingSetting.CycleId
	blindingSetting.Enabled = true
	blindingSetting.CycleId = 1
	t.Cleanup(func() {
		blindingSetting.Enabled = originalEnabled
		blindingSetting.CycleId = originalCycleId
	})

	paymentSetting := operation_setting.GetPaymentSetting()
	originalComplianceConfirmed, originalComplianceVersion := paymentSetting.ComplianceConfirmed, paymentSetting.ComplianceTermsVersion
	paymentSetting.ComplianceConfirmed = true
	paymentSetting.ComplianceTermsVersion = operation_setting.CurrentComplianceTermsVersion
	t.Cleanup(func() {
		paymentSetting.ComplianceConfirmed = originalComplianceConfirmed
		paymentSetting.ComplianceTermsVersion = originalComplianceVersion
	})

	originalPayMethods := operation_setting.PayMethods
	originalPayAddress, originalEpayId, originalEpayKey := operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey
	t.Cleanup(func() {
		operation_setting.PayMethods = originalPayMethods
		operation_setting.PayAddress = originalPayAddress
		operation_setting.EpayId = originalEpayId
		operation_setting.EpayKey = originalEpayKey
		require.NoError(t, operation_setting.UpdateEpayChannelsByJsonString(""))
		operation_setting.SetEpayChannelKey(operation_setting.EpayChannelIDA, "")
		operation_setting.SetEpayChannelKey(operation_setting.EpayChannelIDB, "")
	})
	operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey = "", "", ""
	operation_setting.PayMethods = []map[string]string{
		{"name": "微信", "type": "wxpay"},
		{"name": "支付宝", "type": "alipay"},
	}
	configs := []operation_setting.EpayChannelConfig{
		{
			ID:      operation_setting.EpayChannelIDA,
			Name:    "通道A",
			Address: channelAAddress,
			PID:     "pid-a",
			Methods: map[string]operation_setting.EpayMethodConfig{
				"wxpay": {Enabled: true, QRCodeWrap: true},
			},
		},
		{
			ID:      operation_setting.EpayChannelIDB,
			Name:    "通道B",
			Address: channelBAddress,
			PID:     "pid-b",
			Methods: map[string]operation_setting.EpayMethodConfig{
				"alipay": {Enabled: true, QRCodeWrap: alipayQRCodeWrap},
			},
		},
	}
	jsonBytes, err := common.Marshal(configs)
	require.NoError(t, err)
	require.NoError(t, operation_setting.UpdateEpayChannelsByJsonString(string(jsonBytes)))
	operation_setting.SetEpayChannelKey(operation_setting.EpayChannelIDA, "key-a")
	operation_setting.SetEpayChannelKey(operation_setting.EpayChannelIDB, "key-b")

	require.NoError(t, db.Create(&model.User{
		Id:       42,
		Username: "blind_box_epay_user",
		Status:   common.UserStatusEnabled,
		Group:    "default",
	}).Error)

	box := &model.BlindBox{
		Name:         "测试盲盒",
		Price:        1,
		StockTotal:   10,
		PerUserLimit: 0,
		Enabled:      true,
		Tiers:        `[{"min_multiplier":1,"max_multiplier":2,"probability":100}]`,
	}
	require.NoError(t, model.CreateBlindBox(box))
	return box
}

func postPurchaseBlindBox(t *testing.T, boxId int, paymentMethod string) blindBoxPurchaseTestResponse {
	t.Helper()
	body := fmt.Sprintf(`{"box_id":%d,"payment_method":%q}`, boxId, paymentMethod)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/blind-box/purchase", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Set("id", 42)

	PurchaseBlindBox(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	var resp blindBoxPurchaseTestResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &resp))
	return resp
}

func unmarshalBlindBoxPurchaseData(t *testing.T, resp blindBoxPurchaseTestResponse) map[string]any {
	t.Helper()
	var data map[string]any
	require.NoError(t, json.Unmarshal(resp.Data, &data))
	return data
}

func getBlindBoxOrderForTest(t *testing.T, tradeNo string) model.BlindBoxOrder {
	t.Helper()
	var order model.BlindBoxOrder
	require.NoError(t, model.DB.Where("trade_no = ?", tradeNo).First(&order).Error)
	return order
}

func postBlindBoxEpayNotify(t *testing.T, params map[string]string) string {
	t.Helper()
	form := url.Values{}
	for key, value := range params {
		form.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/blind-box/epay/notify", strings.NewReader(form.Encode()))
	ctx.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	BlindBoxEpayNotify(ctx)
	return recorder.Body.String()
}

func createPendingBlindBoxOrderForTest(t *testing.T, box *model.BlindBox, tradeNo, paymentMethod, paymentChannel string) *model.BlindBoxOrder {
	t.Helper()
	order := &model.BlindBoxOrder{
		TradeNo:         tradeNo,
		UserId:          42,
		BoxId:           box.Id,
		BoxName:         box.Name,
		CycleId:         1,
		Price:           box.Price,
		BaseQuota:       model.BlindBoxBaseQuota(box.Price),
		TiersSnapshot:   box.Tiers,
		Status:          common.TopUpStatusPending,
		PaymentMethod:   paymentMethod,
		PaymentChannel:  paymentChannel,
		PaymentProvider: model.PaymentProviderEpay,
		CreateTime:      common.GetTimestamp(),
	}
	require.NoError(t, model.CreateBlindBoxOrder(order))
	return order
}

func blindBoxCallbackParams(order *model.BlindBoxOrder, pid, method string) map[string]string {
	return map[string]string{
		"pid":          pid,
		"trade_no":     "GATEWAY-" + order.TradeNo,
		"out_trade_no": order.TradeNo,
		"type":         method,
		"name":         fmt.Sprintf("BLINDBOX%d", order.BoxId),
		"money":        fmt.Sprintf("%.2f", order.Price),
		"trade_status": epay.StatusTradeSuccess,
	}
}

func TestPurchaseBlindBoxWxpayRoutesToChannelAQRCode(t *testing.T) {
	aRequests := make(chan recordedBlindBoxEpayRequest, 1)
	var bHits atomic.Int32
	serverA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		aRequests <- recordedBlindBoxEpayRequest{path: r.URL.Path, form: r.PostForm}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":1,"msg":"","trade_no":"GATEWAY-A","qrcode":"weixin://wxpay/bizpayurl?pr=blindbox","payurl":"https://pay-a.example.com/qr"}`)
	}))
	defer serverA.Close()
	serverB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":0,"msg":"channel B must not be used"}`)
	}))
	defer serverB.Close()

	box := setupBlindBoxPurchaseTest(t, serverA.URL, serverB.URL, true)
	resp := postPurchaseBlindBox(t, box.Id, "wxpay")

	require.Equal(t, "success", resp.Message)
	require.NotEmpty(t, resp.TradeNo)
	require.Empty(t, resp.URL)
	data := unmarshalBlindBoxPurchaseData(t, resp)
	require.Equal(t, "qrcode", data["mode"])
	require.Equal(t, resp.TradeNo, data["trade_no"])
	require.Equal(t, "weixin://wxpay/bizpayurl?pr=blindbox", data["qrcode"])
	require.Equal(t, "https://pay-a.example.com/qr", data["payurl"])

	request := <-aRequests
	require.Equal(t, "/mapi.php", request.path)
	require.Equal(t, "pid-a", request.form.Get("pid"))
	require.Equal(t, "wxpay", request.form.Get("type"))
	require.Equal(t, resp.TradeNo, request.form.Get("out_trade_no"))
	require.Equal(t, fmt.Sprintf("BLINDBOX%d", box.Id), request.form.Get("name"))
	require.Equal(t, "1.00", request.form.Get("money"))
	require.Equal(t, "pc", request.form.Get("device"))
	require.Zero(t, bHits.Load())

	order := getBlindBoxOrderForTest(t, resp.TradeNo)
	require.Equal(t, operation_setting.EpayChannelIDA, order.PaymentChannel)
	require.Equal(t, "wxpay", order.PaymentMethod)
	require.Equal(t, common.TopUpStatusPending, order.Status)
}

func TestPurchaseBlindBoxAlipayQRCodeRoutesToChannelB(t *testing.T) {
	var aHits atomic.Int32
	bRequests := make(chan recordedBlindBoxEpayRequest, 1)
	serverA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":0,"msg":"channel A must not be used"}`)
	}))
	defer serverA.Close()
	serverB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		bRequests <- recordedBlindBoxEpayRequest{path: r.URL.Path, form: r.PostForm}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":1,"msg":"","trade_no":"GATEWAY-B","qrcode":"https://qr-b.example.com/alipay","payurl":"https://pay-b.example.com/qr"}`)
	}))
	defer serverB.Close()

	box := setupBlindBoxPurchaseTest(t, serverA.URL, serverB.URL, true)
	resp := postPurchaseBlindBox(t, box.Id, "alipay")

	require.Equal(t, "success", resp.Message)
	require.NotEmpty(t, resp.TradeNo)
	require.Empty(t, resp.URL)
	data := unmarshalBlindBoxPurchaseData(t, resp)
	require.Equal(t, "qrcode", data["mode"])
	require.Equal(t, resp.TradeNo, data["trade_no"])
	require.Equal(t, "https://qr-b.example.com/alipay", data["qrcode"])
	require.Equal(t, "https://pay-b.example.com/qr", data["payurl"])

	request := <-bRequests
	require.Equal(t, "/mapi.php", request.path)
	require.Equal(t, "pid-b", request.form.Get("pid"))
	require.Equal(t, "alipay", request.form.Get("type"))
	require.Equal(t, resp.TradeNo, request.form.Get("out_trade_no"))
	require.Zero(t, aHits.Load())

	order := getBlindBoxOrderForTest(t, resp.TradeNo)
	require.Equal(t, operation_setting.EpayChannelIDB, order.PaymentChannel)
	require.Equal(t, "alipay", order.PaymentMethod)
}

func TestPurchaseBlindBoxWxpayMapiFailureMarksOrderFailed(t *testing.T) {
	var aHits atomic.Int32
	serverA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":0,"msg":"invalid sign"}`)
	}))
	defer serverA.Close()

	box := setupBlindBoxPurchaseTest(t, serverA.URL, "", false)
	resp := postPurchaseBlindBox(t, box.Id, "wxpay")

	require.Equal(t, "error", resp.Message)
	var errorMessage string
	require.NoError(t, json.Unmarshal(resp.Data, &errorMessage))
	require.Equal(t, "拉起支付失败", errorMessage)
	require.EqualValues(t, 1, aHits.Load())

	var count int64
	require.NoError(t, model.DB.Model(&model.BlindBoxOrder{}).Count(&count).Error)
	require.Equal(t, int64(1), count)
	var order model.BlindBoxOrder
	require.NoError(t, model.DB.First(&order).Error)
	require.Equal(t, common.TopUpStatusFailed, order.Status)
	require.Equal(t, operation_setting.EpayChannelIDA, order.PaymentChannel)
}

func TestPurchaseBlindBoxAlipayLegacyFormRoutesToChannelB(t *testing.T) {
	var aHits, bHits atomic.Int32
	serverA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aHits.Add(1)
	}))
	defer serverA.Close()
	serverB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bHits.Add(1)
	}))
	defer serverB.Close()

	box := setupBlindBoxPurchaseTest(t, serverA.URL, serverB.URL, false)
	resp := postPurchaseBlindBox(t, box.Id, "alipay")

	require.Equal(t, "success", resp.Message)
	require.NotEmpty(t, resp.TradeNo)
	require.Contains(t, resp.URL, "/submit.php")
	data := unmarshalBlindBoxPurchaseData(t, resp)
	require.Equal(t, "alipay", data["type"])
	require.Equal(t, resp.TradeNo, data["out_trade_no"])
	require.Equal(t, fmt.Sprintf("BLINDBOX%d", box.Id), data["name"])
	require.Equal(t, "1.00", data["money"])
	require.NotEmpty(t, data["sign"])
	// 旧表单由前端跳转，不应发起 mapi 请求。
	require.Zero(t, aHits.Load())
	require.Zero(t, bHits.Load())

	order := getBlindBoxOrderForTest(t, resp.TradeNo)
	require.Equal(t, operation_setting.EpayChannelIDB, order.PaymentChannel)
	require.Equal(t, "alipay", order.PaymentMethod)
}

func TestBlindBoxEpayNotifySettlesChannelBOrder(t *testing.T) {
	box := setupBlindBoxPurchaseTest(t, "https://a.example.com", "https://b.example.com", true)
	order := createPendingBlindBoxOrderForTest(t, box, "BBX-TEST-SUCCESS-B", "alipay", operation_setting.EpayChannelIDB)

	params := epay.GenerateParams(blindBoxCallbackParams(order, "pid-b", "alipay"), "key-b")
	body := postBlindBoxEpayNotify(t, params)

	require.Equal(t, "success", body)
	settled := getBlindBoxOrderForTest(t, order.TradeNo)
	require.Equal(t, common.TopUpStatusSuccess, settled.Status)
	require.Equal(t, operation_setting.EpayChannelIDB, settled.PaymentChannel)
	require.NotZero(t, settled.RewardQuota)

	var user model.User
	require.NoError(t, model.DB.Where("id = ?", 42).First(&user).Error)
	require.Equal(t, settled.RewardQuota, user.Quota)
}

func TestBlindBoxEpayNotifyRejectsCallbackSignedWithChannelAKey(t *testing.T) {
	box := setupBlindBoxPurchaseTest(t, "https://a.example.com", "https://b.example.com", true)
	order := createPendingBlindBoxOrderForTest(t, box, "BBX-TEST-WRONG-KEY-A", "alipay", operation_setting.EpayChannelIDB)

	params := epay.GenerateParams(blindBoxCallbackParams(order, "pid-b", "alipay"), "key-a")
	body := postBlindBoxEpayNotify(t, params)

	require.Equal(t, "fail", body)
	unchanged := getBlindBoxOrderForTest(t, order.TradeNo)
	require.Equal(t, common.TopUpStatusPending, unchanged.Status)
}

func TestBlindBoxEpayNotifyRejectsChannelMismatch(t *testing.T) {
	box := setupBlindBoxPurchaseTest(t, "https://a.example.com", "https://b.example.com", true)
	order := createPendingBlindBoxOrderForTest(t, box, "BBX-TEST-MISMATCH-A", "wxpay", operation_setting.EpayChannelIDA)

	params := epay.GenerateParams(blindBoxCallbackParams(order, "pid-b", "alipay"), "key-b")
	body := postBlindBoxEpayNotify(t, params)

	require.Equal(t, "fail", body)
	unchanged := getBlindBoxOrderForTest(t, order.TradeNo)
	require.Equal(t, common.TopUpStatusPending, unchanged.Status)
}

func TestBlindBoxEpayNotifyBackfillsLegacyOrderChannel(t *testing.T) {
	box := setupBlindBoxPurchaseTest(t, "https://a.example.com", "https://b.example.com", true)
	order := createPendingBlindBoxOrderForTest(t, box, "BBX-TEST-LEGACY-EMPTY", "alipay", "")

	params := epay.GenerateParams(blindBoxCallbackParams(order, "pid-b", "alipay"), "key-b")
	body := postBlindBoxEpayNotify(t, params)

	require.Equal(t, "success", body)
	settled := getBlindBoxOrderForTest(t, order.TradeNo)
	require.Equal(t, common.TopUpStatusSuccess, settled.Status)
	require.Equal(t, operation_setting.EpayChannelIDB, settled.PaymentChannel)
}
