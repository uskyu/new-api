package model

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/common/dbx"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"

	"github.com/bytedance/gopkg/util/gopool"
	"gorm.io/gorm"
)

func applyExplicitLogTextFilter(tx *gorm.DB, column string, value string) (*gorm.DB, error) {
	if value == "" {
		return tx, nil
	}
	if strings.Contains(value, "%") {
		pattern, err := sanitizeLikePattern(value)
		if err != nil {
			return nil, err
		}
		return tx.Where(column+" LIKE ? ESCAPE '!'", pattern), nil
	}
	return tx.Where(column+" = ?", value), nil
}

// escapeLikeLiteral escapes LIKE wildcards so user input is matched literally.
// "!" is used as the ESCAPE character because it works consistently on
// SQLite, MySQL and PostgreSQL.
func escapeLikeLiteral(value string) string {
	value = strings.ReplaceAll(value, "!", "!!")
	value = strings.ReplaceAll(value, "%", "!%")
	value = strings.ReplaceAll(value, "_", "!_")
	return value
}

type Log struct {
	Id                int    `json:"id" gorm:"index:idx_created_at_id,priority:1;index:idx_user_id_id,priority:2"`
	UserId            int    `json:"user_id" gorm:"index;index:idx_user_id_id,priority:1"`
	CreatedAt         int64  `json:"created_at" gorm:"bigint;index:idx_created_at_id,priority:2;index:idx_created_at_type"`
	Type              int    `json:"type" gorm:"index:idx_created_at_type"`
	Content           string `json:"content"`
	Username          string `json:"username" gorm:"index;index:index_username_model_name,priority:2;default:''"`
	TokenName         string `json:"token_name" gorm:"index;default:''"`
	ModelName         string `json:"model_name" gorm:"index;index:index_username_model_name,priority:1;default:''"`
	Quota             int    `json:"quota" gorm:"default:0"`
	PromptTokens      int    `json:"prompt_tokens" gorm:"default:0"`
	CompletionTokens  int    `json:"completion_tokens" gorm:"default:0"`
	UseTime           int    `json:"use_time" gorm:"default:0"`
	IsStream          bool   `json:"is_stream"`
	ChannelId         int    `json:"channel" gorm:"index"`
	ChannelName       string `json:"channel_name" gorm:"->"`
	TokenId           int    `json:"token_id" gorm:"default:0;index"`
	Group             string `json:"group" gorm:"index"`
	Ip                string `json:"ip" gorm:"index;default:''"`
	RequestId         string `json:"request_id,omitempty" gorm:"type:varchar(64);index:idx_logs_request_id;default:''"`
	UpstreamRequestId string `json:"upstream_request_id,omitempty" gorm:"type:varchar(128);index:idx_logs_upstream_request_id;default:''"`
	Other             string `json:"other"`
}

type UsageLogCleanupResult struct {
	DeletedCount int64 `json:"deleted_count"`
	Cutoff       int64 `json:"cutoff_timestamp"`
	BatchSize    int   `json:"batch_size"`
	Batches      int   `json:"batches"`
}

// don't use iota, avoid change log type value
const (
	LogTypeUnknown = 0
	LogTypeTopup   = 1
	LogTypeConsume = 2
	LogTypeManage  = 3
	LogTypeSystem  = 4
	LogTypeError   = 5
	LogTypeRefund  = 6
)

func formatUserLogs(logs []*Log, startIdx int) {
	for i := range logs {
		logs[i].ChannelName = ""
		var otherMap map[string]interface{}
		otherMap, _ = common.StrToMap(logs[i].Other)
		if otherMap != nil {
			// Remove admin-only debug fields.
			delete(otherMap, "admin_info")
			// delete(otherMap, "reject_reason")
			delete(otherMap, "stream_status")
		}
		logs[i].Other = common.MapToJsonStr(otherMap)
		logs[i].Id = startIdx + i + 1
	}
}

func GetLogByTokenId(tokenId int) (logs []*Log, err error) {
	err = LOG_DB.Model(&Log{}).Where("token_id = ?", tokenId).Order("id desc").Limit(common.MaxRecentItems).Find(&logs).Error
	formatUserLogs(logs, 0)
	return logs, err
}

func RecordLog(userId int, logType int, content string) {
	if logType == LogTypeConsume && !common.LogConsumeEnabled {
		return
	}
	username, _ := GetUsernameById(userId, false)
	log := &Log{
		UserId:    userId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      logType,
		Content:   content,
	}
	err := LOG_DB.Create(log).Error
	if err != nil {
		common.SysLog("failed to record log: " + err.Error())
	}
}

func RecordErrorLog(c *gin.Context, userId int, channelId int, modelName string, tokenName string, content string, tokenId int, useTimeSeconds int,
	isStream bool, group string, other map[string]interface{}) {
	logger.LogInfo(c, fmt.Sprintf("record error log: userId=%d, channelId=%d, modelName=%s, tokenName=%s, content=%s", userId, channelId, modelName, tokenName, common.LocalLogPreview(content)))
	username := c.GetString("username")
	requestId := c.GetString(common.RequestIdKey)
	otherStr := common.MapToJsonStr(other)
	// 判断是否需要记录 IP
	needRecordIp := false
	if settingMap, err := GetUserSetting(userId, false); err == nil {
		if settingMap.RecordIpLog {
			needRecordIp = true
		}
	}
	log := &Log{
		UserId:           userId,
		Username:         username,
		CreatedAt:        common.GetTimestamp(),
		Type:             LogTypeError,
		Content:          content,
		PromptTokens:     0,
		CompletionTokens: 0,
		TokenName:        tokenName,
		ModelName:        modelName,
		Quota:            0,
		ChannelId:        channelId,
		TokenId:          tokenId,
		UseTime:          useTimeSeconds,
		IsStream:         isStream,
		Group:            group,
		Ip: func() string {
			if needRecordIp {
				return c.ClientIP()
			}
			return ""
		}(),
		RequestId: requestId,
		Other:     otherStr,
	}
	err := LOG_DB.Create(log).Error
	if err != nil {
		logger.LogError(c, "failed to record log: "+err.Error())
	}
}

type RecordConsumeLogParams struct {
	ChannelId        int                    `json:"channel_id"`
	PromptTokens     int                    `json:"prompt_tokens"`
	CompletionTokens int                    `json:"completion_tokens"`
	ModelName        string                 `json:"model_name"`
	TokenName        string                 `json:"token_name"`
	Quota            int                    `json:"quota"`
	Content          string                 `json:"content"`
	TokenId          int                    `json:"token_id"`
	UseTimeSeconds   int                    `json:"use_time_seconds"`
	IsStream         bool                   `json:"is_stream"`
	Group            string                 `json:"group"`
	Other            map[string]interface{} `json:"other"`
}

func RecordConsumeLog(c *gin.Context, userId int, params RecordConsumeLogParams) {
	if !common.LogConsumeEnabled {
		return
	}
	logger.LogInfo(c, fmt.Sprintf("record consume log: userId=%d, params=%s", userId, common.GetJsonString(params)))
	username := c.GetString("username")
	requestId := c.GetString(common.RequestIdKey)
	otherStr := common.MapToJsonStr(params.Other)
	// 判断是否需要记录 IP
	needRecordIp := false
	if settingMap, err := GetUserSetting(userId, false); err == nil {
		if settingMap.RecordIpLog {
			needRecordIp = true
		}
	}
	log := &Log{
		UserId:           userId,
		Username:         username,
		CreatedAt:        common.GetTimestamp(),
		Type:             LogTypeConsume,
		Content:          params.Content,
		PromptTokens:     params.PromptTokens,
		CompletionTokens: params.CompletionTokens,
		TokenName:        params.TokenName,
		ModelName:        params.ModelName,
		Quota:            params.Quota,
		ChannelId:        params.ChannelId,
		TokenId:          params.TokenId,
		UseTime:          params.UseTimeSeconds,
		IsStream:         params.IsStream,
		Group:            params.Group,
		Ip: func() string {
			if needRecordIp {
				return c.ClientIP()
			}
			return ""
		}(),
		RequestId: requestId,
		Other:     otherStr,
	}
	err := LOG_DB.Create(log).Error
	if err != nil {
		logger.LogError(c, "failed to record log: "+err.Error())
	}
	if common.DataExportEnabled {
		gopool.Go(func() {
			LogQuotaData(userId, username, params.ModelName, params.Quota, common.GetTimestamp(), params.PromptTokens+params.CompletionTokens)
		})
	}
}

type RecordTaskBillingLogParams struct {
	UserId    int
	LogType   int
	Content   string
	ChannelId int
	ModelName string
	Quota     int
	TokenId   int
	Group     string
	Other     map[string]interface{}
}

func RecordTaskBillingLog(params RecordTaskBillingLogParams) {
	if params.LogType == LogTypeConsume && !common.LogConsumeEnabled {
		return
	}
	username, _ := GetUsernameById(params.UserId, false)
	tokenName := ""
	if params.TokenId > 0 {
		if token, err := GetTokenById(params.TokenId); err == nil {
			tokenName = token.Name
		}
	}
	log := &Log{
		UserId:    params.UserId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      params.LogType,
		Content:   params.Content,
		TokenName: tokenName,
		ModelName: params.ModelName,
		Quota:     params.Quota,
		ChannelId: params.ChannelId,
		TokenId:   params.TokenId,
		Group:     params.Group,
		Other:     common.MapToJsonStr(params.Other),
	}
	err := LOG_DB.Create(log).Error
	if err != nil {
		common.SysLog("failed to record task billing log: " + err.Error())
	}
}

func GetAllLogs(logType int, startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, startIdx int, num int, channel int, group string, requestId string) (logs []*Log, total int64, err error) {
	var tx *gorm.DB
	if logType == LogTypeUnknown {
		tx = LOG_DB
	} else {
		tx = LOG_DB.Where("logs.type = ?", logType)
	}

	if tx, err = applyExplicitLogTextFilter(tx, "logs.model_name", modelName); err != nil {
		return nil, 0, err
	}
	if tx, err = applyExplicitLogTextFilter(tx, "logs.username", username); err != nil {
		return nil, 0, err
	}
	if tokenName != "" {
		tx = tx.Where("logs.token_name = ?", tokenName)
	}
	if requestId != "" {
		tx = tx.Where("logs.request_id = ?", requestId)
	}
	if startTimestamp != 0 {
		tx = tx.Where("logs.created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("logs.created_at <= ?", endTimestamp)
	}
	if channel != 0 {
		tx = tx.Where("logs.channel_id = ?", channel)
	}
	if group != "" {
		tx = tx.Where("logs."+logGroupCol+" = ?", group)
	}
	err = tx.Model(&Log{}).Count(&total).Error
	if err != nil {
		return nil, 0, err
	}
	err = tx.Order("logs.id desc").Limit(num).Offset(startIdx).Find(&logs).Error
	if err != nil {
		return nil, 0, err
	}

	if err = fillLogChannelNames(logs); err != nil {
		return logs, total, err
	}

	return logs, total, err
}

// fillLogChannelNames resolves channel_id to channel_name for log rows.
func fillLogChannelNames(logs []*Log) error {
	channelIds := types.NewSet[int]()
	for _, log := range logs {
		if log.ChannelId != 0 {
			channelIds.Add(log.ChannelId)
		}
	}

	if channelIds.Len() == 0 {
		return nil
	}

	var channels []struct {
		Id   int    `gorm:"column:id"`
		Name string `gorm:"column:name"`
	}
	if common.MemoryCacheEnabled {
		// Cache get channel
		for _, channelId := range channelIds.Items() {
			if cacheChannel, err := CacheGetChannel(channelId); err == nil {
				channels = append(channels, struct {
					Id   int    `gorm:"column:id"`
					Name string `gorm:"column:name"`
				}{
					Id:   channelId,
					Name: cacheChannel.Name,
				})
			}
		}
	} else {
		// Bulk query channels from DB
		if err := DB.Table("channels").Select("id, name").Where("id IN ?", channelIds.Items()).Find(&channels).Error; err != nil {
			return err
		}
	}
	channelMap := make(map[int]string, len(channels))
	for _, channel := range channels {
		channelMap[channel.Id] = channel.Name
	}
	for i := range logs {
		logs[i].ChannelName = channelMap[logs[i].ChannelId]
	}
	return nil
}

const (
	logSearchCountLimit           = 10000
	ErrorWorkbenchLookbackSeconds = int64(24 * 60 * 60)
)

func clampErrorLogTimeRange(startTimestamp int64, endTimestamp int64) (int64, int64) {
	return clampErrorLogTimeRangeAt(startTimestamp, endTimestamp, common.GetTimestamp())
}

func clampErrorLogTimeRangeAt(startTimestamp int64, endTimestamp int64, now int64) (int64, int64) {
	lookbackStart := now - ErrorWorkbenchLookbackSeconds
	if startTimestamp < lookbackStart {
		startTimestamp = lookbackStart
	}
	if endTimestamp == 0 || endTimestamp > now {
		endTimestamp = now
	}
	return startTimestamp, endTimestamp
}

// applyErrorLogFilters builds the shared filter chain for error log queries.
// userId >= 0 filters by the target user; -1 means no user filter.
// errorType and statusCode are matched against the JSON text in logs.other.
func applyErrorLogFilters(startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, userId int, channel int, group string, requestId string, keyword string, errorType string, statusCode int, allowedUserIds []int) (*gorm.DB, error) {
	startTimestamp, endTimestamp = clampErrorLogTimeRange(startTimestamp, endTimestamp)
	tx := LOG_DB.Model(&Log{}).
		Where("logs.type = ?", LogTypeError).
		Where("logs.created_at >= ? AND logs.created_at <= ?", startTimestamp, endTimestamp)

	var err error
	if tx, err = applyExplicitLogTextFilter(tx, "logs.model_name", modelName); err != nil {
		return nil, err
	}
	if tx, err = applyExplicitLogTextFilter(tx, "logs.username", username); err != nil {
		return nil, err
	}
	if tokenName != "" {
		tx = tx.Where("logs.token_name = ?", tokenName)
	}
	if userId >= 0 {
		tx = tx.Where("logs.user_id = ?", userId)
	}
	// allowedUserIds is the agent scope: nil means the global (support) scope,
	// while a non-nil empty slice must produce no rows. System user 0 is never
	// a valid scoped user.
	if allowedUserIds != nil {
		condition, args := errorLogAllowedUserIdsCondition(allowedUserIds)
		tx = tx.Where(condition, args...)
	}
	if requestId != "" {
		tx = tx.Where("logs.request_id = ?", requestId)
	}
	if channel != 0 {
		tx = tx.Where("logs.channel_id = ?", channel)
	}
	if group != "" {
		tx = tx.Where("logs."+logGroupCol+" = ?", group)
	}
	if keyword = strings.TrimSpace(keyword); keyword != "" {
		pattern := "%" + escapeLikeLiteral(keyword) + "%"
		tx = tx.Where(
			"(logs.username LIKE ? ESCAPE '!' OR logs.model_name LIKE ? ESCAPE '!' OR logs.request_id LIKE ? ESCAPE '!' OR logs.content LIKE ? ESCAPE '!')",
			pattern, pattern, pattern, pattern,
		)
	}
	// error_type and status_code live in the JSON text stored in logs.other.
	// The values are whitelisted by the controller, so a plain LIKE pattern is
	// safe and avoids database-specific JSON functions (the log database may be
	// ClickHouse).
	if errorType != "" {
		tx = tx.Where("logs.other LIKE ?", fmt.Sprintf("%%\"error_type\":\"%s\"%%", errorType))
	}
	if statusCode != 0 {
		tx = tx.Where("logs.other LIKE ?", fmt.Sprintf("%%\"status_code\":%d%%", statusCode))
	}
	return tx, nil
}

const errorLogAllowedUserBatchSize = 500

// errorLogUserIdInCondition builds a batched user_id predicate so a single IN
// list never approaches SQLite's variable limit. An empty list yields a
// condition that matches no rows; callers decide which IDs are valid.
func errorLogUserIdInCondition(userIds []int) (string, []any) {
	if len(userIds) == 0 {
		return "1 = 0", nil
	}

	batchCount := (len(userIds) + errorLogAllowedUserBatchSize - 1) / errorLogAllowedUserBatchSize
	conditions := make([]string, 0, batchCount)
	args := make([]any, 0, batchCount)
	for start := 0; start < len(userIds); start += errorLogAllowedUserBatchSize {
		end := min(start+errorLogAllowedUserBatchSize, len(userIds))
		conditions = append(conditions, "logs.user_id IN ?")
		args = append(args, userIds[start:end])
	}
	return "(" + strings.Join(conditions, " OR ") + ")", args
}

// errorLogAllowedUserIdsCondition builds the agent scope predicate. System
// user 0 and negative IDs are never valid agent-scoped users.
func errorLogAllowedUserIdsCondition(allowedUserIds []int) (string, []any) {
	allowedIds := make([]int, 0, len(allowedUserIds))
	for _, allowedId := range allowedUserIds {
		if allowedId > 0 {
			allowedIds = append(allowedIds, allowedId)
		}
	}
	return errorLogUserIdInCondition(allowedIds)
}

// GetErrorLogs returns error logs only. The log type is always forced to
// LogTypeError regardless of caller input.
func GetErrorLogs(startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, userId int, startIdx int, num int, channel int, group string, requestId string, keyword string, errorType string, statusCode int, allowedUserIds []int) (logs []*Log, total int64, err error) {
	tx, err := applyErrorLogFilters(startTimestamp, endTimestamp, modelName, username, tokenName, userId, channel, group, requestId, keyword, errorType, statusCode, allowedUserIds)
	if err != nil {
		return nil, 0, err
	}

	err = tx.Count(&total).Error
	if err != nil {
		return nil, 0, err
	}
	err = tx.Order("logs.created_at DESC, logs.id DESC").Limit(num).Offset(startIdx).Find(&logs).Error
	if err != nil {
		return nil, 0, err
	}

	if err = fillLogChannelNames(logs); err != nil {
		return logs, total, err
	}
	return logs, total, nil
}

type ErrorLogGroup struct {
	UserId               int    `json:"user_id" gorm:"column:user_id"`
	Username             string `json:"username" gorm:"column:username"`
	ErrorCount           int64  `json:"error_count" gorm:"column:error_count"`
	LastErrorAt          int64  `json:"last_error_at" gorm:"column:last_error_at"`
	FirstErrorAt         int64  `json:"first_error_at" gorm:"column:first_error_at"`
	Status               string `json:"status" gorm:"-"`
	LastHandledAt        int64  `json:"last_handled_at" gorm:"-"`
	LastHandlerId        int    `json:"last_handler_id" gorm:"-"`
	LastHandlerName      string `json:"last_handler_name" gorm:"-"`
	HandledErrorCount    int64  `json:"handled_error_count" gorm:"-"`
	HandledLatestErrorAt int64  `json:"handled_latest_error_at" gorm:"-"`
}

const errorLogGroupColumns = "logs.user_id AS user_id, MAX(logs.username) AS username"

// GetGroupedErrorLogs aggregates error logs by user. Groups are keyed only by
// user_id, while username is the maximum username seen in the group. total is
// the number of matching user groups, not the number of error log rows.
func GetGroupedErrorLogs(startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, userId int, startIdx int, num int, channel int, group string, requestId string, keyword string, status string, errorType string, statusCode int, allowedUserIds []int) (groups []*ErrorLogGroup, total int64, err error) {
	tx, err := applyErrorLogFilters(startTimestamp, endTimestamp, modelName, username, tokenName, userId, channel, group, requestId, keyword, errorType, statusCode, allowedUserIds)
	if err != nil {
		return nil, 0, err
	}

	if status != "" {
		// Error logs live in LOG_DB while handling state lives in the main DB.
		// The log database may be independent from the main database (and may
		// even be ClickHouse), so a SQL JOIN across the two is not portable.
		// This is a two-stage filter instead: aggregate the latest error time
		// per user with every filter already applied in tx, load the matching
		// handling states from the main DB in batches, then decide in memory
		// which user groups belong to the requested status.
		var userLastErrors []struct {
			UserId      int   `gorm:"column:user_id"`
			LastErrorAt int64 `gorm:"column:last_error_at"`
		}
		err = tx.Select("logs.user_id AS user_id, MAX(logs.created_at) AS last_error_at").
			Group("logs.user_id").
			Scan(&userLastErrors).Error
		if err != nil {
			return nil, 0, err
		}

		// Keep the main-database IN lists below SQLite's parameter limit.
		const stateBatchSize = 500
		matchedUserIds := make([]int, 0, len(userLastErrors))
		for start := 0; start < len(userLastErrors); start += stateBatchSize {
			end := min(start+stateBatchSize, len(userLastErrors))
			batch := userLastErrors[start:end]
			userIds := make([]int, 0, len(batch))
			for _, aggregate := range batch {
				if aggregate.UserId > 0 {
					userIds = append(userIds, aggregate.UserId)
				}
			}

			states := make([]*ErrorUserHandlingState, 0, len(userIds))
			if len(userIds) > 0 {
				if err = DB.Where("user_id IN ?", userIds).Find(&states).Error; err != nil {
					return nil, 0, err
				}
			}
			stateMap := make(map[int]*ErrorUserHandlingState, len(states))
			for _, state := range states {
				stateMap[state.UserId] = state
			}

			for _, aggregate := range batch {
				// user_id=0 system errors can never be marked handled, so they
				// only satisfy the pending status.
				state := stateMap[aggregate.UserId]
				switch {
				case status == ErrorHandlingStatusPending && state == nil:
					matchedUserIds = append(matchedUserIds, aggregate.UserId)
				case status == ErrorHandlingStatusCompleted && state != nil && aggregate.LastErrorAt <= state.LastHandledAt:
					matchedUserIds = append(matchedUserIds, aggregate.UserId)
				case status == "reopened" && state != nil && aggregate.LastErrorAt > state.LastHandledAt:
					matchedUserIds = append(matchedUserIds, aggregate.UserId)
				}
			}
		}

		if len(matchedUserIds) == 0 {
			return make([]*ErrorLogGroup, 0), 0, nil
		}
		condition, args := errorLogUserIdInCondition(matchedUserIds)
		tx = tx.Where(condition, args...)
	}

	countQuery := tx.Select("logs.user_id").Group("logs.user_id")
	var count struct {
		Count int64 `gorm:"column:count"`
	}
	err = LOG_DB.Table("(?) AS grouped_error_logs", countQuery).Select("COUNT(*) AS count").Scan(&count).Error
	if err != nil {
		return nil, 0, err
	}
	total = count.Count

	err = tx.Select(errorLogGroupColumns + ", COUNT(*) AS error_count, MAX(logs.created_at) AS last_error_at, MIN(logs.created_at) AS first_error_at").
		Group("logs.user_id").
		Order("last_error_at DESC, user_id ASC").
		Limit(num).
		Offset(startIdx).
		Scan(&groups).Error
	if err != nil {
		return nil, 0, err
	}
	if err = fillErrorLogGroupHandling(groups); err != nil {
		return nil, 0, err
	}
	return groups, total, nil
}

const (
	errorLogGroupScanLimit       = 20000
	errorLogGroupUserLimit       = 100
	errorLogGroupValueLimit      = 10
	errorLogGroupStateBatchSize  = 500
	errorLogGroupSampleRuneLimit = 300
	errorLogSignatureSeparator   = "\x1f"

	errorHandlingStatusReopened = "reopened"
)

// ErrorLogErrorGroupUser is one user's error aggregate inside an error group.
type ErrorLogErrorGroupUser struct {
	UserId          int    `json:"user_id"`
	Username        string `json:"username"`
	ErrorCount      int64  `json:"error_count"`
	FirstErrorAt    int64  `json:"first_error_at"`
	LastErrorAt     int64  `json:"last_error_at"`
	Status          string `json:"status"`
	LastHandledAt   int64  `json:"last_handled_at"`
	LastHandlerName string `json:"last_handler_name"`
}

// ErrorLogErrorGroup is one error signature aggregate. Signature combines
// error_type, error_code and status_code with the unit separator rune.
type ErrorLogErrorGroup struct {
	Signature      string                    `json:"signature"`
	ErrorType      string                    `json:"error_type"`
	ErrorCode      string                    `json:"error_code"`
	StatusCode     int                       `json:"status_code"`
	ErrorCount     int64                     `json:"error_count"`
	UserCount      int                       `json:"user_count"`
	FirstErrorAt   int64                     `json:"first_error_at"`
	LastErrorAt    int64                     `json:"last_error_at"`
	Models         []string                  `json:"models"`
	RequestPaths   []string                  `json:"request_paths"`
	SampleContent  string                    `json:"sample_content"`
	Users          []*ErrorLogErrorGroupUser `json:"users"`
	UsersTruncated bool                      `json:"users_truncated"`
}

type errorLogGroupRow struct {
	UserId    int    `gorm:"column:user_id"`
	Username  string `gorm:"column:username"`
	CreatedAt int64  `gorm:"column:created_at"`
	ModelName string `gorm:"column:model_name"`
	Content   string `gorm:"column:content"`
	Other     string `gorm:"column:other"`
}

// GetErrorLogsGroupedByError aggregates error logs by error signature in Go.
// Grouping cannot be pushed down to SQL because error_type, error_code and
// status_code live in the JSON text column logs.other, and the log database may
// be independent or ClickHouse. Only the most recent 20000 matching logs are
// scanned; truncated reports whether older rows were dropped.
func GetErrorLogsGroupedByError(startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, userId int, startIdx int, num int, channel int, group string, requestId string, keyword string, errorType string, statusCode int, allowedUserIds []int) (groups []*ErrorLogErrorGroup, total int64, truncated bool, err error) {
	tx, err := applyErrorLogFilters(startTimestamp, endTimestamp, modelName, username, tokenName, userId, channel, group, requestId, keyword, errorType, statusCode, allowedUserIds)
	if err != nil {
		return nil, 0, false, err
	}

	var rows []errorLogGroupRow
	err = tx.Select("logs.user_id, logs.username, logs.created_at, logs.model_name, logs.content, logs.other").
		Order("logs.created_at DESC, logs.id DESC").
		Limit(errorLogGroupScanLimit + 1).
		Find(&rows).Error
	if err != nil {
		return nil, 0, false, err
	}
	if len(rows) > errorLogGroupScanLimit {
		truncated = true
		rows = rows[:errorLogGroupScanLimit]
	}

	groupMap := make(map[string]*ErrorLogErrorGroup)
	groupUsers := make(map[string]map[int]*ErrorLogErrorGroupUser)
	for _, row := range rows {
		otherMap, parseErr := common.StrToMap(row.Other)
		if parseErr != nil {
			otherMap = nil
		}

		logErrorType := "unknown"
		if value, ok := otherMap["error_type"].(string); ok && value != "" {
			logErrorType = value
		}
		logErrorCode := ""
		if value, ok := otherMap["error_code"].(string); ok {
			logErrorCode = value
		}
		logStatusCode := 0
		switch value := otherMap["status_code"].(type) {
		case float64:
			logStatusCode = int(value)
		case int:
			logStatusCode = value
		case string:
			logStatusCode, _ = strconv.Atoi(value)
		}
		signature := logErrorType + errorLogSignatureSeparator + logErrorCode + errorLogSignatureSeparator + strconv.Itoa(logStatusCode)

		group := groupMap[signature]
		if group == nil {
			sampleContent := row.Content
			if runes := []rune(sampleContent); len(runes) > errorLogGroupSampleRuneLimit {
				sampleContent = string(runes[:errorLogGroupSampleRuneLimit])
			}
			group = &ErrorLogErrorGroup{
				Signature:     signature,
				ErrorType:     logErrorType,
				ErrorCode:     logErrorCode,
				StatusCode:    logStatusCode,
				FirstErrorAt:  row.CreatedAt,
				LastErrorAt:   row.CreatedAt,
				Models:        make([]string, 0, 1),
				RequestPaths:  make([]string, 0, 1),
				SampleContent: sampleContent,
				Users:         make([]*ErrorLogErrorGroupUser, 0, 1),
			}
			groupMap[signature] = group
			groupUsers[signature] = make(map[int]*ErrorLogErrorGroupUser)
		}
		group.ErrorCount++
		if row.CreatedAt > group.LastErrorAt {
			group.LastErrorAt = row.CreatedAt
		}
		if row.CreatedAt < group.FirstErrorAt {
			group.FirstErrorAt = row.CreatedAt
		}
		if row.ModelName != "" && len(group.Models) < errorLogGroupValueLimit && !slices.Contains(group.Models, row.ModelName) {
			group.Models = append(group.Models, row.ModelName)
		}
		if requestPath, ok := otherMap["request_path"].(string); ok && requestPath != "" && len(group.RequestPaths) < errorLogGroupValueLimit && !slices.Contains(group.RequestPaths, requestPath) {
			group.RequestPaths = append(group.RequestPaths, requestPath)
		}

		users := groupUsers[signature]
		user := users[row.UserId]
		if user == nil {
			user = &ErrorLogErrorGroupUser{
				UserId:       row.UserId,
				Username:     row.Username,
				FirstErrorAt: row.CreatedAt,
				LastErrorAt:  row.CreatedAt,
				Status:       ErrorHandlingStatusPending,
			}
			users[row.UserId] = user
		}
		user.ErrorCount++
		if row.CreatedAt > user.LastErrorAt {
			user.LastErrorAt = row.CreatedAt
		}
		if row.CreatedAt < user.FirstErrorAt {
			user.FirstErrorAt = row.CreatedAt
		}
		if user.Username == "" && row.Username != "" {
			user.Username = row.Username
		}
	}

	groups = make([]*ErrorLogErrorGroup, 0, len(groupMap))
	for signature, group := range groupMap {
		users := groupUsers[signature]
		for _, user := range users {
			group.Users = append(group.Users, user)
		}
		slices.SortFunc(group.Users, func(a, b *ErrorLogErrorGroupUser) int {
			if a.LastErrorAt != b.LastErrorAt {
				return cmp.Compare(b.LastErrorAt, a.LastErrorAt)
			}
			return cmp.Compare(a.UserId, b.UserId)
		})
		group.UserCount = len(group.Users)
		if len(group.Users) > errorLogGroupUserLimit {
			group.Users = group.Users[:errorLogGroupUserLimit]
			group.UsersTruncated = true
		}
		groups = append(groups, group)
	}
	slices.SortFunc(groups, func(a, b *ErrorLogErrorGroup) int {
		if a.LastErrorAt != b.LastErrorAt {
			return cmp.Compare(b.LastErrorAt, a.LastErrorAt)
		}
		if a.ErrorCount != b.ErrorCount {
			return cmp.Compare(b.ErrorCount, a.ErrorCount)
		}
		return strings.Compare(a.Signature, b.Signature)
	})

	total = int64(len(groups))
	if startIdx < 0 {
		startIdx = 0
	}
	if startIdx < len(groups) && num > 0 {
		groups = groups[startIdx:min(startIdx+num, len(groups))]
	} else {
		groups = make([]*ErrorLogErrorGroup, 0)
	}

	if err = fillErrorLogErrorGroupUserHandling(groups); err != nil {
		return nil, 0, false, err
	}
	return groups, total, truncated, nil
}

// fillErrorLogErrorGroupUserHandling fills handling state for the users of the
// groups on the current page. Users without a state, and user_id=0 system
// errors, stay pending. Errors newer than the last handling are reopened.
func fillErrorLogErrorGroupUserHandling(groups []*ErrorLogErrorGroup) error {
	userIds := make([]int, 0)
	seenUserIds := make(map[int]struct{})
	for _, group := range groups {
		for _, user := range group.Users {
			user.Status = ErrorHandlingStatusPending
			if user.UserId <= 0 {
				continue
			}
			if _, ok := seenUserIds[user.UserId]; ok {
				continue
			}
			seenUserIds[user.UserId] = struct{}{}
			userIds = append(userIds, user.UserId)
		}
	}
	if len(userIds) == 0 {
		return nil
	}

	stateMap := make(map[int]*ErrorUserHandlingState, len(userIds))
	for start := 0; start < len(userIds); start += errorLogGroupStateBatchSize {
		end := min(start+errorLogGroupStateBatchSize, len(userIds))
		var states []*ErrorUserHandlingState
		if err := DB.Where("user_id IN ?", userIds[start:end]).Find(&states).Error; err != nil {
			return err
		}
		for _, state := range states {
			stateMap[state.UserId] = state
		}
	}

	for _, group := range groups {
		for _, user := range group.Users {
			if user.UserId <= 0 {
				continue
			}
			state := stateMap[user.UserId]
			if state == nil {
				continue
			}
			user.LastHandledAt = state.LastHandledAt
			user.LastHandlerName = state.LastHandlerName
			if user.LastErrorAt <= state.LastHandledAt {
				user.Status = ErrorHandlingStatusCompleted
			} else {
				user.Status = errorHandlingStatusReopened
			}
		}
	}
	return nil
}

func GetUserLogs(userId int, logType int, startTimestamp int64, endTimestamp int64, modelName string, tokenName string, startIdx int, num int, group string, requestId string) (logs []*Log, total int64, err error) {
	var tx *gorm.DB
	if logType == LogTypeUnknown {
		tx = LOG_DB.Where("logs.user_id = ?", userId)
	} else {
		tx = LOG_DB.Where("logs.user_id = ? and logs.type = ?", userId, logType)
	}

	if tx, err = applyExplicitLogTextFilter(tx, "logs.model_name", modelName); err != nil {
		return nil, 0, err
	}
	if tokenName != "" {
		tx = tx.Where("logs.token_name = ?", tokenName)
	}
	if requestId != "" {
		tx = tx.Where("logs.request_id = ?", requestId)
	}
	if startTimestamp != 0 {
		tx = tx.Where("logs.created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("logs.created_at <= ?", endTimestamp)
	}
	if group != "" {
		tx = tx.Where("logs."+logGroupCol+" = ?", group)
	}
	err = tx.Model(&Log{}).Limit(logSearchCountLimit).Count(&total).Error
	if err != nil {
		common.SysError("failed to count user logs: " + err.Error())
		return nil, 0, errors.New("查询日志失败")
	}
	err = tx.Order("logs.id desc").Limit(num).Offset(startIdx).Find(&logs).Error
	if err != nil {
		common.SysError("failed to search user logs: " + err.Error())
		return nil, 0, errors.New("查询日志失败")
	}

	formatUserLogs(logs, startIdx)
	return logs, total, err
}

type Stat struct {
	Quota int `json:"quota"`
	Rpm   int `json:"rpm"`
	Tpm   int `json:"tpm"`
}

func SumUsedQuota(logType int, startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, channel int, group string) (stat Stat, err error) {
	tx := LOG_DB.Table("logs").Select("sum(quota) quota")

	// 为rpm和tpm创建单独的查询
	rpmTpmQuery := LOG_DB.Table("logs").Select("count(*) rpm, sum(prompt_tokens) + sum(completion_tokens) tpm")

	if tx, err = applyExplicitLogTextFilter(tx, "username", username); err != nil {
		return stat, err
	}
	if rpmTpmQuery, err = applyExplicitLogTextFilter(rpmTpmQuery, "username", username); err != nil {
		return stat, err
	}
	if tokenName != "" {
		tx = tx.Where("token_name = ?", tokenName)
		rpmTpmQuery = rpmTpmQuery.Where("token_name = ?", tokenName)
	}
	if startTimestamp != 0 {
		tx = tx.Where("created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("created_at <= ?", endTimestamp)
	}
	if tx, err = applyExplicitLogTextFilter(tx, "model_name", modelName); err != nil {
		return stat, err
	}
	if rpmTpmQuery, err = applyExplicitLogTextFilter(rpmTpmQuery, "model_name", modelName); err != nil {
		return stat, err
	}
	if channel != 0 {
		tx = tx.Where("channel_id = ?", channel)
		rpmTpmQuery = rpmTpmQuery.Where("channel_id = ?", channel)
	}
	if group != "" {
		tx = tx.Where(logGroupCol+" = ?", group)
		rpmTpmQuery = rpmTpmQuery.Where(logGroupCol+" = ?", group)
	}

	tx = tx.Where("type = ?", LogTypeConsume)
	rpmTpmQuery = rpmTpmQuery.Where("type = ?", LogTypeConsume)

	// 只统计最近60秒的rpm和tpm
	rpmTpmQuery = rpmTpmQuery.Where("created_at >= ?", time.Now().Add(-60*time.Second).Unix())

	// 执行查询
	if err := tx.Scan(&stat).Error; err != nil {
		common.SysError("failed to query log stat: " + err.Error())
		return stat, errors.New("查询统计数据失败")
	}
	if err := rpmTpmQuery.Scan(&stat).Error; err != nil {
		common.SysError("failed to query rpm/tpm stat: " + err.Error())
		return stat, errors.New("查询统计数据失败")
	}

	return stat, nil
}

func SumUsedToken(logType int, startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string) (token int) {
	tx := LOG_DB.Table("logs").Select(dbx.CoalesceExpr("sum(prompt_tokens)", "0") + " + " + dbx.CoalesceExpr("sum(completion_tokens)", "0"))
	if username != "" {
		tx = tx.Where("username = ?", username)
	}
	if tokenName != "" {
		tx = tx.Where("token_name = ?", tokenName)
	}
	if startTimestamp != 0 {
		tx = tx.Where("created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("created_at <= ?", endTimestamp)
	}
	if modelName != "" {
		tx = tx.Where("model_name = ?", modelName)
	}
	tx.Where("type = ?", LogTypeConsume).Scan(&token)
	return token
}

func DeleteOldLog(ctx context.Context, targetTimestamp int64, limit int) (int64, error) {
	var total int64 = 0

	for {
		if nil != ctx.Err() {
			return total, ctx.Err()
		}

		result := LOG_DB.Where("created_at < ?", targetTimestamp).Limit(limit).Delete(&Log{})
		if nil != result.Error {
			return total, result.Error
		}

		total += result.RowsAffected

		if result.RowsAffected < int64(limit) {
			break
		}
	}

	return total, nil
}

func DeleteOldUsageLogs(ctx context.Context, targetTimestamp int64, batchSize int) (UsageLogCleanupResult, error) {
	return DeleteOldUsageLogsWithProgress(ctx, targetTimestamp, batchSize, nil)
}

func DeleteOldUsageLogsWithProgress(ctx context.Context, targetTimestamp int64, batchSize int, progress func(UsageLogCleanupResult)) (UsageLogCleanupResult, error) {
	if batchSize <= 0 {
		batchSize = 1000
	}
	result := UsageLogCleanupResult{
		Cutoff:    targetTimestamp,
		BatchSize: batchSize,
	}

	for {
		if err := ctx.Err(); err != nil {
			return result, err
		}

		var ids []int
		err := LOG_DB.WithContext(ctx).
			Model(&Log{}).
			Where("type IN ? AND created_at < ?", []int{LogTypeConsume, LogTypeError}, targetTimestamp).
			Order("created_at asc, id asc").
			Limit(batchSize).
			Pluck("id", &ids).Error
		if err != nil {
			return result, err
		}
		if len(ids) == 0 {
			break
		}

		deleteResult := LOG_DB.WithContext(ctx).
			Where("type IN ? AND created_at < ? AND id IN ?", []int{LogTypeConsume, LogTypeError}, targetTimestamp, ids).
			Delete(&Log{})
		if deleteResult.Error != nil {
			return result, deleteResult.Error
		}
		result.DeletedCount += deleteResult.RowsAffected
		result.Batches++
		if progress != nil {
			progress(result)
		}

		if len(ids) < batchSize || deleteResult.RowsAffected == 0 {
			break
		}
	}

	return result, nil
}
