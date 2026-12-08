package controller

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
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

func newSupportWorkbenchTestRouter(t *testing.T, routePath string, permission string, handler gin.HandlerFunc) *gin.Engine {
	return newSupportWorkbenchTestRouterWithMethod(t, http.MethodGet, routePath, permission, handler)
}

func newSupportWorkbenchTestRouterWithMethod(t *testing.T, method string, routePath string, permission string, handler gin.HandlerFunc) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	store := cookie.NewStore([]byte("support-workbench-controller-test-secret"))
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
	router.Handle(method, routePath, middleware.PermissionAuth(permission), handler)
	return router
}

func performSupportWorkbenchRequest(t *testing.T, router *gin.Engine, method string, path string, role int, userId int, username string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	loginURL := fmt.Sprintf("/__test_login?id=%d&role=%d&status=%d&username=%s",
		userId, role, common.UserStatusEnabled, username)
	loginRecorder := httptest.NewRecorder()
	router.ServeHTTP(loginRecorder, httptest.NewRequest(http.MethodGet, loginURL, nil))
	require.Equal(t, http.StatusOK, loginRecorder.Code)
	cookies := loginRecorder.Result().Cookies()

	var body []byte
	var err error
	if payload != nil {
		body, err = common.Marshal(payload)
		require.NoError(t, err)
	}
	request := httptest.NewRequest(method, path, bytes.NewReader(body))
	request.Header.Set("New-Api-User", strconv.Itoa(userId))
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for _, cookie := range cookies {
		request.AddCookie(cookie)
	}
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	return recorder
}

func performSupportWorkbenchGET(t *testing.T, router *gin.Engine, path string, role int, userId int) *httptest.ResponseRecorder {
	t.Helper()
	return performSupportWorkbenchRequest(t, router, http.MethodGet, path, role, userId, "session-user", nil)
}

func decodeSupportWorkbenchResponse(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var response map[string]any
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &response))
	return response
}

func TestErrorLogsSupportPermissionAndSanitization(t *testing.T) {
	db := setupTopupControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Redemption{}, &model.Channel{}))

	suffix := common.GetRandomString(6)
	supportUser := seedTopupControllerUser(t, db, "errlog_support_"+suffix)
	require.NoError(t, db.Model(supportUser).Update("role", common.RoleSupportUser).Error)
	commonUser := seedTopupControllerUser(t, db, "errlog_common_"+suffix)
	adminUser := seedTopupControllerUser(t, db, "errlog_admin_"+suffix)
	require.NoError(t, db.Model(adminUser).Update("role", common.RoleAdminUser).Error)

	channel := &model.Channel{Name: "errlog_channel_" + suffix, Key: "errlog-key-" + suffix}
	require.NoError(t, db.Create(channel).Error)

	now := common.GetTimestamp()
	errorOther := common.MapToJsonStr(map[string]interface{}{
		"error_type":    "upstream_error",
		"error_code":    "bad_gateway",
		"status_code":   502,
		"request_path":  "/v1/chat/completions",
		"admin_info":    map[string]interface{}{"use_channel": []int{channel.Id}, "channel_affinity": map[string]interface{}{"cache_key": "affinity-key"}},
		"stream_status": map[string]interface{}{"is_stream": true},
		"channel_id":    channel.Id,
		"channel_name":  channel.Name,
		"channel_type":  1,
	})
	logs := []*model.Log{
		{
			UserId:    commonUser.Id,
			Username:  commonUser.Username,
			CreatedAt: now,
			Type:      model.LogTypeError,
			Content:   "upstream request failed",
			ModelName: "gpt-4o",
			TokenName: "errlog-token",
			ChannelId: channel.Id,
			Group:     "default",
			Ip:        "203.0.113.10",
			RequestId: "errlog-request-" + suffix,
			Other:     errorOther,
		},
		{
			UserId:    commonUser.Id,
			Username:  commonUser.Username,
			CreatedAt: now,
			Type:      model.LogTypeConsume,
			Content:   "consume log should not be returned",
			ModelName: "gpt-4o",
			Quota:     100,
		},
		{
			UserId:    commonUser.Id,
			Username:  commonUser.Username,
			CreatedAt: now,
			Type:      model.LogTypeTopup,
			Content:   "topup log should not be returned",
			Quota:     200,
		},
	}
	require.NoError(t, db.Create(&logs).Error)

	router := newSupportWorkbenchTestRouter(t, "/api/log/errors", common.PermissionErrorLogRead, GetErrorLogs)

	// Support users can read error logs; the requested type is ignored.
	response := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, router, "/api/log/errors?p=1&page_size=10&type=2", common.RoleSupportUser, supportUser.Id))
	require.Equal(t, true, response["success"])
	data := response["data"].(map[string]any)
	require.EqualValues(t, 1, data["total"])
	items := data["items"].([]any)
	require.Len(t, items, 1)
	item := items[0].(map[string]any)
	require.EqualValues(t, model.LogTypeError, item["type"])
	require.Equal(t, "", item["ip"])
	require.EqualValues(t, 0, item["channel"])
	require.Equal(t, "", item["channel_name"])
	require.Contains(t, item["content"], "upstream request failed")

	other, err := common.StrToMap(item["other"].(string))
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"error_type", "error_code", "status_code", "request_path"}, mapKeys(other))
	require.NotContains(t, item["other"], "admin_info")
	require.NotContains(t, item["other"], "channel_affinity")
	require.NotContains(t, item["other"], "stream_status")
	require.NotContains(t, item["other"], "channel_id")

	// Administrators keep the complete fields.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, router, "/api/log/errors?p=1&page_size=10", common.RoleAdminUser, adminUser.Id))
	require.Equal(t, true, response["success"])
	data = response["data"].(map[string]any)
	items = data["items"].([]any)
	require.Len(t, items, 1)
	item = items[0].(map[string]any)
	require.Equal(t, "203.0.113.10", item["ip"])
	require.EqualValues(t, channel.Id, item["channel"])
	require.Equal(t, channel.Name, item["channel_name"])
	require.Contains(t, item["other"], "admin_info")
	require.Contains(t, item["other"], "stream_status")

	// Ordinary users and guests cannot access the endpoint.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(t, router, "/api/log/errors?p=1&page_size=10", common.RoleCommonUser, commonUser.Id))
	require.Equal(t, false, response["success"])

	guestRecorder := httptest.NewRecorder()
	router.ServeHTTP(guestRecorder, httptest.NewRequest(http.MethodGet, "/api/log/errors?p=1&page_size=10", nil))
	require.Equal(t, http.StatusUnauthorized, guestRecorder.Code)
	guestResponse := decodeSupportWorkbenchResponse(t, guestRecorder)
	require.Equal(t, false, guestResponse["success"])
}

func TestSupportUserRedemptionBillsPermissionAndFullCode(t *testing.T) {
	db := setupTopupControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Redemption{}))

	suffix := common.GetRandomString(6)
	supportUser := seedTopupControllerUser(t, db, "redemption_support_"+suffix)
	require.NoError(t, db.Model(supportUser).Update("role", common.RoleSupportUser).Error)
	targetUser := seedTopupControllerUser(t, db, "redemption_target_"+suffix)
	otherUser := seedTopupControllerUser(t, db, "redemption_other_"+suffix)
	adminUser := seedTopupControllerUser(t, db, "redemption_admin_"+suffix)
	require.NoError(t, db.Model(adminUser).Update("role", common.RoleAdminUser).Error)

	now := common.GetTimestamp()
	targetCode := common.GetRandomString(32)
	otherCode := common.GetRandomString(32)
	unusedCode := common.GetRandomString(32)
	redemptions := []*model.Redemption{
		{Key: targetCode, Name: "target-" + suffix, Quota: 100, Status: common.RedemptionCodeStatusUsed, UsedUserId: targetUser.Id, RedeemedTime: now},
		{Key: otherCode, Name: "other-" + suffix, Quota: 200, Status: common.RedemptionCodeStatusUsed, UsedUserId: otherUser.Id, RedeemedTime: now},
		{Key: unusedCode, Name: "unused-" + suffix, Quota: 300, Status: common.RedemptionCodeStatusEnabled, UsedUserId: targetUser.Id},
	}
	require.NoError(t, db.Create(&redemptions).Error)

	router := newSupportWorkbenchTestRouter(t, "/api/support/users/:id/redemptions", common.PermissionUserQuotaDecrease, GetSupportUserRedemptionBills)

	response := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, router, fmt.Sprintf("/api/support/users/%d/redemptions?p=1&page_size=10", targetUser.Id), common.RoleSupportUser, supportUser.Id,
	))
	require.Equal(t, true, response["success"])
	data := response["data"].(map[string]any)
	require.EqualValues(t, 1, data["total"])
	items := data["items"].([]any)
	require.Len(t, items, 1)
	bill := items[0].(map[string]any)
	require.Equal(t, targetCode, bill["code"])
	require.EqualValues(t, targetUser.Id, bill["user_id"])
	responseBytes, err := common.Marshal(response)
	require.NoError(t, err)
	body := string(responseBytes)
	require.NotContains(t, body, otherCode)
	require.NotContains(t, body, unusedCode)

	// Ordinary users cannot access the support endpoint.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, router, fmt.Sprintf("/api/support/users/%d/redemptions?p=1&page_size=10", targetUser.Id), common.RoleCommonUser, targetUser.Id,
	))
	require.Equal(t, false, response["success"])

	// The target must be an ordinary user.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, router, fmt.Sprintf("/api/support/users/%d/redemptions?p=1&page_size=10", adminUser.Id), common.RoleSupportUser, supportUser.Id,
	))
	require.Equal(t, false, response["success"])

	// Guests cannot access the support endpoint.
	guestRecorder := httptest.NewRecorder()
	router.ServeHTTP(guestRecorder, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/support/users/%d/redemptions", targetUser.Id), nil))
	require.Equal(t, http.StatusUnauthorized, guestRecorder.Code)
	guestResponse := decodeSupportWorkbenchResponse(t, guestRecorder)
	require.Equal(t, false, guestResponse["success"])
}

func TestGetSupportUserReturnsExtendedFieldsWithoutSensitiveData(t *testing.T) {
	db := setupTopupControllerTestDB(t)

	suffix := common.GetRandomString(6)
	inviter := seedTopupControllerUser(t, db, "support_detail_inviter_"+suffix)
	target := seedTopupControllerUser(t, db, "support_detail_target_"+suffix)
	accessToken := "support-detail-access-token-" + suffix
	require.NoError(t, db.Model(target).Updates(map[string]interface{}{
		"email":                "target_" + suffix + "@example.com",
		"status":               common.UserStatusEnabled,
		"group":                "vip",
		"request_count":        42,
		"last_api_activity_at": int64(1700000000),
		"remark":               "support note " + suffix,
		"inviter_id":           inviter.Id,
		"access_token":         accessToken,
		"setting":              `{"record_ip_log":true}`,
	}).Error)

	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Params = gin.Params{{Key: "id", Value: strconv.Itoa(target.Id)}}
	ctx.Request = httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/support/users/%d", target.Id), nil)
	GetSupportUser(ctx)

	response := decodeSupportWorkbenchResponse(t, recorder)
	require.Equal(t, true, response["success"])
	data := response["data"].(map[string]any)
	require.Equal(t, "target_"+suffix+"@example.com", data["email"])
	require.EqualValues(t, common.UserStatusEnabled, data["status"])
	require.Equal(t, "vip", data["group"])
	require.EqualValues(t, 42, data["request_count"])
	require.NotZero(t, data["created_at"])
	require.EqualValues(t, 1700000000, data["last_api_activity_at"])
	require.Equal(t, "support note "+suffix, data["remark"])
	require.EqualValues(t, inviter.Id, data["inviter_id"])
	require.Equal(t, inviter.Username, data["inviter_username"])

	responseBytes, err := common.Marshal(response)
	require.NoError(t, err)
	body := string(responseBytes)
	require.NotContains(t, body, accessToken)
	require.NotContains(t, body, "record_ip_log")
	require.NotContains(t, body, "hashed-password")

	_, err = model.GetSupportManageUserById(inviter.Id)
	require.NoError(t, err)

	// Non-ordinary users are not exposed through the support detail query.
	admin := seedTopupControllerUser(t, db, "support_detail_admin_"+suffix)
	require.NoError(t, db.Model(admin).Update("role", common.RoleAdminUser).Error)
	_, err = model.GetSupportManageUserById(admin.Id)
	require.Error(t, err)
}

func TestGroupedErrorLogsPermissionAndUserFilters(t *testing.T) {
	db := setupTopupControllerTestDB(t)

	suffix := common.GetRandomString(6)
	supportUser := seedTopupControllerUser(t, db, "grouped_support_"+suffix)
	require.NoError(t, db.Model(supportUser).Update("role", common.RoleSupportUser).Error)
	commonUser := seedTopupControllerUser(t, db, "grouped_common_"+suffix)

	now := common.GetTimestamp()
	logs := []*model.Log{
		{UserId: commonUser.Id, Username: commonUser.Username, CreatedAt: now - 10, Type: model.LogTypeError, Content: "common error old", ModelName: "gpt-4o"},
		{UserId: commonUser.Id, Username: commonUser.Username, CreatedAt: now - 5, Type: model.LogTypeError, Content: "common error new", ModelName: "gpt-4o"},
		{UserId: 0, Username: "", CreatedAt: now - 20, Type: model.LogTypeError, Content: "system error", ModelName: "system"},
		{UserId: commonUser.Id, Username: commonUser.Username, CreatedAt: now, Type: model.LogTypeConsume, Content: "consume log"},
		{UserId: commonUser.Id, Username: commonUser.Username, CreatedAt: now, Type: model.LogTypeTopup, Content: "topup log"},
	}
	require.NoError(t, db.Create(&logs).Error)

	groupedRouter := newSupportWorkbenchTestRouter(t, "/api/log/errors/grouped", common.PermissionErrorLogRead, GetGroupedErrorLogs)
	response := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, groupedRouter, "/api/log/errors/grouped?p=1&page_size=10", common.RoleSupportUser, supportUser.Id,
	))
	require.Equal(t, true, response["success"])
	data := response["data"].(map[string]any)
	require.EqualValues(t, 2, data["total"])
	items := data["items"].([]any)
	require.Len(t, items, 2)
	first := items[0].(map[string]any)
	require.EqualValues(t, commonUser.Id, first["user_id"])
	require.Equal(t, commonUser.Username, first["username"])
	require.EqualValues(t, 2, first["error_count"])
	require.EqualValues(t, now-5, first["last_error_at"])
	require.EqualValues(t, now-10, first["first_error_at"])
	second := items[1].(map[string]any)
	require.EqualValues(t, 0, second["user_id"])
	require.Equal(t, "", second["username"])
	require.EqualValues(t, 1, second["error_count"])
	require.EqualValues(t, now-20, second["last_error_at"])

	// Ordinary users and guests cannot access the grouped endpoint.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, groupedRouter, "/api/log/errors/grouped?p=1&page_size=10", common.RoleCommonUser, commonUser.Id,
	))
	require.Equal(t, false, response["success"])

	guestRecorder := httptest.NewRecorder()
	groupedRouter.ServeHTTP(guestRecorder, httptest.NewRequest(http.MethodGet, "/api/log/errors/grouped", nil))
	require.Equal(t, http.StatusUnauthorized, guestRecorder.Code)

	// user_id filters the error list and user_id=0 selects system errors.
	errorsRouter := newSupportWorkbenchTestRouter(t, "/api/log/errors", common.PermissionErrorLogRead, GetErrorLogs)
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, errorsRouter, fmt.Sprintf("/api/log/errors?p=1&page_size=10&user_id=%d", commonUser.Id), common.RoleSupportUser, supportUser.Id,
	))
	require.Equal(t, true, response["success"])
	data = response["data"].(map[string]any)
	require.EqualValues(t, 2, data["total"])
	items = data["items"].([]any)
	require.Len(t, items, 2)
	for _, rawItem := range items {
		item := rawItem.(map[string]any)
		require.EqualValues(t, commonUser.Id, item["user_id"])
		require.EqualValues(t, model.LogTypeError, item["type"])
	}

	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, errorsRouter, "/api/log/errors?p=1&page_size=10&user_id=0", common.RoleSupportUser, supportUser.Id,
	))
	require.Equal(t, true, response["success"])
	data = response["data"].(map[string]any)
	require.EqualValues(t, 1, data["total"])
	items = data["items"].([]any)
	require.Len(t, items, 1)
	item := items[0].(map[string]any)
	require.EqualValues(t, 0, item["user_id"])
	require.Contains(t, item["content"], "system error")

	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, errorsRouter, "/api/log/errors?p=1&page_size=10&user_id=not-a-number", common.RoleSupportUser, supportUser.Id,
	))
	require.Equal(t, false, response["success"])
}

func TestSidebarConfigIncludesErrorLogs(t *testing.T) {
	permissions := calculateUserPermissions(common.RoleSupportUser)
	sidebar := permissions["sidebar_modules"].(map[string]interface{})
	admin := sidebar["admin"].(map[string]interface{})
	require.Equal(t, true, admin["error_logs"])

	for _, role := range []int{common.RoleSupportUser, common.RoleAdminUser, common.RoleRootUser} {
		var config map[string]interface{}
		require.NoError(t, common.UnmarshalJsonStr(generateDefaultSidebarConfig(role), &config))
		admin, ok := config["admin"].(map[string]interface{})
		require.True(t, ok)
		require.Equal(t, true, admin["error_logs"])
	}
}

func TestErrorUserHandlingPermissionsAndHistory(t *testing.T) {
	db := setupTopupControllerTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.ErrorUserHandlingState{}, &model.ErrorUserHandlingHistory{}))

	suffix := common.GetRandomString(6)
	supportUser := seedTopupControllerUser(t, db, "handling_support_"+suffix)
	require.NoError(t, db.Model(supportUser).Update("role", common.RoleSupportUser).Error)
	adminUser := seedTopupControllerUser(t, db, "handling_admin_"+suffix)
	require.NoError(t, db.Model(adminUser).Update("role", common.RoleAdminUser).Error)
	commonUser := seedTopupControllerUser(t, db, "handling_common_"+suffix)
	otherUser := seedTopupControllerUser(t, db, "handling_other_"+suffix)

	now := common.GetTimestamp()
	logs := []*model.Log{
		{UserId: commonUser.Id, Username: commonUser.Username, CreatedAt: now - 10, Type: model.LogTypeError, Content: "target error old"},
		{UserId: commonUser.Id, Username: commonUser.Username, CreatedAt: now - 5, Type: model.LogTypeError, Content: "target error new"},
		{UserId: otherUser.Id, Username: otherUser.Username, CreatedAt: now, Type: model.LogTypeError, Content: "other user error"},
		{UserId: 0, Username: "", CreatedAt: now - 3, Type: model.LogTypeError, Content: "system error"},
	}
	require.NoError(t, db.Create(&logs).Error)

	handleRouter := newSupportWorkbenchTestRouterWithMethod(t, http.MethodPost, "/api/support/error-users/:user_id/handle", common.PermissionErrorLogHandle, HandleErrorUser)
	handlePath := fmt.Sprintf("/api/support/error-users/%d/handle", commonUser.Id)

	response := decodeSupportWorkbenchResponse(t, performSupportWorkbenchRequest(
		t, handleRouter, http.MethodPost, handlePath, common.RoleSupportUser, supportUser.Id, supportUser.Username,
		map[string]string{"note": "first support note"},
	))
	require.Equal(t, true, response["success"])
	state := response["data"].(map[string]any)
	require.EqualValues(t, supportUser.Id, state["last_handler_id"])
	require.Equal(t, supportUser.Username, state["last_handler_name"])
	require.EqualValues(t, 2, state["last_handled_error_count"])
	require.EqualValues(t, now-5, state["last_handled_latest_error_at"])
	require.NotZero(t, state["last_handled_at"])

	// A repeat handling by another operator appends history and updates state.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchRequest(
		t, handleRouter, http.MethodPost, handlePath, common.RoleAdminUser, adminUser.Id, adminUser.Username,
		map[string]string{"note": "admin follow-up"},
	))
	require.Equal(t, true, response["success"])
	state = response["data"].(map[string]any)
	require.EqualValues(t, adminUser.Id, state["last_handler_id"])
	require.Equal(t, adminUser.Username, state["last_handler_name"])

	// Ordinary users and guests cannot mark errors as handled.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchRequest(
		t, handleRouter, http.MethodPost, handlePath, common.RoleCommonUser, commonUser.Id, commonUser.Username,
		map[string]string{"note": "not allowed"},
	))
	require.Equal(t, false, response["success"])

	guestRecorder := httptest.NewRecorder()
	guestRequest := httptest.NewRequest(http.MethodPost, handlePath, bytes.NewReader([]byte(`{"note":"guest"}`)))
	guestRequest.Header.Set("Content-Type", "application/json")
	handleRouter.ServeHTTP(guestRecorder, guestRequest)
	require.Equal(t, http.StatusUnauthorized, guestRecorder.Code)

	// System errors (user_id=0) cannot be marked.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchRequest(
		t, handleRouter, http.MethodPost, "/api/support/error-users/0/handle", common.RoleSupportUser, supportUser.Id, supportUser.Username,
		map[string]string{"note": "invalid"},
	))
	require.Equal(t, false, response["success"])

	// History query returns the latest state and both history rows.
	historyRouter := newSupportWorkbenchTestRouter(t, "/api/support/error-users/:user_id/handling", common.PermissionErrorLogRead, GetErrorUserHandling)
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, historyRouter, fmt.Sprintf("/api/support/error-users/%d/handling", commonUser.Id), common.RoleSupportUser, supportUser.Id,
	))
	require.Equal(t, true, response["success"])
	data := response["data"].(map[string]any)
	require.NotNil(t, data["state"])
	require.EqualValues(t, 2, data["total"])
	items := data["items"].([]any)
	require.Len(t, items, 2)
	firstHistory := items[0].(map[string]any)
	require.Equal(t, adminUser.Username, firstHistory["handler_name"])
	require.Equal(t, "admin follow-up", firstHistory["note"])
	secondHistory := items[1].(map[string]any)
	require.Equal(t, supportUser.Username, secondHistory["handler_name"])
	require.Equal(t, "first support note", secondHistory["note"])

	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, historyRouter, fmt.Sprintf("/api/support/error-users/%d/handling", commonUser.Id), common.RoleCommonUser, commonUser.Id,
	))
	require.Equal(t, false, response["success"])

	// The grouped endpoint reports the user as completed with the latest handler.
	groupedRouter := newSupportWorkbenchTestRouter(t, "/api/log/errors/grouped", common.PermissionErrorLogRead, GetGroupedErrorLogs)
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, groupedRouter, "/api/log/errors/grouped?p=1&page_size=100", common.RoleSupportUser, supportUser.Id,
	))
	require.Equal(t, true, response["success"])
	data = response["data"].(map[string]any)
	items = data["items"].([]any)
	var targetGroup map[string]any
	var systemGroup map[string]any
	for _, rawGroup := range items {
		group := rawGroup.(map[string]any)
		switch group["user_id"] {
		case float64(commonUser.Id):
			targetGroup = group
		case float64(0):
			systemGroup = group
		}
	}
	require.NotNil(t, targetGroup)
	require.Equal(t, model.ErrorHandlingStatusCompleted, targetGroup["status"])
	require.Equal(t, adminUser.Username, targetGroup["last_handler_name"])
	require.EqualValues(t, 2, targetGroup["handled_error_count"])
	require.NotNil(t, systemGroup)
	require.Equal(t, model.ErrorHandlingStatusPending, systemGroup["status"])
}

func mapKeys(values map[string]interface{}) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}
