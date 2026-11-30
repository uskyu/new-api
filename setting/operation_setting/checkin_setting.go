package operation_setting

import "github.com/QuantumNous/new-api/setting/config"

// CheckinSetting 签到功能配置
type CheckinSetting struct {
	Enabled        bool               `json:"enabled"`         // 是否启用签到功能
	MinQuota       int                `json:"min_quota"`       // 签到最小额度奖励
	MaxQuota       int                `json:"max_quota"`       // 签到最大额度奖励
	CaptchaEnabled bool               `json:"captcha_enabled"` // 是否启用本地图形签到验证码
	CaptchaKind    string             `json:"captcha_kind"`    // math / digit
	BonusEnabled   bool               `json:"bonus_enabled"`   // 是否启用昨日活跃分档奖励
	BonusMetric    string             `json:"bonus_metric"`    // request_count / quota_consumed
	RequestCountTiers  []CheckinBonusTier `json:"request_count_tiers"`
	QuotaConsumedTiers []CheckinBonusTier `json:"quota_consumed_tiers"`
}

// CheckinBonusTier defines one activity-based reward tier.
type CheckinBonusTier struct {
	Threshold int `json:"threshold"`
	MinQuota  int `json:"min_quota"`
	MaxQuota  int `json:"max_quota"`
}

// 默认配置
var checkinSetting = CheckinSetting{
	Enabled:            false, // 默认关闭
	MinQuota:           1000,  // 默认最小额度 1000 (约 0.002 USD)
	MaxQuota:           10000, // 默认最大额度 10000 (约 0.02 USD)
	CaptchaEnabled:     false,
	CaptchaKind:        "math",
	BonusEnabled:       false,
	BonusMetric:        "request_count",
	RequestCountTiers:  []CheckinBonusTier{},
	QuotaConsumedTiers: []CheckinBonusTier{},
}

func init() {
	// 注册到全局配置管理器
	config.GlobalConfig.Register("checkin_setting", &checkinSetting)
}

// GetCheckinSetting 获取签到配置
func GetCheckinSetting() *CheckinSetting {
	return &checkinSetting
}

// ActiveTiers returns the configured tier set for the active activity metric.
func (s *CheckinSetting) ActiveTiers() []CheckinBonusTier {
	if s == nil {
		return nil
	}
	if s.BonusMetric == "quota_consumed" {
		return s.QuotaConsumedTiers
	}
	return s.RequestCountTiers
}

// IsCheckinEnabled 是否启用签到功能
func IsCheckinEnabled() bool {
	return checkinSetting.Enabled
}

// GetCheckinQuotaRange 获取签到额度范围
func GetCheckinQuotaRange() (min, max int) {
	return checkinSetting.MinQuota, checkinSetting.MaxQuota
}
