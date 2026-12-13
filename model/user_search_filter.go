package model

import (
	"strconv"

	"gorm.io/gorm"
)

// ApplyUserSearchConditions adds the shared keyword/group conditions used by
// user list queries. An empty keyword or group adds no condition.
func ApplyUserSearchConditions(query *gorm.DB, keyword, group string) *gorm.DB {
	if keyword != "" {
		likeCondition := "username LIKE ? OR email LIKE ? OR display_name LIKE ?"
		like := "%" + keyword + "%"
		if keywordInt, err := strconv.Atoi(keyword); err == nil {
			query = query.Where("(id = ? OR "+likeCondition+")", keywordInt, like, like, like)
		} else {
			query = query.Where("("+likeCondition+")", like, like, like)
		}
	}
	if group != "" {
		query = query.Where(commonGroupCol+" = ?", group)
	}
	return query
}
