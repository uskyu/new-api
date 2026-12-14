package model

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestGetUserLogsExcludesLoginLogs(t *testing.T) {
	const userID = 424242
	now := time.Now().Unix()
	rows := []*Log{
		{UserId: userID, Type: LogTypeLogin, Content: "Logged in successfully via password", CreatedAt: now + 3},
		{UserId: userID, Type: LogTypeTopup, Content: "topup", CreatedAt: now + 2},
		{UserId: userID, Type: LogTypeConsume, Content: "consume", CreatedAt: now + 1},
		{UserId: userID + 1, Type: LogTypeConsume, Content: "other user", CreatedAt: now},
	}
	require.NoError(t, LOG_DB.Create(&rows).Error)
	t.Cleanup(func() {
		LOG_DB.Where("user_id IN ?", []int{userID, userID + 1}).Delete(&Log{})
	})

	logs, total, err := GetUserLogs(userID, LogTypeUnknown, 0, 0, "", "", 0, 20, "", "", "")
	require.NoError(t, err)
	require.Equal(t, int64(2), total)
	require.Len(t, logs, 2)
	for _, log := range logs {
		require.NotEqual(t, LogTypeLogin, log.Type)
	}

	logs, total, err = GetUserLogs(userID, LogTypeLogin, 0, 0, "", "", 0, 20, "", "", "")
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, logs)
}
