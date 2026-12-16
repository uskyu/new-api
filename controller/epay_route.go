package controller

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/Calcium-Ion/go-epay/epay"
	"github.com/QuantumNous/new-api/setting/operation_setting"
)

// epayPaymentRoute 描述一次易支付下单实际使用的通道、密钥与二维码策略。
type epayPaymentRoute struct {
	Client      *epay.Client
	ChannelID   string
	ChannelName string
	Method      operation_setting.EpayMethodConfig
}

func buildEpayClient(channel operation_setting.EpayChannel) (*epay.Client, error) {
	if strings.TrimSpace(channel.Address) == "" ||
		strings.TrimSpace(channel.PID) == "" ||
		strings.TrimSpace(channel.Key) == "" {
		return nil, fmt.Errorf("易支付通道 %s 配置不完整", channel.ID)
	}
	return epay.NewClient(&epay.Config{
		PartnerID: strings.TrimSpace(channel.PID),
		Key:       strings.TrimSpace(channel.Key),
	}, strings.TrimSpace(channel.Address))
}

// resolveEpayRoute 按支付方式选择通道（A 优先，其次 B）。
func resolveEpayRoute(methodType string) (*epayPaymentRoute, error) {
	channel, methodCfg, ok := operation_setting.ResolveEpayChannel(methodType)
	if !ok {
		return nil, fmt.Errorf("没有可用的易支付通道支持支付方式 %q", methodType)
	}
	client, err := buildEpayClient(channel)
	if err != nil {
		return nil, err
	}
	return &epayPaymentRoute{
		Client:      client,
		ChannelID:   channel.ID,
		ChannelName: channel.Name,
		Method:      methodCfg,
	}, nil
}

// filterEpayPayMethods 以通道配置为准生成用户端可见方式：
// 先保留 PayMethods 中已配置展示信息且可路由的条目，再为通道启用但
// PayMethods 尚未登记的标准方式补默认展示信息，避免管理端开了支付宝
// 但用户端因为旧 PayMethods 没有该项而看不到按钮。
func filterEpayPayMethods(methods []map[string]string) []map[string]string {
	filtered := make([]map[string]string, 0, len(methods)+2)
	seen := make(map[string]struct{}, len(methods))
	for _, method := range methods {
		methodType := strings.ToLower(strings.TrimSpace(method["type"]))
		if !operation_setting.IsEpayMethodType(methodType) {
			filtered = append(filtered, method)
			continue
		}
		if _, methodCfg, ok := operation_setting.ResolveEpayChannel(methodType); ok {
			entry := method
			if methodCfg.Name != "" {
				entry = cloneEpayPayMethod(method)
				entry["name"] = methodCfg.Name
			}
			filtered = append(filtered, entry)
			seen[methodType] = struct{}{}
		}
	}
	for _, methodType := range routedEpayMethodTypes() {
		if _, exists := seen[methodType]; exists {
			continue
		}
		entry := defaultEpayPayMethod(methodType)
		if _, methodCfg, ok := operation_setting.ResolveEpayChannel(methodType); ok && methodCfg.Name != "" {
			entry["name"] = methodCfg.Name
		}
		filtered = append(filtered, entry)
		seen[methodType] = struct{}{}
	}
	return filtered
}

func cloneEpayPayMethod(method map[string]string) map[string]string {
	cloned := make(map[string]string, len(method))
	for key, value := range method {
		cloned[key] = value
	}
	return cloned
}

// routedEpayMethodTypes 汇总 A/B 通道已启用且可用的方式，标准方式优先排序。
func routedEpayMethodTypes() []string {
	seen := make(map[string]struct{})
	for _, channel := range operation_setting.GetEpayChannels() {
		if strings.TrimSpace(channel.Address) == "" ||
			strings.TrimSpace(channel.PID) == "" ||
			strings.TrimSpace(channel.Key) == "" {
			continue
		}
		for methodType, methodCfg := range channel.Methods {
			if !methodCfg.Enabled {
				continue
			}
			if _, _, ok := operation_setting.ResolveEpayChannel(methodType); ok {
				seen[strings.ToLower(strings.TrimSpace(methodType))] = struct{}{}
			}
		}
	}
	result := make([]string, 0, len(seen))
	for _, methodType := range []string{"wxpay", "alipay"} {
		if _, ok := seen[methodType]; ok {
			result = append(result, methodType)
			delete(seen, methodType)
		}
	}
	others := make([]string, 0, len(seen))
	for methodType := range seen {
		others = append(others, methodType)
	}
	sort.Strings(others)
	return append(result, others...)
}

func defaultEpayPayMethod(methodType string) map[string]string {
	name := methodType
	color := "black"
	switch methodType {
	case "wxpay":
		name = "微信"
		color = "rgba(var(--semi-green-5), 1)"
	case "alipay":
		name = "支付宝"
		color = "rgba(var(--semi-blue-5), 1)"
	}
	return map[string]string{
		"name":      name,
		"type":      methodType,
		"color":     color,
		"min_topup": "1",
	}
}

// verifyEpayCallback 按订单所属通道优先验签，其次按回调 pid 匹配，最后遍历所有可用通道。
// 返回验签结果与实际通过验签的通道 ID。
func verifyEpayCallback(params map[string]string, preferredChannelID string) (*epay.VerifyRes, string, error) {
	channels := operation_setting.GetEpayChannels()

	candidates := make([]operation_setting.EpayChannel, 0, len(channels))
	seen := make(map[string]struct{}, len(channels))
	addCandidate := func(channel operation_setting.EpayChannel) {
		if strings.TrimSpace(channel.Address) == "" ||
			strings.TrimSpace(channel.PID) == "" ||
			strings.TrimSpace(channel.Key) == "" {
			return
		}
		if _, exists := seen[channel.ID]; exists {
			return
		}
		seen[channel.ID] = struct{}{}
		candidates = append(candidates, channel)
	}

	preferredChannelID = strings.ToUpper(strings.TrimSpace(preferredChannelID))
	if preferredChannelID != "" {
		for _, channel := range channels {
			if channel.ID == preferredChannelID {
				addCandidate(channel)
				break
			}
		}
	}
	if pid := strings.TrimSpace(params["pid"]); pid != "" {
		for _, channel := range channels {
			if strings.TrimSpace(channel.PID) == pid {
				addCandidate(channel)
			}
		}
	}
	for _, channel := range channels {
		addCandidate(channel)
	}

	var lastErr error
	for _, channel := range candidates {
		client, err := buildEpayClient(channel)
		if err != nil {
			lastErr = err
			continue
		}
		// Verify 会就地改写 params 里的 sign，逐个通道尝试时必须传副本，
		// 否则前一个通道会把签名改写成自己的结果，导致后续通道永远验不过。
		verifyInfo, err := client.Verify(cloneEpayParams(params))
		if err != nil {
			lastErr = err
			continue
		}
		if verifyInfo != nil && verifyInfo.VerifyStatus {
			return verifyInfo, channel.ID, nil
		}
	}
	if lastErr != nil {
		return nil, "", lastErr
	}
	return nil, "", errors.New("易支付回调验签失败")
}

func cloneEpayParams(params map[string]string) map[string]string {
	cloned := make(map[string]string, len(params))
	for key, value := range params {
		cloned[key] = value
	}
	return cloned
}
