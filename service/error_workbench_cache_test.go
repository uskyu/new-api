package service

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestErrorWorkbenchScopeCacheKeyIsolatesAgentScopes(t *testing.T) {
	query := errorWorkbenchSummaryQuery{Kind: "user_groups", UserId: -1, PageSize: errorWorkbenchDefaultPageSize}
	globalKey, err := errorWorkbenchSummaryCacheKey(query, "")
	require.NoError(t, err)

	scopeA := &model.AgentErrorScope{AgentUserId: 10, UserIds: []int{3, 1, 2}}
	scopeAReordered := &model.AgentErrorScope{AgentUserId: 10, UserIds: []int{1, 2, 3}}
	scopeB := &model.AgentErrorScope{AgentUserId: 10, UserIds: []int{3, 1, 4}}
	scopeC := &model.AgentErrorScope{AgentUserId: 11, UserIds: []int{3, 1, 2}}

	scopeKeyA := errorWorkbenchScopeCacheKey(scopeA)
	scopeKeyAReordered := errorWorkbenchScopeCacheKey(scopeAReordered)
	scopeKeyB := errorWorkbenchScopeCacheKey(scopeB)
	scopeKeyC := errorWorkbenchScopeCacheKey(scopeC)
	require.NotEmpty(t, scopeKeyA)
	require.Equal(t, scopeKeyA, scopeKeyAReordered)
	require.NotEqual(t, scopeKeyA, scopeKeyB)
	require.NotEqual(t, scopeKeyA, scopeKeyC)

	agentKeyA, err := errorWorkbenchSummaryCacheKey(query, scopeKeyA)
	require.NoError(t, err)
	agentKeyB, err := errorWorkbenchSummaryCacheKey(query, scopeKeyB)
	require.NoError(t, err)
	require.NotEqual(t, globalKey, agentKeyA)
	require.NotEqual(t, agentKeyA, agentKeyB)
	// The cache key contains the scope hash, never the raw ID list.
	require.NotContains(t, agentKeyA, "1,2,3")
}

func TestNormalizeErrorWorkbenchTimestampsSharesRollingWindowAndPreservesNarrowRanges(t *testing.T) {
	now := common.GetTimestamp()

	start, end := normalizeErrorWorkbenchTimestamps(now-model.ErrorWorkbenchLookbackSeconds, now)
	require.Zero(t, start)
	require.Zero(t, end)

	start, end = normalizeErrorWorkbenchTimestamps(now-model.ErrorWorkbenchLookbackSeconds-60, now+60)
	require.Zero(t, start)
	require.Zero(t, end)

	narrowStart := now - 60*60
	start, end = normalizeErrorWorkbenchTimestamps(narrowStart, now)
	require.Equal(t, narrowStart, start)
	require.Zero(t, end)

	historicalStart := now - 2*60*60
	historicalEnd := now - 60*60
	start, end = normalizeErrorWorkbenchTimestamps(historicalStart, historicalEnd)
	require.Equal(t, historicalStart, start)
	require.Equal(t, historicalEnd, end)
}
