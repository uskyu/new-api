package model

import (
	"errors"
	"fmt"

	"github.com/QuantumNous/new-api/common"

	"gorm.io/gorm"
)

// RiskUserItem is the minimal user projection returned by the risk-control list.
type RiskUserItem struct {
	Id                int    `json:"id"`
	Username          string `json:"username"`
	DisplayName       string `json:"display_name"`
	Email             string `json:"email"`
	Status            int    `json:"status"`
	Role              int    `json:"role"`
	Group             string `json:"group"`
	Quota             int    `json:"quota"`
	UsedQuota         int    `json:"used_quota"`
	RequestCount      int    `json:"request_count"`
	CreatedAt         int64  `json:"created_at"`
	LastAPIActivityAt int64  `json:"last_api_activity_at"`
	InviterId         int    `json:"inviter_id"`
	LastIp            string `json:"last_ip"`
	LastIpAt          int64  `json:"last_ip_at"`
	IpCount           int64  `json:"ip_count"`
	IsAgent           bool   `json:"is_agent"`
	RechargeCount     int64  `json:"recharge_count"`
	HasRecharged      bool   `json:"has_recharged"`
}

// RiskIPSummary aggregates IP activity without loading individual records.
type RiskIPSummary struct {
	Ip          string `json:"ip"`
	UserCount   int64  `json:"user_count"`
	RecordCount int64  `json:"record_count"`
	FirstSeenAt int64  `json:"first_seen_at"`
	LastSeenAt  int64  `json:"last_seen_at"`
}

// RiskFilter is the batch-selection snapshot used for preview and execution.
type RiskFilter struct {
	WindowLimit  int    `json:"window_limit"`
	Order        string `json:"order"`
	BalanceOp    string `json:"balance_op"`
	BalanceQuota int    `json:"balance_quota"`
	Recharge     string `json:"recharge"`
	Status       int    `json:"status"`
}

// RiskFilterPreview describes the effect of a filter before it is applied.
type RiskFilterPreview struct {
	CandidateCount      int64           `json:"candidate_count"`
	MatchedCount        int64           `json:"matched_count"`
	BalanceSum          int64           `json:"balance_sum"`
	NeverRechargedCount int64           `json:"never_recharged_count"`
	BoundaryId          int             `json:"boundary_id"`
	Sample              []*RiskUserItem `json:"sample"`
}

const riskFilterMaxWindowLimit = 30000

// riskGroupColumn falls back to the current dialect when commonGroupCol has
// not been initialized yet (for example in isolated model tests).
func riskGroupColumn() string {
	if commonGroupCol != "" {
		return commonGroupCol
	}
	if common.UsingPostgreSQL {
		return `"group"`
	}
	return "`group`"
}

// GetRiskUsers lists ordinary users with optional search, IP and activity filters.
func GetRiskUsers(keyword, group, ip string, status int, lastIPFrom, lastIPTo int64, page, pageSize int) ([]*RiskUserItem, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	query := DB.Model(&User{}).Where("users.role = ?", common.RoleCommonUser)
	query = ApplyUserSearchConditions(query, keyword, group)
	if status > 0 {
		query = query.Where("users.status = ?", status)
	}
	if ip != "" {
		query = query.Where("EXISTS (SELECT 1 FROM user_ip_records r WHERE r.user_id = users.id AND r.ip = ?)", ip)
	}
	if lastIPFrom > 0 {
		query = query.Where("users.last_ip_at >= ?", lastIPFrom)
	}
	if lastIPTo > 0 {
		query = query.Where("users.last_ip_at <= ?", lastIPTo)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	items := make([]*RiskUserItem, 0)
	if total == 0 {
		return items, 0, nil
	}

	selectColumns := "users.id, users.username, users.display_name, users.email, users.status, users.role, " +
		"users.quota, users.used_quota, users.request_count, users.created_at, users.last_api_activity_at, " +
		"users.inviter_id, users.last_ip, users.last_ip_at, users." + riskGroupColumn()
	query = query.Select(selectColumns).
		Order("users.last_ip_at DESC, users.id DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize)

	if err := query.Find(&items).Error; err != nil {
		return nil, 0, err
	}

	if err := hydrateRiskUserItems(items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// hydrateRiskUserItems fills per-page derived counters with one query per source.
func hydrateRiskUserItems(items []*RiskUserItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]int, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.Id)
	}

	var ipCounts []struct {
		UserId  int   `gorm:"column:user_id"`
		IpCount int64 `gorm:"column:ip_count"`
	}
	if err := DB.Table("user_ip_records").
		Select("user_id, COUNT(*) AS ip_count").
		Where("user_id IN ?", ids).
		Group("user_id").
		Scan(&ipCounts).Error; err != nil {
		return err
	}

	var agentUserIds []int
	if err := DB.Model(&AgentProfile{}).
		Where("user_id IN ? AND status = ?", ids, AgentStatusEnabled).
		Pluck("user_id", &agentUserIds).Error; err != nil {
		return err
	}

	var topUpCounts []struct {
		UserId        int   `gorm:"column:user_id"`
		RechargeCount int64 `gorm:"column:recharge_count"`
	}
	if err := DB.Table("top_ups").
		Select("user_id, COUNT(*) AS recharge_count").
		Where("user_id IN ? AND status = ? AND money > 0", ids, common.TopUpStatusSuccess).
		Group("user_id").
		Scan(&topUpCounts).Error; err != nil {
		return err
	}

	var redemptionCounts []struct {
		UsedUserId    int   `gorm:"column:used_user_id"`
		RechargeCount int64 `gorm:"column:recharge_count"`
	}
	if err := DB.Table("redemptions").
		Select("used_user_id, COUNT(*) AS recharge_count").
		Where("used_user_id IN ? AND status = ?", ids, common.RedemptionCodeStatusUsed).
		Group("used_user_id").
		Scan(&redemptionCounts).Error; err != nil {
		return err
	}

	ipCountMap := make(map[int]int64, len(ipCounts))
	for _, row := range ipCounts {
		ipCountMap[row.UserId] = row.IpCount
	}
	agentMap := make(map[int]bool, len(agentUserIds))
	for _, userId := range agentUserIds {
		agentMap[userId] = true
	}
	rechargeMap := make(map[int]int64, len(topUpCounts)+len(redemptionCounts))
	for _, row := range topUpCounts {
		rechargeMap[row.UserId] += row.RechargeCount
	}
	for _, row := range redemptionCounts {
		rechargeMap[row.UsedUserId] += row.RechargeCount
	}

	for _, item := range items {
		item.IpCount = ipCountMap[item.Id]
		item.IsAgent = agentMap[item.Id]
		item.RechargeCount = rechargeMap[item.Id]
		item.HasRecharged = item.RechargeCount > 0
	}
	return nil
}

// GetUserIPHistory returns the most recent IP records for one user.
func GetUserIPHistory(userId int) ([]UserIPRecord, error) {
	records := make([]UserIPRecord, 0)
	if userId <= 0 {
		return records, nil
	}
	err := DB.Where("user_id = ?", userId).
		Order("last_seen_at DESC, id DESC").
		Limit(200).
		Find(&records).Error
	return records, err
}

// GetRiskIPSummary aggregates usage of a single IP address.
func GetRiskIPSummary(ip string) (*RiskIPSummary, error) {
	summary := &RiskIPSummary{Ip: ip}
	var row struct {
		UserCount   int64 `gorm:"column:user_count"`
		RecordCount int64 `gorm:"column:record_count"`
		FirstSeenAt int64 `gorm:"column:first_seen_at"`
		LastSeenAt  int64 `gorm:"column:last_seen_at"`
	}
	err := DB.Table("user_ip_records").
		Select("COUNT(DISTINCT user_id) AS user_count, COUNT(*) AS record_count, COALESCE(MIN(first_seen_at), 0) AS first_seen_at, COALESCE(MAX(last_seen_at), 0) AS last_seen_at").
		Where("ip = ?", ip).
		Scan(&row).Error
	if err != nil {
		return nil, err
	}
	summary.UserCount = row.UserCount
	summary.RecordCount = row.RecordCount
	summary.FirstSeenAt = row.FirstSeenAt
	summary.LastSeenAt = row.LastSeenAt
	return summary, nil
}

const riskGroupBatchUserLimit = 5000

var ErrRiskGroupBatchTooLarge = fmt.Errorf("matched user count exceeds the limit of %d", riskGroupBatchUserLimit)

// ResolveRiskUserIDsByIP returns the entire batch or an error, never a prefix.
func ResolveRiskUserIDsByIP(ip string) ([]int, error) {
	ids := make([]int, 0)
	if ip == "" {
		return ids, nil
	}
	if err := DB.Table("user_ip_records").
		Where("ip = ? AND user_id > 0", ip).
		Distinct().Order("user_id ASC").Limit(riskGroupBatchUserLimit+1).
		Pluck("user_id", &ids).Error; err != nil {
		return nil, err
	}
	if len(ids) > riskGroupBatchUserLimit {
		return nil, ErrRiskGroupBatchTooLarge
	}
	return ids, nil
}

// normalizeRiskFilter validates a filter and applies the documented status default.
func normalizeRiskFilter(f RiskFilter) (RiskFilter, error) {
	if f.WindowLimit < 1 || f.WindowLimit > riskFilterMaxWindowLimit {
		return f, fmt.Errorf("window_limit must be between 1 and %d", riskFilterMaxWindowLimit)
	}
	if f.Order != "asc" && f.Order != "desc" {
		return f, errors.New("order must be asc or desc")
	}
	if f.BalanceOp != "none" && f.BalanceOp != "lt" && f.BalanceOp != "gt" {
		return f, errors.New("balance_op must be none, lt or gt")
	}
	if f.Recharge != "all" && f.Recharge != "never" && f.Recharge != "has" {
		return f, errors.New("recharge must be all, never or has")
	}
	if f.Status == 0 {
		f.Status = common.UserStatusEnabled
	}
	if f.Status != common.UserStatusEnabled && f.Status != common.UserStatusDisabled {
		return f, fmt.Errorf("status must be %d or %d", common.UserStatusEnabled, common.UserStatusDisabled)
	}
	return f, nil
}

// ValidateRiskFilter exposes filter validation to the controller.
func ValidateRiskFilter(f RiskFilter) error {
	_, err := normalizeRiskFilter(f)
	return err
}

// resolveRiskFilterBoundary locates the last user of the requested id window.
func resolveRiskFilterBoundary(f RiskFilter) (boundaryId int, hasBoundary bool, candidateCount int64, err error) {
	order := "id ASC"
	if f.Order == "desc" {
		order = "id DESC"
	}
	var ids []int
	err = DB.Model(&User{}).
		Where("role = ?", common.RoleCommonUser).
		Order(order).
		Limit(1).
		Offset(f.WindowLimit-1).
		Pluck("id", &ids).Error
	if err != nil {
		return 0, false, 0, err
	}

	windowQuery := DB.Model(&User{}).Where("role = ?", common.RoleCommonUser)
	if len(ids) == 1 {
		boundaryId = ids[0]
		hasBoundary = true
		if f.Order == "asc" {
			windowQuery = windowQuery.Where("id <= ?", boundaryId)
		} else {
			windowQuery = windowQuery.Where("id >= ?", boundaryId)
		}
	}
	if err = windowQuery.Count(&candidateCount).Error; err != nil {
		return 0, false, 0, err
	}
	return boundaryId, hasBoundary, candidateCount, nil
}

func applyNeverRechargedConditions(query *gorm.DB) *gorm.DB {
	return query.
		Where("NOT EXISTS (SELECT 1 FROM top_ups tu WHERE tu.user_id = users.id AND tu.status = ? AND tu.money > 0)", common.TopUpStatusSuccess).
		Where("NOT EXISTS (SELECT 1 FROM redemptions r WHERE r.used_user_id = users.id AND r.status = ?)", common.RedemptionCodeStatusUsed)
}

func applyHasRechargedConditions(query *gorm.DB) *gorm.DB {
	return query.Where("(EXISTS (SELECT 1 FROM top_ups tu WHERE tu.user_id = users.id AND tu.status = ? AND tu.money > 0) OR EXISTS (SELECT 1 FROM redemptions r WHERE r.used_user_id = users.id AND r.status = ?))",
		common.TopUpStatusSuccess, common.RedemptionCodeStatusUsed)
}

// buildRiskFilterQuery applies the snapshot window and all filter conditions.
func buildRiskFilterQuery(f RiskFilter, boundaryId int, hasBoundary bool) *gorm.DB {
	query := DB.Model(&User{}).Where("users.role = ?", common.RoleCommonUser)
	if hasBoundary {
		if f.Order == "asc" {
			query = query.Where("users.id <= ?", boundaryId)
		} else {
			query = query.Where("users.id >= ?", boundaryId)
		}
	}
	query = query.Where("users.status = ?", f.Status)
	switch f.BalanceOp {
	case "lt":
		query = query.Where("users.quota < ?", f.BalanceQuota)
	case "gt":
		query = query.Where("users.quota > ?", f.BalanceQuota)
	}
	switch f.Recharge {
	case "never":
		query = applyNeverRechargedConditions(query)
	case "has":
		query = applyHasRechargedConditions(query)
	}
	return query
}

// PreviewRiskFilter reports the scope and sample of a batch filter.
func PreviewRiskFilter(f RiskFilter) (*RiskFilterPreview, error) {
	f, err := normalizeRiskFilter(f)
	if err != nil {
		return nil, err
	}
	boundaryId, hasBoundary, candidateCount, err := resolveRiskFilterBoundary(f)
	if err != nil {
		return nil, err
	}

	var matchedCount int64
	if err := buildRiskFilterQuery(f, boundaryId, hasBoundary).Count(&matchedCount).Error; err != nil {
		return nil, err
	}

	var balanceAggregate struct {
		BalanceSum int64 `gorm:"column:balance_sum"`
	}
	if err := buildRiskFilterQuery(f, boundaryId, hasBoundary).
		Select("COALESCE(SUM(users.quota), 0) AS balance_sum").
		Scan(&balanceAggregate).Error; err != nil {
		return nil, err
	}

	// Never-recharged is computed from the same window and filter set as the
	// match count. When the filter already selects never-recharged users the
	// matched count is the answer, so the extra NOT EXISTS pass is skipped.
	neverRechargedCount := matchedCount
	if f.Recharge != "never" {
		if err := applyNeverRechargedConditions(buildRiskFilterQuery(f, boundaryId, hasBoundary)).
			Count(&neverRechargedCount).Error; err != nil {
			return nil, err
		}
	}

	order := "users.id ASC"
	if f.Order == "desc" {
		order = "users.id DESC"
	}
	sample := make([]*RiskUserItem, 0)
	selectColumns := "users.id, users.username, users.display_name, users.email, users.status, users.role, " +
		"users.quota, users.used_quota, users.request_count, users.created_at, users.last_api_activity_at, " +
		"users.inviter_id, users.last_ip, users.last_ip_at, users." + riskGroupColumn()
	if err := buildRiskFilterQuery(f, boundaryId, hasBoundary).
		Select(selectColumns).
		Order(order).
		Limit(100).
		Find(&sample).Error; err != nil {
		return nil, err
	}
	if err := hydrateRiskUserItems(sample); err != nil {
		return nil, err
	}

	return &RiskFilterPreview{
		CandidateCount:      candidateCount,
		MatchedCount:        matchedCount,
		BalanceSum:          balanceAggregate.BalanceSum,
		NeverRechargedCount: neverRechargedCount,
		BoundaryId:          boundaryId,
		Sample:              sample,
	}, nil
}

// CountRiskFilterMatches re-counts a filter against an already agreed boundary.
func CountRiskFilterMatches(f RiskFilter, boundaryId int, hasBoundary bool) (int64, error) {
	f, err := normalizeRiskFilter(f)
	if err != nil {
		return 0, err
	}
	var count int64
	err = buildRiskFilterQuery(f, boundaryId, hasBoundary).Count(&count).Error
	return count, err
}

// GetRiskFilterUserIDsBatch returns one cursor page of ids in window order.
func GetRiskFilterUserIDsBatch(f RiskFilter, boundaryId int, hasBoundary bool, afterID, limit int) ([]int, error) {
	f, err := normalizeRiskFilter(f)
	if err != nil {
		return nil, err
	}
	if limit < 1 {
		limit = 1
	}
	if limit > riskFilterMaxWindowLimit {
		limit = riskFilterMaxWindowLimit
	}

	query := buildRiskFilterQuery(f, boundaryId, hasBoundary)
	if afterID > 0 {
		if f.Order == "asc" {
			query = query.Where("users.id > ?", afterID)
		} else {
			query = query.Where("users.id < ?", afterID)
		}
	} else if f.Order == "desc" && hasBoundary {
		query = query.Where("users.id >= ?", boundaryId)
	}
	order := "users.id ASC"
	if f.Order == "desc" {
		order = "users.id DESC"
	}
	ids := make([]int, 0)
	err = query.Order(order).Limit(limit).Pluck("users.id", &ids).Error
	return ids, err
}
