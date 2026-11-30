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
package model

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/QuantumNous/new-api/common"
	"gorm.io/gorm"
)

const (
	SelfServiceRefundStatusSuccess = "success"
	SelfServiceRefundStatusSkipped = "skipped"
	SelfServiceRefundStatusFailed  = "failed"

	SelfServiceAttemptStatusSuccess = "success"
	SelfServiceAttemptStatusFailed  = "failed"

	SelfServiceUpgradeStatusSuccess = "success"
	SelfServiceUpgradeStatusFailed  = "failed"
)

var ErrSelfServiceDailyLimitReached = errors.New("daily refund limit reached, please refresh and retry")
var ErrSelfServiceWalletLimitExceeded = errors.New("refund would exceed the wallet quota limit")
var ErrSelfServiceUpgradeChanged = errors.New("upgrade state changed, please refresh and retry")
var ErrSelfServiceUpgradeRuleChanged = errors.New("upgrade rule changed, please refresh and retry")

type SelfServiceRefundHistory struct {
	Id            int    `json:"id"`
	UserId        int    `json:"user_id" gorm:"index:idx_self_refund_user_time,priority:1"`
	Username      string `json:"username" gorm:"type:varchar(64);default:''"`
	LogId         int    `json:"log_id" gorm:"uniqueIndex"`
	ModelName     string `json:"model_name" gorm:"index;default:''"`
	OriginalQuota int    `json:"original_quota" gorm:"default:0"`
	RefundedQuota int    `json:"refunded_quota" gorm:"default:0"`
	RequestId     string `json:"request_id" gorm:"type:varchar(64);index;default:''"`
	Status        string `json:"status" gorm:"type:varchar(32);index;default:'success'"`
	Message       string `json:"message" gorm:"type:varchar(255);default:''"`
	CreatedAt     int64  `json:"created_at" gorm:"bigint;index:idx_self_refund_user_time,priority:2"`
}

type SelfServiceClaimAttempt struct {
	Id                int    `json:"id"`
	UserId            int    `json:"user_id" gorm:"index:idx_self_attempt_user_time,priority:1"`
	Username          string `json:"username" gorm:"type:varchar(64);default:''"`
	ScannedCount      int    `json:"scanned_count" gorm:"default:0"`
	CandidateCount    int    `json:"candidate_count" gorm:"default:0"`
	NewCandidateCount int    `json:"new_candidate_count" gorm:"default:0"`
	RefundedCount     int    `json:"refunded_count" gorm:"default:0"`
	RefundedQuota     int    `json:"refunded_quota" gorm:"default:0"`
	Status            string `json:"status" gorm:"type:varchar(32);index;default:'success'"`
	Message           string `json:"message" gorm:"type:varchar(255);default:''"`
	CreatedAt         int64  `json:"created_at" gorm:"bigint;index:idx_self_attempt_user_time,priority:2"`
}

type SelfServiceUpgradeRule struct {
	Id             int    `json:"id"`
	ThresholdQuota int    `json:"threshold_quota" gorm:"index"`
	TargetGroup    string `json:"target_group" gorm:"type:varchar(64);uniqueIndex"`
	Description    string `json:"description" gorm:"type:varchar(255);default:''"`
	Enabled        bool   `json:"enabled" gorm:"index;default:true"`
	CreatedAt      int64  `json:"created_at" gorm:"bigint"`
	UpdatedAt      int64  `json:"updated_at" gorm:"bigint"`
}

type SelfServiceUpgradeHistory struct {
	Id         int    `json:"id"`
	UserId     int    `json:"user_id" gorm:"index:idx_self_upgrade_user_time,priority:1"`
	Username   string `json:"username" gorm:"type:varchar(64);default:''"`
	FromGroup  string `json:"from_group" gorm:"type:varchar(64);default:''"`
	ToGroup    string `json:"to_group" gorm:"type:varchar(64);default:''"`
	TotalQuota int    `json:"total_quota" gorm:"default:0"`
	RuleId     int    `json:"rule_id" gorm:"index;default:0"`
	Status     string `json:"status" gorm:"type:varchar(32);index;default:'success'"`
	Message    string `json:"message" gorm:"type:varchar(255);default:''"`
	CreatedAt  int64  `json:"created_at" gorm:"bigint;index:idx_self_upgrade_user_time,priority:2"`
}

func (h *SelfServiceRefundHistory) BeforeCreate(_ *gorm.DB) error {
	if h.CreatedAt == 0 {
		h.CreatedAt = common.GetTimestamp()
	}
	return nil
}

func (a *SelfServiceClaimAttempt) BeforeCreate(_ *gorm.DB) error {
	if a.CreatedAt == 0 {
		a.CreatedAt = common.GetTimestamp()
	}
	return nil
}

func (r *SelfServiceUpgradeRule) BeforeCreate(_ *gorm.DB) error {
	now := common.GetTimestamp()
	if r.CreatedAt == 0 {
		r.CreatedAt = now
	}
	if r.UpdatedAt == 0 {
		r.UpdatedAt = now
	}
	return nil
}

func (r *SelfServiceUpgradeRule) BeforeUpdate(_ *gorm.DB) error {
	r.UpdatedAt = common.GetTimestamp()
	return nil
}

func (h *SelfServiceUpgradeHistory) BeforeCreate(_ *gorm.DB) error {
	if h.CreatedAt == 0 {
		h.CreatedAt = common.GetTimestamp()
	}
	return nil
}

func GetSelfServiceRefundHistoriesByLogIDs(logIDs []int) (map[int]*SelfServiceRefundHistory, error) {
	result := make(map[int]*SelfServiceRefundHistory, len(logIDs))
	if len(logIDs) == 0 {
		return result, nil
	}
	var histories []*SelfServiceRefundHistory
	if err := DB.Where("log_id IN ?", logIDs).Find(&histories).Error; err != nil {
		return nil, err
	}
	for _, history := range histories {
		result[history.LogId] = history
	}
	return result, nil
}

func ListSelfServiceRefundHistories(startIdx int, num int, userId int, status string) ([]*SelfServiceRefundHistory, int64, error) {
	var histories []*SelfServiceRefundHistory
	var total int64
	tx := DB.Model(&SelfServiceRefundHistory{})
	if userId > 0 {
		tx = tx.Where("user_id = ?", userId)
	}
	if status != "" {
		tx = tx.Where("status = ?", status)
	}
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := tx.Order("id desc").Limit(num).Offset(startIdx).Find(&histories).Error
	return histories, total, err
}

func ListSelfServiceClaimAttempts(startIdx int, num int, userId int, status string) ([]*SelfServiceClaimAttempt, int64, error) {
	var attempts []*SelfServiceClaimAttempt
	var total int64
	tx := DB.Model(&SelfServiceClaimAttempt{})
	if userId > 0 {
		tx = tx.Where("user_id = ?", userId)
	}
	if status != "" {
		tx = tx.Where("status = ?", status)
	}
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := tx.Order("id desc").Limit(num).Offset(startIdx).Find(&attempts).Error
	return attempts, total, err
}

func ListSelfServiceUpgradeHistories(startIdx int, num int, userId int) ([]*SelfServiceUpgradeHistory, int64, error) {
	var histories []*SelfServiceUpgradeHistory
	var total int64
	tx := DB.Model(&SelfServiceUpgradeHistory{})
	if userId > 0 {
		tx = tx.Where("user_id = ?", userId)
	}
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := tx.Order("id desc").Limit(num).Offset(startIdx).Find(&histories).Error
	return histories, total, err
}

func ListSelfServiceUpgradeRules(includeDisabled bool) ([]*SelfServiceUpgradeRule, error) {
	return ListSelfServiceUpgradeRulesTx(DB, includeDisabled)
}

func ListSelfServiceUpgradeRulesTx(tx *gorm.DB, includeDisabled bool) ([]*SelfServiceUpgradeRule, error) {
	if tx == nil {
		tx = DB
	}
	var rules []*SelfServiceUpgradeRule
	query := tx.Model(&SelfServiceUpgradeRule{})
	if !includeDisabled {
		query = query.Where("enabled = ?", true)
	}
	err := query.Order("threshold_quota asc, id asc").Find(&rules).Error
	return rules, err
}

func ReplaceSelfServiceUpgradeRules(rules []*SelfServiceUpgradeRule) error {
	return DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&SelfServiceUpgradeRule{}).Where("enabled = ?", true).Update("enabled", false).Error; err != nil {
			return err
		}
		now := common.GetTimestamp()
		for _, rule := range rules {
			if rule.TargetGroup == "" || rule.ThresholdQuota <= 0 {
				continue
			}
			var existing SelfServiceUpgradeRule
			err := tx.Where("target_group = ?", rule.TargetGroup).First(&existing).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				rule.Enabled = true
				rule.CreatedAt = now
				rule.UpdatedAt = now
				if err := tx.Create(rule).Error; err != nil {
					return err
				}
				continue
			}
			if err != nil {
				return err
			}
			updates := map[string]any{
				"threshold_quota": rule.ThresholdQuota,
				"description":     rule.Description,
				"enabled":         true,
				"updated_at":      now,
			}
			if err := tx.Model(&SelfServiceUpgradeRule{}).Where("id = ?", existing.Id).Updates(updates).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func GetSelfServiceStats(todayStart int64) (map[string]int64, error) {
	stats := make(map[string]int64, 4)
	var todayRefunds, todayRefundQuota, totalRefunds, totalUpgrades int64
	if err := DB.Model(&SelfServiceRefundHistory{}).
		Where("status = ? AND created_at >= ?", SelfServiceRefundStatusSuccess, todayStart).
		Count(&todayRefunds).Error; err != nil {
		return nil, err
	}
	if err := DB.Model(&SelfServiceRefundHistory{}).
		Where("status = ? AND created_at >= ?", SelfServiceRefundStatusSuccess, todayStart).
		Select("COALESCE(SUM(refunded_quota), 0)").Scan(&todayRefundQuota).Error; err != nil {
		return nil, err
	}
	if err := DB.Model(&SelfServiceRefundHistory{}).
		Where("status = ?", SelfServiceRefundStatusSuccess).
		Count(&totalRefunds).Error; err != nil {
		return nil, err
	}
	if err := DB.Model(&SelfServiceUpgradeHistory{}).
		Where("status = ?", SelfServiceUpgradeStatusSuccess).
		Count(&totalUpgrades).Error; err != nil {
		return nil, err
	}
	stats["today_refunds"] = todayRefunds
	stats["today_refund_quota"] = todayRefundQuota
	stats["total_refunds"] = totalRefunds
	stats["total_upgrades"] = totalUpgrades
	return stats, nil
}

func CountUserSelfServiceRefundsSince(userId int, since int64) (int64, error) {
	var count int64
	err := DB.Model(&SelfServiceRefundHistory{}).
		Where("user_id = ? AND status = ? AND created_at >= ?", userId, SelfServiceRefundStatusSuccess, since).
		Count(&count).Error
	return count, err
}

func SumUserSelfServiceRefundQuota(userId int) (int64, error) {
	var total int64
	err := DB.Model(&SelfServiceRefundHistory{}).
		Where("user_id = ? AND status = ?", userId, SelfServiceRefundStatusSuccess).
		Select("COALESCE(SUM(refunded_quota), 0)").Scan(&total).Error
	return total, err
}

func CountSelfServiceRefundsSinceTx(tx *gorm.DB, userId int, since int64) (int64, error) {
	if tx == nil {
		tx = DB
	}
	var count int64
	err := tx.Model(&SelfServiceRefundHistory{}).
		Where("user_id = ? AND status = ? AND created_at >= ?", userId, SelfServiceRefundStatusSuccess, since).
		Count(&count).Error
	return count, err
}

func FindSelfServiceEmptyOutputLogs(userId int, startTimestamp int64, endTimestamp int64, limit int, excludeModels []string) ([]*Log, int, error) {
	var logs []*Log
	query := LOG_DB.Model(&Log{}).
		Where("user_id = ?", userId).
		Where("type = ?", LogTypeConsume).
		Where("quota > ?", 0).
		Where("completion_tokens = ?", 0).
		Where("created_at >= ? AND created_at <= ?", startTimestamp, endTimestamp)
	for _, pattern := range excludeModels {
		if pattern != "" {
			query = query.Where("LOWER(model_name) NOT LIKE ?", "%"+pattern+"%")
		}
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if limit < 1 {
		return []*Log{}, int(total), nil
	}
	err := query.Order("id desc").Limit(limit).Find(&logs).Error
	return logs, int(total), err
}

// CalculateSelfServiceRefundQuota keeps partial refunds inside the shared
// quota conversion boundary used by the billing code.
func CalculateSelfServiceRefundQuota(originalQuota int, refundPercent int) (int, error) {
	if originalQuota <= 0 || originalQuota > common.MaxQuota {
		return 0, fmt.Errorf("invalid original quota: %d", originalQuota)
	}
	if refundPercent < 1 || refundPercent > 100 {
		return 0, fmt.Errorf("refund percent must be between 1 and 100")
	}
	quota, err := common.QuotaFromFloatStrict(float64(originalQuota) * float64(refundPercent) / 100)
	if err != nil {
		return 0, err
	}
	return quota, nil
}

// ApplySelfServiceRefunds credits wallet quota and writes one immutable audit
// row per log in the same transaction. The user row lock and log_id unique
// index prevent concurrent claims from crediting the same request twice.
func ApplySelfServiceRefunds(userId int, username string, logs []*Log, refundPercent int, dailyLimit int) (int, int, int, error) {
	if len(logs) == 0 {
		return 0, 0, 0, nil
	}
	if dailyLimit < 1 {
		return 0, 0, 0, ErrSelfServiceDailyLimitReached
	}
	seen := make(map[int]struct{}, len(logs))
	refunds := make([]SelfServiceRefundHistory, 0, len(logs))
	var totalQuota int64
	for _, item := range logs {
		if item == nil || item.Id <= 0 {
			continue
		}
		if _, exists := seen[item.Id]; exists {
			continue
		}
		seen[item.Id] = struct{}{}
		quota, err := CalculateSelfServiceRefundQuota(item.Quota, refundPercent)
		if err != nil {
			return 0, 0, 0, err
		}
		totalQuota += int64(quota)
		if totalQuota > common.MaxWalletQuota {
			return 0, 0, 0, common.ValidateWalletQuota(int(totalQuota))
		}
		refunds = append(refunds, SelfServiceRefundHistory{
			UserId: userId, Username: username, LogId: item.Id, ModelName: item.ModelName,
			OriginalQuota: item.Quota, RefundedQuota: quota, RequestId: item.RequestId,
			Status: SelfServiceRefundStatusSuccess, Message: "self-service",
		})
	}
	if len(refunds) == 0 {
		return 0, 0, dailyLimit, nil
	}
	if totalQuota > int64(common.MaxWalletQuota) {
		return 0, 0, 0, ErrSelfServiceWalletLimitExceeded
	}
	creditedQuota := int(totalQuota)
	todayStart := TodayStartTimestamp()
	var remaining int
	err := DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx).Select("id", "quota").Where("id = ?", userId).First(&user).Error; err != nil {
			return err
		}
		usedToday, err := CountSelfServiceRefundsSinceTx(tx, userId, todayStart)
		if err != nil {
			return err
		}
		if usedToday+int64(len(refunds)) > int64(dailyLimit) {
			return ErrSelfServiceDailyLimitReached
		}
		maxCurrentQuota := common.MaxWalletQuota - creditedQuota
		update := tx.Model(&User{}).
			Where("id = ? AND quota <= ?", userId, maxCurrentQuota).
			Update("quota", gorm.Expr("quota + ?", creditedQuota))
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return ErrSelfServiceWalletLimitExceeded
		}
		if err := tx.Create(&refunds).Error; err != nil {
			return err
		}
		remaining = dailyLimit - int(usedToday) - len(refunds)
		if remaining < 0 {
			remaining = 0
		}
		return nil
	})
	if err != nil {
		return 0, 0, 0, err
	}
	syncCreditUserQuotaCache(userId, creditedQuota, common.LogText("self-service refund"))
	return len(refunds), creditedQuota, remaining, nil
}

func CreateSelfServiceClaimAttempt(attempt *SelfServiceClaimAttempt) error {
	return DB.Create(attempt).Error
}

func selfServiceBestUpgradeRule(currentGroup string, totalQuota int, rules []*SelfServiceUpgradeRule) *SelfServiceUpgradeRule {
	var best *SelfServiceUpgradeRule
	for _, rule := range rules {
		if !rule.Enabled || rule.ThresholdQuota > totalQuota || rule.TargetGroup == "" || rule.TargetGroup == currentGroup {
			continue
		}
		if best == nil || rule.ThresholdQuota > best.ThresholdQuota ||
			(rule.ThresholdQuota == best.ThresholdQuota && rule.Id > best.Id) {
			best = rule
		}
	}
	return best
}

func checkedSelfServiceTotalQuota(quota int, usedQuota int) (int, error) {
	if (usedQuota > 0 && quota > math.MaxInt-usedQuota) ||
		(usedQuota < 0 && quota < math.MinInt-usedQuota) {
		return 0, errors.New("total quota is out of range")
	}
	return quota + usedQuota, nil
}

func UpgradeSelfServiceUserGroup(userId int, username string, expectedFromGroup string, expectedRuleId int, expectedTargetGroup string) (string, int, error) {
	var toGroup string
	var totalQuota int
	err := DB.Transaction(func(tx *gorm.DB) error {
		var user User
		if err := lockForUpdate(tx).Where("id = ?", userId).First(&user).Error; err != nil {
			return err
		}
		if user.Group != expectedFromGroup {
			return ErrSelfServiceUpgradeChanged
		}
		var err error
		totalQuota, err = checkedSelfServiceTotalQuota(user.Quota, user.UsedQuota)
		if err != nil {
			return err
		}
		rules, err := ListSelfServiceUpgradeRulesTx(tx, false)
		if err != nil {
			return err
		}
		offer := selfServiceBestUpgradeRule(user.Group, totalQuota, rules)
		if offer == nil {
			return errors.New("no eligible upgrade is available")
		}
		if offer.Id != expectedRuleId || offer.TargetGroup != expectedTargetGroup {
			return ErrSelfServiceUpgradeRuleChanged
		}
		result := tx.Model(&User{}).Where("id = ? AND `group` = ?", userId, expectedFromGroup).Update("group", offer.TargetGroup)
		if common.UsingMainDatabase(common.DatabaseTypePostgreSQL) {
			result = tx.Model(&User{}).Where(`id = ? AND "group" = ?`, userId, expectedFromGroup).Update("group", offer.TargetGroup)
		}
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrSelfServiceUpgradeChanged
		}
		if err := tx.Create(&SelfServiceUpgradeHistory{
			UserId: userId, Username: username, FromGroup: expectedFromGroup, ToGroup: offer.TargetGroup,
			TotalQuota: totalQuota, RuleId: offer.Id, Status: SelfServiceUpgradeStatusSuccess, Message: "self-upgrade",
		}).Error; err != nil {
			return err
		}
		toGroup = offer.TargetGroup
		return nil
	})
	if err != nil {
		return "", 0, err
	}
	if err := RefreshUserGroupCache(userId); err != nil {
		common.SysLog(common.LogText("failed to refresh user group cache after self-service upgrade: %s", err.Error()))
	}
	if err := InvalidateUserTokensCache(userId); err != nil {
		common.SysLog(common.LogText("failed to invalidate user tokens cache after self-service upgrade: %s", err.Error()))
	}
	return toGroup, totalQuota, nil
}

func CreateSelfServiceUpgradeHistory(history *SelfServiceUpgradeHistory) error {
	return DB.Create(history).Error
}

func ListSelfServiceEmptyOutputLogs(userId int, lookbackHours int, scanLimit int, excludeModels []string) ([]*Log, int, error) {
	now := common.GetTimestamp()
	return FindSelfServiceEmptyOutputLogs(userId, now-int64(lookbackHours)*int64(time.Hour/time.Second), now, scanLimit, excludeModels)
}

func TodayStartTimestamp() int64 {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
}
