package controller

import (
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

type handleErrorUserRequest struct {
	Note string `json:"note"`
}

type batchHandleErrorUsersRequest struct {
	UserIds []int  `json:"user_ids"`
	Note    string `json:"note"`
}

// HandleErrorUser marks the current error set of a user as handled.
func HandleErrorUser(c *gin.Context) {
	userId, err := strconv.Atoi(c.Param("user_id"))
	if err != nil || userId <= 0 {
		common.ApiErrorMsg(c, "无效的用户 ID")
		return
	}

	var request handleErrorUserRequest
	rawBody, err := c.GetRawData()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if len(rawBody) > 0 {
		if err := common.Unmarshal(rawBody, &request); err != nil {
			common.ApiErrorMsg(c, "无效的请求体")
			return
		}
	}

	state, err := model.MarkErrorUserHandled(userId, c.GetInt("id"), c.GetString("username"), request.Note)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateErrorWorkbenchSummaryCache()
	common.ApiSuccess(c, state)
}

// BatchHandleErrorUsers marks the current error sets of multiple users as
// handled in one all-or-nothing operation.
func BatchHandleErrorUsers(c *gin.Context) {
	var request batchHandleErrorUsersRequest
	rawBody, err := c.GetRawData()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if err := common.Unmarshal(rawBody, &request); err != nil {
		common.ApiErrorMsg(c, "无效的请求体")
		return
	}

	userIds := make([]int, 0, len(request.UserIds))
	seen := make(map[int]struct{}, len(request.UserIds))
	for _, userId := range request.UserIds {
		if userId <= 0 {
			common.ApiErrorMsg(c, "无效的用户 ID")
			return
		}
		if _, ok := seen[userId]; ok {
			continue
		}
		seen[userId] = struct{}{}
		userIds = append(userIds, userId)
	}
	if len(userIds) == 0 {
		common.ApiErrorMsg(c, "用户列表不能为空")
		return
	}
	if len(userIds) > 100 {
		common.ApiErrorMsg(c, "单次最多处理 100 个用户")
		return
	}

	handledUserIds, err := model.MarkErrorUsersHandled(userIds, c.GetInt("id"), c.GetString("username"), request.Note)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateErrorWorkbenchSummaryCache()
	common.ApiSuccess(c, gin.H{
		"handled_count": len(handledUserIds),
		"user_ids":      handledUserIds,
	})
}

// GetErrorUserHandling returns the latest handling state and history for a user.
func GetErrorUserHandling(c *gin.Context) {
	userId, err := strconv.Atoi(c.Param("user_id"))
	if err != nil || userId < 0 {
		common.ApiErrorMsg(c, "无效的用户 ID")
		return
	}

	state, err := model.GetErrorUserHandlingState(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}

	pageInfo := common.GetPageQuery(c)
	limit := pageInfo.GetPageSize()
	if c.Query("page_size") == "" && c.Query("ps") == "" && c.Query("size") == "" {
		limit = 50
	}
	if limit > 50 {
		limit = 50
	}
	offset := (pageInfo.GetPage() - 1) * limit

	items, total, err := model.GetErrorUserHandlingHistory(userId, offset, limit)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"state": state,
		"items": items,
		"total": total,
	})
}
