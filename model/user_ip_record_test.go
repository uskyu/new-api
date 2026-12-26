package model

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestUserIPRecordSQLite(t *testing.T) {
	runUserIPRecordTest(t, TestDBDialectSQLite)
}

func TestUserIPChangeHistoryFailureSQLite(t *testing.T) {
	db := openRiskFixtureDB(t, TestDBDialectSQLite)
	require.NoError(t, db.AutoMigrate(&User{}))
	user := createRiskTestUser(t, "ip_retry", common.RoleCommonUser, common.UserStatusEnabled)
	const ip = "198.51.100.10"
	changed, err := recordUserIPChange(user.Id, "", ip) // history table unavailable
	require.Error(t, err)
	require.False(t, changed)
	require.NoError(t, db.First(user, user.Id).Error)
	require.Empty(t, user.LastIp)
	require.NoError(t, db.AutoMigrate(&UserIPRecord{}))
	changed, err = recordUserIPChange(user.Id, "", ip)
	require.NoError(t, err)
	require.True(t, changed)
}

func TestUserIPChangeConcurrentSQLite(t *testing.T) {
	db := openRiskFixtureDB(t, TestDBDialectSQLite)
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1) // SQLite has one writer; workers share the stale cache snapshot.
	require.NoError(t, db.AutoMigrate(&User{}, &UserIPRecord{}))
	user := createRiskTestUser(t, "ip_concurrent", common.RoleCommonUser, common.UserStatusEnabled)
	type outcome struct {
		changed bool
		err     error
	}
	const workers = 8
	results := make(chan outcome, workers)
	for i := 0; i < workers; i++ {
		go func() {
			changed, err := recordUserIPChange(user.Id, "", "::ffff:192.0.2.1")
			results <- outcome{changed, err}
		}()
	}
	writes := 0
	var firstErr error
	for i := 0; i < workers; i++ {
		result := <-results
		if result.changed {
			writes++
		}
		if firstErr == nil {
			firstErr = result.err
		}
	}
	require.NoError(t, firstErr)
	require.Equal(t, 1, writes)
	var records []UserIPRecord
	require.NoError(t, db.Find(&records).Error)
	require.Len(t, records, 1)
	require.Equal(t, "192.0.2.1", records[0].Ip)
}

func TestUserIPRecordMySQL(t *testing.T) {
	if os.Getenv("TEST_MYSQL_DSN") == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	runUserIPRecordTest(t, TestDBDialectMySQL)
}

func TestUserIPRecordPostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES_DSN") == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	runUserIPRecordTest(t, TestDBDialectPostgres)
}

func runUserIPRecordTest(t *testing.T, dialect TestDBDialect) {
	t.Helper()

	db := setupAgentTestDB(t, dialect)
	require.NoError(t, db.AutoMigrate(&UserIPRecord{}))
	require.True(t, db.Migrator().HasIndex(&UserIPRecord{}, "uidx_user_ip_record"))
	require.True(t, db.Migrator().HasIndex(&UserIPRecord{}, "idx_user_ip_record_ip_user"))
	t.Cleanup(func() {
		_ = db.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&UserIPRecord{}).Error
	})

	normalizationCases := map[string]string{
		"  203.0.113.10  ":    "203.0.113.10",
		"::ffff:203.0.113.10": "203.0.113.10",
		"2001:db8::1":         "2001:db8::1",
		"not-an-ip":           "",
		"":                    "",
	}
	for raw, want := range normalizationCases {
		require.Equal(t, want, NormalizeIPAddress(raw), "raw input %q", raw)
	}

	suffix := time.Now().UnixNano()
	user := &User{
		Username: fmt.Sprintf("ip-record-%d", suffix),
		Password: "hashed-password",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
		AffCode:  fmt.Sprintf("ip%d", suffix%100000000),
	}
	require.NoError(t, db.Create(user).Error)

	countRecords := func() int64 {
		var count int64
		require.NoError(t, db.Model(&UserIPRecord{}).Where("user_id = ?", user.Id).Count(&count).Error)
		return count
	}
	loadRecord := func(ip string) UserIPRecord {
		var record UserIPRecord
		require.NoError(t, db.Where("user_id = ? AND ip = ?", user.Id, ip).First(&record).Error)
		return record
	}

	changed, err := recordUserIPChange(user.Id, user.LastIp, "203.0.113.10")
	require.NoError(t, err)
	require.True(t, changed)
	require.EqualValues(t, 1, countRecords())

	var updatedUser User
	require.NoError(t, db.First(&updatedUser, user.Id).Error)
	require.Equal(t, "203.0.113.10", updatedUser.LastIp)
	require.NotZero(t, updatedUser.LastIpAt)

	// Another request started with the same stale cache entry. Neither the
	// last-IP timestamp nor the history row may be refreshed a second time.
	require.NoError(t, db.Model(user).Update("last_ip_at", 123).Error)
	require.NoError(t, db.Model(&UserIPRecord{}).Where("user_id = ?", user.Id).Update("last_seen_at", 123).Error)
	changed, err = recordUserIPChange(user.Id, "", "::ffff:203.0.113.10")
	require.NoError(t, err)
	require.False(t, changed)
	require.NoError(t, db.First(&updatedUser, user.Id).Error)
	require.EqualValues(t, 123, updatedUser.LastIpAt)
	require.EqualValues(t, 123, loadRecord("203.0.113.10").LastSeenAt)
	require.Empty(t, changedUserIP("203.0.113.10", "::ffff:203.0.113.10"))
	require.Empty(t, changedUserIP("203.0.113.10", "203.0.113.10"))
	require.Empty(t, changedUserIP("203.0.113.10", "invalid"))

	changed, err = recordUserIPChange(user.Id, "203.0.113.10", "203.0.113.10")
	require.NoError(t, err)
	require.False(t, changed)
	require.EqualValues(t, 1, countRecords())

	changed, err = recordUserIPChange(user.Id, "203.0.113.10", "198.51.100.7")
	require.NoError(t, err)
	require.True(t, changed)
	require.EqualValues(t, 2, countRecords())
	require.NoError(t, db.First(&updatedUser, user.Id).Error)
	require.Equal(t, "198.51.100.7", updatedUser.LastIp)

	oldRecord := loadRecord("203.0.113.10")
	oldLastSeen := common.GetTimestamp() - 100
	require.NoError(t, db.Model(&UserIPRecord{}).
		Where("user_id = ? AND ip = ?", user.Id, "203.0.113.10").
		Update("last_seen_at", oldLastSeen).Error)

	changed, err = recordUserIPChange(user.Id, "198.51.100.7", "203.0.113.10")
	require.NoError(t, err)
	require.True(t, changed)
	require.EqualValues(t, 2, countRecords())
	revisited := loadRecord("203.0.113.10")
	require.Equal(t, oldRecord.FirstSeenAt, revisited.FirstSeenAt)
	require.Greater(t, revisited.LastSeenAt, oldLastSeen)

	changed, err = recordUserIPChange(user.Id, "203.0.113.10", "  not-an-ip  ")
	require.NoError(t, err)
	require.False(t, changed)
	require.EqualValues(t, 2, countRecords())
	require.NoError(t, db.First(&updatedUser, user.Id).Error)
	require.Equal(t, "203.0.113.10", updatedUser.LastIp)

	changed, err = recordUserIPChange(user.Id, "203.0.113.10", "::ffff:203.0.113.11")
	require.NoError(t, err)
	require.True(t, changed)
	require.EqualValues(t, 3, countRecords())
	require.Equal(t, "203.0.113.11", loadRecord("203.0.113.11").Ip)
}
