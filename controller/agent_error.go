package controller

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

func agentErrorForbidden(c *gin.Context, message string) {
	c.JSON(http.StatusForbidden, gin.H{
		"success": false,
		"message": message,
	})
}

// resolveAgentErrorScope rejects non-agents before any scoped data is queried.
func resolveAgentErrorScope(c *gin.Context) (*model.AgentErrorScope, bool) {
	scope, err := model.ResolveAgentErrorScope(c.GetInt("id"))
	if err != nil {
		if errors.Is(err, model.ErrAgentNotEnabled) {
			agentErrorForbidden(c, "当前用户不是已启用的代理")
			return nil, false
		}
		common.ApiError(c, err)
		return nil, false
	}
	return scope, true
}

// parseAgentErrorLogQuery parses the shared error filters and verifies that a
// client-supplied user_id can only narrow the server-resolved agent scope.
func parseAgentErrorLogQuery(c *gin.Context, scope *model.AgentErrorScope) (*errorLogQueryParams, bool) {
	params, err := parseErrorLogQuery(c)
	if err != nil {
		common.ApiError(c, err)
		return nil, false
	}
	if params.UserId >= 0 && !scope.ContainsUserId(params.UserId) {
		agentErrorForbidden(c, "用户不在当前代理的范围内")
		return nil, false
	}
	return params, true
}

// GetAgentSelfGroupedErrorLogs lists the current agent's scoped error logs
// grouped by user. The response matches /api/log/errors/grouped.
func GetAgentSelfGroupedErrorLogs(c *gin.Context) {
	scope, ok := resolveAgentErrorScope(c)
	if !ok {
		return
	}
	params, ok := parseAgentErrorLogQuery(c, scope)
	if !ok {
		return
	}

	pageInfo := common.GetPageQuery(c)
	groups, total, err := service.GetErrorWorkbenchUserGroups(params.StartTimestamp, params.EndTimestamp, params.ModelName, params.Username, params.TokenName, params.UserId, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), params.Channel, params.Group, params.RequestId, params.Keyword, params.Status, params.ErrorType, params.StatusCode, scope)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(groups)
	common.ApiSuccess(c, pageInfo)
}

// GetAgentSelfErrorGroupsByError lists the current agent's scoped error logs
// grouped by error signature. The response matches /api/log/errors/by-error.
func GetAgentSelfErrorGroupsByError(c *gin.Context) {
	scope, ok := resolveAgentErrorScope(c)
	if !ok {
		return
	}
	params, ok := parseAgentErrorLogQuery(c, scope)
	if !ok {
		return
	}

	pageInfo := common.GetPageQuery(c)
	groups, total, truncated, err := service.GetErrorWorkbenchErrorGroups(params.StartTimestamp, params.EndTimestamp, params.ModelName, params.Username, params.TokenName, params.UserId, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), params.Channel, params.Group, params.RequestId, params.Keyword, params.ErrorType, params.StatusCode, scope)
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

// GetAgentSelfErrorLogs lists the current agent's scoped error logs for
// expanding a user group. The response matches /api/log/errors. Backend-only
// fields are removed because the requester is an ordinary agent account.
func GetAgentSelfErrorLogs(c *gin.Context) {
	scope, ok := resolveAgentErrorScope(c)
	if !ok {
		return
	}
	params, ok := parseAgentErrorLogQuery(c, scope)
	if !ok {
		return
	}

	pageInfo := common.GetPageQuery(c)
	logs, total, err := model.GetErrorLogs(params.StartTimestamp, params.EndTimestamp, params.ModelName, params.Username, params.TokenName, params.UserId, pageInfo.GetStartIdx(), pageInfo.GetPageSize(), params.Channel, params.Group, params.RequestId, params.Keyword, params.ErrorType, params.StatusCode, scope.UserIds)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	sanitizeErrorLogsForSupport(logs)
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(logs)
	common.ApiSuccess(c, pageInfo)
}

// GetAgentErrorSummary returns the platform-wide error handling overview of
// enabled agents for the root account. The rolling window follows the same 24h
// clamp as the other error endpoints; start_timestamp/end_timestamp can only
// narrow it.
func GetAgentErrorSummary(c *gin.Context) {
	startTimestamp, _ := strconv.ParseInt(c.Query("start_timestamp"), 10, 64)
	endTimestamp, _ := strconv.ParseInt(c.Query("end_timestamp"), 10, 64)
	items, total, truncated, err := service.GetAgentErrorOverview(startTimestamp, endTimestamp)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"items":     items,
		"total":     total,
		"truncated": truncated,
	})
}

// GetAgentSelfErrorUser returns the minimal basic profile of a user inside the
// current agent's scope. It intentionally does not reuse the unowned
// /support/users/:id endpoint.
func GetAgentSelfErrorUser(c *gin.Context) {
	scope, userId, ok := resolveAgentScopedUserId(c)
	if !ok {
		return
	}
	user, err := model.GetAgentErrorScopedUser(scope, userId)
	if err != nil {
		if errors.Is(err, model.ErrAgentUserOutOfScope) {
			agentErrorForbidden(c, "用户不在当前代理的范围内")
			return
		}
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, user)
}

// resolveAgentScopedUserId resolves the current agent scope and validates the
// :id path parameter. Out-of-scope users are rejected with 403 so the endpoint
// never discloses whether an account exists outside the agent's scope.
func resolveAgentScopedUserId(c *gin.Context) (*model.AgentErrorScope, int, bool) {
	scope, ok := resolveAgentErrorScope(c)
	if !ok {
		return nil, 0, false
	}
	userId, err := strconv.Atoi(c.Param("id"))
	if err != nil || userId <= 0 || !scope.ContainsUserId(userId) {
		agentErrorForbidden(c, "用户不在当前代理的范围内")
		return nil, 0, false
	}
	return scope, userId, true
}

// GetAgentSelfErrorUserRedemptions lists the used redemption codes of a scoped
// user, with the full code visible because the agent needs it for follow-up
// support. It intentionally does not reuse the unowned support endpoint.
func GetAgentSelfErrorUserRedemptions(c *gin.Context) {
	_, userId, ok := resolveAgentScopedUserId(c)
	if !ok {
		return
	}

	pageInfo := common.GetPageQuery(c)
	bills, total, err := model.GetAllRedemptionBillsByUserWithFullCode(userId, c.Query("keyword"), pageInfo)
	respondRedemptionBills(c, bills, total, pageInfo, err)
}

// HandleAgentSelfErrorUser marks the current error set of a scoped user as
// handled by the logged-in agent account.
func HandleAgentSelfErrorUser(c *gin.Context) {
	_, userId, ok := resolveAgentScopedUserId(c)
	if !ok {
		return
	}
	note, ok := parseHandleErrorUserNote(c)
	if !ok {
		return
	}

	state, err := model.MarkErrorUserHandled(userId, c.GetInt("id"), c.GetString("username"), note)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateErrorWorkbenchSummaryCache()
	common.ApiSuccess(c, state)
}

// BatchHandleAgentSelfErrorUsers marks multiple scoped users as handled in one
// all-or-nothing operation. Any user outside the scope rejects the whole batch
// before a single row is written.
func BatchHandleAgentSelfErrorUsers(c *gin.Context) {
	scope, ok := resolveAgentErrorScope(c)
	if !ok {
		return
	}
	userIds, note, ok := parseBatchHandleErrorUsersRequest(c)
	if !ok {
		return
	}
	for _, userId := range userIds {
		if !scope.ContainsUserId(userId) {
			agentErrorForbidden(c, "用户不在当前代理的范围内")
			return
		}
	}

	handledUserIds, err := model.MarkErrorUsersHandled(userIds, c.GetInt("id"), c.GetString("username"), note)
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

// GetAgentSelfErrorUserHandling returns the handling state and history of a
// scoped user.
func GetAgentSelfErrorUserHandling(c *gin.Context) {
	_, userId, ok := resolveAgentScopedUserId(c)
	if !ok {
		return
	}
	respondErrorUserHandling(c, userId)
}
