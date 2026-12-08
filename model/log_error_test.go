package model

import (
	"strings"
	"testing"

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

	all, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 4, total)
	require.Len(t, all, 4)
	for _, log := range all {
		require.Equal(t, LogTypeError, log.Type)
	}

	// Keyword matching treats % and _ literally.
	masked, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "100%")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, masked, 1)
	require.Equal(t, "alpha", masked[0].Username)
	require.True(t, strings.Contains(masked[0].Content, "100%"))

	underscore, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "user_")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, underscore, 1)
	require.Equal(t, "user_name", underscore[0].Username)

	requestMatch, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "req-a")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "req-alpha", requestMatch[0].RequestId)

	modelMatch, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "gpt-4o-mini")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "beta", modelMatch[0].Username)

	// Explicit field filters and time range.
	byUsername, total, err := GetErrorLogs(0, 0, "", "alpha", "", -1, 0, 100, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "alpha", byUsername[0].Username)

	byModel, total, err := GetErrorLogs(0, 0, "gpt-4o", "", "", -1, 0, 100, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "alpha", byModel[0].Username)

	byRequest, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "req-beta", "")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, "beta", byRequest[0].Username)

	byUser, total, err := GetErrorLogs(0, 0, "", "", "", 1, 0, 100, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Equal(t, 1, byUser[0].UserId)

	fromLogs, total, err := GetErrorLogs(now-60, 0, "", "", "", -1, 0, 100, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, fromLogs, 3)

	toLogs, total, err := GetErrorLogs(0, now-50, "", "", "", -1, 0, 100, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, toLogs, 2)

	byChannel, total, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, channel.Id, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	for _, log := range byChannel {
		require.Equal(t, channel.Name, log.ChannelName)
	}

	paged, total, err := GetErrorLogs(0, 0, "", "", "", -1, 1, 2, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 4, total)
	require.Len(t, paged, 2)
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

	groups, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "")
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

	byUsername, total, err := GetGroupedErrorLogs(0, 0, "", "alpha", "", -1, 0, 100, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, byUsername, 1)
	require.Equal(t, 1, byUsername[0].UserId)
	require.Equal(t, "alpha", byUsername[0].Username)
	require.EqualValues(t, 1, byUsername[0].ErrorCount)

	byKeyword, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "beta failure")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, byKeyword, 1)
	require.Equal(t, 2, byKeyword[0].UserId)

	fromTimestamp, total, err := GetGroupedErrorLogs(now-25, 0, "", "", "", -1, 0, 100, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Equal(t, 1, fromTimestamp[0].UserId)
	require.Equal(t, 0, fromTimestamp[1].UserId)

	toTimestamp, total, err := GetGroupedErrorLogs(0, now-15, "", "", "", -1, 0, 100, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Equal(t, 0, toTimestamp[0].UserId)
	require.Equal(t, 2, toTimestamp[1].UserId)
	require.Equal(t, 1, toTimestamp[2].UserId)
	require.Equal(t, "alpha", toTimestamp[2].Username)
	require.EqualValues(t, 1, toTimestamp[2].ErrorCount)

	// user_id=0 must filter system errors instead of meaning "no filter".
	systemOnly, total, err := GetGroupedErrorLogs(0, 0, "", "", "", 0, 0, 100, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, systemOnly, 1)
	require.Equal(t, 0, systemOnly[0].UserId)
	require.EqualValues(t, 2, systemOnly[0].ErrorCount)

	byUser, total, err := GetGroupedErrorLogs(0, 0, "", "", "", 2, 0, 100, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, byUser, 1)
	require.Equal(t, 2, byUser[0].UserId)

	paged, total, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 1, 0, "", "", "")
	require.NoError(t, err)
	require.EqualValues(t, 3, total)
	require.Len(t, paged, 1)
	require.Equal(t, 1, paged[0].UserId)
}
