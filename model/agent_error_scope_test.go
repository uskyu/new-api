package model

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
)

func TestResolveAgentErrorScopeUsesTwoFixedLevels(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	agent := createAgentTestUser(t, "scope-agent", "SCOPE_AGENT")
	childAgent := createAgentTestUser(t, "scope-child-agent", "SCOPE_CHILD")
	disabledProfileAgent := createAgentTestUser(t, "scope-disabled-profile", "SCOPE_DISABLED_PROFILE")
	disabledRelationAgent := createAgentTestUser(t, "scope-disabled-relation", "SCOPE_DISABLED_RELATION")
	siblingAgent := createAgentTestUser(t, "scope-sibling-agent", "SCOPE_SIBLING")
	directUser := createAgentTestUser(t, "scope-direct-user", "SCOPE_DIRECT")
	childDirectUser := createAgentTestUser(t, "scope-child-direct-user", "SCOPE_CHILD_DIRECT")
	disabledProfileUser := createAgentTestUser(t, "scope-disabled-profile-user", "SCOPE_DISABLED_PROFILE_USER")
	disabledRelationUser := createAgentTestUser(t, "scope-disabled-relation-user", "SCOPE_DISABLED_RELATION_USER")
	siblingUser := createAgentTestUser(t, "scope-sibling-user", "SCOPE_SIBLING_USER")

	require.NoError(t, DB.Create(&AgentProfile{UserId: agent.Id, Status: AgentStatusEnabled}).Error)
	require.NoError(t, DB.Create(&AgentProfile{UserId: childAgent.Id, Status: AgentStatusEnabled}).Error)
	disabledProfile := &AgentProfile{UserId: disabledProfileAgent.Id, Status: AgentStatusEnabled}
	require.NoError(t, DB.Create(disabledProfile).Error)
	require.NoError(t, DB.Model(disabledProfile).Update("status", AgentStatusDisabled).Error)
	disabledRelationProfile := &AgentProfile{UserId: disabledRelationAgent.Id, Status: AgentStatusEnabled}
	require.NoError(t, DB.Create(disabledRelationProfile).Error)
	require.NoError(t, DB.Create(&AgentProfile{UserId: siblingAgent.Id, Status: AgentStatusEnabled}).Error)

	require.NoError(t, DB.Create(&AgentRelationship{ParentAgentUserId: agent.Id, ChildAgentUserId: childAgent.Id, Status: AgentStatusEnabled}).Error)
	require.NoError(t, DB.Create(&AgentRelationship{ParentAgentUserId: agent.Id, ChildAgentUserId: disabledProfileAgent.Id, Status: AgentStatusEnabled}).Error)
	disabledRelationship := &AgentRelationship{ParentAgentUserId: agent.Id, ChildAgentUserId: disabledRelationAgent.Id, Status: AgentStatusEnabled}
	require.NoError(t, DB.Create(disabledRelationship).Error)
	require.NoError(t, DB.Model(disabledRelationship).Update("status", AgentStatusDisabled).Error)

	for user, inviterId := range map[*User]int{
		directUser:           agent.Id,
		childDirectUser:      childAgent.Id,
		disabledProfileUser:  disabledProfileAgent.Id,
		disabledRelationUser: disabledRelationAgent.Id,
		siblingUser:          siblingAgent.Id,
	} {
		require.NoError(t, DB.Model(user).Update("inviter_id", inviterId).Error)
	}

	scope, err := ResolveAgentErrorScope(agent.Id)
	require.NoError(t, err)
	expected := []int{directUser.Id, childDirectUser.Id}
	slices.Sort(expected)
	require.Equal(t, expected, scope.UserIds)
	require.Equal(t, agent.Id, scope.AgentUserId)
	require.True(t, scope.ContainsUserId(directUser.Id))
	require.True(t, scope.ContainsUserId(childDirectUser.Id))
	require.False(t, scope.ContainsUserId(0))
	require.False(t, scope.ContainsUserId(agent.Id))
	require.False(t, scope.ContainsUserId(siblingUser.Id))
	require.False(t, scope.ContainsUserId(disabledProfileUser.Id))
	require.False(t, scope.ContainsUserId(disabledRelationUser.Id))

	// A second-level agent with no child agents only sees its own direct users.
	secondLevelScope, err := ResolveAgentErrorScope(childAgent.Id)
	require.NoError(t, err)
	require.Equal(t, []int{childDirectUser.Id}, secondLevelScope.UserIds)
	require.False(t, secondLevelScope.ContainsUserId(directUser.Id))
	require.False(t, secondLevelScope.ContainsUserId(siblingUser.Id))

	scopedUser, err := GetAgentErrorScopedUser(scope, childDirectUser.Id)
	require.NoError(t, err)
	require.Equal(t, childDirectUser.Id, scopedUser.Id)
	require.Equal(t, childDirectUser.Username, scopedUser.Username)
	require.Equal(t, childAgent.Id, scopedUser.InviterId)
	require.Equal(t, childAgent.Username, scopedUser.InviterUsername)

	_, err = GetAgentErrorScopedUser(scope, siblingUser.Id)
	require.ErrorIs(t, err, ErrAgentUserOutOfScope)
	_, err = GetAgentErrorScopedUser(scope, 0)
	require.ErrorIs(t, err, ErrAgentUserOutOfScope)

	_, err = ResolveAgentErrorScope(disabledProfileAgent.Id)
	require.ErrorIs(t, err, ErrAgentNotEnabled)
	_, err = ResolveAgentErrorScope(siblingUser.Id)
	require.ErrorIs(t, err, ErrAgentNotEnabled)
}

func TestScopedErrorQueriesRespectAllowedUserIds(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	agent := createAgentTestUser(t, "query-scope-agent", "QUERY_SCOPE_AGENT")
	directA := createAgentTestUser(t, "query-scope-direct-a", "QUERY_DIRECT_A")
	directB := createAgentTestUser(t, "query-scope-direct-b", "QUERY_DIRECT_B")
	outsider := createAgentTestUser(t, "query-scope-outsider", "QUERY_OUTSIDER")
	require.NoError(t, DB.Create(&AgentProfile{UserId: agent.Id, Status: AgentStatusEnabled}).Error)
	require.NoError(t, DB.Model(directA).Update("inviter_id", agent.Id).Error)
	require.NoError(t, DB.Model(directB).Update("inviter_id", agent.Id).Error)

	scope, err := ResolveAgentErrorScope(agent.Id)
	require.NoError(t, err)
	require.Equal(t, []int{directA.Id, directB.Id}, scope.UserIds)

	now := common.GetTimestamp()
	errorOther := common.MapToJsonStr(map[string]any{
		"error_type":  "upstream_error",
		"error_code":  "timeout",
		"status_code": 502,
	})
	logs := []*Log{
		{UserId: 0, Username: "system", CreatedAt: now - 5, Type: LogTypeError, Content: "system error", Other: errorOther},
		{UserId: directA.Id, Username: directA.Username, CreatedAt: now - 30, Type: LogTypeError, Content: "direct a error", Other: errorOther},
		{UserId: directB.Id, Username: directB.Username, CreatedAt: now - 20, Type: LogTypeError, Content: "direct b error", Other: errorOther},
		{UserId: outsider.Id, Username: outsider.Username, CreatedAt: now - 10, Type: LogTypeError, Content: "outsider error", Other: errorOther},
	}
	require.NoError(t, DB.Create(&logs).Error)

	// Handling states live in the main DB; only the scoped users may participate
	// in the status two-stage filter.
	require.NoError(t, DB.Create(&ErrorUserHandlingState{UserId: directA.Id, LastHandledAt: now}).Error)
	require.NoError(t, DB.Create(&ErrorUserHandlingState{UserId: outsider.Id, LastHandledAt: now}).Error)

	globalLogs, globalTotal, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", 0, nil)
	require.NoError(t, err)
	require.EqualValues(t, 4, globalTotal)
	require.Len(t, globalLogs, 4)

	scopedLogs, scopedTotal, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", 0, scope.UserIds)
	require.NoError(t, err)
	require.EqualValues(t, 2, scopedTotal)
	require.Len(t, scopedLogs, 2)
	for _, log := range scopedLogs {
		require.Contains(t, scope.UserIds, log.UserId)
		require.NotZero(t, log.UserId)
	}

	emptyLogs, emptyTotal, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", 0, []int{})
	require.NoError(t, err)
	require.Zero(t, emptyTotal)
	require.Empty(t, emptyLogs)

	largeAllowedUserIds := append([]int(nil), scope.UserIds...)
	for userId := 10000; userId < 10500; userId++ {
		largeAllowedUserIds = append(largeAllowedUserIds, userId)
	}
	largeScopedLogs, largeScopedTotal, err := GetErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", 0, largeAllowedUserIds)
	require.NoError(t, err)
	require.EqualValues(t, 2, largeScopedTotal)
	require.Len(t, largeScopedLogs, 2)
	for _, log := range largeScopedLogs {
		require.Contains(t, scope.UserIds, log.UserId)
	}

	scopedGroups, scopedGroupTotal, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", "", 0, scope.UserIds)
	require.NoError(t, err)
	require.EqualValues(t, 2, scopedGroupTotal)
	require.Len(t, scopedGroups, 2)
	for _, group := range scopedGroups {
		require.Contains(t, scope.UserIds, group.UserId)
		require.NotZero(t, group.UserId)
	}

	emptyGroups, emptyGroupTotal, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", "", 0, []int{})
	require.NoError(t, err)
	require.Zero(t, emptyGroupTotal)
	require.Empty(t, emptyGroups)

	completedGroups, completedTotal, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", ErrorHandlingStatusCompleted, "", 0, scope.UserIds)
	require.NoError(t, err)
	require.EqualValues(t, 1, completedTotal)
	require.Len(t, completedGroups, 1)
	require.Equal(t, directA.Id, completedGroups[0].UserId)

	pendingGroups, pendingTotal, err := GetGroupedErrorLogs(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", ErrorHandlingStatusPending, "", 0, scope.UserIds)
	require.NoError(t, err)
	require.EqualValues(t, 1, pendingTotal)
	require.Len(t, pendingGroups, 1)
	require.Equal(t, directB.Id, pendingGroups[0].UserId)

	errorGroups, errorGroupTotal, _, err := GetErrorLogsGroupedByError(0, 0, "", "", "", -1, 0, 100, 0, "", "", "", "", 0, scope.UserIds)
	require.NoError(t, err)
	require.EqualValues(t, 1, errorGroupTotal)
	require.Len(t, errorGroups, 1)
	require.Equal(t, 2, errorGroups[0].UserCount)
	require.Len(t, errorGroups[0].Users, 2)
	for _, user := range errorGroups[0].Users {
		require.Contains(t, scope.UserIds, user.UserId)
		require.NotZero(t, user.UserId)
	}

	_, err = ResolveAgentErrorScope(outsider.Id)
	require.ErrorIs(t, err, ErrAgentNotEnabled)

	var missingProfileScope *AgentErrorScope
	_, err = GetAgentErrorScopedUser(missingProfileScope, directA.Id)
	require.ErrorIs(t, err, ErrAgentUserOutOfScope)
	require.True(t, errors.Is(err, ErrAgentUserOutOfScope))
}

func TestGetAgentErrorSummariesAggregatesScopedUsersAndStatuses(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	primaryAgent := createAgentTestUser(t, "summary-primary-agent", "SUMMARY_PRIMARY")
	secondaryAgent := createAgentTestUser(t, "summary-secondary-agent", "SUMMARY_SECONDARY")
	otherPrimaryAgent := createAgentTestUser(t, "summary-other-primary", "SUMMARY_OTHER_PRIMARY")
	emptyAgent := createAgentTestUser(t, "summary-empty-agent", "SUMMARY_EMPTY")
	directCompleted := createAgentTestUser(t, "summary-direct-completed", "SUMMARY_DIRECT_COMPLETED")
	directPending := createAgentTestUser(t, "summary-direct-pending", "SUMMARY_DIRECT_PENDING")
	secondaryCompleted := createAgentTestUser(t, "summary-secondary-completed", "SUMMARY_SECONDARY_COMPLETED")
	secondaryReopened := createAgentTestUser(t, "summary-secondary-reopened", "SUMMARY_SECONDARY_REOPENED")
	oldErrorUser := createAgentTestUser(t, "summary-old-error", "SUMMARY_OLD_ERROR")
	otherPrimaryUser := createAgentTestUser(t, "summary-other-primary-user", "SUMMARY_OTHER_PRIMARY_USER")
	emptyAgentUser := createAgentTestUser(t, "summary-empty-agent-user", "SUMMARY_EMPTY_USER")

	for _, agent := range []*User{primaryAgent, secondaryAgent, otherPrimaryAgent, emptyAgent} {
		require.NoError(t, DB.Create(&AgentProfile{UserId: agent.Id, Status: AgentStatusEnabled}).Error)
	}
	require.NoError(t, DB.Create(&AgentRelationship{ParentAgentUserId: primaryAgent.Id, ChildAgentUserId: secondaryAgent.Id, Status: AgentStatusEnabled}).Error)

	for user, inviterId := range map[*User]int{
		secondaryAgent:     primaryAgent.Id, // child agents are hierarchy nodes, not ordinary users
		directCompleted:    primaryAgent.Id,
		directPending:      primaryAgent.Id,
		oldErrorUser:       primaryAgent.Id,
		secondaryCompleted: secondaryAgent.Id,
		secondaryReopened:  secondaryAgent.Id,
		otherPrimaryUser:   otherPrimaryAgent.Id,
		emptyAgentUser:     emptyAgent.Id,
	} {
		require.NoError(t, DB.Model(user).Update("inviter_id", inviterId).Error)
	}

	now := common.GetTimestamp()
	require.NoError(t, DB.Create(&ErrorUserHandlingState{UserId: directCompleted.Id, LastHandledAt: now - 1000, LastHandlerName: "handler-direct"}).Error)
	require.NoError(t, DB.Create(&ErrorUserHandlingState{UserId: secondaryCompleted.Id, LastHandledAt: now - 100, LastHandlerName: "handler-secondary"}).Error)
	require.NoError(t, DB.Create(&ErrorUserHandlingState{UserId: secondaryReopened.Id, LastHandledAt: now - 500, LastHandlerName: "handler-reopened"}).Error)

	other := common.MapToJsonStr(map[string]any{
		"error_type":  "upstream_error",
		"error_code":  "timeout",
		"status_code": 502,
	})
	log := func(userId int, username string, createdAt int64) *Log {
		return &Log{UserId: userId, Username: username, CreatedAt: createdAt, Type: LogTypeError, Content: "summary error", Other: other}
	}
	logs := []*Log{
		log(0, "system", now-10),
		log(directCompleted.Id, directCompleted.Username, now-2000),
		log(directCompleted.Id, directCompleted.Username, now-1900),
		log(directPending.Id, directPending.Username, now-100),
		log(secondaryCompleted.Id, secondaryCompleted.Username, now-200),
		log(secondaryReopened.Id, secondaryReopened.Username, now-60),
		log(secondaryReopened.Id, secondaryReopened.Username, now-55),
		log(secondaryReopened.Id, secondaryReopened.Username, now-50),
		// Enabled agents are not counted as ordinary users of their parent.
		log(secondaryAgent.Id, secondaryAgent.Username, now-30),
		log(otherPrimaryUser.Id, otherPrimaryUser.Username, now-20),
		// Outside the rolling 24-hour window.
		log(oldErrorUser.Id, oldErrorUser.Username, now-ErrorWorkbenchLookbackSeconds-60),
	}
	require.NoError(t, DB.Create(&logs).Error)

	items, total, truncated, err := GetAgentErrorSummaries(0, 0)
	require.NoError(t, err)
	require.False(t, truncated)
	require.EqualValues(t, 3, total)
	require.Len(t, items, 3)

	// Primary agents sort first even when a secondary agent has more errors.
	require.Equal(t, primaryAgent.Id, items[0].AgentUserId)
	require.Equal(t, AgentErrorSummaryLevelPrimary, items[0].Level)
	require.Equal(t, 0, items[0].ParentAgentUserId)
	require.Equal(t, 1, items[0].ChildAgentCount)
	require.Equal(t, primaryAgent.Username, items[0].Username)
	require.Equal(t, primaryAgent.DisplayName, items[0].DisplayName)
	require.Equal(t, 4, items[0].ErrorUserCount)
	require.EqualValues(t, 7, items[0].ErrorCount)
	require.Equal(t, 1, items[0].PendingCount)
	require.Equal(t, 1, items[0].ReopenedCount)
	require.Equal(t, 2, items[0].CompletedCount)
	require.EqualValues(t, now-100, items[0].LastHandledAt)
	require.Equal(t, "handler-secondary", items[0].LastHandlerName)

	require.Equal(t, otherPrimaryAgent.Id, items[1].AgentUserId)
	require.Equal(t, AgentErrorSummaryLevelPrimary, items[1].Level)
	require.Equal(t, 1, items[1].ErrorUserCount)
	require.EqualValues(t, 1, items[1].ErrorCount)
	require.Equal(t, 1, items[1].PendingCount)

	require.Equal(t, secondaryAgent.Id, items[2].AgentUserId)
	require.Equal(t, AgentErrorSummaryLevelSecondary, items[2].Level)
	require.Equal(t, primaryAgent.Id, items[2].ParentAgentUserId)
	require.Equal(t, 0, items[2].ChildAgentCount)
	require.Equal(t, 2, items[2].ErrorUserCount)
	require.EqualValues(t, 4, items[2].ErrorCount)
	require.Equal(t, 0, items[2].PendingCount)
	require.Equal(t, 1, items[2].ReopenedCount)
	require.Equal(t, 1, items[2].CompletedCount)
	require.EqualValues(t, now-100, items[2].LastHandledAt)
	require.Equal(t, "handler-secondary", items[2].LastHandlerName)

	for _, item := range items {
		require.NotEqual(t, emptyAgent.Id, item.AgentUserId)
	}
}

func TestErrorLogAllowedUserIdsConditionBatchesIDs(t *testing.T) {
	allowedUserIds := []int{-2, -1, 0}
	for userId := 1; userId <= 1200; userId++ {
		allowedUserIds = append(allowedUserIds, userId)
	}
	condition, args := errorLogAllowedUserIdsCondition(allowedUserIds)
	require.Equal(t, 3, strings.Count(condition, "logs.user_id IN ?"))
	require.Contains(t, condition, " OR ")
	require.Len(t, args, 3)
	require.Len(t, args[0].([]int), errorLogAllowedUserBatchSize)
	require.Len(t, args[1].([]int), errorLogAllowedUserBatchSize)
	require.Len(t, args[2].([]int), 200)
	require.Equal(t, []int{1}, args[0].([]int)[:1])

	emptyCondition, emptyArgs := errorLogAllowedUserIdsCondition([]int{0, -1})
	require.Equal(t, "1 = 0", emptyCondition)
	require.Empty(t, emptyArgs)

	// The status filter keeps user 0 for the global support scope, so its
	// batched helper must preserve zero while still splitting large lists.
	statusUserIds := []int{0}
	for userId := 1; userId <= 1000; userId++ {
		statusUserIds = append(statusUserIds, userId)
	}
	statusCondition, statusArgs := errorLogUserIdInCondition(statusUserIds)
	require.Equal(t, 3, strings.Count(statusCondition, "logs.user_id IN ?"))
	require.Len(t, statusArgs, 3)
	require.Equal(t, []int{0, 1}, statusArgs[0].([]int)[:2])
}
