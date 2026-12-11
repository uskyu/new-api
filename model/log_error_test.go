package model

import (
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestGetErrorLogsOnlyReturnsErrorTypeAndSupportsFilters(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)
	prevMemoryCache := common.MemoryCacheEnabled
	common.MemoryCacheEnabled = false
	t.Cleanup(func() {
		common.MemoryCacheEnabled = prevMemoryCache
	})
	require.NoError(t, DB.AutoMigrate(&Channel{}))

	channel := &Channel{Name: "error-log-channel", Key: "error-log-key"}
	require.NoError(t, DB.Create(channel).Error)

	now := common.GetTimestamp()
	logs := []*Log{
		{UserId: 1, Username: "alpha", CreatedAt: now - 100, Type: LogTypeError, Content: "rate limit 100% hit", ModelName: "gpt-4o", RequestId: "req-alpha", ChannelId: channel.Id},
		{UserId: 2, Username: "beta", CreatedAt: now - 50, Type: LogTypeError, Content: "rate limit 100x hit", ModelName: "gpt-4o-mini", RequestId: "req-beta", ChannelId: channel.Id},
		{UserId: 3, Username: "user_name", CreatedAt: now, Type: LogTypeError, Content: "underscore test", ModelName: "model-x", RequestId: "req-gamma"},
		{UserId: 4, Username: "userXname", CreatedAt: now, Type: LogTypeError, Content: "underscore test", ModelName: "model-x", RequestId: "req-delta"},
		{UserId: 5, Username: "consume", CreatedAt: now, Type: LogTypeConsume, Content: "rate limit 100% hit", ModelName: "gpt-4o"},
		{UserId: 6, Username: "topup", CreatedAt: now, Type: LogTypeTopup, Content: "rate limit 100% hit"},
	}
	require.NoError(t, DB.Create(&logs).Error)

	all, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 4, total)
	require.Len(t, all, 4)
	for _, log := range all {
		require.Equal(t, LogTypeError, log.Type)
	}

	// Keyword matching treats % and _ literally.
	masked, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "100%", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, masked, 1)
	require.Equal(t, "alpha", masked[0].Username)
	require.True(t, strings.Contains(masked[0].Content, "100%"))

	underscore, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "user_", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, underscore, 1)
	require.Equal(t, "user_name", underscore[0].Username)

	requestMatch, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "req-a", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "req-alpha", requestMatch[0].RequestId)

	modelMatch, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "gpt-4o-mini", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "beta", modelMatch[0].Username)

	// Explicit field filters and time range.
	byUsername, total, err := GetErrorLogs(0, 0, "", "alpha", "", -1, 0, 100, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "alpha", byUsername[0].Username)

	byModel, total, err := GetErrorLogs(0, 0, "gpt-4o", "", "", -1, 0, 100, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "alpha", byModel[0].Username)

	byRequest, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "req-beta", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "beta", byRequest[0].Username)

	byUser, total, err := GetErrorLogs(0, 0, "", "", "", 1, 0, 100, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, 1, byUser[0].UserId)

	fromLogs, total, err := GetErrorLogs(now-60, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, fromLogs, 3)

	toLogs, total, err := GetErrorLogs(0, now-50, "", "", "", -1, 0, 100, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, toLogs, 2)

	byChannel, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, channel.Id, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	for _, log := range byChannel {
		require.Equal(t, channel.Name, log.ChannelName)
	}

	paged, total, err := GetErrorLogs(0, 0, "", "", "", -1, 1, 2, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 4, total)
	require.Len(t, paged, 2)
}

func TestErrorWorkbenchEnforcesRolling24HourWindow(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	now := common.GetTimestamp()
	oldTimestamp := now - ErrorWorkbenchLookbackSeconds - 1
	recentTimestamp := now - 1
	futureTimestamp := now + 60
	errorOther := common.MapToJsonStr(map[string]any{
		"error_type":  "upstream_error",
		"error_code":  "timeout",
		"status_code": 502,
	})
	logs := []*Log{
		{UserId: 101, Username: "old-only", CreatedAt: oldTimestamp, Type: LogTypeError, Content: "older than 24 hours", Other: errorOther},
		{UserId: 202, Username: "recent-a", CreatedAt: oldTimestamp, Type: LogTypeError, Content: "old row for recent user", Other: errorOther},
		{UserId: 202, Username: "recent-a", CreatedAt: recentTimestamp, Type: LogTypeError, Content: "recent error a", Other: errorOther},
		{UserId: 303, Username: "future-only", CreatedAt: futureTimestamp, Type: LogTypeError, Content: "future row", Other: errorOther},
		{UserId: 404, Username: "recent-b", CreatedAt: oldTimestamp, Type: LogTypeError, Content: "old row for batch user", Other: errorOther},
		{UserId: 404, Username: "recent-b", CreatedAt: recentTimestamp, Type: LogTypeError, Content: "recent error b", Other: errorOther},
		{UserId: 404, Username: "recent-b", CreatedAt: futureTimestamp, Type: LogTypeError, Content: "future row for batch user", Other: errorOther},
	}
	require.NoError(t, DB.Create(&logs).Error)

	windowStart := now - ErrorWorkbenchLookbackSeconds
	clampedStart, clampedEnd := clampErrorLogTimeRangeAt(windowStart, now+100, now)
	require.Equal(t, windowStart, clampedStart)
	require.Equal(t, now, clampedEnd)
	clampedStart, clampedEnd = clampErrorLogTimeRangeAt(0, 0, now)
	require.Equal(t, windowStart, clampedStart)
	require.Equal(t, now, clampedEnd)

	wideList, total, err := GetErrorLogs(now-10*ErrorWorkbenchLookbackSeconds, now+10*ErrorWorkbenchLookbackSeconds, "", "", "", -1, 0, 100, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, wideList, 2)
	for _, log := range wideList {
		require.GreaterOrEqual(t, log.CreatedAt, now-ErrorWorkbenchLookbackSeconds)
		require.LessOrEqual(t, log.CreatedAt, now)
	}

	defaultList, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, defaultList, 2)

	userGroups, total, err := GetGroupedErrorLogs(now-10*ErrorWorkbenchLookbackSeconds, now+10*ErrorWorkbenchLookbackSeconds, "", "", "", -1, 0, 100, 0, "", "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, userGroups, 2)
	for _, group := range userGroups {
		require.EqualValues(t, 1, group.ErrorCount)
		require.Equal(t, recentTimestamp, group.LastErrorAt)
	}

	errorGroups, total, _, err := GetErrorLogsGroupedByError(now-10*ErrorWorkbenchLookbackSeconds, now+10*ErrorWorkbenchLookbackSeconds, "", "", "", -1, 0, 100, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, errorGroups, 1)
	require.EqualValues(t, 2, errorGroups[0].ErrorCount)
	require.Equal(t, 2, errorGroups[0].UserCount)

	_, err = MarkErrorUserHandled(101, 501, "handler", "")
	require.Error(t, err)
	state, err := MarkErrorUserHandled(202, 501, "handler", "")
	require.NoError(t, err)
	require.EqualValues(t, 1, state.LastHandledErrorCount)
	require.Equal(t, recentTimestamp, state.LastHandledLatestErrorAt)

	handledUserIds, err := MarkErrorUsersHandled([]int{202, 404}, 502, "batch-handler", "")
	require.NoError(t, err)
	require.Equal(t, []int{202, 404}, handledUserIds)
	for _, userId := range handledUserIds {
		state, err := GetErrorUserHandlingState(userId)
		require.NoError(t, err)
		require.NotNil(t, state)
		require.EqualValues(t, 1, state.LastHandledErrorCount)
		require.Equal(t, recentTimestamp, state.LastHandledLatestErrorAt)
	}
	_, err = MarkErrorUserHandled(303, 501, "handler", "")
	require.Error(t, err)

	var retainedLogCount int64
	require.NoError(t, LOG_DB.Model(&Log{}).Count(&retainedLogCount).Error)
	require.EqualValues(t, len(logs), retainedLogCount)
}

func TestGetErrorLogsFiltersByErrorTypeAndStatusCode(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	now := common.GetTimestamp()
	logs := []*Log{
		{UserId: 1, Username: "upstream-502", CreatedAt: now - 100, Type: LogTypeError, Content: "upstream 502", Other: common.MapToJsonStr(map[string]interface{}{"error_type": "upstream_error", "status_code": 502})},
		{UserId: 2, Username: "openai-429", CreatedAt: now - 80, Type: LogTypeError, Content: "openai 429", Other: common.MapToJsonStr(map[string]interface{}{"error_type": "openai_error", "status_code": 429})},
		{UserId: 3, Username: "upstream-429", CreatedAt: now - 60, Type: LogTypeError, Content: "upstream 429", Other: common.MapToJsonStr(map[string]interface{}{"error_type": "upstream_error", "status_code": 429})},
		{UserId: 4, Username: "claude-500", CreatedAt: now - 40, Type: LogTypeError, Content: "claude 500", Other: common.MapToJsonStr(map[string]interface{}{"error_type": "claude_error", "status_code": 500})},
		{UserId: 5, Username: "consume", CreatedAt: now, Type: LogTypeConsume, Content: "consume should not be listed", Other: common.MapToJsonStr(map[string]interface{}{"error_type": "upstream_error", "status_code": 502})},
	}
	require.NoError(t, DB.Create(&logs).Error)

	byType, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "upstream_error", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, byType, 2)
	require.ElementsMatch(t, []string{"upstream-502", "upstream-429"}, []string{byType[0].Username, byType[1].Username})
	for _, log := range byType {
		require.Equal(t, LogTypeError, log.Type)
	}

	byStatusCode, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", 429, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, byStatusCode, 2)
	require.ElementsMatch(t, []string{"openai-429", "upstream-429"}, []string{byStatusCode[0].Username, byStatusCode[1].Username})

	combined, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "upstream_error", 429, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, combined, 1)
	require.Equal(t, "upstream-429", combined[0].Username)

	noMatch, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "openai_error", 502, nil)
	require.NoError(t, err)
	require.EqualValues(t, 0, total)
	require.Empty(t, noMatch)

	groupedByType, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", "upstream_error", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, groupedByType, 2)
	require.ElementsMatch(t, []int{1, 3}, []int{groupedByType[0].UserId, groupedByType[1].UserId})

	groupedByStatusCode, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", "", 429, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, groupedByStatusCode, 2)
	require.ElementsMatch(t, []int{2, 3}, []int{groupedByStatusCode[0].UserId, groupedByStatusCode[1].UserId})

	groupedCombined, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", "upstream_error", 429, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, groupedCombined, 1)
	require.Equal(t, 3, groupedCombined[0].UserId)
	require.EqualValues(t, 1, groupedCombined[0].ErrorCount)

	groupedNoMatch, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", "openai_error", 502, nil)
	require.NoError(t, err)
	require.EqualValues(t, 0, total)
	require.Empty(t, groupedNoMatch)
}

func TestGetGroupedErrorLogsGroupsByUserId(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	now := common.GetTimestamp()
	logs := []*Log{
		// Same user id with a changed username must remain one group.
		{UserId: 1, Username: "alpha", CreatedAt: now - 100, Type: LogTypeError, Content: "alpha old failure", ModelName: "gpt-4o"},
		{UserId: 1, Username: "zulu", CreatedAt: now - 10, Type: LogTypeError, Content: "alpha latest failure", ModelName: "gpt-4o"},
		{UserId: 2, Username: "beta", CreatedAt: now - 50, Type: LogTypeError, Content: "beta failure", ModelName: "gpt-4o-mini"},
		// System errors with empty username and user_id=0 form their own group.
		{UserId: 0, Username: "", CreatedAt: now - 30, Type: LogTypeError, Content: "system failure old", ModelName: "system"},
		{UserId: 0, Username: "", CreatedAt: now - 20, Type: LogTypeError, Content: "system failure new", ModelName: "system"},
		{UserId: 2, Username: "beta", CreatedAt: now, Type: LogTypeConsume, Content: "consume should not be grouped"},
	}
	require.NoError(t, DB.Create(&logs).Error)

	groups, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, groups, 3)
	require.Equal(t, 1, groups[0].UserId)
	require.Equal(t, "zulu", groups[0].Username)
	require.EqualValues(t, 2, groups[0].ErrorCount)
	require.EqualValues(t, now-10, groups[0].LastErrorAt)
	require.EqualValues(t, now-100, groups[0].FirstErrorAt)
	require.Equal(t, 0, groups[1].UserId)
	require.Equal(t, "", groups[1].Username)
	require.EqualValues(t, 2, groups[1].ErrorCount)
	require.EqualValues(t, now-20, groups[1].LastErrorAt)
	require.EqualValues(t, now-30, groups[1].FirstErrorAt)
	require.Equal(t, 2, groups[2].UserId)
	require.Equal(t, "beta", groups[2].Username)
	require.EqualValues(t, 1, groups[2].ErrorCount)
	require.EqualValues(t, now-50, groups[2].LastErrorAt)
	require.EqualValues(t, now-50, groups[2].FirstErrorAt)

	byUsername, total, err := GetGroupedErrorLogs(0, 0, "", "alpha", "", -1, 0, 100, 0, "", "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, byUsername, 1)
	require.Equal(t, 1, byUsername[0].UserId)
	require.Equal(t, "alpha", byUsername[0].Username)
	require.EqualValues(t, 1, byUsername[0].ErrorCount)

	byKeyword, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "beta failure", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, byKeyword, 1)
	require.Equal(t, 2, byKeyword[0].UserId)

	fromTimestamp, total, err := GetGroupedErrorLogs(now-25, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Equal(t, 1, fromTimestamp[0].UserId)
	require.Equal(t, 0, fromTimestamp[1].UserId)

	toTimestamp, total, err := GetGroupedErrorLogs(0, now-15, "", "", "", -1, 0, 100, 0, "", "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Equal(t, 0, toTimestamp[0].UserId)
	require.Equal(t, 2, toTimestamp[1].UserId)
	require.Equal(t, 1, toTimestamp[2].UserId)
	require.Equal(t, "alpha", toTimestamp[2].Username)
	require.EqualValues(t, 1, toTimestamp[2].ErrorCount)

	// user_id=0 must filter system errors instead of meaning "no filter".
	systemOnly, total, err := GetGroupedErrorLogs(0, 0, "", "", "", 0, 0, 100, 0, "", "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, systemOnly, 1)
	require.Equal(t, 0, systemOnly[0].UserId)
	require.EqualValues(t, 2, systemOnly[0].ErrorCount)

	byUser, total, err := GetGroupedErrorLogs(0, 0, "", "", "", 2, 0, 100, 0, "", "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, byUser, 1)
	require.Equal(t, 2, byUser[0].UserId)

	paged, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 1, 0, "", "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, paged, 1)
	require.Equal(t, 1, paged[0].UserId)
}

func TestGetErrorLogsGroupedByErrorAggregatesSignatures(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	now := common.GetTimestamp()
	rateOther := common.MapToJsonStr(map[string]interface{}{
		"error_type":   "upstream_error",
		"error_code":   "rate_limit_exceeded",
		"status_code":  429,
		"request_path": "/v1/chat/completions",
		"admin_info":   map[string]interface{}{"channel_affinity": map[string]interface{}{"cache_key": "affinity-secret"}},
		"channel_id":   9,
		"channel_name": "sensitive-channel",
	})
	rateOtherResponsesPath := common.MapToJsonStr(map[string]interface{}{
		"error_type":   "upstream_error",
		"error_code":   "rate_limit_exceeded",
		"status_code":  429,
		"request_path": "/v1/responses",
	})
	openAIErrorOther := common.MapToJsonStr(map[string]interface{}{
		"error_type":   "openai_error",
		"error_code":   "invalid_request",
		"status_code":  400,
		"request_path": "/v1/chat/completions",
	})
	timeoutOther := common.MapToJsonStr(map[string]interface{}{
		"error_type":   "upstream_error",
		"error_code":   "timeout",
		"status_code":  504,
		"request_path": "/v1/messages",
	})
	logs := []*Log{
		{UserId: 4, Username: "e2e_user_a", CreatedAt: now - 300, Type: LogTypeError, Content: "old rate limit", ModelName: "gpt-4o", Other: rateOther},
		{UserId: 5, Username: "e2e_user_b", CreatedAt: now - 200, Type: LogTypeError, Content: "user b rate limit", ModelName: "gpt-4o-mini", Other: rateOtherResponsesPath},
		{UserId: 4, Username: "e2e_user_a", CreatedAt: now - 100, Type: LogTypeError, Content: "new rate limit", ModelName: "gpt-4o", Other: rateOther},
		{UserId: 0, Username: "", CreatedAt: now - 50, Type: LogTypeError, Content: "system rate limit", ModelName: "gpt-4o", Other: rateOther},
		{UserId: 6, Username: "openai_user", CreatedAt: now - 20, Type: LogTypeError, Content: "openai invalid request", ModelName: "gpt-4o-mini", Other: openAIErrorOther},
		{UserId: 7, Username: "timeout_user", CreatedAt: now - 10, Type: LogTypeError, Content: strings.Repeat("错", 350), ModelName: "claude-sonnet", Other: timeoutOther},
		{UserId: 4, Username: "e2e_user_a", CreatedAt: now, Type: LogTypeConsume, Content: "consume log should not be grouped", Other: rateOther},
	}
	require.NoError(t, DB.Create(&logs).Error)

	handlingTime := now - 150
	states := []*ErrorUserHandlingState{
		{UserId: 4, LastHandledAt: handlingTime, LastHandlerId: 401, LastHandlerName: "handler-a", CreatedAt: handlingTime, UpdatedAt: handlingTime},
		{UserId: 5, LastHandledAt: handlingTime, LastHandlerId: 402, LastHandlerName: "handler-b", CreatedAt: handlingTime, UpdatedAt: handlingTime},
	}
	require.NoError(t, DB.Create(&states).Error)

	groups, total, truncated, err := GetErrorLogsGroupedByError(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.False(t, truncated)
	require.Len(t, groups, 3)

	// Groups are ordered by last_error_at DESC.
	require.Equal(t, "upstream_error\x1ftimeout\x1f504", groups[0].Signature)
	require.Equal(t, "openai_error\x1finvalid_request\x1f400", groups[1].Signature)
	rateGroup := findErrorLogErrorGroup(groups, "upstream_error\x1frate_limit_exceeded\x1f429")
	require.NotNil(t, rateGroup)

	require.Equal(t, "upstream_error", rateGroup.ErrorType)
	require.Equal(t, "rate_limit_exceeded", rateGroup.ErrorCode)
	require.Equal(t, 429, rateGroup.StatusCode)
	require.EqualValues(t, 4, rateGroup.ErrorCount)
	require.Equal(t, 3, rateGroup.UserCount)
	require.EqualValues(t, now-300, rateGroup.FirstErrorAt)
	require.EqualValues(t, now-50, rateGroup.LastErrorAt)
	require.Equal(t, []string{"gpt-4o", "gpt-4o-mini"}, rateGroup.Models)
	require.Equal(t, []string{"/v1/chat/completions", "/v1/responses"}, rateGroup.RequestPaths)
	require.Equal(t, "system rate limit", rateGroup.SampleContent)
	require.False(t, rateGroup.UsersTruncated)
	require.Len(t, rateGroup.Users, 3)

	// Users are ordered by last_error_at DESC, including user_id=0 system errors.
	require.Equal(t, 0, rateGroup.Users[0].UserId)
	require.Equal(t, "", rateGroup.Users[0].Username)
	require.EqualValues(t, 1, rateGroup.Users[0].ErrorCount)
	require.Equal(t, ErrorHandlingStatusPending, rateGroup.Users[0].Status)
	require.EqualValues(t, 0, rateGroup.Users[0].LastHandledAt)
	require.Equal(t, "", rateGroup.Users[0].LastHandlerName)

	require.Equal(t, 4, rateGroup.Users[1].UserId)
	require.Equal(t, "e2e_user_a", rateGroup.Users[1].Username)
	require.EqualValues(t, 2, rateGroup.Users[1].ErrorCount)
	require.EqualValues(t, now-300, rateGroup.Users[1].FirstErrorAt)
	require.EqualValues(t, now-100, rateGroup.Users[1].LastErrorAt)
	require.Equal(t, errorHandlingStatusReopened, rateGroup.Users[1].Status)
	require.EqualValues(t, handlingTime, rateGroup.Users[1].LastHandledAt)
	require.Equal(t, "handler-a", rateGroup.Users[1].LastHandlerName)

	require.Equal(t, 5, rateGroup.Users[2].UserId)
	require.EqualValues(t, 1, rateGroup.Users[2].ErrorCount)
	require.Equal(t, ErrorHandlingStatusCompleted, rateGroup.Users[2].Status)
	require.Equal(t, "handler-b", rateGroup.Users[2].LastHandlerName)

	// Sample content is truncated to 300 runes.
	timeoutGroup := groups[0]
	require.Equal(t, "upstream_error", timeoutGroup.ErrorType)
	require.EqualValues(t, 300, len([]rune(timeoutGroup.SampleContent)))

	// Existing filters also apply before in-memory grouping.
	upstreamOnly, total, _, err := GetErrorLogsGroupedByError(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "upstream_error", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Nil(t, findErrorLogErrorGroup(upstreamOnly, "openai_error\x1finvalid_request\x1f400"))

	statusCodeOnly, total, _, err := GetErrorLogsGroupedByError(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", 429, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, statusCodeOnly, 1)
	require.EqualValues(t, 4, statusCodeOnly[0].ErrorCount)

	keywordOnly, total, _, err := GetErrorLogsGroupedByError(0, 0, "", "", "", -1, 0, 100, 0, "", "", "new rate", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, keywordOnly, 1)
	require.EqualValues(t, 1, keywordOnly[0].ErrorCount)
	require.EqualValues(t, now-100, keywordOnly[0].LastErrorAt)

	// Pagination slices groups in memory and keeps total as the group count.
	firstPage, total, _, err := GetErrorLogsGroupedByError(0, 0, "", "", "", -1, 0, 2, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, firstPage, 2)
	require.Equal(t, "upstream_error\x1ftimeout\x1f504", firstPage[0].Signature)
	require.Equal(t, "openai_error\x1finvalid_request\x1f400", firstPage[1].Signature)

	secondPage, total, _, err := GetErrorLogsGroupedByError(0, 0, "", "", "", -1, 2, 2, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, secondPage, 1)
	require.Equal(t, "upstream_error\x1frate_limit_exceeded\x1f429", secondPage[0].Signature)
}

func findErrorLogErrorGroup(groups []*ErrorLogErrorGroup, signature string) *ErrorLogErrorGroup {
	for _, group := range groups {
		if group.Signature == signature {
			return group
		}
	}
	return nil
}

func TestGetGroupedErrorLogsFiltersByHandlingStatus(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	now := common.GetTimestamp()
	logs := []*Log{
		{UserId: 31, Username: "status-user", CreatedAt: now - 100, Type: LogTypeError, Content: "old error", Other: common.MapToJsonStr(map[string]interface{}{"error_type": "upstream_error", "status_code": 502})},
		{UserId: 32, Username: "openai-user", CreatedAt: now - 50, Type: LogTypeError, Content: "openai error", Other: common.MapToJsonStr(map[string]interface{}{"error_type": "openai_error", "status_code": 429})},
		{UserId: 33, Username: "other-user", CreatedAt: now - 30, Type: LogTypeError, Content: "other error", Other: common.MapToJsonStr(map[string]interface{}{"error_type": "upstream_error", "status_code": 502})},
		{UserId: 0, Username: "", CreatedAt: now - 20, Type: LogTypeError, Content: "system error", Other: common.MapToJsonStr(map[string]interface{}{"error_type": "upstream_error", "status_code": 502})},
	}
	require.NoError(t, DB.Create(&logs).Error)

	// No handling state yet: every group, including user_id=0, is pending.
	pending, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", ErrorHandlingStatusPending, "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 4, total)
	require.Len(t, pending, 4)
	require.NotNil(t, findErrorLogGroup(pending, 0))
	require.NotNil(t, findErrorLogGroup(pending, 31))
	require.NotNil(t, findErrorLogGroup(pending, 32))
	require.NotNil(t, findErrorLogGroup(pending, 33))
	for _, group := range pending {
		require.Equal(t, ErrorHandlingStatusPending, group.Status)
	}

	completed, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", ErrorHandlingStatusCompleted, "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 0, total)
	require.Empty(t, completed)

	reopened, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "reopened", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 0, total)
	require.Empty(t, reopened)

	state, err := MarkErrorUserHandled(31, 401, "handler-a", "")
	require.NoError(t, err)

	completed, total, err = GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", ErrorHandlingStatusCompleted, "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, completed, 1)
	require.Equal(t, 31, completed[0].UserId)
	require.Equal(t, ErrorHandlingStatusCompleted, completed[0].Status)
	require.Equal(t, "handler-a", completed[0].LastHandlerName)
	require.EqualValues(t, state.LastHandledAt, completed[0].LastHandledAt)

	pending, total, err = GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", ErrorHandlingStatusPending, "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Nil(t, findErrorLogGroup(pending, 31))
	require.NotNil(t, findErrorLogGroup(pending, 0))

	// A newer error after the handling time reopens the group. Wait for the clock
	// to pass the handled timestamp first so the error is not in the future; the
	// workbench window never includes future records.
	deadline := time.Now().Add(3 * time.Second)
	for common.GetTimestamp() <= state.LastHandledAt && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	newErrorAt := common.GetTimestamp()
	require.Greater(t, newErrorAt, state.LastHandledAt)
	require.NoError(t, DB.Create(&Log{
		UserId:    31,
		Username:  "status-user",
		CreatedAt: newErrorAt,
		Type:      LogTypeError,
		Content:   "error after handling",
		Other:     common.MapToJsonStr(map[string]interface{}{"error_type": "upstream_error", "status_code": 502}),
	}).Error)

	reopened, total, err = GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "reopened", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, reopened, 1)
	require.Equal(t, 31, reopened[0].UserId)
	require.EqualValues(t, newErrorAt, reopened[0].LastErrorAt)
	require.EqualValues(t, state.LastHandledAt, reopened[0].LastHandledAt)

	completed, total, err = GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", ErrorHandlingStatusCompleted, "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 0, total)
	require.Empty(t, completed)

	// Handle the reopened errors; the new error is no longer in the future.
	state, err = MarkErrorUserHandled(31, 402, "handler-b", "second note")
	require.NoError(t, err)

	completed, total, err = GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", ErrorHandlingStatusCompleted, "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, completed, 1)
	require.Equal(t, 31, completed[0].UserId)
	require.Equal(t, ErrorHandlingStatusCompleted, completed[0].Status)
	require.Equal(t, 402, completed[0].LastHandlerId)
	require.EqualValues(t, 2, completed[0].HandledErrorCount)

	reopened, total, err = GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "reopened", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 0, total)
	require.Empty(t, reopened)

	// Status filters combine with error_type and status_code filters.
	completedUpstream, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", ErrorHandlingStatusCompleted, "upstream_error", 502, nil)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, completedUpstream, 1)
	require.Equal(t, 31, completedUpstream[0].UserId)

	completedOpenAI, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", ErrorHandlingStatusCompleted, "openai_error", 429, nil)
	require.NoError(t, err)
	require.EqualValues(t, 0, total)
	require.Empty(t, completedOpenAI)

	// Pagination applies after the status filter: pending upstream errors are
	// user 0 (newest) and user 33, so the second page item is user 33.
	pendingUpstream, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", ErrorHandlingStatusPending, "upstream_error", 502, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, pendingUpstream, 2)
	require.Equal(t, 0, pendingUpstream[0].UserId)
	require.Equal(t, 33, pendingUpstream[1].UserId)

	pagedPending, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 1, 1, 0, "", "", "", ErrorHandlingStatusPending, "upstream_error", 502, nil)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, pagedPending, 1)
	require.Equal(t, 33, pagedPending[0].UserId)
	require.EqualValues(t, now-30, pagedPending[0].LastErrorAt)
}
