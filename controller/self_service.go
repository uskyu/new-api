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
package controller

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"
	"github.com/gin-gonic/gin"
)

type selfServiceRulesUpdateRequest struct {
	Rules []service.SelfServiceUpgradeRuleInput `json:"rules"`
}

func getSelfServiceCurrentUser(c *gin.Context) (*model.User, error) {
	userId := c.GetInt("id")
	if userId == 0 {
		return nil, fmt.Errorf("user not found")
	}
	return model.GetUserById(userId, false)
}

func GetSelfServiceSelf(c *gin.Context) {
	user, err := getSelfServiceCurrentUser(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	info, err := service.GetSelfServiceInfo(user)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, info)
}

func CheckSelfService(c *gin.Context) {
	user, err := getSelfServiceCurrentUser(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	result, err := service.CheckSelfService(user)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if result.RefundedQuota > 0 {
		model.RecordLog(user.Id, model.LogTypeManage, common.NewMessage(
			"Self-service refunded empty-output quota: {{quota}}",
			map[string]any{"quota": logger.FormatQuota(result.RefundedQuota)},
		))
	}
	common.ApiSuccess(c, result)
}

func UpgradeSelfServiceGroup(c *gin.Context) {
	user, err := getSelfServiceCurrentUser(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	toGroup, err := service.UpgradeSelfServiceGroup(user)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.Set("group", toGroup)
	model.RecordLog(user.Id, model.LogTypeManage, common.NewMessage(
		"Self-service group upgrade: {{from}} → {{to}}",
		map[string]any{"from": user.Group, "to": toGroup},
	))
	common.ApiSuccess(c, gin.H{"current_group": toGroup})
}

func GetSelfServiceAdminConfig(c *gin.Context) {
	data, err := service.GetSelfServiceAdminData()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

func UpdateSelfServiceAdminConfig(c *gin.Context) {
	var config service.SelfServiceConfig
	if err := common.DecodeJson(c.Request.Body, &config); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	if err := service.SaveSelfServiceConfig(config); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, service.GetSelfServiceConfig())
}

func UpdateSelfServiceUpgradeRules(c *gin.Context) {
	var request selfServiceRulesUpdateRequest
	if err := common.DecodeJson(c.Request.Body, &request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"success": false, "message": err.Error()})
		return
	}
	rules, err := service.UpdateSelfServiceUpgradeRules(request.Rules)
	if err != nil {
		common.ApiErrorMsg(c, err.Error())
		return
	}
	common.ApiSuccess(c, rules)
}

func GetSelfServiceRefundHistories(c *gin.Context) {
	pageInfo, startIdx := selfServiceAdminPage(c)
	items, total, err := service.ListSelfServiceRefundHistories(startIdx, pageInfo.GetPageSize(), selfServiceAdminUserID(c), strings.TrimSpace(c.Query("status")))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}

func GetSelfServiceClaimAttempts(c *gin.Context) {
	pageInfo, startIdx := selfServiceAdminPage(c)
	items, total, err := service.ListSelfServiceClaimAttempts(startIdx, pageInfo.GetPageSize(), selfServiceAdminUserID(c), strings.TrimSpace(c.Query("status")))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}

func GetSelfServiceUpgradeHistories(c *gin.Context) {
	pageInfo, startIdx := selfServiceAdminPage(c)
	items, total, err := service.ListSelfServiceUpgradeHistories(startIdx, pageInfo.GetPageSize(), selfServiceAdminUserID(c))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}

func selfServiceAdminPage(c *gin.Context) (*common.PageInfo, int) {
	pageInfo := common.GetPageQuery(c)
	page, pageSize := service.ValidateSelfServiceAdminPage(pageInfo.GetPage(), pageInfo.GetPageSize())
	pageInfo.Page = page
	pageInfo.PageSize = pageSize
	return pageInfo, (page - 1) * pageSize
}

func selfServiceAdminUserID(c *gin.Context) int {
	userId, err := strconv.Atoi(c.Query("user_id"))
	if err != nil || userId < 1 {
		return 0
	}
	return userId
}
