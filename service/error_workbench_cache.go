package service

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/cachex"
	"github.com/bytedance/gopkg/util/gopool"
	"github.com/samber/hot"
	"golang.org/x/sync/singleflight"
)

const (
	errorWorkbenchSummaryCacheNamespace = "new-api:error_workbench_summary:v1"
	errorWorkbenchSummaryCachePrefix    = "summary"
	errorWorkbenchSummaryReadTTL        = 20 * time.Second
	errorWorkbenchAgentSummaryTTL       = 15 * time.Second
	errorWorkbenchDefaultSummaryTTL     = 75 * time.Second
	errorWorkbenchSummaryRefreshEvery   = 60 * time.Second
	errorWorkbenchSummaryCacheCapacity  = 500
	errorWorkbenchDefaultPageSize       = 20
	errorWorkbenchWindowEndTolerance    = 5

	agentErrorOverviewCacheNamespace = "new-api:agent_error_overview:v1"
	agentErrorOverviewCachePrefix    = "overview"
	agentErrorOverviewCacheTTL       = 30 * time.Second
	agentErrorOverviewCacheCapacity  = 10
)

var (
	errorWorkbenchSummaryCacheOnce       sync.Once
	errorWorkbenchSummaryCache           *cachex.HybridCache[errorWorkbenchSummary]
	errorWorkbenchSummaryCacheMiss       singleflight.Group
	errorWorkbenchSummaryCacheGeneration atomic.Uint64
	errorWorkbenchSummaryTaskOnce        sync.Once

	agentErrorOverviewCacheOnce sync.Once
	agentErrorOverviewCache     *cachex.HybridCache[agentErrorOverviewSnapshot]
)

type errorWorkbenchSummary struct {
	Kind        string                      `json:"kind"`
	UserGroups  []*model.ErrorLogGroup      `json:"user_groups,omitempty"`
	ErrorGroups []*model.ErrorLogErrorGroup `json:"error_groups,omitempty"`
	Total       int64                       `json:"total"`
	Truncated   bool                        `json:"truncated,omitempty"`
}

type agentErrorOverviewSnapshot struct {
	Items     []*model.AgentErrorSummaryItem `json:"items"`
	Total     int64                          `json:"total"`
	Truncated bool                           `json:"truncated"`
}

type errorWorkbenchSummaryQuery struct {
	Kind           string `json:"kind"`
	StartTimestamp int64  `json:"start_timestamp"`
	EndTimestamp   int64  `json:"end_timestamp"`
	ModelName      string `json:"model_name"`
	Username       string `json:"username"`
	TokenName      string `json:"token_name"`
	UserId         int    `json:"user_id"`
	StartIndex     int    `json:"start_index"`
	PageSize       int    `json:"page_size"`
	Channel        int    `json:"channel"`
	Group          string `json:"group"`
	RequestId      string `json:"request_id"`
	Keyword        string `json:"keyword"`
	Status         string `json:"status"`
	ErrorType      string `json:"error_type"`
	StatusCode     int    `json:"status_code"`
}

type errorWorkbenchSummaryLoader func() (errorWorkbenchSummary, error)

func getErrorWorkbenchSummaryCache() *cachex.HybridCache[errorWorkbenchSummary] {
	errorWorkbenchSummaryCacheOnce.Do(func() {
		errorWorkbenchSummaryCache = cachex.NewHybridCache[errorWorkbenchSummary](cachex.HybridCacheConfig[errorWorkbenchSummary]{
			Namespace: cachex.Namespace(errorWorkbenchSummaryCacheNamespace),
			Redis:     common.RDB,
			RedisEnabled: func() bool {
				return common.RedisEnabled && common.RDB != nil
			},
			RedisCodec: cachex.JSONCodec[errorWorkbenchSummary]{},
			Memory: func() *hot.HotCache[string, errorWorkbenchSummary] {
				return hot.NewHotCache[string, errorWorkbenchSummary](hot.LRU, errorWorkbenchSummaryCacheCapacity).
					WithTTL(errorWorkbenchDefaultSummaryTTL).
					WithJanitor().
					Build()
			},
		})
	})
	return errorWorkbenchSummaryCache
}

func getAgentErrorOverviewCache() *cachex.HybridCache[agentErrorOverviewSnapshot] {
	agentErrorOverviewCacheOnce.Do(func() {
		agentErrorOverviewCache = cachex.NewHybridCache[agentErrorOverviewSnapshot](cachex.HybridCacheConfig[agentErrorOverviewSnapshot]{
			Namespace: cachex.Namespace(agentErrorOverviewCacheNamespace),
			Redis:     common.RDB,
			RedisEnabled: func() bool {
				return common.RedisEnabled && common.RDB != nil
			},
			RedisCodec: cachex.JSONCodec[agentErrorOverviewSnapshot]{},
			Memory: func() *hot.HotCache[string, agentErrorOverviewSnapshot] {
				return hot.NewHotCache[string, agentErrorOverviewSnapshot](hot.LRU, agentErrorOverviewCacheCapacity).
					WithTTL(agentErrorOverviewCacheTTL).
					WithJanitor().
					Build()
			},
		})
	})
	return agentErrorOverviewCache
}

// GetAgentErrorOverview returns the root-only platform overview. The snapshot
// is cached briefly because the aggregation scans the whole rolling window;
// repeated refreshes should not repeat that work.
func GetAgentErrorOverview(startTimestamp int64, endTimestamp int64) ([]*model.AgentErrorSummaryItem, int64, bool, error) {
	cache := getAgentErrorOverviewCache()
	key := fmt.Sprintf("%s:%d:%d", agentErrorOverviewCachePrefix, startTimestamp, endTimestamp)
	if cached, found, err := cache.Get(key); err == nil && found {
		return cached.Items, cached.Total, cached.Truncated, nil
	}
	items, total, truncated, err := model.GetAgentErrorSummaries(startTimestamp, endTimestamp)
	if err != nil {
		return nil, 0, false, err
	}
	snapshot := agentErrorOverviewSnapshot{
		Items:     items,
		Total:     total,
		Truncated: truncated,
	}
	if err := cache.SetWithTTL(key, snapshot, agentErrorOverviewCacheTTL); err != nil {
		common.SysError("agent error overview cache write failed: " + err.Error())
	}
	return items, total, truncated, nil
}

func errorWorkbenchSummaryCacheKey(query errorWorkbenchSummaryQuery, scopeKey string) (string, error) {
	encoded, err := common.Marshal(query)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	key := errorWorkbenchSummaryCachePrefix + ":" + hex.EncodeToString(digest[:])
	if scopeKey != "" {
		key += ":" + scopeKey
	}
	return key, nil
}

// errorWorkbenchScopeCacheKey identifies an agent scope by the hash of its
// sorted user IDs plus the agent's user ID. The returned key never contains
// the full ID list, so the JSON cache value and query encoding stay compact and
// agent entries can never collide with the global default summary.
func errorWorkbenchScopeCacheKey(scope *model.AgentErrorScope) string {
	if scope == nil {
		return ""
	}
	userIds := append([]int(nil), scope.UserIds...)
	slices.Sort(userIds)
	encoded, err := common.Marshal(userIds)
	if err != nil {
		common.SysError("error workbench scope cache key failed: " + err.Error())
		return fmt.Sprintf("agent:%d:marshal_error", scope.AgentUserId)
	}
	digest := sha256.Sum256(encoded)
	return fmt.Sprintf("agent:%d:%s", scope.AgentUserId, hex.EncodeToString(digest[:]))
}

// normalizeErrorWorkbenchTimestamps makes the rolling 24-hour range share the
// same cache key across sessions while retaining explicitly narrower ranges.
func normalizeErrorWorkbenchTimestamps(startTimestamp int64, endTimestamp int64) (int64, int64) {
	if startTimestamp == 0 && endTimestamp == 0 {
		return 0, 0
	}

	now := common.GetTimestamp()
	// The workbench initializes its date filter to client-now minus 24 hours
	// through client-now. Treat that full rolling range as the server window,
	// despite request transit or second-rounding differences.
	if startTimestamp > 0 && endTimestamp > 0 &&
		endTimestamp-startTimestamp >= model.ErrorWorkbenchLookbackSeconds &&
		endTimestamp >= now-errorWorkbenchWindowEndTolerance {
		return 0, 0
	}

	windowStart := now - model.ErrorWorkbenchLookbackSeconds
	if startTimestamp == 0 || startTimestamp <= windowStart {
		startTimestamp = 0
	}
	if endTimestamp == 0 || endTimestamp >= now {
		endTimestamp = 0
	}
	return startTimestamp, endTimestamp
}

func loadErrorWorkbenchSummary(key string) (errorWorkbenchSummary, bool) {
	cached, found, err := getErrorWorkbenchSummaryCache().Get(key)
	if err != nil {
		common.SysError("error workbench summary cache read failed: " + err.Error())
		return errorWorkbenchSummary{}, false
	}
	if !found {
		return errorWorkbenchSummary{}, false
	}
	return cached, true
}

func getOrLoadErrorWorkbenchSummary(key string, ttl time.Duration, forceRefresh bool, loader errorWorkbenchSummaryLoader) (errorWorkbenchSummary, error) {
	cache := getErrorWorkbenchSummaryCache()
	generation := errorWorkbenchSummaryCacheGeneration.Load()
	if !forceRefresh {
		if cached, found := loadErrorWorkbenchSummary(key); found {
			return cached, nil
		}
	}

	flightKey := fmt.Sprintf("%d:%s", generation, key)
	result, err, _ := errorWorkbenchSummaryCacheMiss.Do(flightKey, func() (any, error) {
		if !forceRefresh {
			if cached, found := loadErrorWorkbenchSummary(key); found {
				return cached, nil
			}
		}

		value, err := loader()
		if err != nil {
			return errorWorkbenchSummary{}, err
		}
		if generation == errorWorkbenchSummaryCacheGeneration.Load() {
			if err := cache.SetWithTTL(key, value, ttl); err != nil {
				common.SysError("error workbench summary cache write failed: " + err.Error())
			}
		}
		return value, nil
	})
	if err != nil {
		return errorWorkbenchSummary{}, err
	}
	value, ok := result.(errorWorkbenchSummary)
	if !ok {
		return errorWorkbenchSummary{}, fmt.Errorf("unexpected error workbench summary cache result %T", result)
	}
	return value, nil
}

// GetErrorWorkbenchUserGroups returns a cached page of the grouped-by-user
// summary. A nil scope keeps the global support behavior; a non-nil scope
// restricts queries and cache entries to the agent's user IDs.
func GetErrorWorkbenchUserGroups(startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, userId int, startIdx int, num int, channel int, group string, requestId string, keyword string, status string, errorType string, statusCode int, scope *model.AgentErrorScope) ([]*model.ErrorLogGroup, int64, error) {
	return getErrorWorkbenchUserGroups(startTimestamp, endTimestamp, modelName, username, tokenName, userId, startIdx, num, channel, group, requestId, keyword, status, errorType, statusCode, scope, false)
}

func getErrorWorkbenchUserGroups(startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, userId int, startIdx int, num int, channel int, group string, requestId string, keyword string, status string, errorType string, statusCode int, scope *model.AgentErrorScope, forceRefresh bool) ([]*model.ErrorLogGroup, int64, error) {
	startTimestamp, endTimestamp = normalizeErrorWorkbenchTimestamps(startTimestamp, endTimestamp)
	query := errorWorkbenchSummaryQuery{
		Kind: "user_groups", StartTimestamp: startTimestamp, EndTimestamp: endTimestamp,
		ModelName: modelName, Username: username, TokenName: tokenName, UserId: userId,
		StartIndex: startIdx, PageSize: num, Channel: channel, Group: group,
		RequestId: requestId, Keyword: keyword, Status: status,
		ErrorType: errorType, StatusCode: statusCode,
	}
	scopeKey := errorWorkbenchScopeCacheKey(scope)
	var allowedUserIds []int
	if scope != nil {
		allowedUserIds = scope.UserIds
		if allowedUserIds == nil {
			allowedUserIds = []int{}
		}
	}
	key, keyErr := errorWorkbenchSummaryCacheKey(query, scopeKey)
	if keyErr != nil {
		common.SysError("error workbench summary cache key failed: " + keyErr.Error())
		return model.GetGroupedErrorLogs(startTimestamp, endTimestamp, modelName, username, tokenName, userId, startIdx, num, channel, group, requestId, keyword, status, errorType, statusCode, allowedUserIds)
	}

	ttl := errorWorkbenchSummaryReadTTL
	if scopeKey != "" {
		ttl = errorWorkbenchAgentSummaryTTL
	} else if isDefaultErrorWorkbenchUserGroupQuery(query) {
		ttl = errorWorkbenchDefaultSummaryTTL
	}
	value, err := getOrLoadErrorWorkbenchSummary(key, ttl, forceRefresh, func() (errorWorkbenchSummary, error) {
		groups, total, err := model.GetGroupedErrorLogs(startTimestamp, endTimestamp, modelName, username, tokenName, userId, startIdx, num, channel, group, requestId, keyword, status, errorType, statusCode, allowedUserIds)
		if err != nil {
			return errorWorkbenchSummary{}, err
		}
		return errorWorkbenchSummary{Kind: "user_groups", UserGroups: groups, Total: total}, nil
	})
	if err != nil {
		return nil, 0, err
	}
	return cloneErrorLogGroups(value.UserGroups), value.Total, nil
}

func isDefaultErrorWorkbenchUserGroupQuery(query errorWorkbenchSummaryQuery) bool {
	return query.Kind == "user_groups" && query.StartTimestamp == 0 && query.EndTimestamp == 0 &&
		query.ModelName == "" && query.Username == "" && query.TokenName == "" && query.UserId == -1 &&
		query.StartIndex == 0 && query.PageSize == errorWorkbenchDefaultPageSize && query.Channel == 0 &&
		query.Group == "" && query.RequestId == "" && query.Keyword == "" && query.Status == "" &&
		query.ErrorType == "" && query.StatusCode == 0
}

// GetErrorWorkbenchErrorGroups returns a cached page of the grouped-by-error
// summary. A nil scope keeps the global support behavior; a non-nil scope
// restricts queries and cache entries to the agent's user IDs.
func GetErrorWorkbenchErrorGroups(startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, userId int, startIdx int, num int, channel int, group string, requestId string, keyword string, errorType string, statusCode int, scope *model.AgentErrorScope) ([]*model.ErrorLogErrorGroup, int64, bool, error) {
	startTimestamp, endTimestamp = normalizeErrorWorkbenchTimestamps(startTimestamp, endTimestamp)
	query := errorWorkbenchSummaryQuery{
		Kind: "error_groups", StartTimestamp: startTimestamp, EndTimestamp: endTimestamp,
		ModelName: modelName, Username: username, TokenName: tokenName, UserId: userId,
		StartIndex: startIdx, PageSize: num, Channel: channel, Group: group,
		RequestId: requestId, Keyword: keyword, ErrorType: errorType, StatusCode: statusCode,
	}
	scopeKey := errorWorkbenchScopeCacheKey(scope)
	var allowedUserIds []int
	if scope != nil {
		allowedUserIds = scope.UserIds
		if allowedUserIds == nil {
			allowedUserIds = []int{}
		}
	}
	key, keyErr := errorWorkbenchSummaryCacheKey(query, scopeKey)
	if keyErr != nil {
		common.SysError("error workbench summary cache key failed: " + keyErr.Error())
		return model.GetErrorLogsGroupedByError(startTimestamp, endTimestamp, modelName, username, tokenName, userId, startIdx, num, channel, group, requestId, keyword, errorType, statusCode, allowedUserIds)
	}

	ttl := errorWorkbenchSummaryReadTTL
	if scopeKey != "" {
		ttl = errorWorkbenchAgentSummaryTTL
	}
	value, err := getOrLoadErrorWorkbenchSummary(key, ttl, false, func() (errorWorkbenchSummary, error) {
		groups, total, truncated, err := model.GetErrorLogsGroupedByError(startTimestamp, endTimestamp, modelName, username, tokenName, userId, startIdx, num, channel, group, requestId, keyword, errorType, statusCode, allowedUserIds)
		if err != nil {
			return errorWorkbenchSummary{}, err
		}
		return errorWorkbenchSummary{Kind: "error_groups", ErrorGroups: groups, Total: total, Truncated: truncated}, nil
	})
	if err != nil {
		return nil, 0, false, err
	}
	return cloneErrorLogErrorGroups(value.ErrorGroups), value.Total, value.Truncated, nil
}

func cloneErrorLogGroups(groups []*model.ErrorLogGroup) []*model.ErrorLogGroup {
	if groups == nil {
		return nil
	}
	cloned := make([]*model.ErrorLogGroup, len(groups))
	for i, group := range groups {
		if group == nil {
			continue
		}
		item := *group
		cloned[i] = &item
	}
	return cloned
}

func cloneErrorLogErrorGroups(groups []*model.ErrorLogErrorGroup) []*model.ErrorLogErrorGroup {
	if groups == nil {
		return nil
	}
	cloned := make([]*model.ErrorLogErrorGroup, len(groups))
	for i, group := range groups {
		if group == nil {
			continue
		}
		item := *group
		item.Models = append([]string(nil), group.Models...)
		item.RequestPaths = append([]string(nil), group.RequestPaths...)
		if group.Users != nil {
			item.Users = make([]*model.ErrorLogErrorGroupUser, len(group.Users))
			for userIndex, user := range group.Users {
				if user == nil {
					continue
				}
				userCopy := *user
				item.Users[userIndex] = &userCopy
			}
		}
		cloned[i] = &item
	}
	return cloned
}

// InvalidateErrorWorkbenchSummaryCache drops cached aggregate pages after a
// successful handling action. In-flight reads started before invalidation won't
// repopulate the cache afterward.
func InvalidateErrorWorkbenchSummaryCache() {
	errorWorkbenchSummaryCacheGeneration.Add(1)
	if _, err := getErrorWorkbenchSummaryCache().DeleteByPrefix(errorWorkbenchSummaryCachePrefix); err != nil {
		common.SysError("error workbench summary cache invalidation failed: " + err.Error())
	}
	if _, err := getAgentErrorOverviewCache().DeleteByPrefix(agentErrorOverviewCachePrefix); err != nil {
		common.SysError("agent error overview cache invalidation failed: " + err.Error())
	}
}

// StartErrorWorkbenchSummaryRefreshTask warms the default page on the master
// node immediately, then refreshes it every minute.
func StartErrorWorkbenchSummaryRefreshTask() {
	errorWorkbenchSummaryTaskOnce.Do(func() {
		if !common.IsMasterNode {
			return
		}
		gopool.Go(func() {
			refreshDefaultErrorWorkbenchSummary()
			ticker := time.NewTicker(errorWorkbenchSummaryRefreshEvery)
			defer ticker.Stop()
			for range ticker.C {
				refreshDefaultErrorWorkbenchSummary()
			}
		})
	})
}

func refreshDefaultErrorWorkbenchSummary() {
	if _, _, err := getErrorWorkbenchUserGroups(0, 0, "", "", "", -1, 0, errorWorkbenchDefaultPageSize, 0, "", "", "", "", "", 0, nil, true); err != nil {
		common.SysError("error workbench default summary refresh failed: " + err.Error())
	}
}
