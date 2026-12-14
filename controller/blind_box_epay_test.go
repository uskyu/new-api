package controller

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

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

// setupBlindBoxPurchaseTest creates an in-memory blind box order store and
// enables the blind box activity plus the EPAY credentials used by the handler.
func setupBlindBoxPurchaseTest(t *testing.T, payAddress string) *model.BlindBox {
	t.Helper()
	gin.SetMode(gin.TestMode)

	originalDB := model.DB
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	model.DB = db
	require.NoError(t, db.AutoMigrate(&model.BlindBox{}, &model.BlindBoxOrder{}))
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
		model.DB = originalDB
	})

	setting := operation_setting.GetBlindBoxSetting()
	originalEnabled, originalCycleId := setting.Enabled, setting.CycleId
	setting.Enabled = true
	setting.CycleId = 1
	t.Cleanup(func() {
		setting.Enabled = originalEnabled
		setting.CycleId = originalCycleId
	})

	originalPayAddress, originalEpayId, originalEpayKey := operation_setting.PayAddress, operation_setting.EpayId, operation_setting.EpayKey
	t.Cleanup(func() {
		operation_setting.PayAddress = originalPayAddress
		operation_setting.EpayId = originalEpayId
		operation_setting.EpayKey = originalEpayKey
	})
	operation_setting.PayAddress = payAddress
	operation_setting.EpayId = "4494"
	operation_setting.EpayKey = "test-merchant-key"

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

func TestPurchaseBlindBoxWxpayReturnsQRCode(t *testing.T) {
	postedForm := make(chan url.Values, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		postedForm <- r.PostForm
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":1,"msg":"","trade_no":"GATEWAY-1","qrcode":"weixin://wxpay/bizpayurl?pr=blindbox","payurl":"https://pay.example.com/qr"}`)
	}))
	defer server.Close()

	box := setupBlindBoxPurchaseTest(t, server.URL)
	resp := postPurchaseBlindBox(t, box.Id, "wxpay")

	require.Equal(t, "success", resp.Message)
	require.NotEmpty(t, resp.TradeNo)
	require.Empty(t, resp.URL)
	data := unmarshalBlindBoxPurchaseData(t, resp)
	require.Equal(t, "qrcode", data["mode"])
	require.Equal(t, resp.TradeNo, data["trade_no"])
	require.Equal(t, "weixin://wxpay/bizpayurl?pr=blindbox", data["qrcode"])
	require.Equal(t, "https://pay.example.com/qr", data["payurl"])

	form := <-postedForm
	require.Equal(t, "4494", form.Get("pid"))
	require.Equal(t, "wxpay", form.Get("type"))
	require.Equal(t, resp.TradeNo, form.Get("out_trade_no"))
	require.Equal(t, fmt.Sprintf("BLINDBOX%d", box.Id), form.Get("name"))
	require.Equal(t, "1.00", form.Get("money"))
	require.Equal(t, "pc", form.Get("device"))
}

func TestPurchaseBlindBoxWxpayMapiFailureMarksOrderFailed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":0,"msg":"invalid sign"}`)
	}))
	defer server.Close()

	box := setupBlindBoxPurchaseTest(t, server.URL)
	resp := postPurchaseBlindBox(t, box.Id, "wxpay")

	require.Equal(t, "error", resp.Message)
	var errorMessage string
	require.NoError(t, json.Unmarshal(resp.Data, &errorMessage))
	require.Equal(t, "拉起支付失败", errorMessage)

	var count int64
	require.NoError(t, model.DB.Model(&model.BlindBoxOrder{}).Count(&count).Error)
	require.Equal(t, int64(1), count)
	var order model.BlindBoxOrder
	require.NoError(t, model.DB.First(&order).Error)
	require.Equal(t, common.TopUpStatusFailed, order.Status)
}

func TestPurchaseBlindBoxLegacyPaymentKeepsFormResponse(t *testing.T) {
	box := setupBlindBoxPurchaseTest(t, "https://pay.example.com")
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
}
