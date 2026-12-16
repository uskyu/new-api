package controller

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

type epayChannelSettingPayload struct {
	ID      string                                        `json:"id"`
	Name    string                                        `json:"name"`
	Address string                                        `json:"address"`
	PID     string                                        `json:"pid"`
	Key     string                                        `json:"key"`
	Methods map[string]operation_setting.EpayMethodConfig `json:"methods"`
}

type epayChannelsUpdatePayload struct {
	Channels []epayChannelSettingPayload `json:"channels"`
}

type epayChannelSettingsView struct {
	ID      string                                        `json:"id"`
	Name    string                                        `json:"name"`
	Address string                                        `json:"address"`
	PID     string                                        `json:"pid"`
	KeySet  bool                                          `json:"key_set"`
	Methods map[string]operation_setting.EpayMethodConfig `json:"methods"`
}

func buildEpayChannelSettingsView() []epayChannelSettingsView {
	channels := operation_setting.GetEpayChannels()
	views := make([]epayChannelSettingsView, 0, len(channels))
	for _, channel := range channels {
		views = append(views, epayChannelSettingsView{
			ID:      channel.ID,
			Name:    channel.Name,
			Address: channel.Address,
			PID:     channel.PID,
			KeySet:  strings.TrimSpace(channel.Key) != "",
			Methods: channel.Methods,
		})
	}
	return views
}

func epayChannelPayMethodOptions() []map[string]string {
	options := make([]map[string]string, 0, len(operation_setting.PayMethods)+2)
	seen := make(map[string]struct{}, len(operation_setting.PayMethods))
	for _, method := range operation_setting.PayMethods {
		methodType := strings.ToLower(strings.TrimSpace(method["type"]))
		if !operation_setting.IsEpayMethodType(methodType) {
			continue
		}
		if _, exists := seen[methodType]; exists {
			continue
		}
		seen[methodType] = struct{}{}
		options = append(options, method)
	}
	// 管理端始终能看到标准和支付宝/微信开关，即使旧 PayMethods 尚未登记。
	for _, methodType := range []string{"wxpay", "alipay"} {
		if _, exists := seen[methodType]; exists {
			continue
		}
		options = append(options, defaultEpayPayMethod(methodType))
	}
	return options
}

// GetEpayChannelSettings 返回双通道配置（不返回商户密钥，仅返回 key_set 标记）。
func GetEpayChannelSettings(c *gin.Context) {
	common.ApiSuccess(c, gin.H{
		"channels":    buildEpayChannelSettingsView(),
		"pay_methods": epayChannelPayMethodOptions(),
	})
}

// UpdateEpayChannelSettings 原子保存双通道配置，并同步旧版单通道字段用于回滚兼容。
func UpdateEpayChannelSettings(c *gin.Context) {
	var payload epayChannelsUpdatePayload
	if err := c.ShouldBindJSON(&payload); err != nil {
		common.ApiErrorMsg(c, "参数错误")
		return
	}
	if len(payload.Channels) > 2 {
		common.ApiErrorMsg(c, "最多配置两个易支付通道")
		return
	}

	existing := make(map[string]operation_setting.EpayChannel, 2)
	for _, channel := range operation_setting.GetEpayChannels() {
		existing[channel.ID] = channel
	}

	configs := make([]operation_setting.EpayChannelConfig, 0, len(payload.Channels))
	providedKeys := make(map[string]string, 2)
	for index, input := range payload.Channels {
		id := strings.ToUpper(strings.TrimSpace(input.ID))
		if id == "" {
			switch index {
			case 0:
				id = operation_setting.EpayChannelIDA
			case 1:
				id = operation_setting.EpayChannelIDB
			}
		}
		if id != operation_setting.EpayChannelIDA && id != operation_setting.EpayChannelIDB {
			common.ApiErrorMsg(c, "通道标识只能是 A 或 B")
			return
		}
		if _, duplicated := providedKeys[id]; duplicated {
			common.ApiErrorMsg(c, "通道标识重复")
			return
		}

		address := strings.TrimSpace(input.Address)
		if address != "" {
			parsed, err := url.Parse(address)
			if err != nil || parsed.Scheme == "" || parsed.Host == "" ||
				(parsed.Scheme != "http" && parsed.Scheme != "https") {
				common.ApiErrorMsg(c, fmt.Sprintf("通道 %s 的支付地址格式不正确", id))
				return
			}
		}

		methods := make(map[string]operation_setting.EpayMethodConfig, len(input.Methods))
		for methodType, methodCfg := range input.Methods {
			normalizedType := strings.ToLower(strings.TrimSpace(methodType))
			if normalizedType == "" {
				continue
			}
			methods[normalizedType] = methodCfg
		}

		providedKey := strings.TrimSpace(input.Key)
		providedKeys[id] = providedKey
		key := providedKey
		if key == "" {
			key = existing[id].Key
		}
		for methodType, methodCfg := range methods {
			if !methodCfg.Enabled {
				continue
			}
			if address == "" || strings.TrimSpace(input.PID) == "" || key == "" {
				common.ApiErrorMsg(c, fmt.Sprintf("通道 %s 启用了 %s，但支付地址/PID/密钥不完整", id, methodType))
				return
			}
		}

		configs = append(configs, operation_setting.EpayChannelConfig{
			ID:      id,
			Name:    strings.TrimSpace(input.Name),
			Address: strings.TrimRight(address, "/"),
			PID:     strings.TrimSpace(input.PID),
			Methods: methods,
		})
	}

	normalized := operation_setting.NormalizeEpayChannelConfigs(configs)
	jsonBytes, err := common.Marshal(normalized)
	if err != nil {
		common.ApiErrorMsg(c, "保存通道配置失败")
		return
	}

	updates := map[string]string{
		operation_setting.EpayChannelsOptionKey: string(jsonBytes),
	}
	if key := providedKeys[operation_setting.EpayChannelIDA]; key != "" {
		updates[operation_setting.EpayChannelAKeyOptionKey] = key
	}
	if key := providedKeys[operation_setting.EpayChannelIDB]; key != "" {
		updates[operation_setting.EpayChannelBKeyOptionKey] = key
	}

	// 旧版单通道字段始终镜像 A 通道：A 通道密钥即旧版 EpayKey。
	// 这样既保证回滚兼容，也避免 B 通道的密钥被 A 的旧字段回退逻辑误用。
	effectiveChannels := buildEpayChannelsForUpdate(normalized, existing, providedKeys)
	legacyChannel := operation_setting.EpayChannel{}
	for _, channel := range effectiveChannels {
		if channel.ID == operation_setting.EpayChannelIDA {
			legacyChannel = channel
			break
		}
	}
	updates["PayAddress"] = legacyChannel.Address
	updates["EpayId"] = legacyChannel.PID
	updates["EpayKey"] = legacyChannel.Key

	if err := model.UpdateOptionsBulk(updates); err != nil {
		common.ApiErrorMsg(c, "保存通道配置失败")
		return
	}

	common.ApiSuccess(c, gin.H{
		"channels":    buildEpayChannelSettingsView(),
		"pay_methods": epayChannelPayMethodOptions(),
	})
}

func buildEpayChannelsForUpdate(configs []operation_setting.EpayChannelConfig, existing map[string]operation_setting.EpayChannel, providedKeys map[string]string) []operation_setting.EpayChannel {
	channels := make([]operation_setting.EpayChannel, 0, len(configs))
	for _, config := range configs {
		key := strings.TrimSpace(providedKeys[config.ID])
		if key == "" {
			key = existing[config.ID].Key
		}
		channels = append(channels, operation_setting.EpayChannel{
			ID:      config.ID,
			Name:    config.Name,
			Address: config.Address,
			PID:     config.PID,
			Key:     key,
			Methods: config.Methods,
		})
	}
	return channels
}
