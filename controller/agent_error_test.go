package controller

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/middleware"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func newAgentErrorTestRouter(t *testing.T, routePath string, handler gin.HandlerFunc) *gin.Engine {
	t.Helper()
	return newAgentErrorTestRouterWithAuth(t, http.MethodGet, routePath, middleware.UserAuth(), handler)
}

func newAgentErrorTestRouterWithAuth(t *testing.T, method string, routePath string, auth gin.HandlerFunc, handler gin.HandlerFunc) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	store := cookie.NewStore([]byte("agent-error-controller-test-secret"))
	router.Use(sessions.Sessions("session", store))
	router.GET("/__test_login", func(c *gin.Context) {
		id, _ := strconv.Atoi(c.Query("id"))
		role, _ := strconv.Atoi(c.Query("role"))
		status, _ := strconv.Atoi(c.Query("status"))
		session := sessions.Default(c)
		session.Set("id", id)
		session.Set("username", c.Query("username"))
		session.Set("role", role)
		session.Set("status", status)
		session.Set("group", "default")
		if err := session.Save(); err != nil {
			c.AbortWithStatus(http.StatusInternalServerError)
			return
		}
		c.Status(http.StatusOK)
	})
	router.Handle(method, routePath, auth, handler)
	return router
}

func TestAgentScopedErrorEndpoints(t *testing.T) {
	db := setupTopupControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.AgentProfile{}, &model.AgentRelationship{}))

	suffix := common.GetRandomString(6)
	primaryAgent := seedTopupControllerUser(t, db, "agent_primary_"+suffix)
	childAgent := seedTopupControllerUser(t, db, "agent_child_"+suffix)
	siblingAgent := seedTopupControllerUser(t, db, "agent_sibling_"+suffix)
	directUser := seedTopupControllerUser(t, db, "agent_direct_"+suffix)
	childDirectUser := seedTopupControllerUser(t, db, "agent_child_direct_"+suffix)
	outsider := seedTopupControllerUser(t, db, "agent_outsider_"+suffix)
	nonAgent := seedTopupControllerUser(t, db, "agent_non_agent_"+suffix)

	require.NoError(t, db.Create(&model.AgentProfile{UserId: primaryAgent.Id, Status: model.AgentStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.AgentProfile{UserId: childAgent.Id, Status: model.AgentStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.AgentProfile{UserId: siblingAgent.Id, Status: model.AgentStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.AgentRelationship{ParentAgentUserId: primaryAgent.Id, ChildAgentUserId: childAgent.Id, Status: model.AgentStatusEnabled}).Error)
	require.NoError(t, db.Model(directUser).Update("inviter_id", primaryAgent.Id).Error)
	require.NoError(t, db.Model(childDirectUser).Update("inviter_id", childAgent.Id).Error)
	require.NoError(t, db.Model(outsider).Update("inviter_id", siblingAgent.Id).Error)

	other := common.MapToJsonStr(map[string]any{
		"error_type":  "upstream_error",
		"error_code":  "timeout",
		"status_code": 502,
	})
	now := common.GetTimestamp()
	logs := []*model.Log{
		{UserId: 0, Username: "system", CreatedAt: now - 4, Type: model.LogTypeError, Content: "system error", Other: other},
		{UserId: directUser.Id, Username: directUser.Username, CreatedAt: now - 3, Type: model.LogTypeError, Content: "direct error", Other: other},
		{UserId: childDirectUser.Id, Username: childDirectUser.Username, CreatedAt: now - 2, Type: model.LogTypeError, Content: "child direct error", Other: other},
		{UserId: outsider.Id, Username: outsider.Username, CreatedAt: now - 1, Type: model.LogTypeError, Content: "outsider error", Other: other},
	}
	require.NoError(t, db.Create(&logs).Error)

	groupedRouter := newAgentErrorTestRouter(t, "/api/agent/self/errors/grouped", GetAgentSelfGroupedErrorLogs)
	byErrorRouter := newAgentErrorTestRouter(t, "/api/agent/self/errors/by-error", GetAgentSelfErrorGroupsByError)
	errorsRouter := newAgentErrorTestRouter(t, "/api/agent/self/errors", GetAgentSelfErrorLogs)
	userRouter := newAgentErrorTestRouter(t, "/api/agent/self/errors/users/:id", GetAgentSelfErrorUser)

	// Non-agents must be rejected by the backend, not only by the console.
	nonAgentResponse := performSupportWorkbenchGET(t, groupedRouter, "/api/agent/self/errors/grouped?p=1&page_size=10", common.RoleCommonUser, nonAgent.Id)
	require.Equal(t, http.StatusForbidden, nonAgentResponse.Code)

	response := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, groupedRouter, "/api/agent/self/errors/grouped?p=1&page_size=10", common.RoleCommonUser, primaryAgent.Id))
	require.Equal(t, true, response["success"])
	data := response["data"].(map[string]any)
	require.EqualValues(t, 2, data["total"])
	groupedUserIds := collectAgentErrorGroupedUserIds(t, data["items"].([]any))
	require.ElementsMatch(t, []int{directUser.Id, childDirectUser.Id}, groupedUserIds)

	// A client user_id may narrow the scope but never widen it.
	outOfScopeResponse := performSupportWorkbenchGET(t, groupedRouter, fmt.Sprintf("/api/agent/self/errors/grouped?p=1&page_size=10&user_id=%d", outsider.Id), common.RoleCommonUser, primaryAgent.Id)
	require.Equal(t, http.StatusForbidden, outOfScopeResponse.Code)
	systemResponse := performSupportWorkbenchGET(t, groupedRouter, "/api/agent/self/errors/grouped?p=1&page_size=10&user_id=0", common.RoleCommonUser, primaryAgent.Id)
	require.Equal(t, http.StatusForbidden, systemResponse.Code)

	secondLevelResponse := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, groupedRouter, "/api/agent/self/errors/grouped?p=1&page_size=10", common.RoleCommonUser, childAgent.Id))
	secondLevelData := secondLevelResponse["data"].(map[string]any)
	require.EqualValues(t, 1, secondLevelData["total"])
	require.ElementsMatch(t, []int{childDirectUser.Id}, collectAgentErrorGroupedUserIds(t, secondLevelData["items"].([]any)))

	byErrorResponse := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, byErrorRouter, "/api/agent/self/errors/by-error?p=1&page_size=10", common.RoleCommonUser, primaryAgent.Id))
	require.Equal(t, true, byErrorResponse["success"])
	byErrorData := byErrorResponse["data"].(map[string]any)
	require.EqualValues(t, 1, byErrorData["total"])
	errorGroups := byErrorData["items"].([]any)
	require.Len(t, errorGroups, 1)
	group := errorGroups[0].(map[string]any)
	groupUsers := group["users"].([]any)
	require.Len(t, groupUsers, 2)
	userIds := make([]int, 0, len(groupUsers))
	for _, rawUser := range groupUsers {
		userIds = append(userIds, int(rawUser.(map[string]any)["user_id"].(float64)))
	}
	require.ElementsMatch(t, []int{directUser.Id, childDirectUser.Id}, userIds)

	missingScopeResponse := performSupportWorkbenchGET(t, byErrorRouter, fmt.Sprintf("/api/agent/self/errors/by-error?p=1&page_size=10&user_id=%d", outsider.Id), common.RoleCommonUser, primaryAgent.Id)
	require.Equal(t, http.StatusForbidden, missingScopeResponse.Code)

	errorsResponse := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, errorsRouter, "/api/agent/self/errors?p=1&page_size=10", common.RoleCommonUser, primaryAgent.Id))
	require.Equal(t, true, errorsResponse["success"])
	errorData := errorsResponse["data"].(map[string]any)
	require.EqualValues(t, 2, errorData["total"])
	items := errorData["items"].([]any)
	require.Len(t, items, 2)
	for _, rawItem := range items {
		item := rawItem.(map[string]any)
		require.Contains(t, []int{directUser.Id, childDirectUser.Id}, int(item["user_id"].(float64)))
	}

	userResponse := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, userRouter, fmt.Sprintf("/api/agent/self/errors/users/%d", directUser.Id), common.RoleCommonUser, primaryAgent.Id))
	require.Equal(t, true, userResponse["success"])
	userData := userResponse["data"].(map[string]any)
	require.EqualValues(t, directUser.Id, userData["id"])
	require.Equal(t, directUser.Username, userData["username"])
	require.Equal(t, directUser.DisplayName, userData["display_name"])
	require.Equal(t, directUser.Email, userData["email"])
	require.EqualValues(t, primaryAgent.Id, userData["inviter_id"])
	require.Equal(t, primaryAgent.Username, userData["inviter_username"])
	require.Equal(t, primaryAgent.DisplayName, userData["inviter_display_name"])
	for _, forbiddenField := range []string{"quota", "used_quota", "request_count", "aff_code", "aff_quota", "access_token"} {
		_, present := userData[forbiddenField]
		require.False(t, present, "agent detail must not expose %s", forbiddenField)
	}

	outOfScopeUserResponse := performSupportWorkbenchGET(t, userRouter, fmt.Sprintf("/api/agent/self/errors/users/%d", outsider.Id), common.RoleCommonUser, primaryAgent.Id)
	require.Equal(t, http.StatusForbidden, outOfScopeUserResponse.Code)
	systemUserResponse := performSupportWorkbenchGET(t, userRouter, "/api/agent/self/errors/users/0", common.RoleCommonUser, primaryAgent.Id)
	require.Equal(t, http.StatusForbidden, systemUserResponse.Code)
}

func TestAgentErrorSummaryEndpointRootOnly(t *testing.T) {
	db := setupTopupControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.AgentProfile{}, &model.AgentRelationship{}))

	suffix := common.GetRandomString(6)
	rootUser := seedTopupControllerUser(t, db, "agent_summary_root_"+suffix)
	require.NoError(t, db.Model(rootUser).Update("role", common.RoleRootUser).Error)
	adminUser := seedTopupControllerUser(t, db, "agent_summary_admin_"+suffix)
	require.NoError(t, db.Model(adminUser).Update("role", common.RoleAdminUser).Error)
	commonUser := seedTopupControllerUser(t, db, "agent_summary_common_"+suffix)
	primaryAgent := seedTopupControllerUser(t, db, "agent_summary_primary_"+suffix)
	secondaryAgent := seedTopupControllerUser(t, db, "agent_summary_secondary_"+suffix)
	directPending := seedTopupControllerUser(t, db, "agent_summary_direct_pending_"+suffix)
	childCompleted := seedTopupControllerUser(t, db, "agent_summary_child_completed_"+suffix)
	childReopened := seedTopupControllerUser(t, db, "agent_summary_child_reopened_"+suffix)

	require.NoError(t, db.Create(&model.AgentProfile{UserId: primaryAgent.Id, Status: model.AgentStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.AgentProfile{UserId: secondaryAgent.Id, Status: model.AgentStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.AgentRelationship{ParentAgentUserId: primaryAgent.Id, ChildAgentUserId: secondaryAgent.Id, Status: model.AgentStatusEnabled}).Error)
	require.NoError(t, db.Model(directPending).Update("inviter_id", primaryAgent.Id).Error)
	require.NoError(t, db.Model(childCompleted).Update("inviter_id", secondaryAgent.Id).Error)
	require.NoError(t, db.Model(childReopened).Update("inviter_id", secondaryAgent.Id).Error)

	now := common.GetTimestamp()
	require.NoError(t, db.Create(&model.ErrorUserHandlingState{UserId: childCompleted.Id, LastHandledAt: now - 100, LastHandlerName: "handler-child"}).Error)
	require.NoError(t, db.Create(&model.ErrorUserHandlingState{UserId: childReopened.Id, LastHandledAt: now - 500, LastHandlerName: "handler-reopened"}).Error)

	other := common.MapToJsonStr(map[string]any{
		"error_type":  "upstream_error",
		"error_code":  "timeout",
		"status_code": 502,
	})
	logs := []*model.Log{
		{UserId: 0, Username: "system", CreatedAt: now - 10, Type: model.LogTypeError, Content: "system error", Other: other},
		{UserId: directPending.Id, Username: directPending.Username, CreatedAt: now - 100, Type: model.LogTypeError, Content: "pending error", Other: other},
		{UserId: childCompleted.Id, Username: childCompleted.Username, CreatedAt: now - 200, Type: model.LogTypeError, Content: "completed error", Other: other},
		{UserId: childReopened.Id, Username: childReopened.Username, CreatedAt: now - 50, Type: model.LogTypeError, Content: "reopened error", Other: other},
		{UserId: childReopened.Id, Username: childReopened.Username, CreatedAt: now - 40, Type: model.LogTypeError, Content: "reopened error", Other: other},
	}
	require.NoError(t, db.Create(&logs).Error)

	router := newAgentErrorTestRouterWithAuth(t, http.MethodGet, "/api/log/errors/agent-summary", middleware.RootAuth(), GetAgentErrorSummary)

	rootResponse := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, router, "/api/log/errors/agent-summary", common.RoleRootUser, rootUser.Id))
	require.Equal(t, true, rootResponse["success"])
	data := rootResponse["data"].(map[string]any)
	require.EqualValues(t, 2, data["total"])
	require.Equal(t, false, data["truncated"])
	items := data["items"].([]any)
	require.Len(t, items, 2)

	primaryItem := items[0].(map[string]any)
	require.EqualValues(t, primaryAgent.Id, primaryItem["agent_user_id"])
	require.Equal(t, model.AgentErrorSummaryLevelPrimary, primaryItem["level"])
	require.EqualValues(t, 0, primaryItem["parent_agent_user_id"])
	require.EqualValues(t, 1, primaryItem["child_agent_count"])
	require.EqualValues(t, 3, primaryItem["error_user_count"])
	require.EqualValues(t, 4, primaryItem["error_count"])
	require.EqualValues(t, 1, primaryItem["pending_count"])
	require.EqualValues(t, 1, primaryItem["reopened_count"])
	require.EqualValues(t, 1, primaryItem["completed_count"])
	require.EqualValues(t, now-100, primaryItem["last_handled_at"])
	require.Equal(t, "handler-child", primaryItem["last_handler_name"])

	secondaryItem := items[1].(map[string]any)
	require.EqualValues(t, secondaryAgent.Id, secondaryItem["agent_user_id"])
	require.Equal(t, model.AgentErrorSummaryLevelSecondary, secondaryItem["level"])
	require.EqualValues(t, primaryAgent.Id, secondaryItem["parent_agent_user_id"])
	require.EqualValues(t, 0, secondaryItem["child_agent_count"])
	require.EqualValues(t, 2, secondaryItem["error_user_count"])
	require.EqualValues(t, 3, secondaryItem["error_count"])
	require.EqualValues(t, 0, secondaryItem["pending_count"])
	require.EqualValues(t, 1, secondaryItem["reopened_count"])
	require.EqualValues(t, 1, secondaryItem["completed_count"])

	// RootAuth is the project-wide root middleware; insufficient role is
	// reported as HTTP 200 with success=false and no data payload.
	for _, actor := range []struct {
		role   int
		userId int
	}{
		{role: common.RoleAdminUser, userId: adminUser.Id},
		{role: common.RoleCommonUser, userId: commonUser.Id},
	} {
		response := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, router, "/api/log/errors/agent-summary", actor.role, actor.userId))
		require.Equal(t, false, response["success"])
		_, hasData := response["data"]
		require.False(t, hasData)
	}
}

func collectAgentErrorGroupedUserIds(t *testing.T, items []any) []int {
	t.Helper()
	userIds := make([]int, 0, len(items))
	for _, rawItem := range items {
		userIds = append(userIds, int(rawItem.(map[string]any)["user_id"].(float64)))
	}
	return userIds
}

func TestAgentSelfErrorUserRedemptionsAndHandling(t *testing.T) {
	db := setupTopupControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.AgentProfile{}, &model.AgentRelationship{}, &model.Redemption{}))

	suffix := common.GetRandomString(6)
	primaryAgent := seedTopupControllerUser(t, db, "agent_redeem_primary_"+suffix)
	childAgent := seedTopupControllerUser(t, db, "agent_redeem_child_"+suffix)
	siblingAgent := seedTopupControllerUser(t, db, "agent_redeem_sibling_"+suffix)
	directUser := seedTopupControllerUser(t, db, "agent_redeem_direct_"+suffix)
	childDirectUser := seedTopupControllerUser(t, db, "agent_redeem_child_direct_"+suffix)
	siblingUser := seedTopupControllerUser(t, db, "agent_redeem_sibling_user_"+suffix)
	nonAgent := seedTopupControllerUser(t, db, "agent_redeem_non_agent_"+suffix)

	require.NoError(t, db.Create(&model.AgentProfile{UserId: primaryAgent.Id, Status: model.AgentStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.AgentProfile{UserId: childAgent.Id, Status: model.AgentStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.AgentProfile{UserId: siblingAgent.Id, Status: model.AgentStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.AgentRelationship{ParentAgentUserId: primaryAgent.Id, ChildAgentUserId: childAgent.Id, Status: model.AgentStatusEnabled}).Error)
	require.NoError(t, db.Model(directUser).Update("inviter_id", primaryAgent.Id).Error)
	require.NoError(t, db.Model(childDirectUser).Update("inviter_id", childAgent.Id).Error)
	require.NoError(t, db.Model(siblingUser).Update("inviter_id", siblingAgent.Id).Error)

	now := common.GetTimestamp()
	directKey := common.GetRandomString(32)
	childDirectKey := common.GetRandomString(32)
	siblingKey := common.GetRandomString(32)
	redemptions := []*model.Redemption{
		{Key: directKey, Name: "direct-code-" + suffix, Quota: 100, Status: common.RedemptionCodeStatusUsed, UsedUserId: directUser.Id, RedeemedTime: now},
		{Key: childDirectKey, Name: "child-code-" + suffix, Quota: 200, Status: common.RedemptionCodeStatusUsed, UsedUserId: childDirectUser.Id, RedeemedTime: now},
		{Key: siblingKey, Name: "sibling-code-" + suffix, Quota: 300, Status: common.RedemptionCodeStatusUsed, UsedUserId: siblingUser.Id, RedeemedTime: now},
	}
	require.NoError(t, db.Create(&redemptions).Error)

	other := common.MapToJsonStr(map[string]any{
		"error_type":  "upstream_error",
		"error_code":  "timeout",
		"status_code": 502,
	})
	logs := []*model.Log{
		{UserId: directUser.Id, Username: directUser.Username, CreatedAt: now - 10, Type: model.LogTypeError, Content: "direct error", Other: other},
		{UserId: childDirectUser.Id, Username: childDirectUser.Username, CreatedAt: now - 5, Type: model.LogTypeError, Content: "child direct error", Other: other},
	}
	require.NoError(t, db.Create(&logs).Error)

	redemptionsRouter := newAgentErrorTestRouter(t, "/api/agent/self/errors/users/:id/redemptions", GetAgentSelfErrorUserRedemptions)
	handleRouter := newAgentErrorTestRouterWithAuth(t, http.MethodPost, "/api/agent/self/errors/users/:id/handle", middleware.UserAuth(), HandleAgentSelfErrorUser)
	batchRouter := newAgentErrorTestRouterWithAuth(t, http.MethodPost, "/api/agent/self/errors/batch-handle", middleware.UserAuth(), BatchHandleAgentSelfErrorUsers)
	handlingRouter := newAgentErrorTestRouter(t, "/api/agent/self/errors/users/:id/handling", GetAgentSelfErrorUserHandling)

	redemptionsPath := func(userId int) string {
		return fmt.Sprintf("/api/agent/self/errors/users/%d/redemptions", userId)
	}
	handlePath := func(userId int) string {
		return fmt.Sprintf("/api/agent/self/errors/users/%d/handle", userId)
	}
	handlingPath := func(userId int) string {
		return fmt.Sprintf("/api/agent/self/errors/users/%d/handling", userId)
	}

	// A primary agent sees its child agent's direct user redemptions, and the
	// code is returned in full because the agent must follow up with the user.
	response := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, redemptionsRouter, redemptionsPath(childDirectUser.Id), common.RoleCommonUser, primaryAgent.Id))
	require.Equal(t, true, response["success"])
	data := response["data"].(map[string]any)
	require.EqualValues(t, 1, data["total"])
	items := data["items"].([]any)
	require.Len(t, items, 1)
	item := items[0].(map[string]any)
	require.EqualValues(t, redemptions[1].Id, item["id"])
	require.EqualValues(t, childDirectUser.Id, item["user_id"])
	require.Equal(t, redemptions[1].Name, item["name"])
	require.Equal(t, childDirectKey, item["code"])
	require.EqualValues(t, redemptions[1].Quota, item["quota"])
	require.EqualValues(t, now, item["redeemed_time"])

	// A second-level agent sees its own direct user's redemptions.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, redemptionsRouter, redemptionsPath(childDirectUser.Id), common.RoleCommonUser, childAgent.Id))
	require.Equal(t, true, response["success"])
	require.EqualValues(t, 1, response["data"].(map[string]any)["total"])

	// A second-level agent cannot read a user that belongs to its parent.
	responseRecorder := performSupportWorkbenchGET(t, redemptionsRouter, redemptionsPath(directUser.Id), common.RoleCommonUser, childAgent.Id)
	require.Equal(t, http.StatusForbidden, responseRecorder.Code)

	// Another primary agent's user is out of scope.
	responseRecorder = performSupportWorkbenchGET(t, redemptionsRouter, redemptionsPath(siblingUser.Id), common.RoleCommonUser, primaryAgent.Id)
	require.Equal(t, http.StatusForbidden, responseRecorder.Code)

	// Non-agents are rejected before any scoped query.
	responseRecorder = performSupportWorkbenchGET(t, redemptionsRouter, redemptionsPath(childDirectUser.Id), common.RoleCommonUser, nonAgent.Id)
	require.Equal(t, http.StatusForbidden, responseRecorder.Code)

	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchRequest(
		t, batchRouter, http.MethodPost, "/api/agent/self/errors/batch-handle", common.RoleCommonUser, nonAgent.Id, nonAgent.Username,
		map[string]any{"user_ids": []int{childDirectUser.Id}},
	))
	require.Equal(t, false, response["success"])
	require.NotContains(t, response, "data")

	// A batch containing an out-of-scope user fails as a whole and writes
	// nothing, including for the in-scope user in the same request.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchRequest(
		t, batchRouter, http.MethodPost, "/api/agent/self/errors/batch-handle", common.RoleCommonUser, primaryAgent.Id, primaryAgent.Username,
		map[string]any{"user_ids": []int{childDirectUser.Id, siblingUser.Id}, "note": "must not persist"},
	))
	require.Equal(t, false, response["success"])
	state, err := model.GetErrorUserHandlingState(childDirectUser.Id)
	require.NoError(t, err)
	require.Nil(t, state)
	history, total, err := model.GetErrorUserHandlingHistory(childDirectUser.Id, 0, 50)
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, history)

	// Single handling by the primary agent is recorded against the agent.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchRequest(
		t, handleRouter, http.MethodPost, handlePath(childDirectUser.Id), common.RoleCommonUser, primaryAgent.Id, primaryAgent.Username,
		map[string]string{"note": "agent handled"},
	))
	require.Equal(t, true, response["success"])
	handledState := response["data"].(map[string]any)
	require.EqualValues(t, primaryAgent.Id, handledState["last_handler_id"])
	require.Equal(t, primaryAgent.Username, handledState["last_handler_name"])

	// The handling history is readable inside the scope and carries the note.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, handlingRouter, handlingPath(childDirectUser.Id), common.RoleCommonUser, primaryAgent.Id))
	require.Equal(t, true, response["success"])
	data = response["data"].(map[string]any)
	require.NotNil(t, data["state"])
	require.EqualValues(t, 1, data["total"])
	historyItems := data["items"].([]any)
	require.Len(t, historyItems, 1)
	historyItem := historyItems[0].(map[string]any)
	require.EqualValues(t, primaryAgent.Id, historyItem["handler_id"])
	require.Equal(t, primaryAgent.Username, historyItem["handler_name"])
	require.Equal(t, "agent handled", historyItem["note"])

	// Handling history outside the scope is forbidden.
	responseRecorder = performSupportWorkbenchGET(t, handlingRouter, handlingPath(siblingUser.Id), common.RoleCommonUser, primaryAgent.Id)
	require.Equal(t, http.StatusForbidden, responseRecorder.Code)

	// Single handling outside the scope is forbidden and writes nothing.
	responseRecorder = performSupportWorkbenchRequest(
		t, handleRouter, http.MethodPost, handlePath(siblingUser.Id), common.RoleCommonUser, primaryAgent.Id, primaryAgent.Username,
		map[string]string{"note": "out of scope"},
	)
	require.Equal(t, http.StatusForbidden, responseRecorder.Code)
	siblingState, err := model.GetErrorUserHandlingState(siblingUser.Id)
	require.NoError(t, err)
	require.Nil(t, siblingState)

	// A batch fully inside the scope succeeds and is attributed to the agent.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchRequest(
		t, batchRouter, http.MethodPost, "/api/agent/self/errors/batch-handle", common.RoleCommonUser, primaryAgent.Id, primaryAgent.Username,
		map[string]any{"user_ids": []int{directUser.Id, childDirectUser.Id}, "note": "agent batch"},
	))
	require.Equal(t, true, response["success"])
	data = response["data"].(map[string]any)
	require.EqualValues(t, 2, data["handled_count"])
	state, err = model.GetErrorUserHandlingState(directUser.Id)
	require.NoError(t, err)
	require.NotNil(t, state)
	require.Equal(t, primaryAgent.Id, state.LastHandlerId)
	require.Equal(t, primaryAgent.Username, state.LastHandlerName)
}
