package model

import (
	"errors"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ErrorHandlingStatusCompleted = "completed"
	ErrorHandlingStatusPending   = "pending"
)

// ErrorUserHandlingState is the latest handling state for one error user.
type ErrorUserHandlingState struct {
	Id                       int    `json:"id"`
	UserId                   int    `json:"user_id" gorm:"uniqueIndex"`
	LastHandledAt            int64  `json:"last_handled_at" gorm:"bigint"`
	LastHandlerId            int    `json:"last_handler_id"`
	LastHandlerName          string `json:"last_handler_name"`
	LastHandledErrorCount    int64  `json:"last_handled_error_count" gorm:"bigint"`
	LastHandledLatestErrorAt int64  `json:"last_handled_latest_error_at" gorm:"bigint"`
	CreatedAt                int64  `json:"created_at" gorm:"bigint"`
	UpdatedAt                int64  `json:"updated_at" gorm:"bigint"`
}

// ErrorUserHandlingHistory records every handling action, including repeats.
type ErrorUserHandlingHistory struct {
	Id            int    `json:"id"`
	UserId        int    `json:"user_id" gorm:"index"`
	HandlerId     int    `json:"handler_id"`
	HandlerName   string `json:"handler_name"`
	HandledAt     int64  `json:"handled_at" gorm:"bigint;index"`
	ErrorCount    int64  `json:"error_count" gorm:"bigint"`
	LatestErrorAt int64  `json:"latest_error_at" gorm:"bigint"`
	Note          string `json:"note" gorm:"type:text"`
	CreatedAt     int64  `json:"created_at" gorm:"bigint"`
}

func getErrorLogAggregate(userId int) (count int64, latest int64, err error) {
	var aggregate struct {
		Count  int64 `gorm:"column:count"`
		Latest int64 `gorm:"column:latest"`
	}
	startTimestamp, endTimestamp := clampErrorLogTimeRange(0, 0)
	err = LOG_DB.Model(&Log{}).
		Select("COUNT(*) AS count, COALESCE(MAX(created_at), 0) AS latest").
		Where("type = ? AND user_id = ? AND created_at >= ? AND created_at <= ?", LogTypeError, userId, startTimestamp, endTimestamp).
		Scan(&aggregate).Error
	if err != nil {
		return 0, 0, err
	}
	return aggregate.Count, aggregate.Latest, nil
}

// MarkErrorUserHandled marks the current error set of a user as handled. It
// upserts the user state and always appends a new history row.
func MarkErrorUserHandled(userId int, handlerId int, handlerName string, note string) (*ErrorUserHandlingState, error) {
	if userId <= 0 {
		return nil, errors.New("无效的用户 ID")
	}
	errorCount, latestErrorAt, err := getErrorLogAggregate(userId)
	if err != nil {
		return nil, err
	}
	if errorCount == 0 {
		return nil, errors.New("该用户没有错误日志")
	}

	now := common.GetTimestamp()
	err = DB.Transaction(func(tx *gorm.DB) error {
		return writeErrorUserHandlingRecords(tx, userId, handlerId, handlerName, note, errorCount, latestErrorAt, now)
	})
	if err != nil {
		return nil, err
	}

	var result ErrorUserHandlingState
	if err := DB.Where("user_id = ?", userId).First(&result).Error; err != nil {
		return nil, err
	}
	return &result, nil
}

// writeErrorUserHandlingRecords upserts the latest state and appends one
// history row for a single user handling action.
func writeErrorUserHandlingRecords(tx *gorm.DB, userId int, handlerId int, handlerName string, note string, errorCount int64, latestErrorAt int64, handledAt int64) error {
	state := &ErrorUserHandlingState{
		UserId:                   userId,
		LastHandledAt:            handledAt,
		LastHandlerId:            handlerId,
		LastHandlerName:          handlerName,
		LastHandledErrorCount:    errorCount,
		LastHandledLatestErrorAt: latestErrorAt,
		CreatedAt:                handledAt,
		UpdatedAt:                handledAt,
	}
	history := &ErrorUserHandlingHistory{
		UserId:        userId,
		HandlerId:     handlerId,
		HandlerName:   handlerName,
		HandledAt:     handledAt,
		ErrorCount:    errorCount,
		LatestErrorAt: latestErrorAt,
		Note:          note,
		CreatedAt:     handledAt,
	}

	if err := tx.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.Assignments(map[string]any{
			"last_handled_at":              handledAt,
			"last_handler_id":              handlerId,
			"last_handler_name":            handlerName,
			"last_handled_error_count":     errorCount,
			"last_handled_latest_error_at": latestErrorAt,
			"updated_at":                   handledAt,
		}),
	}).Create(state).Error; err != nil {
		return err
	}
	return tx.Create(history).Error
}

// MarkErrorUsersHandled marks the current error sets of multiple users as
// handled in one all-or-nothing operation. Aggregates are read before the
// transaction starts, so a user without errors leaves every user untouched.
func MarkErrorUsersHandled(userIds []int, handlerId int, handlerName string, note string) ([]int, error) {
	uniqueUserIds := make([]int, 0, len(userIds))
	seen := make(map[int]struct{}, len(userIds))
	for _, userId := range userIds {
		if userId <= 0 {
			return nil, errors.New("无效的用户 ID")
		}
		if _, ok := seen[userId]; ok {
			continue
		}
		seen[userId] = struct{}{}
		uniqueUserIds = append(uniqueUserIds, userId)
	}
	if len(uniqueUserIds) == 0 {
		return nil, errors.New("用户列表不能为空")
	}

	errorCounts := make([]int64, 0, len(uniqueUserIds))
	latestErrorAts := make([]int64, 0, len(uniqueUserIds))
	for _, userId := range uniqueUserIds {
		errorCount, latestErrorAt, err := getErrorLogAggregate(userId)
		if err != nil {
			return nil, err
		}
		if errorCount == 0 {
			return nil, errors.New("该用户没有错误日志")
		}
		errorCounts = append(errorCounts, errorCount)
		latestErrorAts = append(latestErrorAts, latestErrorAt)
	}

	now := common.GetTimestamp()
	err := DB.Transaction(func(tx *gorm.DB) error {
		for i, userId := range uniqueUserIds {
			if err := writeErrorUserHandlingRecords(tx, userId, handlerId, handlerName, note, errorCounts[i], latestErrorAts[i], now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return uniqueUserIds, nil
}

// GetErrorUserHandlingState returns nil when the user has never been handled.
func GetErrorUserHandlingState(userId int) (*ErrorUserHandlingState, error) {
	var state ErrorUserHandlingState
	err := DB.Where("user_id = ?", userId).First(&state).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &state, nil
}

func GetErrorUserHandlingHistory(userId int, offset int, limit int) ([]*ErrorUserHandlingHistory, int64, error) {
	items := make([]*ErrorUserHandlingHistory, 0)
	query := DB.Model(&ErrorUserHandlingHistory{}).Where("user_id = ?", userId)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if err := query.Order("handled_at desc, id desc").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// fillErrorLogGroupHandling fills handling state into grouped error users.
// Groups without a state, or with errors newer than the last handling, stay
// pending. user_id=0 system errors always stay pending.
func fillErrorLogGroupHandling(groups []*ErrorLogGroup) error {
	userIds := make([]int, 0, len(groups))
	for _, group := range groups {
		group.Status = ErrorHandlingStatusPending
		if group.UserId > 0 {
			userIds = append(userIds, group.UserId)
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
		if group.UserId <= 0 {
			continue
		}
		state := stateMap[group.UserId]
		if state == nil {
			continue
		}
		group.LastHandledAt = state.LastHandledAt
		group.LastHandlerId = state.LastHandlerId
		group.LastHandlerName = state.LastHandlerName
		group.HandledErrorCount = state.LastHandledErrorCount
		group.HandledLatestErrorAt = state.LastHandledLatestErrorAt
		if group.LastErrorAt <= state.LastHandledAt {
			group.Status = ErrorHandlingStatusCompleted
		}
	}
	return nil
}
