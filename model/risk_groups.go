package model

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
)

const (
	riskSharedIPMinUsers  = 2
	riskSharedIPUserLimit = 50
)

// RiskOverview aggregates risk-control counters without scanning logs.
type RiskOverview struct {
	TrackedUsers     int64 `json:"tracked_users"`
	TrackedIPs       int64 `json:"tracked_ips"`
	SharedIPGroups   int64 `json:"shared_ip_groups"`
	InviterCount     int64 `json:"inviter_count"`
	ActiveRecords24h int64 `json:"active_records_24h"`
}

// RiskSharedIPUser is the compact user projection shown under one shared IP.
type RiskSharedIPUser struct {
	Id          int    `json:"id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Email       string `json:"email"`
	Status      int    `json:"status"`
	Quota       int    `json:"quota"`
}

// RiskSharedIPItem is one shared-IP aggregation row.
type RiskSharedIPItem struct {
	Ip          string             `json:"ip"`
	UserCount   int64              `json:"user_count"`
	RecordCount int64              `json:"record_count"`
	BannedCount int64              `json:"banned_count"`
	FirstSeenAt int64              `json:"first_seen_at"`
	LastSeenAt  int64              `json:"last_seen_at"`
	Users       []RiskSharedIPUser `json:"users" gorm:"-"`
}

// RiskInviterItem is one inviter aggregation row.
type RiskInviterItem struct {
	InviterId          int                `json:"inviter_id"`
	Username           string             `json:"username"`
	DisplayName        string             `json:"display_name"`
	Email              string             `json:"email"`
	Status             int                `json:"status"`
	Quota              int                `json:"quota"`
	InviteeCount       int64              `json:"invitee_count"`
	BannedInviteeCount int64              `json:"banned_invitee_count"`
	CreatedAt          int64              `json:"created_at"`
	LastInviteAt       int64              `json:"last_invite_at"`
	Invitees           []RiskSharedIPUser `json:"invitees" gorm:"-"`
}

// riskBannedUserCountExpr counts the ordinary, non-deleted users of a group
// whose status is disabled. It is used inside HAVING so ban_state filtering
// happens before the groups are materialized for pagination.
const riskBannedUserCountExpr = "COUNT(DISTINCT CASE WHEN user_id IN (" +
	"SELECT id FROM users WHERE deleted_at IS NULL AND role = ? AND status = ?" +
	") THEN user_id END)"

// riskEligibleUserCountExpr counts the ordinary, non-deleted users of a group.
const riskEligibleUserCountExpr = "COUNT(DISTINCT CASE WHEN user_id IN (" +
	"SELECT id FROM users WHERE deleted_at IS NULL AND role = ?" +
	") THEN user_id END)"

// riskKeywordUserCondition renders the ApplyUserSearchConditions keyword
// predicate with an explicit users alias so it can be used inside EXISTS
// subqueries without ambiguous column names.
func riskKeywordUserCondition(alias, keyword string) (string, []any) {
	like := "%" + keyword + "%"
	if keywordInt, err := strconv.Atoi(keyword); err == nil {
		return fmt.Sprintf("(%s.id = ? OR %s.username LIKE ? OR %s.email LIKE ? OR %s.display_name LIKE ?)", alias, alias, alias, alias),
			[]any{keywordInt, like, like, like}
	}
	return fmt.Sprintf("(%s.username LIKE ? OR %s.email LIKE ? OR %s.display_name LIKE ?)", alias, alias, alias),
		[]any{like, like, like}
}

func normalizeRiskPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

// GetRiskOverview returns the aggregate counters shown on the risk overview.
func GetRiskOverview() (*RiskOverview, error) {
	overview := &RiskOverview{}

	var ipAggregate struct {
		TrackedUsers int64 `gorm:"column:tracked_users"`
		TrackedIPs   int64 `gorm:"column:tracked_ips"`
	}
	if err := DB.Table("user_ip_records").
		Select("COUNT(DISTINCT user_id) AS tracked_users, COUNT(DISTINCT ip) AS tracked_ips").
		Scan(&ipAggregate).Error; err != nil {
		return nil, err
	}
	overview.TrackedUsers = ipAggregate.TrackedUsers
	overview.TrackedIPs = ipAggregate.TrackedIPs

	sharedIPQuery := DB.Table("user_ip_records").
		Select("ip").
		Group("ip").
		Having("COUNT(DISTINCT user_id) >= ?", riskSharedIPMinUsers)
	var sharedAggregate struct {
		Count int64 `gorm:"column:count"`
	}
	if err := DB.Table("(?) AS t", sharedIPQuery).
		Select("COUNT(*) AS count").
		Scan(&sharedAggregate).Error; err != nil {
		return nil, err
	}
	overview.SharedIPGroups = sharedAggregate.Count

	if err := DB.Model(&User{}).
		Where("inviter_id > 0").
		Distinct("inviter_id").
		Count(&overview.InviterCount).Error; err != nil {
		return nil, err
	}

	var activeAggregate struct {
		Count int64 `gorm:"column:count"`
	}
	if err := DB.Table("user_ip_records").
		Where("last_seen_at >= ?", common.GetTimestamp()-86400).
		Select("COUNT(*) AS count").
		Scan(&activeAggregate).Error; err != nil {
		return nil, err
	}
	overview.ActiveRecords24h = activeAggregate.Count
	return overview, nil
}

// GetRiskSharedIPs lists IPs used by at least minUsers distinct users.
func GetRiskSharedIPs(ip, keyword, banState string, minUsers int, active24h bool, sortBy, order string, page, pageSize int) ([]*RiskSharedIPItem, int64, error) {
	if minUsers < riskSharedIPMinUsers {
		minUsers = riskSharedIPMinUsers
	}
	page, pageSize = normalizeRiskPage(page, pageSize)
	items := make([]*RiskSharedIPItem, 0)

	base := DB.Table("user_ip_records").
		Select("ip, COUNT(DISTINCT user_id) AS user_count, COUNT(*) AS record_count, MIN(first_seen_at) AS first_seen_at, MAX(last_seen_at) AS last_seen_at").
		Group("ip").
		Having("COUNT(DISTINCT user_id) >= ?", minUsers)
	switch banState {
	case "has_banned":
		base = base.Having(riskBannedUserCountExpr+" > 0", common.RoleCommonUser, common.UserStatusDisabled)
	case "all_banned":
		base = base.Having(riskBannedUserCountExpr+" > 0", common.RoleCommonUser, common.UserStatusDisabled).
			Having(riskBannedUserCountExpr+" = "+riskEligibleUserCountExpr,
				common.RoleCommonUser, common.UserStatusDisabled, common.RoleCommonUser)
	}
	if active24h {
		base = base.Having("MAX(last_seen_at) >= ?", common.GetTimestamp()-86400)
	}

	outer := DB.Table("(?) AS t", base)
	if ip != "" {
		outer = outer.Where("t.ip LIKE ?", "%"+ip+"%")
	}
	if keyword != "" {
		condition, args := riskKeywordUserCondition("u2", keyword)
		args = append([]any{"%" + keyword + "%"}, args...)
		outer = outer.Where("(t.ip LIKE ? OR EXISTS (SELECT 1 FROM user_ip_records r2 JOIN users u2 ON u2.id = r2.user_id AND u2.deleted_at IS NULL WHERE r2.ip = t.ip AND "+condition+"))", args...)
	}

	var total int64
	if err := outer.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return items, 0, nil
	}

	order = strings.ToLower(strings.TrimSpace(order))
	if order != "asc" && order != "desc" {
		order = "desc"
	}
	sortColumn := "t.user_count"
	switch sortBy {
	case "last_seen_at":
		sortColumn = "t.last_seen_at"
	case "first_seen_at":
		sortColumn = "t.first_seen_at"
	case "ip":
		sortColumn = "t.ip"
	}
	orderClause := sortColumn + " " + strings.ToUpper(order)
	if sortColumn != "t.last_seen_at" {
		orderClause += ", t.last_seen_at DESC"
	}
	if sortColumn != "t.ip" {
		orderClause += ", t.ip ASC"
	}

	err := outer.
		Select("t.ip AS ip, t.user_count AS user_count, t.record_count AS record_count, t.first_seen_at AS first_seen_at, t.last_seen_at AS last_seen_at").
		Order(orderClause).
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Scan(&items).Error
	if err != nil {
		return nil, 0, err
	}
	if len(items) == 0 {
		return items, total, nil
	}

	ips := make([]string, 0, len(items))
	for _, item := range items {
		ips = append(ips, item.Ip)
	}

	var bannedRows []struct {
		Ip          string `gorm:"column:ip"`
		BannedCount int64  `gorm:"column:banned_count"`
	}
	if err := DB.Table("user_ip_records AS r").
		Select("r.ip AS ip, COUNT(DISTINCT CASE WHEN u.status = ? THEN u.id END) AS banned_count", common.UserStatusDisabled).
		Joins("JOIN users u ON u.id = r.user_id").
		Where("r.ip IN ?", ips).
		Where("u.deleted_at IS NULL AND u.role = ?", common.RoleCommonUser).
		Group("r.ip").
		Scan(&bannedRows).Error; err != nil {
		return nil, 0, err
	}

	var userRows []struct {
		Ip          string `gorm:"column:ip"`
		Id          int    `gorm:"column:id"`
		Username    string `gorm:"column:username"`
		DisplayName string `gorm:"column:display_name"`
		Email       string `gorm:"column:email"`
		Status      int    `gorm:"column:status"`
		Quota       int    `gorm:"column:quota"`
	}
	if err := DB.Table("user_ip_records AS r").
		Select("r.ip AS ip, u.id AS id, u.username AS username, u.display_name AS display_name, u.email AS email, u.status AS status, u.quota AS quota").
		Joins("JOIN users u ON u.id = r.user_id").
		Where("r.ip IN ?", ips).
		Where("u.deleted_at IS NULL").
		Where("(SELECT COUNT(*) FROM user_ip_records r4 WHERE r4.ip = r.ip AND r4.user_id < r.user_id) < ?", riskSharedIPUserLimit).
		Order("r.ip ASC, u.id ASC").
		Scan(&userRows).Error; err != nil {
		return nil, 0, err
	}

	bannedMap := make(map[string]int64, len(bannedRows))
	for _, row := range bannedRows {
		bannedMap[row.Ip] = row.BannedCount
	}
	userMap := make(map[string][]RiskSharedIPUser, len(items))
	for _, row := range userRows {
		userMap[row.Ip] = append(userMap[row.Ip], RiskSharedIPUser{
			Id:          row.Id,
			Username:    row.Username,
			DisplayName: row.DisplayName,
			Email:       row.Email,
			Status:      row.Status,
			Quota:       row.Quota,
		})
	}
	for _, item := range items {
		item.BannedCount = bannedMap[item.Ip]
		item.Users = userMap[item.Ip]
		if item.Users == nil {
			item.Users = make([]RiskSharedIPUser, 0)
		}
	}
	return items, total, nil
}

// GetRiskInviters lists inviters with aggregated invitee counters.
func GetRiskInviters(keyword, banState string, minInvites int, sortBy, order string, page, pageSize int) ([]*RiskInviterItem, int64, error) {
	if minInvites < 1 {
		minInvites = 1
	}
	page, pageSize = normalizeRiskPage(page, pageSize)
	items := make([]*RiskInviterItem, 0)

	base := DB.Table("users AS invitee").
		Select("inviter.id AS inviter_id, inviter.username AS username, inviter.display_name AS display_name, inviter.email AS email, inviter.status AS status, inviter.quota AS quota, inviter.created_at AS created_at, COUNT(*) AS invitee_count, COALESCE(SUM(CASE WHEN invitee.status = ? THEN 1 ELSE 0 END), 0) AS banned_invitee_count, MAX(invitee.created_at) AS last_invite_at", common.UserStatusDisabled).
		Joins("JOIN users AS inviter ON inviter.id = invitee.inviter_id").
		Where("invitee.inviter_id > 0").
		Where("invitee.deleted_at IS NULL").
		Where("inviter.deleted_at IS NULL").
		Group("inviter.id, inviter.username, inviter.display_name, inviter.email, inviter.status, inviter.quota, inviter.created_at")
	if minInvites > 1 {
		base = base.Having("COUNT(*) >= ?", minInvites)
	}
	if keyword != "" {
		condition, args := riskKeywordUserCondition("inviter", keyword)
		base = base.Where(condition, args...)
	}
	if banState == "disabled" {
		base = base.Where("inviter.status = ?", common.UserStatusDisabled)
	}

	outer := DB.Table("(?) AS t", base)
	var total int64
	if err := outer.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return items, 0, nil
	}

	order = strings.ToLower(strings.TrimSpace(order))
	if order != "asc" && order != "desc" {
		order = "desc"
	}
	sortColumn := "t.invitee_count"
	switch sortBy {
	case "created_at":
		sortColumn = "t.created_at"
	case "id":
		sortColumn = "t.inviter_id"
	}
	orderClause := sortColumn + " " + strings.ToUpper(order)
	if sortColumn != "t.inviter_id" {
		orderClause += ", t.inviter_id ASC"
	}

	err := outer.
		Select("t.inviter_id AS inviter_id, t.username AS username, t.display_name AS display_name, t.email AS email, t.status AS status, t.quota AS quota, t.invitee_count AS invitee_count, t.banned_invitee_count AS banned_invitee_count, t.created_at AS created_at, t.last_invite_at AS last_invite_at").
		Order(orderClause).
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Scan(&items).Error
	if err != nil {
		return nil, 0, err
	}
	for _, item := range items {
		if err := DB.Model(&User{}).
			Select("id, username, display_name, email, status, quota").
			Where("inviter_id = ? AND role = ?", item.InviterId, common.RoleCommonUser).
			Order("id DESC").
			Limit(3).
			Find(&item.Invitees).Error; err != nil {
			return nil, 0, err
		}
		if item.Invitees == nil {
			item.Invitees = make([]RiskSharedIPUser, 0)
		}
	}
	return items, total, nil
}

// GetRiskInviterInvitees lists the ordinary users invited by one inviter.
func GetRiskInviterInvitees(inviterId, page, pageSize int) ([]*RiskUserItem, int64, error) {
	items := make([]*RiskUserItem, 0)
	if inviterId <= 0 {
		return items, 0, nil
	}
	page, pageSize = normalizeRiskPage(page, pageSize)

	query := DB.Model(&User{}).
		Where("users.inviter_id = ? AND users.role = ?", inviterId, common.RoleCommonUser)
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return items, 0, nil
	}

	selectColumns := "users.id, users.username, users.display_name, users.email, users.status, users.role, " +
		"users.quota, users.used_quota, users.request_count, users.created_at, users.last_api_activity_at, " +
		"users.inviter_id, users.last_ip, users.last_ip_at, users." + riskGroupColumn()
	if err := query.
		Select(selectColumns).
		Order("users.id DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&items).Error; err != nil {
		return nil, 0, err
	}
	if err := hydrateRiskUserItems(items); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// ResolveRiskInviterBatchUserIDs collects the direct ordinary invitees of an
// inviter, optionally prepending the inviter itself for the batch update.
func ResolveRiskInviterBatchUserIDs(inviterId int, includeInviter bool) ([]int, error) {
	if inviterId <= 0 {
		return make([]int, 0), nil
	}
	ids := make([]int, 0)
	if err := DB.Model(&User{}).
		Where("inviter_id = ? AND role = ?", inviterId, common.RoleCommonUser).
		Order("id ASC").
		Pluck("id", &ids).Error; err != nil {
		return nil, err
	}
	if includeInviter {
		ids = append([]int{inviterId}, ids...)
	}
	return UniquePositiveUserIDs(ids), nil
}
