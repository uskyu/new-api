package operation_setting

import (
	"strings"
	"sync"

	"github.com/QuantumNous/new-api/common"
)

const (
	EpayChannelIDA = "A"
	EpayChannelIDB = "B"

	// EpayChannelsOptionKey 保存不含商户密钥的通道配置。
	// 密钥单独存放在 EpayChannelAKey / EpayChannelBKey，避免被配置列表接口回显。
	EpayChannelsOptionKey    = "EpayChannels"
	EpayChannelAKeyOptionKey = "EpayChannelAKey"
	EpayChannelBKeyOptionKey = "EpayChannelBKey"
)

var nonEpayPaymentMethodTypes = map[string]struct{}{
	"stripe":        {},
	"creem":         {},
	"waffo":         {},
	"waffo_pancake": {},
}

// EpayMethodConfig 描述某通道下某支付方式是否启用、是否用二维码弹窗包装，
// 以及可选的用户端显示名称（用于备注/自定义按钮文案）。
type EpayMethodConfig struct {
	Enabled    bool   `json:"enabled"`
	QRCodeWrap bool   `json:"qrcode_wrap"`
	Name       string `json:"name,omitempty"`
}

// EpayChannelConfig 是可持久化的通道配置，不包含商户密钥。
type EpayChannelConfig struct {
	ID      string                      `json:"id"`
	Name    string                      `json:"name"`
	Address string                      `json:"address"`
	PID     string                      `json:"pid"`
	Methods map[string]EpayMethodConfig `json:"methods"`
}

// EpayChannel 是运行期通道配置，包含商户密钥。
type EpayChannel struct {
	ID      string
	Name    string
	Address string
	PID     string
	Key     string
	Methods map[string]EpayMethodConfig
}

var (
	epayChannelsMu     sync.RWMutex
	epayChannelConfigs []EpayChannelConfig
	epayChannelsLoaded bool
	epayChannelAKey    string
	epayChannelBKey    string
)

// IsEpayMethodType 判断支付方式是否属于易支付（排除 Stripe/Creem/Waffo 等独立网关）。
func IsEpayMethodType(methodType string) bool {
	methodType = strings.ToLower(strings.TrimSpace(methodType))
	if methodType == "" {
		return false
	}
	_, excluded := nonEpayPaymentMethodTypes[methodType]
	return !excluded
}

// NormalizeEpayChannelConfigs 将配置规范化为固定的 A/B 两个槽位。
func NormalizeEpayChannelConfigs(configs []EpayChannelConfig) []EpayChannelConfig {
	byID := make(map[string]EpayChannelConfig, len(configs))
	for _, cfg := range configs {
		id := strings.ToUpper(strings.TrimSpace(cfg.ID))
		if id != EpayChannelIDA && id != EpayChannelIDB {
			continue
		}
		if _, exists := byID[id]; exists {
			continue
		}
		byID[id] = normalizeEpayChannelConfig(cfg, id)
	}

	result := make([]EpayChannelConfig, 0, 2)
	for _, id := range []string{EpayChannelIDA, EpayChannelIDB} {
		if cfg, ok := byID[id]; ok {
			result = append(result, cfg)
			continue
		}
		result = append(result, defaultEpayChannelConfig(id))
	}
	return result
}

func normalizeEpayChannelConfig(cfg EpayChannelConfig, id string) EpayChannelConfig {
	name := strings.TrimSpace(cfg.Name)
	if name == "" {
		name = "通道" + id
	}
	address := strings.TrimRight(strings.TrimSpace(cfg.Address), "/")
	methods := make(map[string]EpayMethodConfig, len(cfg.Methods))
	for methodType, methodCfg := range cfg.Methods {
		normalizedType := strings.ToLower(strings.TrimSpace(methodType))
		if normalizedType == "" {
			continue
		}
		methodCfg.Name = strings.TrimSpace(methodCfg.Name)
		methods[normalizedType] = methodCfg
	}
	return EpayChannelConfig{
		ID:      id,
		Name:    name,
		Address: address,
		PID:     strings.TrimSpace(cfg.PID),
		Methods: methods,
	}
}

func defaultEpayChannelConfig(id string) EpayChannelConfig {
	return EpayChannelConfig{
		ID:      id,
		Name:    "通道" + id,
		Methods: map[string]EpayMethodConfig{},
	}
}

// UpdateEpayChannelsByJsonString 从 OptionMap 加载通道配置。空值表示尚未配置，
// 运行期回退到旧的单套 PayAddress/EpayId/EpayKey 配置。
func UpdateEpayChannelsByJsonString(jsonString string) error {
	trimmed := strings.TrimSpace(jsonString)
	if trimmed == "" || trimmed == "null" || trimmed == "[]" {
		epayChannelsMu.Lock()
		epayChannelConfigs = nil
		epayChannelsLoaded = false
		epayChannelsMu.Unlock()
		return nil
	}

	var configs []EpayChannelConfig
	if err := common.Unmarshal([]byte(trimmed), &configs); err != nil {
		return err
	}
	normalized := NormalizeEpayChannelConfigs(configs)

	epayChannelsMu.Lock()
	epayChannelConfigs = normalized
	epayChannelsLoaded = true
	epayChannelsMu.Unlock()
	return nil
}

// SetEpayChannelKey 更新运行期通道密钥（由 OptionMap 的 EpayChannelAKey/B 驱动）。
func SetEpayChannelKey(id string, key string) {
	epayChannelsMu.Lock()
	defer epayChannelsMu.Unlock()
	switch strings.ToUpper(strings.TrimSpace(id)) {
	case EpayChannelIDA:
		epayChannelAKey = strings.TrimSpace(key)
	case EpayChannelIDB:
		epayChannelBKey = strings.TrimSpace(key)
	}
}

// EpayChannelsConfigsJSON 返回可持久化的通道配置 JSON（不含密钥）。
func EpayChannelsConfigsJSON() string {
	configs := effectiveEpayChannelConfigs()
	jsonBytes, err := common.Marshal(configs)
	if err != nil {
		return "[]"
	}
	return string(jsonBytes)
}

// GetEpayChannels 返回包含密钥的运行期通道配置。未显式配置通道时，从旧版单通道配置派生。
func GetEpayChannels() []EpayChannel {
	epayChannelsMu.RLock()
	loaded := epayChannelsLoaded
	configs := epayChannelConfigs
	aKey := epayChannelAKey
	bKey := epayChannelBKey
	epayChannelsMu.RUnlock()

	if !loaded {
		return buildEpayChannels(legacyEpayChannelConfigs(), strings.TrimSpace(EpayKey), "")
	}

	// 兼容只在旧字段里保留 A 通道密钥的数据库：新配置未写 A 密钥时回退旧字段。
	if aKey == "" {
		aKey = strings.TrimSpace(EpayKey)
	}
	return buildEpayChannels(configs, aKey, bKey)
}

func effectiveEpayChannelConfigs() []EpayChannelConfig {
	epayChannelsMu.RLock()
	loaded := epayChannelsLoaded
	configs := epayChannelConfigs
	epayChannelsMu.RUnlock()
	if loaded {
		return NormalizeEpayChannelConfigs(configs)
	}
	return legacyEpayChannelConfigs()
}

func buildEpayChannels(configs []EpayChannelConfig, aKey, bKey string) []EpayChannel {
	normalized := NormalizeEpayChannelConfigs(configs)
	channels := make([]EpayChannel, 0, len(normalized))
	for _, cfg := range normalized {
		key := ""
		switch cfg.ID {
		case EpayChannelIDA:
			key = strings.TrimSpace(aKey)
		case EpayChannelIDB:
			key = strings.TrimSpace(bKey)
		}
		channels = append(channels, EpayChannel{
			ID:      cfg.ID,
			Name:    cfg.Name,
			Address: cfg.Address,
			PID:     cfg.PID,
			Key:     key,
			Methods: cloneEpayMethods(cfg.Methods),
		})
	}
	return channels
}

func cloneEpayMethods(methods map[string]EpayMethodConfig) map[string]EpayMethodConfig {
	if len(methods) == 0 {
		return map[string]EpayMethodConfig{}
	}
	result := make(map[string]EpayMethodConfig, len(methods))
	for methodType, methodCfg := range methods {
		result[methodType] = methodCfg
	}
	return result
}

func legacyEpayChannelConfigs() []EpayChannelConfig {
	a := EpayChannelConfig{
		ID:      EpayChannelIDA,
		Name:    "通道A",
		Address: strings.TrimRight(strings.TrimSpace(PayAddress), "/"),
		PID:     strings.TrimSpace(EpayId),
		Methods: map[string]EpayMethodConfig{},
	}
	b := defaultEpayChannelConfig(EpayChannelIDB)

	if a.Address == "" || a.PID == "" || strings.TrimSpace(EpayKey) == "" {
		return []EpayChannelConfig{a, b}
	}

	for _, payMethod := range PayMethods {
		methodType := strings.ToLower(strings.TrimSpace(payMethod["type"]))
		if !IsEpayMethodType(methodType) {
			continue
		}
		a.Methods[methodType] = EpayMethodConfig{
			Enabled:    true,
			QRCodeWrap: methodType == "wxpay",
		}
	}
	return []EpayChannelConfig{a, b}
}

// ResolveEpayChannel 按支付方式解析实际服务的通道：A 优先，其次 B。
// 只有启用该方式且地址/PID/密钥完整的通道才会命中。
func ResolveEpayChannel(methodType string) (EpayChannel, EpayMethodConfig, bool) {
	methodType = strings.ToLower(strings.TrimSpace(methodType))
	if methodType == "" {
		return EpayChannel{}, EpayMethodConfig{}, false
	}
	for _, channel := range GetEpayChannels() {
		if !channelCredentialsComplete(channel) {
			continue
		}
		methodCfg, ok := channel.Methods[methodType]
		if !ok || !methodCfg.Enabled {
			continue
		}
		return channel, methodCfg, true
	}
	return EpayChannel{}, EpayMethodConfig{}, false
}

// HasUsableEpayChannel 是否存在凭据完整的通道（包含已关闭新下单的方式，用于回调验签）。
func HasUsableEpayChannel() bool {
	for _, channel := range GetEpayChannels() {
		if channelCredentialsComplete(channel) {
			return true
		}
	}
	return false
}

// HasEnabledEpayMethod 是否存在可下单的支付方式。
func HasEnabledEpayMethod() bool {
	for _, channel := range GetEpayChannels() {
		if !channelCredentialsComplete(channel) {
			continue
		}
		for _, methodCfg := range channel.Methods {
			if methodCfg.Enabled {
				return true
			}
		}
	}
	return false
}

func channelCredentialsComplete(channel EpayChannel) bool {
	return strings.TrimSpace(channel.Address) != "" &&
		strings.TrimSpace(channel.PID) != "" &&
		strings.TrimSpace(channel.Key) != ""
}
