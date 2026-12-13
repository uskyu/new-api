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

func TestErrorLogsGroupedByErrorPermissionAndFields(t *testing.T) {
	db := setupTopupControllerTestDB(t)

	suffix := common.GetRandomString(6)
	supportUser := seedTopupControllerUser(t, db, "by_error_support_"+suffix)
	require.NoError(t, db.Model(supportUser).Update("role", common.RoleSupportUser).Error)
	commonUser := seedTopupControllerUser(t, db, "by_error_common_"+suffix)
	adminUser := seedTopupControllerUser(t, db, "by_error_admin_"+suffix)
	require.NoError(t, db.Model(adminUser).Update("role", common.RoleAdminUser).Error)

	now := common.GetTimestamp()
	rateOther := common.MapToJsonStr(map[string]interface{}{
		"error_type":   "upstream_error",
		"error_code":   "rate_limit_exceeded",
		"status_code":  429,
		"request_path": "/v1/chat/completions",
		"admin_info":   map[string]interface{}{"channel_affinity": map[string]interface{}{"cache_key": "affinity-secret"}},
		"channel_id":   9001,
		"channel_name": "sensitive-channel-" + suffix,
	})
	systemOther := common.MapToJsonStr(map[string]interface{}{
		"error_type":   "new_api_error",
		"error_code":   "system_error",
		"status_code":  500,
		"request_path": "/v1/internal",
	})
	logs := []*model.Log{
		{UserId: commonUser.Id, Username: commonUser.Username, CreatedAt: now - 100, Type: model.LogTypeError, Content: "common rate old", ModelName: "gpt-4o", Ip: "203.0.113.10", Other: rateOther},
		{UserId: commonUser.Id, Username: commonUser.Username, CreatedAt: now - 50, Type: model.LogTypeError, Content: "common rate new", ModelName: "gpt-4o", Ip: "203.0.113.10", Other: rateOther},
		{UserId: 0, Username: "", CreatedAt: now - 20, Type: model.LogTypeError, Content: "system failure", ModelName: "system", Other: systemOther},
		{UserId: commonUser.Id, Username: commonUser.Username, CreatedAt: now, Type: model.LogTypeConsume, Content: "consume log should not be grouped", ModelName: "gpt-4o", Other: rateOther},
	}
	require.NoError(t, db.Create(&logs).Error)

	router := newSupportWorkbenchTestRouter(t, "/api/log/errors/by-error", common.PermissionErrorLogRead, GetErrorLogsGroupedByError)

	// Support users can read grouped error signatures. The status parameter is
	// accepted but must not filter the aggregate.
	response := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, router, "/api/log/errors/by-error?p=1&page_size=10&status=completed", common.RoleSupportUser, supportUser.Id,
	))
	require.Equal(t, true, response["success"])
	data := response["data"].(map[string]any)
	require.EqualValues(t, 2, data["total"])
	require.Equal(t, false, data["truncated"])
	items := data["items"].([]any)
	require.Len(t, items, 2)

	systemGroup := items[0].(map[string]any)
	require.Equal(t, "new_api_error\x1fsystem_error\x1f500", systemGroup["signature"])
	require.Equal(t, "new_api_error", systemGroup["error_type"])
	require.Equal(t, "system_error", systemGroup["error_code"])
	require.EqualValues(t, 500, systemGroup["status_code"])
	require.EqualValues(t, 1, systemGroup["error_count"])
	require.EqualValues(t, 1, systemGroup["user_count"])
	require.EqualValues(t, now-20, systemGroup["last_error_at"])
	require.Equal(t, []any{"system"}, systemGroup["models"])
	require.Equal(t, []any{"/v1/internal"}, systemGroup["request_paths"])
	require.Equal(t, false, systemGroup["users_truncated"])
	_, hasRawOther := systemGroup["other"]
	require.False(t, hasRawOther)
	systemUsers := systemGroup["users"].([]any)
	require.Len(t, systemUsers, 1)
	systemUser := systemUsers[0].(map[string]any)
	require.EqualValues(t, 0, systemUser["user_id"])
	require.Equal(t, "", systemUser["username"])
	require.Equal(t, model.ErrorHandlingStatusPending, systemUser["status"])
	require.EqualValues(t, 0, systemUser["last_handled_at"])
	require.Equal(t, "", systemUser["last_handler_name"])

	rateGroup := items[1].(map[string]any)
	require.Equal(t, "upstream_error\x1frate_limit_exceeded\x1f429", rateGroup["signature"])
	require.EqualValues(t, 2, rateGroup["error_count"])
	require.EqualValues(t, 1, rateGroup["user_count"])
	require.EqualValues(t, now-100, rateGroup["first_error_at"])
	require.EqualValues(t, now-50, rateGroup["last_error_at"])
	require.Equal(t, "common rate new", rateGroup["sample_content"])
	require.Equal(t, []any{"gpt-4o"}, rateGroup["models"])
	require.Equal(t, []any{"/v1/chat/completions"}, rateGroup["request_paths"])
	require.Equal(t, false, rateGroup["users_truncated"])
	rateUsers := rateGroup["users"].([]any)
	require.Len(t, rateUsers, 1)
	rateUser := rateUsers[0].(map[string]any)
	require.EqualValues(t, commonUser.Id, rateUser["user_id"])
	require.Equal(t, commonUser.Username, rateUser["username"])
	require.EqualValues(t, 2, rateUser["error_count"])
	require.Equal(t, model.ErrorHandlingStatusPending, rateUser["status"])

	responseBytes, err := common.Marshal(response)
	require.NoError(t, err)
	body := string(responseBytes)
	require.NotContains(t, body, "affinity-secret")
	require.NotContains(t, body, "admin_info")
	require.NotContains(t, body, "203.0.113.10")
	require.NotContains(t, body, "sensitive-channel-"+suffix)

	// Administrators can read the same aggregate.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, router, "/api/log/errors/by-error?p=1&page_size=10", common.RoleAdminUser, adminUser.Id,
	))
	require.Equal(t, true, response["success"])

	// Ordinary users and guests cannot access the endpoint.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, router, "/api/log/errors/by-error?p=1&page_size=10", common.RoleCommonUser, commonUser.Id,
	))
	require.Equal(t, false, response["success"])

	guestRecorder := httptest.NewRecorder()
	router.ServeHTTP(guestRecorder, httptest.NewRequest(http.MethodGet, "/api/log/errors/by-error?p=1&page_size=10", nil))
	require.Equal(t, http.StatusUnauthorized, guestRecorder.Code)
	guestResponse := decodeSupportWorkbenchResponse(t, guestRecorder)
	require.Equal(t, false, guestResponse["success"])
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

	groupedRouter := newSupportWorkbenchTestRouter(t, "/api/log/errors/grouped", common.PermissionErrorLogRead, GetGroupedErrorLogs)
	initialGroupedResponse := decodeSupportWorkbenchResponse(t, performSupportWorkbenchGET(
		t, groupedRouter, "/api/log/errors/grouped?p=1&page_size=100", common.RoleSupportUser, supportUser.Id,
	))
	require.Equal(t, true, initialGroupedResponse["success"])
	initialData := initialGroupedResponse["data"].(map[string]any)
	initialItems := initialData["items"].([]any)
	var initialTargetGroup map[string]any
	for _, rawGroup := range initialItems {
		group := rawGroup.(map[string]any)
		if group["user_id"] == float64(commonUser.Id) {
			initialTargetGroup = group
			break
		}
	}
	require.NotNil(t, initialTargetGroup)
	require.Equal(t, model.ErrorHandlingStatusPending, initialTargetGroup["status"])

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

func TestBatchHandleErrorUsersValidationAndPermissions(t *testing.T) {
	db := setupTopupControllerTestDB(t)

	suffix := common.GetRandomString(6)
	supportUser := seedTopupControllerUser(t, db, "batch_support_"+suffix)
	require.NoError(t, db.Model(supportUser).Update("role", common.RoleSupportUser).Error)
	adminUser := seedTopupControllerUser(t, db, "batch_admin_"+suffix)
	require.NoError(t, db.Model(adminUser).Update("role", common.RoleAdminUser).Error)
	commonUser := seedTopupControllerUser(t, db, "batch_common_"+suffix)
	targetA := seedTopupControllerUser(t, db, "batch_target_a_"+suffix)
	targetB := seedTopupControllerUser(t, db, "batch_target_b_"+suffix)

	now := common.GetTimestamp()
	logs := []*model.Log{
		{UserId: targetA.Id, Username: targetA.Username, CreatedAt: now - 10, Type: model.LogTypeError, Content: "batch target a error"},
		{UserId: targetB.Id, Username: targetB.Username, CreatedAt: now - 5, Type: model.LogTypeError, Content: "batch target b error"},
	}
	require.NoError(t, db.Create(&logs).Error)

	router := newSupportWorkbenchTestRouterWithMethod(t, http.MethodPost, "/api/support/error-users/batch-handle", common.PermissionErrorLogHandle, BatchHandleErrorUsers)
	path := "/api/support/error-users/batch-handle"

	// Support users can handle multiple users; duplicate IDs are collapsed.
	response := decodeSupportWorkbenchResponse(t, performSupportWorkbenchRequest(
		t, router, http.MethodPost, path, common.RoleSupportUser, supportUser.Id, supportUser.Username,
		map[string]any{"user_ids": []int{targetA.Id, targetA.Id, targetB.Id}, "note": "batch note"},
	))
	require.Equal(t, true, response["success"])
	data := response["data"].(map[string]any)
	require.EqualValues(t, 2, data["handled_count"])
	userIds := data["user_ids"].([]any)
	require.Len(t, userIds, 2)
	require.EqualValues(t, targetA.Id, userIds[0])
	require.EqualValues(t, targetB.Id, userIds[1])

	state, err := model.GetErrorUserHandlingState(targetA.Id)
	require.NoError(t, err)
	require.NotNil(t, state)
	require.Equal(t, supportUser.Id, state.LastHandlerId)
	require.Equal(t, supportUser.Username, state.LastHandlerName)

	// Administrators can repeat the batch handling.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchRequest(
		t, router, http.MethodPost, path, common.RoleAdminUser, adminUser.Id, adminUser.Username,
		map[string]any{"user_ids": []int{targetA.Id, targetB.Id}, "note": "admin batch note"},
	))
	require.Equal(t, true, response["success"])
	state, err = model.GetErrorUserHandlingState(targetA.Id)
	require.NoError(t, err)
	require.Equal(t, adminUser.Id, state.LastHandlerId)
	require.Equal(t, adminUser.Username, state.LastHandlerName)

	history, total, err := model.GetErrorUserHandlingHistory(targetB.Id, 0, 50)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, history, 2)
	require.Equal(t, "admin batch note", history[0].Note)

	// Ordinary users cannot access the endpoint.
	response = decodeSupportWorkbenchResponse(t, performSupportWorkbenchRequest(
		t, router, http.MethodPost, path, common.RoleCommonUser, commonUser.Id, commonUser.Username,
		map[string]any{"user_ids": []int{targetA.Id}},
	))
	require.Equal(t, false, response["success"])

	// Guests cannot access the endpoint.
	guestRecorder := httptest.NewRecorder()
	guestRequest := httptest.NewRequest(http.MethodPost, path, bytes.NewReader([]byte(`{"user_ids":[1]}`)))
	guestRequest.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(guestRecorder, guestRequest)
	require.Equal(t, http.StatusUnauthorized, guestRecorder.Code)
	guestResponse := decodeSupportWorkbenchResponse(t, guestRecorder)
	require.Equal(t, false, guestResponse["success"])

	tooManyUserIds := make([]int, 101)
	for i := range tooManyUserIds {
		tooManyUserIds[i] = 1000 + i
	}
	validationCases := []struct {
		name    string
		payload any
	}{
		{name: "empty user ids", payload: map[string]any{"user_ids": []int{}}},
		{name: "missing user ids", payload: map[string]any{}},
		{name: "user id zero", payload: map[string]any{"user_ids": []int{0}}},
		{name: "negative user id", payload: map[string]any{"user_ids": []int{-1}}},
		{name: "invalid user ids type", payload: map[string]any{"user_ids": "not-an-array"}},
		{name: "too many user ids", payload: map[string]any{"user_ids": tooManyUserIds}},
	}
	for _, tc := range validationCases {
		t.Run(tc.name, func(t *testing.T) {
			response := decodeSupportWorkbenchResponse(t, performSupportWorkbenchRequest(
				t, router, http.MethodPost, path, common.RoleSupportUser, supportUser.Id, supportUser.Username, tc.payload,
			))
			require.Equal(t, false, response["success"])
		})
	}
}

func mapKeys(values map[string]interface{}) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	return keys
}
