/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
package service

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
)

const selfServiceConfigOptionKey = "SelfServiceConfig"

const (
	selfServiceMaxLookbackHours = 24 * 30
	selfServiceMaxRefunds       = 100
	selfServiceMaxDailyRefunds  = 1000
	selfServiceMaxDisplay       = 100
	selfServiceMaxScan          = 1000
	selfServiceMaxRules         = 50
	selfServiceMaxPageSize      = 100
)

type SelfServiceConfig struct {
	Enabled            bool   `json:"enabled"`
	LookbackHours      int    `json:"lookback_hours"`
	MaxRefundsPerClaim int    `json:"max_refunds_per_claim"`
	DailyRefundLimit   int    `json:"daily_refund_limit"`
	DisplayLimit       int    `json:"display_limit"`
	RefundPercent      int    `json:"refund_percent"`
	ExcludeModels      string `json:"exclude_models"`
	ScanLimit          int    `json:"scan_limit"`
}

type SelfServiceUpgradeOffer struct {
	RuleId         int    `json:"rule_id"`
	TargetGroup    string `json:"target_group"`
	Description    string `json:"description"`
	ThresholdQuota int    `json:"threshold_quota"`
}

type SelfServiceIssueRecord struct {
	LogId         int    `json:"log_id"`
	CreatedAt     int64  `json:"created_at"`
	ModelName     string `json:"model_name"`
	Quota         int    `json:"quota"`
	RefundedQuota int    `json:"refunded_quota"`
	RequestId     string `json:"request_id"`
	Status        string `json:"status"`
}

type SelfServiceSelfInfo struct {
	Enabled      bool                            `json:"enabled"`
	UserId       int                             `json:"user_id"`
	Username     string                          `json:"username"`
	CurrentGroup string                          `json:"current_group"`
	Quota        int                             `json:"quota"`
	UsedQuota    int                             `json:"used_quota"`
	TotalQuota   int                             `json:"total_quota"`
	TotalRefund  int64                           `json:"total_refunded_quota"`
	Config       SelfServiceConfig               `json:"config"`
	UpgradeOffer *SelfServiceUpgradeOffer        `json:"upgrade_offer"`
	UpgradeRules []*model.SelfServiceUpgradeRule `json:"upgrade_rules"`
}

type SelfServiceCheckResult struct {
	SelfServiceSelfInfo
	ScannedCount      int                      `json:"scanned_count"`
	CandidateCount    int                      `json:"candidate_count"`
	NewCandidateCount int                      `json:"new_candidate_count"`
	RefundedCount     int                      `json:"refunded_count"`
	RefundedQuota     int                      `json:"refunded_quota"`
	RemainingDaily    int                      `json:"remaining_daily"`
	Records           []SelfServiceIssueRecord `json:"records"`
	Message           string                   `json:"message"`
}

type SelfServiceAdminData struct {
	Config SelfServiceConfig               `json:"config"`
	Rules  []*model.SelfServiceUpgradeRule `json:"rules"`
	Stats  map[string]int64                `json:"stats"`
}

type SelfServiceUpgradeRuleInput struct {
	ThresholdQuota int    `json:"threshold_quota"`
	TargetGroup    string `json:"target_group"`
	Description    string `json:"description"`
}

func defaultSelfServiceConfig() SelfServiceConfig {
	return SelfServiceConfig{
		Enabled: true, LookbackHours: 24, MaxRefundsPerClaim: 10,
		DailyRefundLimit: 10, DisplayLimit: 10, RefundPercent: 100,
		ExcludeModels: "gpt-image,dall-e", ScanLimit: 200,
	}
}

func normalizeSelfServiceConfig(config SelfServiceConfig) SelfServiceConfig {
	defaults := defaultSelfServiceConfig()
	if config.LookbackHours < 1 {
		config.LookbackHours = defaults.LookbackHours
	}
	config.LookbackHours = min(config.LookbackHours, selfServiceMaxLookbackHours)
	if config.MaxRefundsPerClaim < 1 {
		config.MaxRefundsPerClaim = defaults.MaxRefundsPerClaim
	}
	config.MaxRefundsPerClaim = min(config.MaxRefundsPerClaim, selfServiceMaxRefunds)
	if config.DailyRefundLimit < 1 {
		config.DailyRefundLimit = defaults.DailyRefundLimit
	}
	config.DailyRefundLimit = min(config.DailyRefundLimit, selfServiceMaxDailyRefunds)
	if config.DisplayLimit < 1 {
		config.DisplayLimit = defaults.DisplayLimit
	}
	config.DisplayLimit = min(config.DisplayLimit, selfServiceMaxDisplay)
	if config.RefundPercent < 1 {
		config.RefundPercent = defaults.RefundPercent
	}
	config.RefundPercent = min(config.RefundPercent, 100)
	if strings.TrimSpace(config.ExcludeModels) == "" {
		config.ExcludeModels = defaults.ExcludeModels
	}
	if len(config.ExcludeModels) > 2048 {
		config.ExcludeModels = config.ExcludeModels[:2048]
	}
	if config.ScanLimit < 1 {
		config.ScanLimit = defaults.ScanLimit
	}
	config.ScanLimit = min(config.ScanLimit, selfServiceMaxScan)
	return config
}

func GetSelfServiceConfig() SelfServiceConfig {
	config := defaultSelfServiceConfig()
	common.OptionMapRWMutex.RLock()
	raw := common.OptionMap[selfServiceConfigOptionKey]
	common.OptionMapRWMutex.RUnlock()
	if raw != "" {
		_ = common.UnmarshalJsonStr(raw, &config)
	}
	return normalizeSelfServiceConfig(config)
}

func SaveSelfServiceConfig(config SelfServiceConfig) error {
	config = normalizeSelfServiceConfig(config)
	encoded, err := common.Marshal(config)
	if err != nil {
		return err
	}
	return model.UpdateOption(selfServiceConfigOptionKey, string(encoded))
}

func SelfServiceBestOffer(currentGroup string, totalQuota int, rules []*model.SelfServiceUpgradeRule) *SelfServiceUpgradeOffer {
	eligible := make([]*model.SelfServiceUpgradeRule, 0, len(rules))
	for _, rule := range rules {
		if !rule.Enabled || rule.ThresholdQuota > totalQuota || strings.TrimSpace(rule.TargetGroup) == "" || rule.TargetGroup == currentGroup {
			continue
		}
		eligible = append(eligible, rule)
	}
	if len(eligible) == 0 {
		return nil
	}
	sort.SliceStable(eligible, func(i, j int) bool {
		if eligible[i].ThresholdQuota == eligible[j].ThresholdQuota {
			return eligible[i].Id > eligible[j].Id
		}
		return eligible[i].ThresholdQuota > eligible[j].ThresholdQuota
	})
	best := eligible[0]
	return &SelfServiceUpgradeOffer{RuleId: best.Id, TargetGroup: best.TargetGroup, Description: best.Description, ThresholdQuota: best.ThresholdQuota}
}

func selfServiceTotalQuota(user *model.User) (int, error) {
	if user.UsedQuota > 0 && user.Quota > math.MaxInt-user.UsedQuota {
		return 0, errors.New("total quota is out of range")
	}
	if user.UsedQuota < 0 && user.Quota < math.MinInt-user.UsedQuota {
		return 0, errors.New("total quota is out of range")
	}
	return user.Quota + user.UsedQuota, nil
}

func buildSelfServiceSelfInfo(user *model.User, config SelfServiceConfig) (SelfServiceSelfInfo, error) {
	if user == nil {
		return SelfServiceSelfInfo{}, errors.New("user not found")
	}
	totalQuota, err := selfServiceTotalQuota(user)
	if err != nil {
		return SelfServiceSelfInfo{}, err
	}
	rules, err := model.ListSelfServiceUpgradeRules(false)
	if err != nil {
		return SelfServiceSelfInfo{}, err
	}
	totalRefund, err := model.SumUserSelfServiceRefundQuota(user.Id)
	if err != nil {
		return SelfServiceSelfInfo{}, err
	}
	return SelfServiceSelfInfo{
		Enabled: config.Enabled, UserId: user.Id, Username: user.Username,
		CurrentGroup: user.Group, Quota: user.Quota, UsedQuota: user.UsedQuota,
		TotalQuota: totalQuota, TotalRefund: totalRefund, Config: config,
		UpgradeOffer: SelfServiceBestOffer(user.Group, totalQuota, rules), UpgradeRules: rules,
	}, nil
}

func GetSelfServiceInfo(user *model.User) (SelfServiceSelfInfo, error) {
	return buildSelfServiceSelfInfo(user, GetSelfServiceConfig())
}

func selfServiceExcludedModels(config SelfServiceConfig) []string {
	parts := strings.Split(config.ExcludeModels, ",")
	models := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.ToLower(strings.TrimSpace(part))
		if part != "" {
			models = append(models, part)
		}
	}
	return models
}

func CheckSelfService(user *model.User) (SelfServiceCheckResult, error) {
	if user == nil {
		return SelfServiceCheckResult{}, errors.New("user not found")
	}
	config := GetSelfServiceConfig()
	if !config.Enabled {
		return SelfServiceCheckResult{}, errors.New("Self-service platform is disabled")
	}
	queryLimit := max(config.ScanLimit, config.DisplayLimit+config.MaxRefundsPerClaim)
	logs, totalCandidates, err := model.ListSelfServiceEmptyOutputLogs(user.Id, config.LookbackHours, queryLimit, selfServiceExcludedModels(config))
	if err != nil {
		return SelfServiceCheckResult{}, err
	}
	todayRefunded, err := model.CountUserSelfServiceRefundsSince(user.Id, model.TodayStartTimestamp())
	if err != nil {
		return SelfServiceCheckResult{}, err
	}
	remainingDaily := max(0, config.DailyRefundLimit-int(todayRefunded))
	claimLimit := min(config.MaxRefundsPerClaim, remainingDaily)
	logIDs := make([]int, len(logs))
	for index, item := range logs {
		logIDs[index] = item.Id
	}
	histories, err := model.GetSelfServiceRefundHistoriesByLogIDs(logIDs)
	if err != nil {
		return SelfServiceCheckResult{}, err
	}
	freshLogs := make([]*model.Log, 0, len(logs))
	records := make([]SelfServiceIssueRecord, 0, min(config.DisplayLimit, len(logs)))
	for _, item := range logs {
		record := SelfServiceIssueRecord{
			LogId: item.Id, CreatedAt: item.CreatedAt, ModelName: item.ModelName,
			Quota: item.Quota, RequestId: item.RequestId, Status: "checked",
		}
		if history, found := histories[item.Id]; found {
			record.Status = "fixed"
			record.RefundedQuota = history.RefundedQuota
		} else {
			freshLogs = append(freshLogs, item)
		}
		if len(records) < config.DisplayLimit {
			records = append(records, record)
		}
	}
	selected := freshLogs[:min(len(freshLogs), claimLimit)]
	refundedCount, refundedQuota, remainingAfterClaim := 0, 0, remainingDaily
	selectedLogIDs := make(map[int]int, len(selected))
	if len(selected) > 0 {
		refundedCount, refundedQuota, remainingAfterClaim, err = model.ApplySelfServiceRefunds(user.Id, user.Username, selected, config.RefundPercent, config.DailyRefundLimit)
		if err != nil {
			_ = model.CreateSelfServiceClaimAttempt(&model.SelfServiceClaimAttempt{
				UserId: user.Id, Username: user.Username, ScannedCount: len(logs),
				CandidateCount: totalCandidates, NewCandidateCount: len(freshLogs),
				Status: model.SelfServiceAttemptStatusFailed, Message: err.Error(),
			})
			return SelfServiceCheckResult{}, err
		}
		for _, item := range selected {
			quota, quotaErr := model.CalculateSelfServiceRefundQuota(item.Quota, config.RefundPercent)
			if quotaErr == nil {
				selectedLogIDs[item.Id] = quota
			}
		}
		for index := range records {
			if quota, found := selectedLogIDs[records[index].LogId]; found {
				records[index].Status = "fixed"
				records[index].RefundedQuota = quota
			}
		}
	}
	attemptMessage := ""
	if totalCandidates == 0 {
		attemptMessage = "no_candidates"
	} else if remainingDaily <= 0 && len(freshLogs) > 0 {
		attemptMessage = "daily_limit_reached"
	} else if len(freshLogs) == 0 {
		attemptMessage = "already_processed"
	}
	_ = model.CreateSelfServiceClaimAttempt(&model.SelfServiceClaimAttempt{
		UserId: user.Id, Username: user.Username, ScannedCount: len(logs),
		CandidateCount: totalCandidates, NewCandidateCount: len(freshLogs),
		RefundedCount: refundedCount, RefundedQuota: refundedQuota,
		Status: model.SelfServiceAttemptStatusSuccess, Message: attemptMessage,
	})
	updatedUser, err := model.GetUserById(user.Id, false)
	if err != nil {
		return SelfServiceCheckResult{}, err
	}
	info, err := buildSelfServiceSelfInfo(updatedUser, config)
	if err != nil {
		return SelfServiceCheckResult{}, err
	}
	message := "No empty output records found"
	if refundedCount > 0 {
		message = "Empty output records were found and refunded"
	} else if remainingDaily <= 0 && len(freshLogs) > 0 {
		message = "Daily refund limit reached"
	} else if totalCandidates > 0 {
		message = "Empty output records were already checked"
	}
	return SelfServiceCheckResult{
		SelfServiceSelfInfo: info, ScannedCount: len(logs), CandidateCount: totalCandidates,
		NewCandidateCount: len(freshLogs), RefundedCount: refundedCount,
		RefundedQuota: refundedQuota, RemainingDaily: remainingAfterClaim,
		Records: records, Message: message,
	}, nil
}

func UpgradeSelfServiceGroup(user *model.User) (string, error) {
	if user == nil {
		return "", errors.New("user not found")
	}
	config := GetSelfServiceConfig()
	if !config.Enabled {
		return "", errors.New("Self-service platform is disabled")
	}
	totalQuota, err := selfServiceTotalQuota(user)
	if err != nil {
		return "", err
	}
	rules, err := model.ListSelfServiceUpgradeRules(false)
	if err != nil {
		return "", err
	}
	offer := SelfServiceBestOffer(user.Group, totalQuota, rules)
	if offer == nil {
		return "", errors.New("No eligible upgrade is available")
	}
	toGroup, _, err := model.UpgradeSelfServiceUserGroup(user.Id, user.Username, user.Group, offer.RuleId, offer.TargetGroup)
	if err != nil {
		_ = model.CreateSelfServiceUpgradeHistory(&model.SelfServiceUpgradeHistory{
			UserId: user.Id, Username: user.Username, FromGroup: user.Group,
			ToGroup: offer.TargetGroup, TotalQuota: totalQuota,
			RuleId: offer.RuleId, Status: model.SelfServiceUpgradeStatusFailed, Message: err.Error(),
		})
		return "", err
	}
	return toGroup, nil
}

func GetSelfServiceAdminData() (SelfServiceAdminData, error) {
	rules, err := model.ListSelfServiceUpgradeRules(true)
	if err != nil {
		return SelfServiceAdminData{}, err
	}
	stats, err := model.GetSelfServiceStats(model.TodayStartTimestamp())
	if err != nil {
		return SelfServiceAdminData{}, err
	}
	return SelfServiceAdminData{Config: GetSelfServiceConfig(), Rules: rules, Stats: stats}, nil
}

func UpdateSelfServiceUpgradeRules(inputs []SelfServiceUpgradeRuleInput) ([]*model.SelfServiceUpgradeRule, error) {
	if len(inputs) > selfServiceMaxRules {
		return nil, errors.New("Too many upgrade rules")
	}
	groups := ratio_setting.GetGroupRatioCopy()
	rules := make([]*model.SelfServiceUpgradeRule, 0, len(inputs))
	seenGroups := make(map[string]struct{}, len(inputs))
	for _, input := range inputs {
		targetGroup := strings.TrimSpace(input.TargetGroup)
		if targetGroup == "" || input.ThresholdQuota <= 0 {
			continue
		}
		if input.ThresholdQuota > common.MaxWalletQuota {
			return nil, fmt.Errorf("threshold quota exceeds %d", common.MaxWalletQuota)
		}
		if _, ok := groups[targetGroup]; !ok {
			return nil, fmt.Errorf("Invalid target group: %s", targetGroup)
		}
		if _, ok := seenGroups[targetGroup]; ok {
			return nil, fmt.Errorf("duplicate target group: %s", targetGroup)
		}
		seenGroups[targetGroup] = struct{}{}
		rules = append(rules, &model.SelfServiceUpgradeRule{
			ThresholdQuota: input.ThresholdQuota, TargetGroup: targetGroup,
			Description: strings.TrimSpace(input.Description), Enabled: true,
		})
	}
	if err := model.ReplaceSelfServiceUpgradeRules(rules); err != nil {
		return nil, err
	}
	return model.ListSelfServiceUpgradeRules(true)
}

func ListSelfServiceRefundHistories(startIdx int, pageSize int, userId int, status string) ([]*model.SelfServiceRefundHistory, int64, error) {
	return model.ListSelfServiceRefundHistories(startIdx, pageSize, userId, status)
}

func ListSelfServiceClaimAttempts(startIdx int, pageSize int, userId int, status string) ([]*model.SelfServiceClaimAttempt, int64, error) {
	return model.ListSelfServiceClaimAttempts(startIdx, pageSize, userId, status)
}

func ListSelfServiceUpgradeHistories(startIdx int, pageSize int, userId int) ([]*model.SelfServiceUpgradeHistory, int64, error) {
	return model.ListSelfServiceUpgradeHistories(startIdx, pageSize, userId)
}

func ValidateSelfServiceAdminPage(page int, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if page > math.MaxInt/selfServiceMaxPageSize {
		page = math.MaxInt / selfServiceMaxPageSize
	}
	if pageSize < 1 {
		pageSize = common.ItemsPerPage
	}
	if pageSize > selfServiceMaxPageSize {
		pageSize = selfServiceMaxPageSize
	}
	return page, pageSize
}
