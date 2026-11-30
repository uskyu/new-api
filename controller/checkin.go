package controller

import (
	"net/http"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/gin-gonic/gin"
)

// GetCheckinStatus 获取用户签到状态和历史记录
func GetCheckinStatus(c *gin.Context) {
	setting := operation_setting.GetCheckinSetting()
	if !setting.Enabled {
		common.ApiErrorT(c, "Check-in feature is not enabled")
		return
	}
	userId := c.GetInt("id")
	// 获取月份参数，默认为当前月份
	month := c.DefaultQuery("month", time.Now().Format("2006-01"))

	stats, err := model.GetUserCheckinStats(userId, month)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	data := gin.H{
		"enabled":         setting.Enabled,
		"min_quota":       setting.MinQuota,
		"max_quota":       setting.MaxQuota,
		"captcha_enabled": setting.CaptchaEnabled,
		"captcha_kind":    setting.CaptchaKind,
		"bonus_enabled":   setting.BonusEnabled,
		"bonus_metric":    setting.BonusMetric,
		"bonus_tiers":     setting.ActiveTiers(),
		"stats":           stats,
	}
	if setting.BonusEnabled {
		calls, consumedQuota, usageErr := model.GetYesterdayCheckinUsage(userId)
		if usageErr == nil {
			data["yesterday_calls"] = calls
			data["yesterday_quota"] = consumedQuota
			metric := calls
			if setting.BonusMetric == "quota_consumed" {
				metric = consumedQuota
			}
			if tier := model.SelectCheckinTier(setting.ActiveTiers(), metric); tier != nil {
				data["bonus_tier"] = gin.H{
					"threshold": tier.Threshold,
					"min_quota": tier.MinQuota,
					"max_quota": tier.MaxQuota,
				}
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data":    data,
	})
}

// GetCheckinCaptcha returns a self-hosted image challenge for the current
// check-in. The router exposes this only to authenticated users.
func GetCheckinCaptcha(c *gin.Context) {
	setting := operation_setting.GetCheckinSetting()
	if !setting.Enabled || !setting.CaptchaEnabled {
		common.ApiErrorT(c, "Check-in captcha is not enabled")
		return
	}
	captchaID, imageBase64, err := service.GenerateCheckinCaptcha(setting.CaptchaKind)
	if err != nil {
		common.SysLog("failed to generate check-in captcha: " + err.Error())
		c.JSON(http.StatusInternalServerError, gin.H{"success": false, "message": "Failed to generate check-in captcha"})
		return
	}
	common.ApiSuccess(c, gin.H{"captcha_id": captchaID, "image_base64": imageBase64})
}

// DoCheckin 执行用户签到
func DoCheckin(c *gin.Context) {
	setting := operation_setting.GetCheckinSetting()
	if !setting.Enabled {
		common.ApiErrorT(c, "Check-in feature is not enabled")
		return
	}
	if setting.CaptchaEnabled {
		if err := service.VerifyCheckinCaptcha(c.Query("captcha_id"), c.Query("captcha_answer")); err != nil {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
			return
		}
	}

	userId := c.GetInt("id")

	checkin, err := model.UserCheckin(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	model.RecordLog(userId, model.LogTypeSystem, common.NewMessage("Daily check-in, received {{quota}}", map[string]any{"quota": logger.FormatQuota(checkin.QuotaAwarded)}))
	common.ApiSuccessT(c, "Check-in successful", gin.H{
		"quota_awarded": checkin.QuotaAwarded,
		"checkin_date":  checkin.CheckinDate,
	})
}
