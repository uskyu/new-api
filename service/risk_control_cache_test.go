package service

import (
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/require"
)

func TestRiskControlCacheKeyIncludesAllFilters(t *testing.T) {
	base := riskSharedIPCacheQuery{
		Ip:        "10.0.0.1",
		Keyword:   "alice",
		BanState:  "has_banned",
		MinUsers:  2,
		Active24h: true,
		SortBy:    "user_count",
		Order:     "desc",
		Page:      1,
		PageSize:  20,
	}
	baseKey, err := riskControlCacheKey(riskSharedIPsCachePrefix, base)
	require.NoError(t, err)
	sameKey, err := riskControlCacheKey(riskSharedIPsCachePrefix, base)
	require.NoError(t, err)
	require.Equal(t, baseKey, sameKey)

	variants := []riskSharedIPCacheQuery{
		base,
		base,
		base,
		base,
		base,
		base,
		base,
		base,
		base,
	}
	variants[0].Ip = "10.0.0.2"
	variants[1].Keyword = "bob"
	variants[2].BanState = "all_banned"
	variants[3].MinUsers = 3
	variants[4].Active24h = false
	variants[5].SortBy = "last_seen_at"
	variants[6].Order = "asc"
	variants[7].Page = 2
	variants[8].PageSize = 50
	seen := map[string]struct{}{baseKey: {}}
	for _, variant := range variants {
		key, keyErr := riskControlCacheKey(riskSharedIPsCachePrefix, variant)
		require.NoError(t, keyErr)
		require.NotEqual(t, baseKey, key)
		require.NotContains(t, seen, key)
		seen[key] = struct{}{}
	}

	inviterBase := riskInviterCacheQuery{
		Keyword: "carol", BanState: "disabled", MinInvites: 5,
		SortBy: "invitee_count", Order: "desc", Page: 1, PageSize: 20,
	}
	inviterKey, err := riskControlCacheKey(riskInvitersCachePrefix, inviterBase)
	require.NoError(t, err)
	inviterPageKey, err := riskControlCacheKey(riskInvitersCachePrefix, riskInviterCacheQuery{
		Keyword: "carol", BanState: "disabled", MinInvites: 5,
		SortBy: "invitee_count", Order: "desc", Page: 2, PageSize: 20,
	})
	require.NoError(t, err)
	require.NotEqual(t, inviterKey, inviterPageKey)
}

func TestRiskControlPageCacheReusesHitAndReloadsAfterInvalidate(t *testing.T) {
	cache := getRiskSharedIPsCache()
	keyA, err := riskControlCacheKey(riskSharedIPsCachePrefix, riskSharedIPCacheQuery{Page: 1, PageSize: 20})
	require.NoError(t, err)
	keyB, err := riskControlCacheKey(riskSharedIPsCachePrefix, riskSharedIPCacheQuery{Page: 2, PageSize: 20})
	require.NoError(t, err)
	// Start from a clean slate so an earlier test run cannot satisfy these keys.
	InvalidateRiskControlCache()

	loads := 0
	items := []*model.RiskSharedIPItem{{Ip: "10.0.0.1", UserCount: 2}, {Ip: "10.0.0.2", UserCount: 3}}
	loader := func() ([]*model.RiskSharedIPItem, int64, error) {
		loads++
		return items, 2, nil
	}

	firstItems, firstTotal, err := getOrLoadRiskControlPage(cache, "shared_ips", keyA, riskSharedIPsCacheTTL, loader)
	require.NoError(t, err)
	require.Equal(t, int64(2), firstTotal)
	require.Len(t, firstItems, 2)
	require.Equal(t, 1, loads)

	cachedItems, cachedTotal, err := getOrLoadRiskControlPage(cache, "shared_ips", keyA, riskSharedIPsCacheTTL, loader)
	require.NoError(t, err)
	require.Equal(t, 1, loads, "cache hit must not query again")
	require.Equal(t, firstItems, cachedItems)
	require.Equal(t, firstTotal, cachedTotal)

	_, _, err = getOrLoadRiskControlPage(cache, "shared_ips", keyB, riskSharedIPsCacheTTL, loader)
	require.NoError(t, err)
	require.Equal(t, 2, loads, "a different filter key must load again")

	InvalidateRiskControlCache()
	_, found, err := cache.Get(keyA)
	require.NoError(t, err)
	require.False(t, found, "invalidation must drop cached pages")

	_, _, err = getOrLoadRiskControlPage(cache, "shared_ips", keyA, riskSharedIPsCacheTTL, loader)
	require.NoError(t, err)
	require.Equal(t, 3, loads, "the page must reload after invalidation")
}

func TestRiskOverviewCacheServesCachedSnapshot(t *testing.T) {
	InvalidateRiskControlCache()
	expected := &model.RiskOverview{TrackedUsers: 42, TrackedIPs: 17, SharedIPGroups: 3}
	require.NoError(t, getRiskOverviewCache().SetWithTTL(riskOverviewCacheKey, expected, riskOverviewCacheTTL))

	overview, err := GetRiskOverviewCached()
	require.NoError(t, err)
	require.Equal(t, expected, overview)

	InvalidateRiskControlCache()
	_, found, err := getRiskOverviewCache().Get(riskOverviewCacheKey)
	require.NoError(t, err)
	require.False(t, found, "invalidation must drop the overview snapshot")
}
