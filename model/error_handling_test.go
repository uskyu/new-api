package model

import (
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupErrorHandlingTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := setupAgentTestDB(t, TestDBDialectSQLite)
	require.NoError(t, db.AutoMigrate(&ErrorUserHandlingState{}, &ErrorUserHandlingHistory{}))
	return db
}

func findErrorLogGroup(groups []*ErrorLogGroup, userId int) *ErrorLogGroup {
	for _, group := range groups {
		if group.UserId == userId {
			return group
		}
	}
	return nil
}

func TestMarkErrorUserHandledAppendsHistory(t *testing.T) {
	setupErrorHandlingTestDB(t)

	now := common.GetTimestamp()
	logs := []*Log{
		{UserId: 11, Username: "handled-user", CreatedAt: now - 100, Type: LogTypeError, Content: "old error"},
		{UserId: 11, Username: "handled-user", CreatedAt: now - 10, Type: LogTypeError, Content: "new error"},
		{UserId: 12, Username: "other-user", CreatedAt: now, Type: LogTypeError, Content: "other error"},
	}
	require.NoError(t, DB.Create(&logs).Error)

	state, err := MarkErrorUserHandled(11, 101, "handler-a", "first note")
	require.NoError(t, err)
	require.Equal(t, 11, state.UserId)
	require.Equal(t, 101, state.LastHandlerId)
	require.Equal(t, "handler-a", state.LastHandlerName)
	require.EqualValues(t, 2, state.LastHandledErrorCount)
	require.EqualValues(t, now-10, state.LastHandledLatestErrorAt)
	require.NotZero(t, state.LastHandledAt)
	require.NotZero(t, state.CreatedAt)
	require.NotZero(t, state.UpdatedAt)

	history, total, err := GetErrorUserHandlingHistory(11, 0, 50)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, history, 1)
	require.Equal(t, 101, history[0].HandlerId)
	require.Equal(t, "handler-a", history[0].HandlerName)
	require.Equal(t, "first note", history[0].Note)
	require.EqualValues(t, 2, history[0].ErrorCount)
	require.EqualValues(t, now-10, history[0].LatestErrorAt)

	_, err = MarkErrorUserHandled(99, 101, "handler-a", "")
	require.Error(t, err)

	_, err = MarkErrorUserHandled(0, 101, "handler-a", "")
	require.Error(t, err)

	// Repeating the handling keeps old history and appends a new row.
	state, err = MarkErrorUserHandled(11, 202, "handler-b", "second note")
	require.NoError(t, err)
	require.Equal(t, 202, state.LastHandlerId)
	require.Equal(t, "handler-b", state.LastHandlerName)
	require.EqualValues(t, 2, state.LastHandledErrorCount)

	history, total, err = GetErrorUserHandlingHistory(11, 0, 50)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, history, 2)
	require.Equal(t, 202, history[0].HandlerId)
	require.Equal(t, "handler-b", history[0].HandlerName)
	require.Equal(t, "second note", history[0].Note)
	require.Equal(t, 101, history[1].HandlerId)
	require.Equal(t, "handler-a", history[1].HandlerName)
	require.Equal(t, "first note", history[1].Note)

	unhandledState, err := GetErrorUserHandlingState(13)
	require.NoError(t, err)
	require.Nil(t, unhandledState)
}

func TestGroupedErrorLogsHandlingStatusTransitions(t *testing.T) {
	setupErrorHandlingTestDB(t)

	now := common.GetTimestamp()
	logs := []*Log{
		{UserId: 21, Username: "status-user", CreatedAt: now - 10, Type: LogTypeError, Content: "first error"},
		{UserId: 0, Username: "", CreatedAt: now - 20, Type: LogTypeError, Content: "system error"},
	}
	require.NoError(t, DB.Create(&logs).Error)

	state, err := MarkErrorUserHandled(21, 301, "handler-a", "")
	require.NoError(t, err)

	groups, _, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", "", 0, nil)
	require.NoError(t, err)
	userGroup := findErrorLogGroup(groups, 21)
	require.NotNil(t, userGroup)
	require.Equal(t, ErrorHandlingStatusCompleted, userGroup.Status)
	require.Equal(t, 301, userGroup.LastHandlerId)
	require.Equal(t, "handler-a", userGroup.LastHandlerName)
	require.EqualValues(t, 1, userGroup.HandledErrorCount)
	require.EqualValues(t, state.LastHandledAt, userGroup.LastHandledAt)
	systemGroup := findErrorLogGroup(groups, 0)
	require.NotNil(t, systemGroup)
	require.Equal(t, ErrorHandlingStatusPending, systemGroup.Status)
	require.Zero(t, systemGroup.LastHandlerId)

	// A new error after handling makes the group pending again. Wait for the
	// clock to pass the handled timestamp first so the error is not in the future;
	// the workbench window never includes future records.
	deadline := time.Now().Add(3 * time.Second)
	for common.GetTimestamp() <= state.LastHandledAt && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	newErrorAt := common.GetTimestamp()
	require.Greater(t, newErrorAt, state.LastHandledAt)
	require.NoError(t, DB.Create(&Log{
		UserId:    21,
		Username:  "status-user",
		CreatedAt: newErrorAt,
		Type:      LogTypeError,
		Content:   "error after handling",
	}).Error)

	groups, _, err = GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", "", 0, nil)
	require.NoError(t, err)
	userGroup = findErrorLogGroup(groups, 21)
	require.NotNil(t, userGroup)
	require.Equal(t, ErrorHandlingStatusPending, userGroup.Status)
	require.Equal(t, "handler-a", userGroup.LastHandlerName)
	require.EqualValues(t, state.LastHandledAt, userGroup.LastHandledAt)

	// Re-handling now makes it completed because the new error is no longer
	// newer than the handling timestamp.
	state, err = MarkErrorUserHandled(21, 302, "handler-b", "second note")
	require.NoError(t, err)

	groups, _, err = GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", "", 0, nil)
	require.NoError(t, err)
	userGroup = findErrorLogGroup(groups, 21)
	require.NotNil(t, userGroup)
	require.Equal(t, ErrorHandlingStatusCompleted, userGroup.Status)
	require.Equal(t, 302, userGroup.LastHandlerId)
	require.Equal(t, "handler-b", userGroup.LastHandlerName)
	require.EqualValues(t, 2, userGroup.HandledErrorCount)
	require.EqualValues(t, newErrorAt, userGroup.LastErrorAt)

	history, total, err := GetErrorUserHandlingHistory(21, 0, 50)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, history, 2)
	require.Equal(t, 302, history[0].HandlerId)
	require.Equal(t, 301, history[1].HandlerId)
}

func TestMarkErrorUsersHandledBatchSuccess(t *testing.T) {
	setupErrorHandlingTestDB(t)

	now := common.GetTimestamp()
	logs := []*Log{
		{UserId: 31, Username: "batch-user-a", CreatedAt: now - 20, Type: LogTypeError, Content: "batch a old"},
		{UserId: 31, Username: "batch-user-a", CreatedAt: now - 5, Type: LogTypeError, Content: "batch a new"},
		{UserId: 32, Username: "batch-user-b", CreatedAt: now - 7, Type: LogTypeError, Content: "batch b error"},
	}
	require.NoError(t, DB.Create(&logs).Error)

	handledUserIds, err := MarkErrorUsersHandled([]int{31, 32}, 401, "batch-handler", "batch note")
	require.NoError(t, err)
	require.Equal(t, []int{31, 32}, handledUserIds)

	expectedErrorCounts := map[int]int64{31: 2, 32: 1}
	expectedLatestErrorAt := map[int]int64{31: now - 5, 32: now - 7}
	handledAtByUser := make(map[int]int64, 2)
	for _, userId := range handledUserIds {
		state, err := GetErrorUserHandlingState(userId)
		require.NoError(t, err)
		require.NotNil(t, state)
		require.Equal(t, 401, state.LastHandlerId)
		require.Equal(t, "batch-handler", state.LastHandlerName)
		require.EqualValues(t, expectedErrorCounts[userId], state.LastHandledErrorCount)
		require.EqualValues(t, expectedLatestErrorAt[userId], state.LastHandledLatestErrorAt)
		require.NotZero(t, state.LastHandledAt)
		require.NotZero(t, state.CreatedAt)
		require.NotZero(t, state.UpdatedAt)

		history, total, err := GetErrorUserHandlingHistory(userId, 0, 50)
		require.NoError(t, err)
		require.EqualValues(t, 1, total)
		require.Len(t, history, 1)
		require.Equal(t, 401, history[0].HandlerId)
		require.Equal(t, "batch-handler", history[0].HandlerName)
		require.Equal(t, "batch note", history[0].Note)
		require.EqualValues(t, expectedErrorCounts[userId], history[0].ErrorCount)
		require.EqualValues(t, expectedLatestErrorAt[userId], history[0].LatestErrorAt)
		require.EqualValues(t, state.LastHandledAt, history[0].HandledAt)
		handledAtByUser[userId] = history[0].HandledAt
	}
	require.EqualValues(t, handledAtByUser[31], handledAtByUser[32])
}

func TestMarkErrorUsersHandledFailsWithoutWritesWhenAnyUserHasNoErrors(t *testing.T) {
	setupErrorHandlingTestDB(t)

	now := common.GetTimestamp()
	require.NoError(t, DB.Create(&Log{
		UserId:    33,
		Username:  "batch-user-c",
		CreatedAt: now,
		Type:      LogTypeError,
		Content:   "batch c error",
	}).Error)

	_, err := MarkErrorUsersHandled([]int{33, 34}, 402, "batch-handler", "should not persist")
	require.Error(t, err)

	state, err := GetErrorUserHandlingState(33)
	require.NoError(t, err)
	require.Nil(t, state)
	_, total, err := GetErrorUserHandlingHistory(33, 0, 50)
	require.NoError(t, err)
	require.Zero(t, total)

	var stateCount int64
	require.NoError(t, DB.Model(&ErrorUserHandlingState{}).Count(&stateCount).Error)
	require.Zero(t, stateCount)
	var historyCount int64
	require.NoError(t, DB.Model(&ErrorUserHandlingHistory{}).Count(&historyCount).Error)
	require.Zero(t, historyCount)
}

func TestMarkErrorUsersHandledDeduplicatesUserIds(t *testing.T) {
	setupErrorHandlingTestDB(t)

	now := common.GetTimestamp()
	require.NoError(t, DB.Create(&Log{
		UserId:    41,
		Username:  "batch-user-d",
		CreatedAt: now,
		Type:      LogTypeError,
		Content:   "batch d error",
	}).Error)

	handledUserIds, err := MarkErrorUsersHandled([]int{41, 41, 41}, 403, "batch-handler", "dedupe note")
	require.NoError(t, err)
	require.Equal(t, []int{41}, handledUserIds)

	state, err := GetErrorUserHandlingState(41)
	require.NoError(t, err)
	require.NotNil(t, state)
	require.Equal(t, 403, state.LastHandlerId)

	history, total, err := GetErrorUserHandlingHistory(41, 0, 50)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, history, 1)
	require.Equal(t, "dedupe note", history[0].Note)

	var stateCount int64
	require.NoError(t, DB.Model(&ErrorUserHandlingState{}).Where("user_id = ?", 41).Count(&stateCount).Error)
	require.EqualValues(t, 1, stateCount)
	var historyCount int64
	require.NoError(t, DB.Model(&ErrorUserHandlingHistory{}).Where("user_id = ?", 41).Count(&historyCount).Error)
	require.EqualValues(t, 1, historyCount)
}

func TestMarkErrorUsersHandledRejectsInvalidUserIds(t *testing.T) {
	setupErrorHandlingTestDB(t)

	now := common.GetTimestamp()
	require.NoError(t, DB.Create(&Log{
		UserId:    51,
		Username:  "batch-user-e",
		CreatedAt: now,
		Type:      LogTypeError,
		Content:   "batch e error",
	}).Error)

	_, err := MarkErrorUsersHandled([]int{51, 0}, 404, "batch-handler", "")
	require.Error(t, err)

	_, err = MarkErrorUsersHandled([]int{-1}, 404, "batch-handler", "")
	require.Error(t, err)

	_, err = MarkErrorUsersHandled(nil, 404, "batch-handler", "")
	require.Error(t, err)

	state, err := GetErrorUserHandlingState(51)
	require.NoError(t, err)
	require.Nil(t, state)
	var historyCount int64
	require.NoError(t, DB.Model(&ErrorUserHandlingHistory{}).Count(&historyCount).Error)
	require.Zero(t, historyCount)
}
