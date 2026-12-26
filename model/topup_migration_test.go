package model

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
	"gorm.io/gorm/schema"
)

// Frozen MySQL input model from 6b622f7. Keep this independent of TopUp tags.
type firstRiskTopUp struct {
	Id            int
	UserId        int `gorm:"index;index:idx_top_ups_user_status,priority:1"`
	Amount        int64
	Money         float64
	TradeNo       string `gorm:"unique;type:varchar(255);index"`
	PaymentMethod string `gorm:"type:varchar(50)"`
	CreateTime    int64
	CompleteTime  int64
	Status        string `gorm:"index:idx_top_ups_user_status,priority:2"`
}

func (firstRiskTopUp) TableName(namer schema.Namer) string { return namer.TableName("TopUp") }

func TestTopUpStatusSchemaMySQL(t *testing.T) {
	if os.Getenv("TEST_MYSQL_DSN") == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}
	for _, shape := range []string{"new", "indexed", "longtext", "unsupported"} {
		t.Run(shape, func(t *testing.T) { runTopUpStatusSchemaTest(t, TestDBDialectMySQL, shape) })
	}
}

func TestTopUpStatusSchemaProjection(t *testing.T) {
	stmt := &gorm.Statement{DB: DB}
	require.NoError(t, stmt.Parse(&existingTopUpSchema{}))
	require.Equal(t, "top_ups", stmt.Table)
	require.True(t, stmt.Schema.LookUpField("status").IgnoreMigration)
	require.True(t, stmt.Schema.LookUpField("id").PrimaryKey)
	require.True(t, stmt.Schema.LookUpField("trade_no").Unique)
	require.NotNil(t, stmt.Schema.LookIndex("idx_top_ups_user_id"))
	require.Nil(t, stmt.Schema.LookIndex("idx_top_ups_user_status"))
}

func TestTopUpStatusSchemaSQLite(t *testing.T) {
	runTopUpStatusSchemaTest(t, TestDBDialectSQLite, "new")
}

func TestTopUpStatusSchemaPostgres(t *testing.T) {
	if os.Getenv("TEST_POSTGRES_DSN") == "" {
		t.Skip("TEST_POSTGRES_DSN is not set")
	}
	runTopUpStatusSchemaTest(t, TestDBDialectPostgres, "new")
}

func runTopUpStatusSchemaTest(t *testing.T, dialect TestDBDialect, shape string) {
	t.Helper()
	// Use a fresh GORM schema cache and a unique table prefix on the existing
	// test DSN. No shared tables, global deletes, or whole-schema migrations.
	namer := schema.NamingStrategy{TablePrefix: fmt.Sprintf("risk_%x_", time.Now().UnixNano())}
	table := namer.TableName("TopUp")
	open := func() *gorm.DB {
		db := openRiskFixtureDB(t, dialect)
		db.NamingStrategy = namer
		return db
	}
	db := open()
	require.False(t, db.Migrator().HasTable(table))
	guard := preSchemaCompatMigrations()[0]
	require.Equal(t, "top_up_status_schema", guard.Name())
	require.NoError(t, guard.Run())
	// Exercise the exact registry entry shared by both startup paths.
	registeredModel := func() any {
		for _, candidate := range CoreSchemaModels() {
			switch candidate.(type) {
			case *TopUp, *existingTopUpSchema, *sqliteTopUpSchema:
				stmt := &gorm.Statement{DB: DB}
				require.NoError(t, stmt.Parse(candidate))
				require.Equal(t, table, stmt.Table)
				return candidate
			}
		}
		t.Fatal("missing top-up schema model")
		return nil
	}
	switch shape {
	case "new":
		require.NoError(t, db.AutoMigrate(registeredModel()))
	case "indexed":
		require.NoError(t, db.Migrator().CreateTable(&firstRiskTopUp{}))
	case "longtext":
		require.NoError(t, db.Migrator().CreateTable(&TopUp{}))
	case "unsupported":
		require.NoError(t, db.Exec("CREATE TABLE ? (status INT)", clause.Table{Name: table}).Error)
	}
	t.Cleanup(func() { require.NoError(t, db.Exec("DROP TABLE ?", clause.Table{Name: table}).Error) })
	if shape == "unsupported" {
		require.ErrorContains(t, guard.Run(), "refusing automatic conversion")
		return
	}
	require.True(t, db.Migrator().HasColumn(&TopUp{}, "status"))
	seed := []TopUp{
		{UserId: 7, TradeNo: "existing-paid", Money: 9.5, Amount: 10, PaymentMethod: "stripe", Status: common.TopUpStatusSuccess, CreateTime: 123, CompleteTime: 130},
		{UserId: 7, TradeNo: "existing-pending", Money: 5, Amount: 5, PaymentMethod: "epay", Status: common.TopUpStatusPending, CreateTime: 456},
	}
	if shape == "longtext" {
		seed = append(seed, TopUp{UserId: 8, TradeNo: "long-status", Status: strings.Repeat("x", 256)})
	}
	require.NoError(t, db.Create(&seed).Error)
	ddl := func(conn *gorm.DB) string {
		var name, create string
		require.NoError(t, conn.Raw("SHOW CREATE TABLE ?", clause.Table{Name: table}).Row().Scan(&name, &create))
		return create
	}
	var before string
	if dialect == TestDBDialectMySQL {
		before = ddl(db)
		if shape == "indexed" {
			require.Contains(t, before, "`status` varchar(191)")
			require.Contains(t, before, "KEY `idx_top_ups_user_status` (`user_id`,`status`)")
		} else {
			require.Contains(t, before, "`status` longtext")
			require.NotContains(t, before, "idx_top_ups_user_status")
		}
		t.Logf("before migration: %s", before)
	}
	for i := 0; i < 2; i++ {
		conn := open() // fresh connection pool and schema cache on every restart
		trace := &riskSQLTrace{Interface: logger.Discard}
		DB = conn.Session(&gorm.Session{Logger: trace})
		require.NoError(t, guard.Run())
		require.NoError(t, DB.AutoMigrate(registeredModel()))
		for _, statement := range trace.statements {
			prefix := strings.ToUpper(strings.TrimSpace(statement))
			for _, op := range []string{"ALTER ", "DROP ", "CREATE "} {
				require.False(t, strings.HasPrefix(prefix, op), "unexpected restart DDL: %s", statement)
			}
		}
		if dialect == TestDBDialectMySQL {
			require.Equal(t, before, ddl(conn))
		}
		var rows []TopUp
		require.NoError(t, conn.Order("id ASC").Find(&rows).Error)
		require.Equal(t, seed, rows)
		if i == 0 {
			seed[1].Status = common.TopUpStatusSuccess
			require.NoError(t, seed[1].Update())
		}
	}
	if shape == "indexed" {
		// Only the matching indexed shape is safe for the 6b622f7 migrator.
		// Do not run that migrator against longtext: it can narrow user data.
		require.NoError(t, db.AutoMigrate(&firstRiskTopUp{}))
		require.Equal(t, before, ddl(db))
		var legacy firstRiskTopUp
		require.NoError(t, db.First(&legacy, seed[1].Id).Error)
		require.Equal(t, common.TopUpStatusSuccess, legacy.Status)
		require.NoError(t, db.Model(&legacy).Update("complete_time", 789).Error)
		require.EqualValues(t, 789, GetTopUpById(legacy.Id).CompleteTime)
	}
}
