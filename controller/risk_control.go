package controller

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"github.com/gin-gonic/gin"
)

const (
	riskBatchUserLimit     = 2000
	riskBatchIPUserLimit   = 5000
	riskBatchFilterLimit   = 30000
	riskFilterCollectLimit = 1000
)

type riskUserBatchStatusRequest struct {
	Action  string `json:"action"`
	UserIDs []int  `json:"user_ids"`
	Reason  string `json:"reason"`
}

type riskIPBatchStatusRequest struct {
	Action string `json:"action"`
	Ip     string `json:"ip"`
	Reason string `json:"reason"`
}

type riskFilterBatchStatusRequest struct {
	model.RiskFilter
	BoundaryId    int    `json:"boundary_id"`
	ExpectedCount int64  `json:"expected_count"`
	Reason        string `json:"reason"`
}

type riskInviterBatchStatusRequest struct {
	Action         string `json:"action"`
	IncludeInviter bool   `json:"include_inviter"`
	Reason         string `json:"reason"`
}

type riskIPHistoryItem struct {
	Ip          string `json:"ip"`
	FirstSeenAt int64  `json:"first_seen_at"`
	LastSeenAt  int64  `json:"last_seen_at"`
}

func riskBadRequest(c *gin.Context, message string) {
	c.JSON(http.StatusBadRequest, gin.H{
		"success": false,
		"message": message,
	})
}

func requireRiskReason(c *gin.Context, reason string) (string, bool) {
	normalized, err := model.ValidateRiskReason(reason)
	if err != nil {
		riskBadRequest(c, err.Error())
		return "", false
	}
	return normalized, true
}

func parseRiskQueryInt64(c *gin.Context, key string) (int64, error) {
	raw := c.Query(key)
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a unix timestamp", key)
	}
	return value, nil
}

// GetRiskUsers lists risk-control candidates with search and IP filters.
func GetRiskUsers(c *gin.Context) {
	status, _ := strconv.Atoi(c.Query("status"))
	lastIPFrom, err := parseRiskQueryInt64(c, "last_ip_from")
	if err != nil {
		riskBadRequest(c, err.Error())
		return
	}
	lastIPTo, err := parseRiskQueryInt64(c, "last_ip_to")
	if err != nil {
		riskBadRequest(c, err.Error())
		return
	}

	pageInfo := common.GetPageQuery(c)
	items, total, err := model.GetRiskUsers(
		c.Query("keyword"),
		c.Query("group"),
		c.Query("ip"),
		status,
		lastIPFrom,
		lastIPTo,
		pageInfo.Page,
		pageInfo.PageSize,
	)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}

// GetRiskUserIPs returns the recent IP history of one user.
func GetRiskUserIPs(c *gin.Context) {
	userId, err := strconv.Atoi(c.Param("id"))
	if err != nil || userId <= 0 {
		riskBadRequest(c, "invalid user id")
		return
	}
	records, err := model.GetUserIPHistory(userId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	items := make([]riskIPHistoryItem, 0, len(records))
	for _, record := range records {
		items = append(items, riskIPHistoryItem{
			Ip:          record.Ip,
			FirstSeenAt: record.FirstSeenAt,
			LastSeenAt:  record.LastSeenAt,
		})
	}
	common.ApiSuccess(c, gin.H{"items": items})
}

// GetRiskIPSummary aggregates users and records observed for one IP.
func GetRiskIPSummary(c *gin.Context) {
	ip := c.Query("ip")
	if ip == "" {
		riskBadRequest(c, "ip is required")
		return
	}
	summary, err := model.GetRiskIPSummary(ip)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, summary)
}

// BatchRiskUserStatus disables or enables an explicitly selected user set.
func BatchRiskUserStatus(c *gin.Context) {
	var req riskUserBatchStatusRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		riskBadRequest(c, "invalid request body")
		return
	}

	reason, ok := requireRiskReason(c, req.Reason)
	if !ok {
		return
	}

	userIds := model.UniquePositiveUserIDs(req.UserIDs)
	if len(userIds) == 0 {
		riskBadRequest(c, "user_ids is required")
		return
	}
	if len(userIds) > riskBatchUserLimit {
		riskBadRequest(c, fmt.Sprintf("selected %d users, exceeds the limit of %d", len(userIds), riskBatchUserLimit))
		return
	}

	scopeJson, err := common.Marshal(map[string]any{"source": "user_ids"})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	result, err := model.BatchUpdateUserStatus(
		c.GetInt("id"),
		c.GetInt("role"),
		req.Action,
		userIds,
		reason,
		string(scopeJson),
		0,
	)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRiskControlCache()
	common.ApiSuccess(c, result)
}

// BatchRiskIPStatus disables or enables all users observed with one IP.
func BatchRiskIPStatus(c *gin.Context) {
	var req riskIPBatchStatusRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		riskBadRequest(c, "invalid request body")
		return
	}
	reason, ok := requireRiskReason(c, req.Reason)
	if !ok {
		return
	}

	ip := strings.TrimSpace(req.Ip)
	if ip == "" {
		riskBadRequest(c, "ip is required")
		return
	}

	userIds, err := model.ResolveRiskUserIDsByIP(ip)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	userIds = model.UniquePositiveUserIDs(userIds)
	if len(userIds) == 0 {
		riskBadRequest(c, "ip did not match any users")
		return
	}
	if len(userIds) > riskBatchIPUserLimit {
		riskBadRequest(c, fmt.Sprintf("ip matched %d users, exceeds the limit of %d", len(userIds), riskBatchIPUserLimit))
		return
	}

	scopeJson, err := common.Marshal(map[string]any{"ip": ip})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	result, err := model.BatchUpdateUserStatus(
		c.GetInt("id"),
		c.GetInt("role"),
		req.Action,
		userIds,
		reason,
		string(scopeJson),
		0,
	)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRiskControlCache()
	common.ApiSuccess(c, result)
}

// PreviewRiskFilter returns the candidate window, matched scope and sample.
func PreviewRiskFilter(c *gin.Context) {
	var filter model.RiskFilter
	if err := common.DecodeJson(c.Request.Body, &filter); err != nil {
		riskBadRequest(c, "invalid request body")
		return
	}
	preview, err := model.PreviewRiskFilter(filter)
	if err != nil {
		riskBadRequest(c, err.Error())
		return
	}
	common.ApiSuccess(c, preview)
}

// BatchRiskFilterStatus applies the filter after verifying its expected count.
func BatchRiskFilterStatus(c *gin.Context) {
	var req riskFilterBatchStatusRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		riskBadRequest(c, "invalid request body")
		return
	}
	reason, ok := requireRiskReason(c, req.Reason)
	if !ok {
		return
	}
	if err := model.ValidateRiskFilter(req.RiskFilter); err != nil {
		riskBadRequest(c, err.Error())
		return
	}
	if req.RiskFilter.Status == 0 {
		req.RiskFilter.Status = common.UserStatusEnabled
	}

	boundaryId := req.BoundaryId
	hasBoundary := boundaryId > 0
	if !hasBoundary {
		preview, err := model.PreviewRiskFilter(req.RiskFilter)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		boundaryId = preview.BoundaryId
		hasBoundary = preview.BoundaryId > 0
	}

	matchedCount, err := model.CountRiskFilterMatches(req.RiskFilter, boundaryId, hasBoundary)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if matchedCount == 0 {
		riskBadRequest(c, "filter matched no users")
		return
	}
	if matchedCount != req.ExpectedCount {
		c.JSON(http.StatusConflict, gin.H{
			"success": false,
			"message": "matched user count changed, refresh the preview",
			"data":    gin.H{"new_count": matchedCount},
		})
		return
	}
	if matchedCount > riskBatchFilterLimit {
		riskBadRequest(c, fmt.Sprintf("matched %d users, exceeds the limit of %d", matchedCount, riskBatchFilterLimit))
		return
	}

	allIds := make([]int, 0, matchedCount)
	afterId := 0
	for len(allIds) < int(matchedCount) {
		ids, err := model.GetRiskFilterUserIDsBatch(req.RiskFilter, boundaryId, hasBoundary, afterId, riskFilterCollectLimit)
		if err != nil {
			common.ApiError(c, err)
			return
		}
		if len(ids) == 0 {
			break
		}
		allIds = append(allIds, ids...)
		afterId = ids[len(ids)-1]
	}
	if len(allIds) > int(matchedCount) {
		allIds = allIds[:matchedCount]
	}
	if len(allIds) == 0 {
		riskBadRequest(c, "filter matched no users")
		return
	}

	scopeJson, err := common.Marshal(req.RiskFilter)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	result, err := model.BatchUpdateUserStatus(
		c.GetInt("id"),
		c.GetInt("role"),
		model.RiskActionDisable,
		allIds,
		reason,
		string(scopeJson),
		boundaryId,
	)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRiskControlCache()
	common.ApiSuccess(c, result)
}

// RevokeRiskBanBatch restores users disabled by a previous batch.
func RevokeRiskBanBatch(c *gin.Context) {
	batchId, err := strconv.Atoi(c.Param("id"))
	if err != nil || batchId <= 0 {
		riskBadRequest(c, "invalid batch id")
		return
	}
	result, err := model.RevokeUserBanBatch(c.GetInt("id"), batchId)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRiskControlCache()
	common.ApiSuccess(c, result)
}

// ListRiskBanBatches returns the batch audit trail.
func ListRiskBanBatches(c *gin.Context) {
	pageInfo := common.GetPageQuery(c)
	batches, total, err := model.ListUserBanBatches(pageInfo.Page, pageInfo.PageSize)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(batches)
	common.ApiSuccess(c, pageInfo)
}

// GetRiskOverview returns aggregate counters for the risk-control overview.
func GetRiskOverview(c *gin.Context) {
	overview, err := service.GetRiskOverviewCached()
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, overview)
}

// GetRiskSharedIPs lists IPs used by multiple users.
func GetRiskSharedIPs(c *gin.Context) {
	minUsers, _ := strconv.Atoi(c.Query("min_users"))
	pageInfo := common.GetPageQuery(c)
	items, total, err := service.GetRiskSharedIPsCached(
		c.Query("ip"),
		c.Query("keyword"),
		c.Query("ban_state"),
		minUsers,
		c.Query("active_24h") == "true",
		c.Query("sort_by"),
		c.Query("order"),
		pageInfo.Page,
		pageInfo.PageSize,
	)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}

// GetRiskInviters lists inviters with invitee counters.
func GetRiskInviters(c *gin.Context) {
	minInvites, _ := strconv.Atoi(c.Query("min_invites"))
	pageInfo := common.GetPageQuery(c)
	items, total, err := service.GetRiskInvitersCached(
		c.Query("keyword"),
		c.Query("ban_state"),
		minInvites,
		c.Query("sort_by"),
		c.Query("order"),
		pageInfo.Page,
		pageInfo.PageSize,
	)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}

// GetRiskInviterInvitees lists the users directly invited by one inviter.
func GetRiskInviterInvitees(c *gin.Context) {
	inviterId, err := strconv.Atoi(c.Param("id"))
	if err != nil || inviterId <= 0 {
		riskBadRequest(c, "invalid inviter id")
		return
	}
	pageInfo := common.GetPageQuery(c)
	items, total, err := model.GetRiskInviterInvitees(inviterId, pageInfo.Page, pageInfo.PageSize)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	pageInfo.SetTotal(int(total))
	pageInfo.SetItems(items)
	common.ApiSuccess(c, pageInfo)
}

// BatchRiskInviterStatus disables or enables the invitees of one inviter.
func BatchRiskInviterStatus(c *gin.Context) {
	inviterId, err := strconv.Atoi(c.Param("id"))
	if err != nil || inviterId <= 0 {
		riskBadRequest(c, "invalid inviter id")
		return
	}

	var req riskInviterBatchStatusRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		riskBadRequest(c, "invalid request body")
		return
	}
	if req.Action != model.RiskActionDisable && req.Action != model.RiskActionEnable {
		riskBadRequest(c, "action must be disable or enable")
		return
	}
	reason, ok := requireRiskReason(c, req.Reason)
	if !ok {
		return
	}

	userIds, err := model.ResolveRiskInviterBatchUserIDs(inviterId, req.IncludeInviter)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if len(userIds) == 0 {
		riskBadRequest(c, "inviter has no invitees")
		return
	}
	if len(userIds) > riskBatchIPUserLimit {
		riskBadRequest(c, fmt.Sprintf("inviter matched %d users, exceeds the limit of %d", len(userIds), riskBatchIPUserLimit))
		return
	}

	scopeJson, err := common.Marshal(map[string]any{
		"inviter_id":      inviterId,
		"include_inviter": req.IncludeInviter,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	result, err := model.BatchUpdateUserStatus(
		c.GetInt("id"),
		c.GetInt("role"),
		req.Action,
		userIds,
		reason,
		string(scopeJson),
		0,
	)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	service.InvalidateRiskControlCache()
	common.ApiSuccess(c, result)
}
