package controller

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newEpayMapiTestArgs(t *testing.T) *epay.PurchaseArgs {
	t.Helper()
	notifyURL, err := url.Parse("https://app.example.com/api/user/epay/notify")
	require.NoError(t, err)
	returnURL, err := url.Parse("https://app.example.com/console/log")
	require.NoError(t, err)
	return &epay.PurchaseArgs{
		Type:           "wxpay",
		ServiceTradeNo: "USR42NO123",
		Name:           "TUC1",
		Money:          "0.01",
		Device:         epay.PC,
		NotifyUrl:      notifyURL,
		ReturnUrl:      returnURL,
	}
}

func TestRequestEpayMapiOrderBuildsSignedPcRequest(t *testing.T) {
	const merchantKey = "test-merchant-key"
	postedForm := make(chan url.Values, 1)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/mapi.php", r.URL.Path)
		require.NoError(t, r.ParseForm())
		postedForm <- r.PostForm
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":1,"msg":"","trade_no":"GATEWAY-1","payurl":"https://pay.example.com/redirect","qrcode":"weixin://wxpay/bizpayurl?pr=test"}`)
	}))
	defer server.Close()

	client, err := epay.NewClient(&epay.Config{PartnerID: "4494", Key: merchantKey}, server.URL)
	require.NoError(t, err)

	order, err := requestEpayMapiOrder(context.Background(), client, newEpayMapiTestArgs(t), "203.0.113.7")
	require.NoError(t, err)
	require.Equal(t, "GATEWAY-1", order.TradeNo)
	require.Equal(t, "weixin://wxpay/bizpayurl?pr=test", order.QRCode)
	require.Equal(t, "https://pay.example.com/redirect", order.PayURL)

	form := <-postedForm
	require.Equal(t, "4494", form.Get("pid"))
	require.Equal(t, "wxpay", form.Get("type"))
	require.Equal(t, "USR42NO123", form.Get("out_trade_no"))
	require.Equal(t, "TUC1", form.Get("name"))
	require.Equal(t, "0.01", form.Get("money"))
	require.Equal(t, "pc", form.Get("device"))
	require.Equal(t, "203.0.113.7", form.Get("clientip"))
	require.Equal(t, "https://app.example.com/api/user/epay/notify", form.Get("notify_url"))
	require.Equal(t, "https://app.example.com/console/log", form.Get("return_url"))
	require.Equal(t, "MD5", form.Get("sign_type"))

	signParams := map[string]string{}
	for key := range form {
		if key == "sign" || key == "sign_type" {
			continue
		}
		signParams[key] = form.Get(key)
	}
	signed := epay.GenerateParams(signParams, merchantKey)
	require.Equal(t, signed["sign"], form.Get("sign"))
}

func TestRequestEpayMapiOrderFallsBackToPayURL(t *testing.T) {
	postedForm := make(chan url.Values, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.NoError(t, r.ParseForm())
		postedForm <- r.PostForm
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":1,"msg":"","payurl":"https://pay.example.com/redirect","qrcode":""}`)
	}))
	defer server.Close()

	client, err := epay.NewClient(&epay.Config{PartnerID: "4494", Key: "test-merchant-key"}, server.URL)
	require.NoError(t, err)

	order, err := requestEpayMapiOrder(context.Background(), client, newEpayMapiTestArgs(t), "")
	require.NoError(t, err)
	require.Equal(t, "https://pay.example.com/redirect", order.QRCode)
	require.Equal(t, "127.0.0.1", (<-postedForm).Get("clientip"))
}

func TestRequestEpayMapiOrderRejectsFailureResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"code":0,"msg":"invalid sign"}`)
	}))
	defer server.Close()

	client, err := epay.NewClient(&epay.Config{PartnerID: "4494", Key: "test-merchant-key"}, server.URL)
	require.NoError(t, err)

	_, err = requestEpayMapiOrder(context.Background(), client, newEpayMapiTestArgs(t), "203.0.113.7")
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid sign")
}
