package model

import (
	"errors"
	"slices"

	"gorm.io/gorm"
)

var (
	// ErrAgentNotEnabled is returned when the current user has no enabled
	// AgentProfile and therefore cannot use agent-scoped error APIs.
	ErrAgentNotEnabled = errors.New("current user is not an enabled agent")
	// ErrAgentUserOutOfScope is returned when a target user is not one of the
	// current agent's direct users or a direct user of its enabled child agents.
	ErrAgentUserOutOfScope = errors.New("user is outside the agent error scope")
)

// AgentErrorScope is the fixed two-level user scope for an enabled agent:
// the agent's own direct users plus the direct users of its enabled child
// agents. System user 0 and the agent itself are never part of the scope.
type AgentErrorScope struct {
	AgentUserId int
	UserIds     []int
	userIdSet   map[int]struct{}
}

// ContainsUserId reports whether userId is inside the resolved scope.
func (s *AgentErrorScope) ContainsUserId(userId int) bool {
	if s == nil || userId <= 0 {
		return false
	}
	if s.userIdSet != nil {
		_, ok := s.userIdSet[userId]
		return ok
	}
	return slices.Contains(s.UserIds, userId)
}

// ResolveAgentErrorScope validates that agentUserId belongs to an enabled
// agent and resolves the two-level user scope. The returned IDs are positive,
// deduplicated and sorted ascending so callers can build stable cache keys.
func ResolveAgentErrorScope(agentUserId int) (*AgentErrorScope, error) {
	if agentUserId <= 0 || DB == nil {
		return nil, ErrAgentNotEnabled
	}

	var profile AgentProfile
	err := DB.Where("user_id = ? AND status = ?", agentUserId, AgentStatusEnabled).First(&profile).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAgentNotEnabled
	}
	if err != nil {
		return nil, err
	}

	userIds := make(map[int]struct{})
	collectScopedUserIds := func(inviterIds []int) error {
		if len(inviterIds) == 0 {
			return nil
		}
		var directUserIds []int
		if err := DB.Model(&User{}).
			Where("inviter_id IN ? AND id > 0 AND id <> ?", inviterIds, agentUserId).
			Pluck("id", &directUserIds).Error; err != nil {
			return err
		}
		for _, userId := range directUserIds {
			if userId > 0 && userId != agentUserId {
				userIds[userId] = struct{}{}
			}
		}
		return nil
	}

	if err := collectScopedUserIds([]int{agentUserId}); err != nil {
		return nil, err
	}

	var childAgentIds []int
	if err := DB.Model(&AgentRelationship{}).
		Joins("JOIN agent_profiles AS child_profiles ON child_profiles.user_id = agent_relationships.child_agent_user_id").
		Where("agent_relationships.parent_agent_user_id = ? AND agent_relationships.status = ? AND child_profiles.status = ?",
			agentUserId, AgentStatusEnabled, AgentStatusEnabled).
		Pluck("agent_relationships.child_agent_user_id", &childAgentIds).Error; err != nil {
		return nil, err
	}
	childAgentIds = slices.DeleteFunc(childAgentIds, func(childAgentId int) bool {
		return childAgentId <= 0 || childAgentId == agentUserId
	})
	if err := collectScopedUserIds(childAgentIds); err != nil {
		return nil, err
	}

	scope := &AgentErrorScope{
		AgentUserId: agentUserId,
		UserIds:     make([]int, 0, len(userIds)),
		userIdSet:   userIds,
	}
	for userId := range userIds {
		scope.UserIds = append(scope.UserIds, userId)
	}
	slices.Sort(scope.UserIds)
	return scope, nil
}

// AgentErrorScopedUser is the deliberately minimal user profile exposed to an
// agent. It excludes quota, usage counters and redemption-code data.
type AgentErrorScopedUser struct {
	Id                 int    `json:"id"`
	Username           string `json:"username"`
	DisplayName        string `json:"display_name"`
	Email              string `json:"email"`
	Status             int    `json:"status"`
	Group              string `json:"group"`
	CreatedAt          int64  `json:"created_at"`
	LastAPIActivityAt  int64  `json:"last_api_activity_at"`
	InviterId          int    `json:"inviter_id"`
	InviterUsername    string `json:"inviter_username"`
	InviterDisplayName string `json:"inviter_display_name"`
}

// GetAgentErrorScopedUser returns the basic profile of a user inside the
// resolved scope. Users outside the scope are reported as out of scope so
// callers can return 403 without disclosing whether the account exists.
func GetAgentErrorScopedUser(scope *AgentErrorScope, userId int) (*AgentErrorScopedUser, error) {
	if scope == nil || !scope.ContainsUserId(userId) {
		return nil, ErrAgentUserOutOfScope
	}

	var user AgentErrorScopedUser
	err := DB.Model(&User{}).
		Joins("LEFT JOIN users AS inviter ON inviter.id = users.inviter_id").
		Select("users.id, users.username, users.display_name, users.email, users.status, users."+supportManagedUserGroupColumn()+
			", users.created_at, users.last_api_activity_at, users.inviter_id"+
			", COALESCE(inviter.username, '') AS inviter_username, COALESCE(inviter.display_name, '') AS inviter_display_name").
		Where("users.id = ?", userId).
		First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrAgentUserOutOfScope
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}
