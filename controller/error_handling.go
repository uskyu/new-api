package controller

import (
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"

	"github.com/gin-gonic/gin"
)

type handleErrorUserRequest struct {
	Note string `json:"note"`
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
	common.ApiSuccess(c, state)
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
