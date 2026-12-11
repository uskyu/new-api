package model

import (
	"cmp"
	"slices"
)

const (
	AgentErrorSummaryLevelPrimary   = "primary"
	AgentErrorSummaryLevelSecondary = "secondary"

	// agentErrorSummaryUserGroupLimit caps how many user error groups are
	// loaded for the whole-platform agent summary. The extra row detects
	// truncation without a second count query.
	agentErrorSummaryUserGroupLimit = 20000
	agentErrorSummaryBatchSize      = 500
)

// AgentErrorSummaryItem is one enabled agent's error handling overview for the
// rolling window. ErrorUserCount, ErrorCount and the status counters only
// include the agent's scoped users, and LastHandledAt/LastHandlerName describe
// the most recent handled user group in that scope. A primary agent's scope
// includes its enabled child agents' direct users; a secondary agent's scope
// contains only its own direct users.
type AgentErrorSummaryItem struct {
	AgentUserId       int    `json:"agent_user_id"`
	Username          string `json:"username"`
	DisplayName       string `json:"display_name"`
	Level             string `json:"level"`
	ParentAgentUserId int    `json:"parent_agent_user_id"`
	ChildAgentCount   int    `json:"child_agent_count"`
	ErrorUserCount    int    `json:"error_user_count"`
	ErrorCount        int64  `json:"error_count"`
	PendingCount      int    `json:"pending_count"`
	ReopenedCount     int    `json:"reopened_count"`
	CompletedCount    int    `json:"completed_count"`
	LastHandledAt     int64  `json:"last_handled_at"`
	LastHandlerName   string `json:"last_handler_name"`
}

// GetAgentErrorSummaries aggregates the rolling-window error handling state of
// enabled agents for the platform root. Agents without any scoped user error
// group are omitted. total is the number of returned agents; truncated reports
// that the underlying user-group scan hit its row cap.
func GetAgentErrorSummaries(startTimestamp int64, endTimestamp int64) ([]*AgentErrorSummaryItem, int64, bool, error) {
	if DB == nil || LOG_DB == nil {
		return make([]*AgentErrorSummaryItem, 0), 0, false, nil
	}

	var profiles []struct {
		UserId      int    `gorm:"column:user_id"`
		Username    string `gorm:"column:username"`
		DisplayName string `gorm:"column:display_name"`
	}
	err := DB.Table("agent_profiles AS ap").
		Select("ap.user_id AS user_id, COALESCE(u.username, '') AS username, COALESCE(u.display_name, '') AS display_name").
		Joins("LEFT JOIN users AS u ON u.id = ap.user_id").
		Where("ap.status = ? AND ap.user_id > 0", AgentStatusEnabled).
		Order("ap.user_id ASC").
		Scan(&profiles).Error
	if err != nil {
		return nil, 0, false, err
	}
	if len(profiles) == 0 {
		return make([]*AgentErrorSummaryItem, 0), 0, false, nil
	}

	agentByUserId := make(map[int]*AgentErrorSummaryItem, len(profiles))
	agentUserIds := make([]int, 0, len(profiles))
	for _, profile := range profiles {
		if _, exists := agentByUserId[profile.UserId]; exists {
			continue
		}
		agentByUserId[profile.UserId] = &AgentErrorSummaryItem{
			AgentUserId: profile.UserId,
			Username:    profile.Username,
			DisplayName: profile.DisplayName,
			Level:       AgentErrorSummaryLevelPrimary,
		}
		agentUserIds = append(agentUserIds, profile.UserId)
	}

	var relationships []AgentRelationship
	err = DB.Where("status = ? AND parent_agent_user_id > 0 AND child_agent_user_id > 0 AND parent_agent_user_id <> child_agent_user_id",
		AgentStatusEnabled).Find(&relationships).Error
	if err != nil {
		return nil, 0, false, err
	}

	parentByChildAgent := make(map[int]int)
	enabledChildrenByParent := make(map[int][]int)
	for _, relationship := range relationships {
		parentAgentId := relationship.ParentAgentUserId
		childAgentId := relationship.ChildAgentUserId
		if _, isEnabledChild := agentByUserId[childAgentId]; !isEnabledChild {
			continue
		}
		// Existing agent profile views treat any enabled relationship as the
		// child's parent, even when the parent profile is currently disabled.
		if _, exists := parentByChildAgent[childAgentId]; !exists {
			parentByChildAgent[childAgentId] = parentAgentId
		}
		if _, isEnabledParent := agentByUserId[parentAgentId]; !isEnabledParent {
			continue
		}
		enabledChildrenByParent[parentAgentId] = append(enabledChildrenByParent[parentAgentId], childAgentId)
	}
	for agentId, item := range agentByUserId {
		if parentAgentId, isSecondary := parentByChildAgent[agentId]; isSecondary {
			item.Level = AgentErrorSummaryLevelSecondary
			item.ParentAgentUserId = parentAgentId
		}
		item.ChildAgentCount = len(enabledChildrenByParent[agentId])
	}

	type downlineUser struct {
		Id          int    `gorm:"column:id"`
		InviterId   int    `gorm:"column:inviter_id"`
		Username    string `gorm:"column:username"`
		DisplayName string `gorm:"column:display_name"`
	}
	var downlineUsers []downlineUser
	for start := 0; start < len(agentUserIds); start += agentErrorSummaryBatchSize {
		end := min(start+agentErrorSummaryBatchSize, len(agentUserIds))
		var batchUsers []downlineUser
		err = DB.Table("users").
			Select("id, inviter_id, username, display_name").
			Where("inviter_id IN ? AND id > 0", agentUserIds[start:end]).
			Scan(&batchUsers).Error
		if err != nil {
			return nil, 0, false, err
		}
		downlineUsers = append(downlineUsers, batchUsers...)
	}

	directUsersByInviter := make(map[int][]int)
	for _, user := range downlineUsers {
		if user.Id <= 0 || user.InviterId <= 0 || user.Id == user.InviterId {
			continue
		}
		// Enabled agents are hierarchy nodes, not ordinary members of their
		// inviter's error scope.
		if _, isAgent := agentByUserId[user.Id]; isAgent {
			continue
		}
		directUsersByInviter[user.InviterId] = append(directUsersByInviter[user.InviterId], user.Id)
	}

	allowedUserIdsSet := make(map[int]struct{})
	scopedUserIdsByAgent := make(map[int][]int, len(agentByUserId))
	for agentId, item := range agentByUserId {
		inviterIds := []int{agentId}
		if item.Level == AgentErrorSummaryLevelPrimary {
			inviterIds = append(inviterIds, enabledChildrenByParent[agentId]...)
		}

		scopedUserIdsSet := make(map[int]struct{})
		for _, inviterId := range inviterIds {
			for _, userId := range directUsersByInviter[inviterId] {
				if userId <= 0 || userId == agentId {
					continue
				}
				if _, isAgent := agentByUserId[userId]; isAgent {
					continue
				}
				scopedUserIdsSet[userId] = struct{}{}
			}
		}
		scopedUserIds := make([]int, 0, len(scopedUserIdsSet))
		for userId := range scopedUserIdsSet {
			scopedUserIds = append(scopedUserIds, userId)
			allowedUserIdsSet[userId] = struct{}{}
		}
		slices.Sort(scopedUserIds)
		scopedUserIdsByAgent[agentId] = scopedUserIds
	}

	if len(allowedUserIdsSet) == 0 {
		return make([]*AgentErrorSummaryItem, 0), 0, false, nil
	}
	allowedUserIds := make([]int, 0, len(allowedUserIdsSet))
	for userId := range allowedUserIdsSet {
		allowedUserIds = append(allowedUserIds, userId)
	}
	slices.Sort(allowedUserIds)

	groups, total, err := GetGroupedErrorLogs(startTimestamp, endTimestamp, "", "", "", -1, 0,
		agentErrorSummaryUserGroupLimit+1, 0, "", "", "", "", "", 0, allowedUserIds)
	if err != nil {
		return nil, 0, false, err
	}
	truncated := total > agentErrorSummaryUserGroupLimit

	groupByUserId := make(map[int]*ErrorLogGroup, len(groups))
	for _, group := range groups {
		groupByUserId[group.UserId] = group
	}

	items := make([]*AgentErrorSummaryItem, 0, len(agentByUserId))
	for agentId, item := range agentByUserId {
		for _, userId := range scopedUserIdsByAgent[agentId] {
			group := groupByUserId[userId]
			if group == nil {
				continue
			}
			item.ErrorUserCount++
			item.ErrorCount += group.ErrorCount
			// The grouped-by-user fill leaves reopened groups on pending, so
			// derive the three-state result from the raw timestamps here.
			switch {
			case group.LastHandledAt <= 0:
				item.PendingCount++
			case group.LastErrorAt > group.LastHandledAt:
				item.ReopenedCount++
			default:
				item.CompletedCount++
			}
			if group.LastHandledAt > item.LastHandledAt {
				item.LastHandledAt = group.LastHandledAt
				item.LastHandlerName = group.LastHandlerName
			}
		}
		if item.ErrorUserCount > 0 {
			items = append(items, item)
		}
	}

	slices.SortFunc(items, func(a, b *AgentErrorSummaryItem) int {
		if a.Level != b.Level {
			if a.Level == AgentErrorSummaryLevelPrimary {
				return -1
			}
			return 1
		}
		if a.ErrorCount != b.ErrorCount {
			return cmp.Compare(b.ErrorCount, a.ErrorCount)
		}
		return cmp.Compare(a.AgentUserId, b.AgentUserId)
	})
	return items, int64(len(items)), truncated, nil
}
