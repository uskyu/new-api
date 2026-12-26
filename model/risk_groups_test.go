package model

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Unlike setupAgentTestDB this neither initializes nor resets any shared table.
func openRiskFixtureDB(t *testing.T, dialect TestDBDialect) *gorm.DB {
	t.Helper()
	prev, sqlite, mysql, postgres := DB, common.UsingSQLite, common.UsingMySQL, common.UsingPostgreSQL
	t.Cleanup(func() {
		DB, common.UsingSQLite, common.UsingMySQL, common.UsingPostgreSQL = prev, sqlite, mysql, postgres
	})
	db := openTestDB(t, dialect)
	t.Cleanup(func() { require.NoError(t, closeDB(db)) })
	DB = db
	return db
}

type riskSQLTrace struct {
	logger.Interface
	statements []string
}

func (l *riskSQLTrace) Trace(_ context.Context, _ time.Time, sql func() (string, int64), _ error) {
	statement, _ := sql()
	l.statements = append(l.statements, statement)
}

func TestRiskAggregateIsolationSQLite(t *testing.T) {
	db := openRiskFixtureDB(t, TestDBDialectSQLite)
	require.NoError(t, db.AutoMigrate(&User{}, &UserIPRecord{}))
	for range cap(riskAggregateSlots) {
		conn, release, err := riskAggregateDB()
		require.NoError(t, err)
		_, ok := conn.Statement.Context.Deadline()
		require.True(t, ok)
		defer release()
	}
	_, err := GetRiskOverview()
	require.ErrorContains(t, err, "busy")
	// The bound applies only to workbench aggregation, never to auth.
	var count int64
	require.NoError(t, db.Model(&User{}).Count(&count).Error)
}

func TestRiskGroupBoundedPreviewsSQLite(t *testing.T) {
	db := openRiskFixtureDB(t, TestDBDialectSQLite)
	require.NoError(t, db.AutoMigrate(&User{}, &UserIPRecord{}))
	var users []User
	var records []UserIPRecord
	for id := 1; id <= 55; id++ {
		user := User{Id: id, Username: fmt.Sprint(id), AffCode: fmt.Sprint(id), Role: common.RoleCommonUser}
		if id >= 3 && id <= 8 {
			user.InviterId = 1
		} else if id == 9 {
			user.InviterId = 2
		}
		if id == 7 {
			user.Role = common.RoleAdminUser
		}
		if id == 55 {
			user.Status = common.UserStatusDisabled
		}
		users = append(users, user)
		records = append(records, UserIPRecord{UserId: id, Ip: "192.0.2.1"})
		if id >= 54 {
			records = append(records, UserIPRecord{UserId: id, Ip: "192.0.2.2"})
		}
	}
	require.NoError(t, db.CreateInBatches(users, 20).Error)
	require.NoError(t, db.Create(&records).Error)
	require.NoError(t, db.Delete(&User{}, 8).Error)
	trace := &riskSQLTrace{Interface: logger.Discard}
	DB = db.Session(&gorm.Session{Logger: trace})
	groups, total, err := GetRiskSharedIPs("", "", "", 2, false, "", "", 1, 100)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, groups, 2)
	require.EqualValues(t, 55, groups[0].UserCount)
	require.EqualValues(t, 1, groups[0].BannedCount)
	require.Len(t, groups[0].Users, 49) // User 8 consumes a slot before the join.
	require.Equal(t, 7, groups[0].Users[6].Id)
	require.Equal(t, 9, groups[0].Users[7].Id)
	require.Equal(t, 50, groups[0].Users[48].Id)
	require.Len(t, groups[1].Users, 2)
	require.Equal(t, 54, groups[1].Users[0].Id)
	require.Len(t, trace.statements, 4)
	require.Equal(t, 2, strings.Count(trace.statements[3], "LIMIT 50"))
	require.NotContains(t, trace.statements[3], "COUNT(")

	trace.statements = nil
	inviters, total, err := GetRiskInviters("", "", 1, "", "", 1, 100)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Len(t, inviters, 2)
	require.EqualValues(t, 5, inviters[0].InviteeCount)
	require.Len(t, inviters[0].Invitees, 3)
	for i, id := range []int{6, 5, 4} {
		require.Equal(t, id, inviters[0].Invitees[i].Id)
	}
	require.Len(t, inviters[1].Invitees, 1)
	require.Equal(t, 9, inviters[1].Invitees[0].Id)
	require.Len(t, trace.statements, 3)
	require.Equal(t, 2, strings.Count(trace.statements[2], "LIMIT 3"))
}

func TestRiskGroupBatchLimitsSQLite(t *testing.T) {
	db := openRiskFixtureDB(t, TestDBDialectSQLite)
	require.NoError(t, db.AutoMigrate(&User{}, &UserIPRecord{}))
	const inviter = 9000
	const ip = "192.0.2.3"
	require.NoError(t, db.Exec(`WITH RECURSIVE seq(id) AS (SELECT 1 UNION ALL SELECT id+1 FROM seq WHERE id < ?)
		INSERT INTO users (id, username, password, inviter_id, role) SELECT id, 'u'||id, '', ?, ? FROM seq`,
		riskGroupBatchUserLimit, inviter, common.RoleCommonUser).Error)
	require.NoError(t, db.Exec("INSERT INTO user_ip_records (ip, user_id) SELECT ?, id FROM users", ip).Error)
	trace := &riskSQLTrace{Interface: logger.Discard}
	DB = db.Session(&gorm.Session{Logger: trace})
	ids, err := ResolveRiskUserIDsByIP(ip)
	require.NoError(t, err)
	require.Len(t, ids, riskGroupBatchUserLimit)
	ids, err = ResolveRiskInviterBatchUserIDs(inviter, false)
	require.NoError(t, err)
	require.Len(t, ids, riskGroupBatchUserLimit)
	ids, err = ResolveRiskInviterBatchUserIDs(inviter, true)
	require.ErrorIs(t, err, ErrRiskGroupBatchTooLarge)
	require.Nil(t, ids)
	user := User{Username: "extra", InviterId: inviter, Role: common.RoleCommonUser}
	require.NoError(t, db.Create(&user).Error)
	require.NoError(t, db.Create(&UserIPRecord{Ip: ip, UserId: user.Id}).Error)
	ids, err = ResolveRiskUserIDsByIP(ip)
	require.ErrorIs(t, err, ErrRiskGroupBatchTooLarge)
	require.Nil(t, ids)
	ids, err = ResolveRiskInviterBatchUserIDs(inviter, false)
	require.ErrorIs(t, err, ErrRiskGroupBatchTooLarge)
	require.Nil(t, ids)
	require.Len(t, trace.statements, 5)
	for _, sql := range trace.statements {
		require.Contains(t, sql, "LIMIT 5001")
	}
}
