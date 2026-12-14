package controller

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/common"
)

// epayMapiOrder is the unified-order response of the EPAY mapi.php endpoint.
type epayMapiOrder struct {
	Code    any    `json:"code"`
	Msg     string `json:"msg"`
	TradeNo string `json:"trade_no"`
	PayURL  string `json:"payurl"`
	QRCode  string `json:"qrcode"`
}

var epayMapiHTTPClient = &http.Client{Timeout: 15 * time.Second}

// requestEpayMapiOrder creates a QR-code based EPAY order through mapi.php.
// The gateway returns a raw payment URL (qrcode/payurl) instead of a page
// redirect, which lets the frontend render its own QR-code payment window.
func requestEpayMapiOrder(ctx context.Context, client *epay.Client, args *epay.PurchaseArgs, clientIP string) (*epayMapiOrder, error) {
	if client == nil || client.Config == nil || client.BaseUrl == nil {
		return nil, fmt.Errorf("epay client is not configured")
	}
	if args == nil {
		return nil, fmt.Errorf("epay purchase args are required")
	}
	if clientIP = strings.TrimSpace(clientIP); clientIP == "" {
		clientIP = "127.0.0.1"
	}

	requestURL := *client.BaseUrl
	requestURL.Path = path.Join(requestURL.Path, "mapi.php")
	requestURL.RawQuery = ""
	requestURL.Fragment = ""

	params := map[string]string{
		"pid":          client.Config.PartnerID,
		"type":         args.Type,
		"out_trade_no": args.ServiceTradeNo,
		"notify_url":   args.NotifyUrl.String(),
		"return_url":   args.ReturnUrl.String(),
		"name":         args.Name,
		"money":        args.Money,
		"clientip":     clientIP,
		"device":       "pc",
		"sign_type":    "MD5",
	}
	signedParams := epay.GenerateParams(params, client.Config.Key)

	form := url.Values{}
	for key, value := range signedParams {
		form.Set(key, value)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, requestURL.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create epay mapi request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := epayMapiHTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request epay mapi: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("epay mapi returned http status %d", resp.StatusCode)
	}

	var order epayMapiOrder
	if err := common.DecodeJson(resp.Body, &order); err != nil {
		return nil, fmt.Errorf("decode epay mapi response: %w", err)
	}
	if fmt.Sprint(order.Code) != "1" {
		return nil, fmt.Errorf("epay mapi order failed: code=%v msg=%s", order.Code, order.Msg)
	}
	if order.QRCode == "" {
		order.QRCode = order.PayURL
	}
	if order.QRCode == "" {
		return nil, fmt.Errorf("epay mapi response missing qrcode and payurl")
	}
	return &order, nil
}
