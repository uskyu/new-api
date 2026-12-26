package model

import (
	"testing"

	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type testMigration struct {
	name string
	run  func() error
}

func (m testMigration) Name() string {
	return m.name
}

func (m testMigration) Run() error {
	if m.run == nil {
		return nil
	}
	return m.run()
}

func TestCheckAgentSchemaReadyWithNilDB(t *testing.T) {
	prevDB := DB
	DB = nil
	t.Cleanup(func() {
		DB = prevDB
	})

	missing, err := CheckAgentSchemaReady()
	require.NoError(t, err)
	require.Equal(t, []string{"database"}, missing)
}

func TestCheckAgentSchemaReady(t *testing.T) {
	setupAgentTestDB(t, TestDBDialectSQLite)

	missing, err := CheckAgentSchemaReady()
	require.NoError(t, err)
	require.Empty(t, missing)
}

func TestExistingUsersNeedNoStartupRewrite(t *testing.T) {
	db := openRiskFixtureDB(t, TestDBDialectSQLite)
	require.NoError(t, db.AutoMigrate(&User{}))
	require.NoError(t, db.Create(&User{Username: "legacy", CreatedAt: 123}).Error)
	trace := &riskSQLTrace{Interface: logger.Discard}
	DB = db.Session(&gorm.Session{Logger: trace})
	require.NoError(t, ensureUserCreatedAtColumn())
	for _, stmt := range trace.statements {
		require.NotContains(t, stmt, "UPDATE ")
	}
	require.NoError(t, db.Model(&User{}).Where("username = ?", "legacy").UpdateColumn("created_at", 0).Error)
	require.NoError(t, ensureUserCreatedAtColumn())
	var user User
	require.NoError(t, db.First(&user).Error)
	require.Positive(t, user.CreatedAt)
}

func TestMigrationRunnerRunAll(t *testing.T) {
	order := make([]string, 0, 2)
	runner := NewMigrationRunner()
	err := runner.RunAll(
		testMigration{name: "first", run: func() error {
			order = append(order, "first")
			return nil
		}},
		testMigration{name: "second", run: func() error {
			order = append(order, "second")
			return nil
		}},
	)
	require.NoError(t, err)
	require.Equal(t, []string{"first", "second"}, order)
}
