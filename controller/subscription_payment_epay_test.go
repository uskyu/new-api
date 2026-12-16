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

type subscriptionEpayPurchaseTestResponse struct {
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
	URL     string          `json:"url"`
	TradeNo string          `json:"trade_no"`
}

type recordedSubscriptionEpayRequest struct {
	path string
	form url.Values
}

// setupSubscriptionEpayTest creates an in-memory subscription store and
// configures two EPAY channels (A for wxpay, B for alipay).
func setupSubscriptionEpayTest(t *testing.T, channelAAddress, channelBAddress string, alipayQRCodeWrap bool) *model.SubscriptionPlan {
	t.Helper()
	gin.SetMode(gin.TestMode)

	originalDB, originalLogDB := model.DB, model.LOG_DB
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
	require.NoError(t, db.AutoMigrate(
		&model.User{},
		&model.Log{},
		&model.TopUp{},
		&model.SubscriptionPlan{},
		&model.SubscriptionOrder{},
		&model.UserSubscription{},
	))
	require.NoError(t, db.Create(&model.User{
		Id:       42,
		Username: "subscription_epay_user",
		Status:   common.UserStatusEnabled,
		Group:    "default",
	}).Error)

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
	// 只按通道配置判断可用性：旧 PayMethods 不应再限制下单。
	operation_setting.PayMethods = []map[string]string{}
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

	plan := &model.SubscriptionPlan{
		Id:            501,
		Title:         "测试订阅套餐",
		PriceAmount:   1.00,
		Currency:      "CNY",
		DurationUnit:  model.SubscriptionDurationMonth,
		DurationValue: 1,
		Enabled:       true,
		TotalAmount:   100000,
	}
	require.NoError(t, db.Create(plan).Error)
	model.InvalidateSubscriptionPlanCache(plan.Id)
	t.Cleanup(func() {
		model.InvalidateSubscriptionPlanCache(plan.Id)
	})
	return plan
}

func postSubscriptionRequestEpay(t *testing.T, planId int, paymentMethod string) subscriptionEpayPurchaseTestResponse {
	t.Helper()
	body := fmt.Sprintf(`{"plan_id":%d,"payment_method":%q}`, planId, paymentMethod)
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/subscription/epay", strings.NewReader(body))
	ctx.Request.Header.Set("Content-Type", "application/json")
	ctx.Set("id", 42)

	SubscriptionRequestEpay(ctx)

	require.Equal(t, http.StatusOK, recorder.Code)
	var resp subscriptionEpayPurchaseTestResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &resp))
	return resp
}

func createPendingSubscriptionOrderForTest(t *testing.T, plan *model.SubscriptionPlan, tradeNo, paymentMethod, paymentChannel string) *model.SubscriptionOrder {
	t.Helper()
	order := &model.SubscriptionOrder{
		UserId:          42,
		PlanId:          plan.Id,
		Money:           plan.PriceAmount,
		TradeNo:         tradeNo,
		PaymentMethod:   paymentMethod,
		PaymentChannel:  paymentChannel,
		PaymentProvider: model.PaymentProviderEpay,
		CreateTime:      common.GetTimestamp(),
		Status:          common.TopUpStatusPending,
	}
	require.NoError(t, order.Insert())
	return order
}

func subscriptionCallbackParams(order *model.SubscriptionOrder, pid string) map[string]string {
	return map[string]string{
		"pid":          pid,
		"trade_no":     "GATEWAY-" + order.TradeNo,
		"out_trade_no": order.TradeNo,
		"type":         order.PaymentMethod,
		"name":         "SUB:test",
		"money":        fmt.Sprintf("%.2f", order.Money),
		"trade_status": epay.StatusTradeSuccess,
	}
}

func postSubscriptionEpayNotify(t *testing.T, params map[string]string) string {
	t.Helper()
	form := url.Values{}
	for key, value := range params {
		form.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodPost, "/api/subscription/epay/notify", strings.NewReader(form.Encode()))
	ctx.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	SubscriptionEpayNotify(ctx)
	return recorder.Body.String()
}

func getSubscriptionOrderForTest(t *testing.T, tradeNo string) model.SubscriptionOrder {
	t.Helper()
	order := model.GetSubscriptionOrderByTradeNo(tradeNo)
	require.NotNil(t, order)
	return *order
}

func getSubscriptionTopUpForTest(t *testing.T, tradeNo string) model.TopUp {
	t.Helper()
	var topUp model.TopUp
	require.NoError(t, model.DB.Where("trade_no = ?", tradeNo).First(&topUp).Error)
	return topUp
}

func TestSubscriptionRequestEpayWxpayQRCodeRoutesToChannelA(t *testing.T) {
	aRequests := make(chan recordedSubscriptionEpayRequest, 1)
	var bHits atomic.Int32
	serverA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		aRequests <- recordedSubscriptionEpayRequest{path: r.URL.Path, form: r.PostForm}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":1,"msg":"","trade_no":"GATEWAY-SUB-A","qrcode":"weixin://wxpay/bizpayurl?pr=sub","payurl":"https://pay-a.example.com/sub-qr"}`)
	}))
	defer serverA.Close()
	serverB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":0,"msg":"channel B must not be used"}`)
	}))
	defer serverB.Close()

	plan := setupSubscriptionEpayTest(t, serverA.URL, serverB.URL, true)
	resp := postSubscriptionRequestEpay(t, plan.Id, "wxpay")

	require.Equal(t, "success", resp.Message)
	require.NotEmpty(t, resp.TradeNo)
	require.Empty(t, resp.URL)
	var data map[string]any
	require.NoError(t, json.Unmarshal(resp.Data, &data))
	require.Equal(t, "qrcode", data["mode"])
	require.Equal(t, resp.TradeNo, data["trade_no"])
	require.Equal(t, "weixin://wxpay/bizpayurl?pr=sub", data["qrcode"])
	require.Equal(t, "https://pay-a.example.com/sub-qr", data["payurl"])

	request := <-aRequests
	require.Equal(t, "/mapi.php", request.path)
	require.Equal(t, "pid-a", request.form.Get("pid"))
	require.Equal(t, "wxpay", request.form.Get("type"))
	require.Equal(t, resp.TradeNo, request.form.Get("out_trade_no"))
	require.Equal(t, "1.00", request.form.Get("money"))
	require.Zero(t, bHits.Load())

	order := getSubscriptionOrderForTest(t, resp.TradeNo)
	require.Equal(t, operation_setting.EpayChannelIDA, order.PaymentChannel)
	require.Equal(t, "wxpay", order.PaymentMethod)
	require.Equal(t, common.TopUpStatusPending, order.Status)
}

func TestSubscriptionRequestEpayAlipayLegacyFormRoutesToChannelB(t *testing.T) {
	var aHits, bHits atomic.Int32
	serverA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		aHits.Add(1)
	}))
	defer serverA.Close()
	serverB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bHits.Add(1)
	}))
	defer serverB.Close()

	plan := setupSubscriptionEpayTest(t, serverA.URL, serverB.URL, false)
	resp := postSubscriptionRequestEpay(t, plan.Id, "alipay")

	require.Equal(t, "success", resp.Message)
	require.NotEmpty(t, resp.URL)
	require.Contains(t, resp.URL, "/submit.php")
	// 旧表单由前端跳转，不应发起 mapi 请求。
	require.Zero(t, aHits.Load())
	require.Zero(t, bHits.Load())

	var data map[string]any
	require.NoError(t, json.Unmarshal(resp.Data, &data))
	require.Equal(t, "alipay", data["type"])
	require.Equal(t, "1.00", data["money"])
	require.NotEmpty(t, data["sign"])
	tradeNo, _ := data["out_trade_no"].(string)
	require.NotEmpty(t, tradeNo)

	order := getSubscriptionOrderForTest(t, tradeNo)
	require.Equal(t, operation_setting.EpayChannelIDB, order.PaymentChannel)
	require.Equal(t, "alipay", order.PaymentMethod)
}

func TestSubscriptionEpayNotifySettlesChannelBOrder(t *testing.T) {
	plan := setupSubscriptionEpayTest(t, "https://a.example.com", "https://b.example.com", true)
	order := createPendingSubscriptionOrderForTest(t, plan, "SUBUSR42NOTEST-B", "alipay", operation_setting.EpayChannelIDB)

	params := epay.GenerateParams(subscriptionCallbackParams(order, "pid-b"), "key-b")
	body := postSubscriptionEpayNotify(t, params)

	require.Equal(t, "success", body)
	settled := getSubscriptionOrderForTest(t, order.TradeNo)
	require.Equal(t, common.TopUpStatusSuccess, settled.Status)
	require.Equal(t, operation_setting.EpayChannelIDB, settled.PaymentChannel)

	topUp := getSubscriptionTopUpForTest(t, order.TradeNo)
	require.Equal(t, common.TopUpStatusSuccess, topUp.Status)
	require.Equal(t, operation_setting.EpayChannelIDB, topUp.PaymentChannel)
	require.Equal(t, "alipay", topUp.PaymentMethod)

	var subCount int64
	require.NoError(t, model.DB.Model(&model.UserSubscription{}).
		Where("user_id = ? AND plan_id = ?", 42, plan.Id).
		Count(&subCount).Error)
	require.EqualValues(t, 1, subCount)
}

func TestSubscriptionEpayNotifyRejectsWrongKey(t *testing.T) {
	plan := setupSubscriptionEpayTest(t, "https://a.example.com", "https://b.example.com", true)
	order := createPendingSubscriptionOrderForTest(t, plan, "SUBUSR42NOTEST-WRONGKEY", "alipay", operation_setting.EpayChannelIDB)

	params := epay.GenerateParams(subscriptionCallbackParams(order, "pid-b"), "not-a-channel-key")
	body := postSubscriptionEpayNotify(t, params)

	require.Equal(t, "fail", body)
	unchanged := getSubscriptionOrderForTest(t, order.TradeNo)
	require.Equal(t, common.TopUpStatusPending, unchanged.Status)

	var topUpCount int64
	require.NoError(t, model.DB.Model(&model.TopUp{}).Where("trade_no = ?", order.TradeNo).Count(&topUpCount).Error)
	require.Zero(t, topUpCount)
}

func TestSubscriptionEpayNotifyRejectsChannelMismatch(t *testing.T) {
	plan := setupSubscriptionEpayTest(t, "https://a.example.com", "https://b.example.com", true)
	order := createPendingSubscriptionOrderForTest(t, plan, "SUBUSR42NOTEST-CHANNEL-AKEY", "alipay", operation_setting.EpayChannelIDB)

	params := epay.GenerateParams(subscriptionCallbackParams(order, "pid-b"), "key-a")
	body := postSubscriptionEpayNotify(t, params)

	require.Equal(t, "fail", body)
	unchanged := getSubscriptionOrderForTest(t, order.TradeNo)
	require.Equal(t, common.TopUpStatusPending, unchanged.Status)
}

func TestSubscriptionEpayNotifyBackfillsLegacyOrderChannel(t *testing.T) {
	plan := setupSubscriptionEpayTest(t, "https://a.example.com", "https://b.example.com", true)
	order := createPendingSubscriptionOrderForTest(t, plan, "SUBUSR42NOTEST-LEGACY", "alipay", "")

	params := epay.GenerateParams(subscriptionCallbackParams(order, "pid-b"), "key-b")
	body := postSubscriptionEpayNotify(t, params)

	require.Equal(t, "success", body)
	settled := getSubscriptionOrderForTest(t, order.TradeNo)
	require.Equal(t, common.TopUpStatusSuccess, settled.Status)
	require.Equal(t, operation_setting.EpayChannelIDB, settled.PaymentChannel)

	topUp := getSubscriptionTopUpForTest(t, order.TradeNo)
	require.Equal(t, operation_setting.EpayChannelIDB, topUp.PaymentChannel)
}

func TestSubscriptionEpayReturnRedirectsSuccessAfterChannelVerify(t *testing.T) {
	plan := setupSubscriptionEpayTest(t, "https://a.example.com", "https://b.example.com", true)
	order := createPendingSubscriptionOrderForTest(t, plan, "SUBUSR42NOTEST-RETURN", "alipay", operation_setting.EpayChannelIDB)

	query := url.Values{}
	for key, value := range epay.GenerateParams(subscriptionCallbackParams(order, "pid-b"), "key-b") {
		query.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/api/subscription/epay/return?"+query.Encode(), nil)

	SubscriptionEpayReturn(ctx)

	require.Equal(t, http.StatusFound, recorder.Code)
	require.Contains(t, recorder.Header().Get("Location"), "pay=success")
	settled := getSubscriptionOrderForTest(t, order.TradeNo)
	require.Equal(t, common.TopUpStatusSuccess, settled.Status)
}
