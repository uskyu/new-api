package controller

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
	"github.com/samber/lo"
)

type SubscriptionEpayPayRequest struct {
	PlanId        int    `json:"plan_id"`
	PaymentMethod string `json:"payment_method"`
}

func SubscriptionRequestEpay(c *gin.Context) {
	if !requirePaymentCompliance(c) {
		return
	}

	var req SubscriptionEpayPayRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.PlanId <= 0 {
		common.ApiErrorMsg(c, "参数错误")
		return
	}

	plan, err := model.GetSubscriptionPlanById(req.PlanId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if !plan.Enabled {
		common.ApiErrorMsg(c, "套餐未启用")
		return
	}
	if plan.PriceAmount < 0.01 {
		common.ApiErrorMsg(c, "套餐金额过低")
		return
	}

	userId := c.GetInt("id")
	if plan.MaxPurchasePerUser > 0 {
		count, err := model.CountUserSubscriptionsByPlan(userId, plan.Id)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		if count >= int64(plan.MaxPurchasePerUser) {
			common.ApiErrorMsg(c, "已达到该套餐购买上限")
			return
		}
	}

	callBackAddress := service.GetCallbackAddress()
	returnUrl, err := url.Parse(callBackAddress + "/api/subscription/epay/return")
	if err != nil {
		common.ApiErrorMsg(c, "回调地址配置错误")
		return
	}
	notifyUrl, err := url.Parse(callBackAddress + "/api/subscription/epay/notify")
	if err != nil {
		common.ApiErrorMsg(c, "回调地址配置错误")
		return
	}

	tradeNo := fmt.Sprintf("%s%d", common.GetRandomString(6), time.Now().Unix())
	tradeNo = fmt.Sprintf("SUBUSR%dNO%s", userId, tradeNo)

	route, err := resolveEpayRoute(req.PaymentMethod)
	if err != nil {
		common.ApiErrorMsg(c, "当前管理员未配置支付信息")
		return
	}

	order := &model.SubscriptionOrder{
		UserId:          userId,
		PlanId:          plan.Id,
		Money:           plan.PriceAmount,
		TradeNo:         tradeNo,
		PaymentMethod:   req.PaymentMethod,
		PaymentChannel:  route.ChannelID,
		PaymentProvider: model.PaymentProviderEpay,
		CreateTime:      time.Now().Unix(),
		Status:          common.TopUpStatusPending,
	}
	if err := order.Insert(); err != nil {
		common.ApiErrorMsg(c, "创建订单失败")
		return
	}
	purchaseArgs := &epay.PurchaseArgs{
		Type:           req.PaymentMethod,
		ServiceTradeNo: tradeNo,
		Name:           fmt.Sprintf("SUB:%s", plan.Title),
		Money:          strconv.FormatFloat(plan.PriceAmount, 'f', 2, 64),
		Device:         epay.PC,
		NotifyUrl:      notifyUrl,
		ReturnUrl:      returnUrl,
	}
	var (
		uri       string
		params    map[string]string
		mapiOrder *epayMapiOrder
	)
	if route.Method.QRCodeWrap {
		// 该支付方式开启了二维码包装：走 mapi.php 统一下单，返回二维码链接
		// 供前端自行渲染扫码窗口，避免跳转到支付商收银台页面。
		mapiOrder, err = requestEpayMapiOrder(c.Request.Context(), route.Client, purchaseArgs, c.ClientIP())
	} else {
		uri, params, err = route.Client.Purchase(purchaseArgs)
	}
	if err != nil {
		_ = model.ExpireSubscriptionOrder(tradeNo, model.PaymentProviderEpay)
		common.ApiErrorMsg(c, "拉起支付失败")
		return
	}
	if mapiOrder != nil {
		c.JSON(http.StatusOK, gin.H{
			"message": "success",
			"data": gin.H{
				"mode":     "qrcode",
				"trade_no": tradeNo,
				"qrcode":   mapiOrder.QRCode,
				"payurl":   mapiOrder.PayURL,
			},
			"trade_no": tradeNo,
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "success", "data": params, "url": uri})
}

// reconcileEpayChannel 校验回调验签通道与订单创建时记录的通道是否一致。
// 旧订单通道为空时允许通过，并由调用方回填；其余冲突一律拒绝。
func reconcileEpayChannel(orderChannel, verifiedChannel string) (string, error) {
	orderChannel = strings.TrimSpace(orderChannel)
	verifiedChannel = strings.TrimSpace(verifiedChannel)
	if orderChannel == "" {
		return verifiedChannel, nil
	}
	if verifiedChannel == "" {
		return "", errors.New("易支付回调缺少验签通道")
	}
	if !strings.EqualFold(orderChannel, verifiedChannel) {
		return "", fmt.Errorf("易支付回调通道不匹配 order_channel=%s callback_channel=%s", orderChannel, verifiedChannel)
	}
	return verifiedChannel, nil
}

// loadVerifiedSubscriptionOrder 按回调中的订单号读取订阅订单，并用订单通道优先验签。
// 验签成功且通道一致后，旧订单（通道为空）会先回填通道再返回。
func loadVerifiedSubscriptionOrder(params map[string]string) (*model.SubscriptionOrder, *epay.VerifyRes, error) {
	tradeNo := strings.TrimSpace(params["out_trade_no"])
	if tradeNo == "" {
		return nil, nil, errors.New("易支付回调缺少订单号")
	}
	order := model.GetSubscriptionOrderByTradeNo(tradeNo)
	if order == nil {
		return nil, nil, errors.New("订阅订单不存在")
	}
	if order.PaymentProvider != model.PaymentProviderEpay {
		return nil, nil, model.ErrPaymentMethodMismatch
	}

	verifyInfo, verifiedChannelID, err := verifyEpayCallback(params, order.PaymentChannel)
	if err != nil {
		return nil, nil, err
	}
	if verifyInfo == nil || !verifyInfo.VerifyStatus {
		return nil, nil, errors.New("易支付回调验签失败")
	}
	if strings.TrimSpace(verifyInfo.ServiceTradeNo) != tradeNo {
		return nil, nil, errors.New("易支付回调订单号不一致")
	}
	channelID, err := reconcileEpayChannel(order.PaymentChannel, verifiedChannelID)
	if err != nil {
		return nil, nil, err
	}
	if order.PaymentChannel == "" && channelID != "" {
		if err := model.DB.Model(&model.SubscriptionOrder{}).
			Where("trade_no = ?", tradeNo).
			Update("payment_channel", channelID).Error; err != nil {
			return nil, nil, err
		}
		order.PaymentChannel = channelID
	}
	return order, verifyInfo, nil
}

func SubscriptionEpayNotify(c *gin.Context) {
	var params map[string]string

	if c.Request.Method == "POST" {
		// POST 请求：从 POST body 解析参数
		if err := c.Request.ParseForm(); err != nil {
			_, _ = c.Writer.Write([]byte("fail"))
			return
		}
		params = lo.Reduce(lo.Keys(c.Request.PostForm), func(r map[string]string, t string, i int) map[string]string {
			r[t] = c.Request.PostForm.Get(t)
			return r
		}, map[string]string{})
	} else {
		// GET 请求：从 URL Query 解析参数
		params = lo.Reduce(lo.Keys(c.Request.URL.Query()), func(r map[string]string, t string, i int) map[string]string {
			r[t] = c.Request.URL.Query().Get(t)
			return r
		}, map[string]string{})
	}

	if len(params) == 0 {
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}

	_, verifyInfo, err := loadVerifiedSubscriptionOrder(params)
	if err != nil {
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}

	if verifyInfo.TradeStatus != epay.StatusTradeSuccess {
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}

	LockOrder(verifyInfo.ServiceTradeNo)
	defer UnlockOrder(verifyInfo.ServiceTradeNo)

	if err := model.CompleteSubscriptionOrder(verifyInfo.ServiceTradeNo, common.GetJsonString(verifyInfo), model.PaymentProviderEpay, verifyInfo.Type); err != nil {
		_, _ = c.Writer.Write([]byte("fail"))
		return
	}

	_, _ = c.Writer.Write([]byte("success"))
}

// SubscriptionEpayReturn handles browser return after payment.
// It verifies the payload and completes the order, then redirects to console.
func SubscriptionEpayReturn(c *gin.Context) {
	var params map[string]string

	if c.Request.Method == "POST" {
		// POST 请求：从 POST body 解析参数
		if err := c.Request.ParseForm(); err != nil {
			c.Redirect(http.StatusFound, paymentReturnPath("/console/topup?pay=fail"))
			return
		}
		params = lo.Reduce(lo.Keys(c.Request.PostForm), func(r map[string]string, t string, i int) map[string]string {
			r[t] = c.Request.PostForm.Get(t)
			return r
		}, map[string]string{})
	} else {
		// GET 请求：从 URL Query 解析参数
		params = lo.Reduce(lo.Keys(c.Request.URL.Query()), func(r map[string]string, t string, i int) map[string]string {
			r[t] = c.Request.URL.Query().Get(t)
			return r
		}, map[string]string{})
	}

	if len(params) == 0 {
		c.Redirect(http.StatusFound, paymentReturnPath("/console/topup?pay=fail"))
		return
	}

	_, verifyInfo, err := loadVerifiedSubscriptionOrder(params)
	if err != nil {
		c.Redirect(http.StatusFound, paymentReturnPath("/console/topup?pay=fail"))
		return
	}
	if verifyInfo.TradeStatus == epay.StatusTradeSuccess {
		LockOrder(verifyInfo.ServiceTradeNo)
		defer UnlockOrder(verifyInfo.ServiceTradeNo)
		if err := model.CompleteSubscriptionOrder(verifyInfo.ServiceTradeNo, common.GetJsonString(verifyInfo), model.PaymentProviderEpay, verifyInfo.Type); err != nil {
			c.Redirect(http.StatusFound, paymentReturnPath("/console/topup?pay=fail"))
			return
		}
		c.Redirect(http.StatusFound, paymentReturnPath("/console/topup?pay=success"))
		return
	}
	c.Redirect(http.StatusFound, paymentReturnPath("/console/topup?pay=pending"))
}
