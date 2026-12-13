package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

func GetAllLogs(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	logType, _ := strconv.Atoi(c.Query("type"))
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	username := c.Query("username")
	tokenName := c.Query("token_name")
	modelName := c.Query("model_name")
	channel, _ := strconv.Atoi(c.Query("channel"))
	group := c.Query("group")
	requestId := c.Query("request_id")
	logs, total, err := model.GetAllLogs(logType, startTimestamp, endTimestamp, modelName, username, tokenName, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), channel, group, requestId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(logs)
	common.ApiSuccess(c, pageInfo)
	return
}

// errorLogQueryParams are the shared filters for the error log list and
// grouped-by-user endpoints.
type errorLogQueryParams struct {
	StartTimestamp int64
	EndTimestamp   int64
	Username       string
	TokenName      string
	ModelName      string
	Channel        int
	Group          string
	RequestId      string
	Keyword        string
	UserId         int
	Status         string
	ErrorType      string
	StatusCode     int
}

// parseErrorLogQuery parses error log filters. UserId defaults to -1 (no
// filter); an explicit user_id=0 filters system errors, so the presence of the
// query parameter must not be confused with an absent value.
func parseErrorLogQuery(c *gin.Context) (*errorLogQueryParams, error) {
	params := &errorLogQueryParams{UserId: -1}
	params.StartTimestamp, _ = strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	params.EndTimestamp, _ = strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	params.Username = c.Query("username")
	params.TokenName = c.Query("token_name")
	params.ModelName = c.Query("model_name")
	params.Channel, _ = strconv.Atoi(c.Query("channel"))
	params.Group = c.Query("group")
	params.RequestId = c.Query("request_id")
	params.Keyword = c.Query("keyword")
	if rawUserId := c.Query("user_id"); rawUserId != "" {
		userId, err := strconv.Atoi(rawUserId)
		if err != nil || userId < 0 {
			return nil, errors.New("无效的用户 ID")
		}
		params.UserId = userId
	}
	params.Status = strings.TrimSpace(c.Query("status"))
	if params.Status != "" {
		switch params.Status {
		case "pending", "reopened", "completed":
		default:
			return nil, errors.New("无效的处理状态")
		}
	}
	params.ErrorType = strings.TrimSpace(c.Query("error_type"))
	if params.ErrorType != "" {
		switch params.ErrorType {
		case "new_api_error", "openai_error", "claude_error", "midjourney_error", "gemini_error", "rerank_error", "upstream_error":
		default:
			return nil, errors.New("无效的错误类型")
		}
	}
	rawStatusCode := strings.TrimSpace(c.Query("status_code"))
	if rawStatusCode != "" {
		statusCode, err := strconv.Atoi(rawStatusCode)
		if err != nil || statusCode < 100 || statusCode > 599 {
			return nil, errors.New("无效的 HTTP 状态码")
		}
		params.StatusCode = statusCode
	}
	return params, nil
}

// GetErrorLogs lists error logs for the support workbench. The log type is
// always LogTypeError and the request "type" parameter is intentionally ignored.
func GetErrorLogs(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	params, err := parseErrorLogQuery(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	logs, total, err := model.GetErrorLogs(params.StartTimestamp, params.EndTimestamp, params.ModelName, params.Username, params.TokenName, params.UserId, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), params.Channel, params.Group, params.RequestId, params.Keyword, params.ErrorType, params.StatusCode, nil)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if c.GetInt("role") == common.RoleSupportUser {
		sanitizeErrorLogsForSupport(logs)
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(logs)
	common.ApiSuccess(c, pageInfo)
	return
}

// GetGroupedErrorLogs lists error logs grouped by user for the support
// workbench. total is the number of matching user groups.
func GetGroupedErrorLogs(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	params, err := parseErrorLogQuery(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	groups, total, err := service.GetErrorWorkbenchUserGroups(params.StartTimestamp, params.EndTimestamp, params.ModelName, params.Username, params.TokenName, params.UserId, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), params.Channel, params.Group, params.RequestId, params.Keyword, params.Status, params.ErrorType, params.StatusCode, nil)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(groups)
	common.ApiSuccess(c, pageInfo)
	return
}

// GetErrorLogsGroupedByError lists error logs grouped by error signature. The
// status filter is accepted for compatibility with the other error endpoints
// but ignored here; grouping covers all matching error signatures.
func GetErrorLogsGroupedByError(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	params, err := parseErrorLogQuery(c)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	groups, total, truncated, err := service.GetErrorWorkbenchErrorGroups(params.StartTimestamp, params.EndTimestamp, params.ModelName, params.Username, params.TokenName, params.UserId, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), params.Channel, params.Group, params.RequestId, params.Keyword, params.ErrorType, params.StatusCode, nil)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"items":     groups,
		"total":     total,
		"truncated": truncated,
	})
}

var supportErrorLogOtherFields = []string{"error_type", "error_code", "status_code", "request_path"}

// sanitizeErrorLogsForSupport removes backend-only fields from error logs that
// are visible to the support role.
func sanitizeErrorLogsForSupport(logs []*model.Log) {
	for _, log := range logs {
		log.Ip = ""
		log.ChannelId = 0
		log.ChannelName = ""

		otherMap, err := common.StrToMap(log.Other)
		filtered := make(map[string]interface{}, len(supportErrorLogOtherFields))
		if err == nil {
			for _, field := range supportErrorLogOtherFields {
				if value, ok := otherMap[field]; ok {
					filtered[field] = value
				}
			}
		}
		log.Other = common.MapToJsonStr(filtered)
	}
}

// clearLogIPs removes historical IP addresses from user-facing log payloads.
func clearLogIPs(logs []*model.Log) {
	for _, log := range logs {
		log.Ip = ""
	}
}

func GetUserLogs(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	userId := c.GetInt("id")
	logType, _ := strconv.Atoi(c.Query("type"))
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	tokenName := c.Query("token_name")
	modelName := c.Query("model_name")
	group := c.Query("group")
	requestId := c.Query("request_id")
	logs, total, err := model.GetUserLogs(userId, logType, startTimestamp, endTimestamp, modelName, tokenName, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), group, requestId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	clearLogIPs(logs)
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(logs)
	common.ApiSuccess(c, pageInfo)
	return
}

// Deprecated: SearchAllLogs 已废弃，前端未使用该接口。
func SearchAllLogs(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"success": false,
		"message": "该接口已废弃",
	})
}

// Deprecated: SearchUserLogs 已废弃，前端未使用该接口。
func SearchUserLogs(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"success": false,
		"message": "该接口已废弃",
	})
}

func GetLogByKey(c *gin.Context) {
	tokenId := c.GetInt("token_id")
	if tokenId == 0 {
		c.JSON(200, gin.H{
			"success": false,
			"message": "无效的令牌",
		})
		return
	}
	logs, err := model.GetLogByTokenId(tokenId)
	if err != nil {
		c.JSON(200, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}
	clearLogIPs(logs)
	c.JSON(200, gin.H{
		"success": true,
		"message": "",
		"data":    logs,
	})
}

func GetLogsStat(c *gin.Context) {
	logType, _ := strconv.Atoi(c.Query("type"))
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	tokenName := c.Query("token_name")
	username := c.Query("username")
	modelName := c.Query("model_name")
	channel, _ := strconv.Atoi(c.Query("channel"))
	group := c.Query("group")
	stat, err := model.SumUsedQuota(logType, startTimestamp, endTimestamp, modelName, username, tokenName, channel, group)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	//tokenNum := model.SumUsedToken(logType, startTimestamp, endTimestamp, modelName, username, "")
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"quota": stat.Quota,
			"rpm":   stat.Rpm,
			"tpm":   stat.Tpm,
		},
	})
	return
}

func GetLogsSelfStat(c *gin.Context) {
	username := c.GetString("username")
	logType, _ := strconv.Atoi(c.Query("type"))
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	tokenName := c.Query("token_name")
	modelName := c.Query("model_name")
	channel, _ := strconv.Atoi(c.Query("channel"))
	group := c.Query("group")
	quotaNum, err := model.SumUsedQuota(logType, startTimestamp, endTimestamp, modelName, username, tokenName, channel, group)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	//tokenNum := model.SumUsedToken(logType, startTimestamp, endTimestamp, modelName, username, tokenName)
	c.JSON(200, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"quota": quotaNum.Quota,
			"rpm":   quotaNum.Rpm,
			"tpm":   quotaNum.Tpm,
			//"token": tokenNum,
		},
	})
	return
}

func DeleteHistoryLogs(c *gin.Context) {
	targetTimestamp, _ := strconv.ParseInt(c.Query("target_timestamp"), 10, 64)
	if targetTimestamp == 0 {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "target timestamp is required",
		})
		return
	}
	count, err := model.DeleteOldLog(c.Request.Context(), targetTimestamp, 100)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data":    count,
	})
	return
}
