package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/cachex"
	"github.com/go-redis/redis/v8"
	"github.com/samber/hot"
	"golang.org/x/sync/singleflight"
)

const (
	riskOverviewCacheNamespace = "new-api:risk_overview:v1"
	riskOverviewCachePrefix    = "overview"
	riskOverviewCacheKey       = riskOverviewCachePrefix + ":current"
	riskOverviewCacheTTL       = 15 * time.Second
	riskOverviewCacheCapacity  = 4

	riskSharedIPsCacheNamespace = "new-api:risk_shared_ips:v1"
	riskSharedIPsCachePrefix    = "page"
	riskSharedIPsCacheTTL       = 20 * time.Second
	riskSharedIPsCacheCapacity  = 200

	riskInvitersCacheNamespace = "new-api:risk_inviters:v1"
	riskInvitersCachePrefix    = "page"
	riskInvitersCacheTTL       = 20 * time.Second
	riskInvitersCacheCapacity  = 200
)

var (
	riskOverviewCacheOnce sync.Once
	riskOverviewCache     *cachex.HybridCache[*model.RiskOverview]

	riskSharedIPsCacheOnce sync.Once
	riskSharedIPsCache     *cachex.HybridCache[riskPageSnapshot[model.RiskSharedIPItem]]

	riskInvitersCacheOnce sync.Once
	riskInvitersCache     *cachex.HybridCache[riskPageSnapshot[model.RiskInviterItem]]

	riskControlCacheMiss       singleflight.Group
	riskControlCacheGeneration atomic.Uint64
	riskRedisBypassUntil       atomic.Int64
)

// riskPageSnapshot is the cached shape of a paginated risk-control list.
type riskPageSnapshot[T any] struct {
	Items []*T  `json:"items"`
	Total int64 `json:"total"`
}

// riskSharedIPCacheQuery contains every filter that changes the shared-IP page.
type riskSharedIPCacheQuery struct {
	Ip        string `json:"ip"`
	Keyword   string `json:"keyword"`
	BanState  string `json:"ban_state"`
	MinUsers  int    `json:"min_users"`
	Active24h bool   `json:"active_24h"`
	SortBy    string `json:"sort_by"`
	Order     string `json:"order"`
	Page      int    `json:"page"`
	PageSize  int    `json:"page_size"`
}

// riskInviterCacheQuery contains every filter that changes the inviter page.
type riskInviterCacheQuery struct {
	Keyword    string `json:"keyword"`
	BanState   string `json:"ban_state"`
	MinInvites int    `json:"min_invites"`
	SortBy     string `json:"sort_by"`
	Order      string `json:"order"`
	Page       int    `json:"page"`
	PageSize   int    `json:"page_size"`
}

func getRiskOverviewCache() *cachex.HybridCache[*model.RiskOverview] {
	riskOverviewCacheOnce.Do(func() {
		riskOverviewCache = cachex.NewHybridCache[*model.RiskOverview](cachex.HybridCacheConfig[*model.RiskOverview]{
			Namespace: cachex.Namespace(riskOverviewCacheNamespace),
			Redis:     common.RDB,
			RedisEnabled: func() bool {
				return common.RedisEnabled && common.RDB != nil
			},
			RedisCodec: cachex.JSONCodec[*model.RiskOverview]{},
			Memory: func() *hot.HotCache[string, *model.RiskOverview] {
				return hot.NewHotCache[string, *model.RiskOverview](hot.LRU, riskOverviewCacheCapacity).
					WithTTL(riskOverviewCacheTTL).
					WithJanitor().
					Build()
			},
		})
	})
	return riskOverviewCache
}

func getRiskSharedIPsCache() *cachex.HybridCache[riskPageSnapshot[model.RiskSharedIPItem]] {
	riskSharedIPsCacheOnce.Do(func() {
		riskSharedIPsCache = cachex.NewHybridCache[riskPageSnapshot[model.RiskSharedIPItem]](cachex.HybridCacheConfig[riskPageSnapshot[model.RiskSharedIPItem]]{
			Namespace: cachex.Namespace(riskSharedIPsCacheNamespace),
			Redis:     common.RDB,
			RedisEnabled: func() bool {
				return common.RedisEnabled && common.RDB != nil
			},
			RedisCodec: cachex.JSONCodec[riskPageSnapshot[model.RiskSharedIPItem]]{},
			Memory: func() *hot.HotCache[string, riskPageSnapshot[model.RiskSharedIPItem]] {
				return hot.NewHotCache[string, riskPageSnapshot[model.RiskSharedIPItem]](hot.LRU, riskSharedIPsCacheCapacity).
					WithTTL(riskSharedIPsCacheTTL).
					WithJanitor().
					Build()
			},
		})
	})
	return riskSharedIPsCache
}

func getRiskInvitersCache() *cachex.HybridCache[riskPageSnapshot[model.RiskInviterItem]] {
	riskInvitersCacheOnce.Do(func() {
		riskInvitersCache = cachex.NewHybridCache[riskPageSnapshot[model.RiskInviterItem]](cachex.HybridCacheConfig[riskPageSnapshot[model.RiskInviterItem]]{
			Namespace: cachex.Namespace(riskInvitersCacheNamespace),
			Redis:     common.RDB,
			RedisEnabled: func() bool {
				return common.RedisEnabled && common.RDB != nil
			},
			RedisCodec: cachex.JSONCodec[riskPageSnapshot[model.RiskInviterItem]]{},
			Memory: func() *hot.HotCache[string, riskPageSnapshot[model.RiskInviterItem]] {
				return hot.NewHotCache[string, riskPageSnapshot[model.RiskInviterItem]](hot.LRU, riskInvitersCacheCapacity).
					WithTTL(riskInvitersCacheTTL).
					WithJanitor().
					Build()
			},
		})
	})
	return riskInvitersCache
}

// riskControlCacheKey hashes the full filter set so each distinct query has its
// own entry and the cache key never contains raw search terms or IPs.
func riskControlCacheKey(prefix string, query any) (string, error) {
	encoded, err := common.Marshal(query)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return prefix + ":" + hex.EncodeToString(digest[:]), nil
}

const riskRedisGeneration = "new-api:risk_control:v2:generation"

// A concurrent failed read must not shorten a failed invalidation's TTL.
func bypassRiskRedis(duration time.Duration) {
	until := time.Now().Add(duration).UnixNano()
	for previous := riskRedisBypassUntil.Load(); previous < until; previous = riskRedisBypassUntil.Load() {
		if riskRedisBypassUntil.CompareAndSwap(previous, until) {
			return
		}
	}
}

// A single generation key replaces three scans over the entire Redis DB.
// All older pages expire naturally in at most 20 seconds. A failed generation
// read must bypass Redis, not return a possibly stale moderation snapshot.
func riskVersionedKey(key string) (string, bool) {
	if !common.RedisEnabled || common.RDB == nil {
		return key, true
	}
	if time.Now().UnixNano() < riskRedisBypassUntil.Load() {
		return "", false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	version, err := common.RDB.Get(ctx, riskRedisGeneration).Result()
	if err != nil && err != redis.Nil {
		bypassRiskRedis(time.Second)
		common.SysError("risk cache generation unavailable: " + err.Error())
		return "", false
	}
	return key + ":v2:" + version, true
}

// GetRiskOverviewCached returns the overview counters, reusing a short-lived
// aggregate snapshot so repeated dashboard entries do not re-run the counts.
func GetRiskOverviewCached() (*model.RiskOverview, error) {
	cache := getRiskOverviewCache()
	generation := riskControlCacheGeneration.Load()
	key, cacheable := riskVersionedKey(riskOverviewCacheKey)
	if !cacheable {
		return model.GetRiskOverview()
	}
	if cached, found, err := cache.Get(key); err == nil && found && cached != nil {
		return cached, nil
	} else if err != nil {
		common.SysError("risk overview cache read failed: " + err.Error())
	}

	result, err, _ := riskControlCacheMiss.Do(fmt.Sprintf("overview:%d:%s", generation, key), func() (any, error) {
		if cached, found, err := cache.Get(key); err == nil && found && cached != nil {
			return cached, nil
		}
		overview, err := model.GetRiskOverview()
		if err != nil {
			return nil, err
		}
		if generation == riskControlCacheGeneration.Load() {
			if err := cache.SetWithTTL(key, overview, riskOverviewCacheTTL); err != nil {
				common.SysError("risk overview cache write failed: " + err.Error())
			}
		}
		return overview, nil
	})
	if err != nil {
		return nil, err
	}
	overview, ok := result.(*model.RiskOverview)
	if !ok {
		return nil, fmt.Errorf("unexpected risk overview cache result %T", result)
	}
	return overview, nil
}

// getOrLoadRiskControlPage serves one cached list page and collapses concurrent
// cache misses so a burst of identical requests performs a single query.
func getOrLoadRiskControlPage[T any](cache *cachex.HybridCache[riskPageSnapshot[T]], flightPrefix, key string, ttl time.Duration, loader func() ([]*T, int64, error)) ([]*T, int64, error) {
	generation := riskControlCacheGeneration.Load()
	key, cacheable := riskVersionedKey(key)
	if !cacheable {
		return loader()
	}
	if cached, found, err := cache.Get(key); err == nil && found {
		return cached.Items, cached.Total, nil
	} else if err != nil {
		common.SysError("risk control cache read failed: " + err.Error())
	}

	result, err, _ := riskControlCacheMiss.Do(fmt.Sprintf("%s:%d:%s", flightPrefix, generation, key), func() (any, error) {
		if cached, found, err := cache.Get(key); err == nil && found {
			return cached, nil
		}
		items, total, err := loader()
		if err != nil {
			return riskPageSnapshot[T]{}, err
		}
		snapshot := riskPageSnapshot[T]{Items: items, Total: total}
		if generation == riskControlCacheGeneration.Load() {
			if err := cache.SetWithTTL(key, snapshot, ttl); err != nil {
				common.SysError("risk control cache write failed: " + err.Error())
			}
		}
		return snapshot, nil
	})
	if err != nil {
		return nil, 0, err
	}
	snapshot, ok := result.(riskPageSnapshot[T])
	if !ok {
		return nil, 0, fmt.Errorf("unexpected risk control cache result %T", result)
	}
	return snapshot.Items, snapshot.Total, nil
}

// GetRiskSharedIPsCached returns one cached page of shared-IP groups.
func GetRiskSharedIPsCached(ip, keyword, banState string, minUsers int, active24h bool, sortBy, order string, page, pageSize int) ([]*model.RiskSharedIPItem, int64, error) {
	key, err := riskControlCacheKey(riskSharedIPsCachePrefix, riskSharedIPCacheQuery{
		Ip: ip, Keyword: keyword, BanState: banState, MinUsers: minUsers,
		Active24h: active24h, SortBy: sortBy, Order: order, Page: page, PageSize: pageSize,
	})
	if err != nil {
		common.SysError("risk shared ips cache key failed: " + err.Error())
		return model.GetRiskSharedIPs(ip, keyword, banState, minUsers, active24h, sortBy, order, page, pageSize)
	}
	return getOrLoadRiskControlPage(getRiskSharedIPsCache(), "shared_ips", key, riskSharedIPsCacheTTL, func() ([]*model.RiskSharedIPItem, int64, error) {
		return model.GetRiskSharedIPs(ip, keyword, banState, minUsers, active24h, sortBy, order, page, pageSize)
	})
}

// GetRiskInvitersCached returns one cached page of inviter groups.
func GetRiskInvitersCached(keyword, banState string, minInvites int, sortBy, order string, page, pageSize int) ([]*model.RiskInviterItem, int64, error) {
	key, err := riskControlCacheKey(riskInvitersCachePrefix, riskInviterCacheQuery{
		Keyword: keyword, BanState: banState, MinInvites: minInvites,
		SortBy: sortBy, Order: order, Page: page, PageSize: pageSize,
	})
	if err != nil {
		common.SysError("risk inviters cache key failed: " + err.Error())
		return model.GetRiskInviters(keyword, banState, minInvites, sortBy, order, page, pageSize)
	}
	return getOrLoadRiskControlPage(getRiskInvitersCache(), "inviters", key, riskInvitersCacheTTL, func() ([]*model.RiskInviterItem, int64, error) {
		return model.GetRiskInviters(keyword, banState, minInvites, sortBy, order, page, pageSize)
	})
}

// InvalidateRiskControlCache drops the overview and both grouped list caches
// after a successful batch action. The generation bump prevents reads started
// before invalidation from repopulating stale entries.
func InvalidateRiskControlCache() {
	riskControlCacheGeneration.Add(1)
	if common.RedisEnabled && common.RDB != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		if err := common.RDB.Set(ctx, riskRedisGeneration, common.GetUUID(), 0).Err(); err != nil {
			// A failed invalidation must never make this process trust the old
			// Redis pages when the connection comes back.
			bypassRiskRedis(max(riskSharedIPsCacheTTL, riskInvitersCacheTTL, riskOverviewCacheTTL))
			common.SysError("risk cache invalidation failed: " + err.Error())
		}
		return
	}
	if _, err := getRiskOverviewCache().DeleteByPrefix(riskOverviewCachePrefix); err != nil {
		common.SysError("risk overview cache invalidation failed: " + err.Error())
	}
	if _, err := getRiskSharedIPsCache().DeleteByPrefix(riskSharedIPsCachePrefix); err != nil {
		common.SysError("risk shared ips cache invalidation failed: " + err.Error())
	}
	if _, err := getRiskInvitersCache().DeleteByPrefix(riskInvitersCachePrefix); err != nil {
		common.SysError("risk inviters cache invalidation failed: " + err.Error())
	}
}
