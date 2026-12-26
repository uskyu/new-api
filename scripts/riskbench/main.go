// Command riskbench seeds a production-shaped risk-control dataset into MySQL
// and measures the latency of the exported risk-control queries and their
// service cache layer.
//
// It is intended for the "Risk Control MySQL Bench" GitHub Actions workflow.
// It never runs against a real deployment: the DSN is taken from BENCH_DSN and
// the target database is dropped at the end.
package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	benchInsertBatchSize = 1000
	benchWarnThreshold   = 500 * time.Millisecond
	benchWarmupRuns      = 2
	benchTimedRuns       = 20
	benchCacheHotRuns    = 40
	benchConcurrency     = 32

	benchDatabase = "riskbench"
)

// insertBuffer batches multi-row raw INSERT statements.
type insertBuffer struct {
	db      *gorm.DB
	table   string
	columns []string
	rows    [][]any
}

func newInsertBuffer(db *gorm.DB, table string, columns ...string) *insertBuffer {
	return &insertBuffer{
		db:      db,
		table:   table,
		columns: columns,
		rows:    make([][]any, 0, benchInsertBatchSize),
	}
}

func (b *insertBuffer) Add(values ...any) error {
	b.rows = append(b.rows, values)
	if len(b.rows) >= benchInsertBatchSize {
		return b.Flush()
	}
	return nil
}

func (b *insertBuffer) Flush() error {
	if len(b.rows) == 0 {
		return nil
	}
	var sql strings.Builder
	sql.WriteString("INSERT INTO ")
	sql.WriteString(b.table)
	sql.WriteString(" (")
	sql.WriteString(strings.Join(b.columns, ", "))
	sql.WriteString(") VALUES ")
	args := make([]any, 0, len(b.rows)*len(b.columns))
	for i, row := range b.rows {
		if i > 0 {
			sql.WriteString(", ")
		}
		sql.WriteString("(")
		for j := range row {
			if j > 0 {
				sql.WriteString(", ")
			}
			sql.WriteString("?")
		}
		sql.WriteString(")")
		args = append(args, row...)
	}
	if err := b.db.Exec(sql.String(), args...).Error; err != nil {
		return fmt.Errorf("insert into %s: %w", b.table, err)
	}
	b.rows = b.rows[:0]
	return nil
}

type datasetCounts struct {
	Users       int64
	IPRecords   int64
	TopUps      int64
	Redemptions int64
}

// seedBenchData inserts the fixed benchmark dataset. All writes are multi-row
// raw INSERT statements of at most 1000 rows.
func seedBenchData(db *gorm.DB) (*datasetCounts, error) {
	const (
		userCount       = 50000
		ipRecordTarget  = 200000
		topUpCount      = 50000
		redemptionCount = 5000
	)

	users := newInsertBuffer(db, "users",
		"id", "username", "password", "display_name", "email", "role", "status", "quota",
		"created_at", "inviter_id", "aff_code", "last_ip", "last_ip_at")
	for u := 1; u <= userCount; u++ {
		// Every 500-user block links to its first user as the inviter, giving
		// 100 inviters with 499 invitees each.
		inviterID := 0
		if u%500 != 1 {
			inviterID = u - (u-1)%500
		}
		status := common.UserStatusEnabled
		if u > 49000 {
			status = common.UserStatusDisabled
		}
		createdAt := int64(1700000000 + u)
		firstIP := fmt.Sprintf("192.0.2.%d", ((u-1)*7)%254+1)
		// Quota cycles 0..1,000,000 in steps of 1,000, so every 1,001st user
		// sits at a zero balance and balance filters have real candidates.
		if err := users.Add(
			u,
			fmt.Sprintf("u%05d", u),
			"bench-password",
			"bench",
			// Risk queries scan email/display_name/last_ip into plain Go
			// strings, so these columns must hold "" rather than NULL.
			"",
			common.RoleCommonUser,
			status,
			((u-1)%1001)*1000,
			createdAt,
			inviterID,
			fmt.Sprintf("AF%08d", u),
			firstIP,
			createdAt,
		); err != nil {
			return nil, err
		}
	}
	if err := users.Flush(); err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "seeded %d users\n", userCount)

	// Base records: 1-3 distinct IPs per user (100,001 rows) inside the
	// TEST-NET ranges 192.0.2.0/24 and 198.51.100.0/24. Each /24 only has 254
	// usable host addresses, so these addresses are heavily shared, which is
	// the realistic shape of tracked client IPs.
	baseRecords := 0
	for u := 1; u <= userCount; u++ {
		baseRecords += 1 + u%3
	}
	sharedRecords := 0
	for g := 0; g < 300; g++ {
		sharedRecords += 2 + g%19
	}
	sharedRecords += 20 * 50
	// Model the original Docker proxy misconfiguration without changing the
	// total row count, so database results remain comparable across runs.
	largeGroups := []int{5000, 10000, 30000}
	for _, n := range largeGroups {
		sharedRecords += n
	}
	remainingRecords := ipRecordTarget - baseRecords - sharedRecords
	if remainingRecords < 0 {
		remainingRecords = 0
	}

	// Timestamps stay inside the last 72h so a meaningful share of records is
	// recent while the active_24h=true case still exercises its HAVING filter.
	now := common.GetTimestamp()
	ipRecords := newInsertBuffer(db, "user_ip_records",
		"user_id", "ip", "first_seen_at", "last_seen_at")
	// Base records: 1-3 distinct IPs per user inside 192.0.2.0/24 and
	// 198.51.100.0/24. Only 508 addresses exist in those ranges, so the base
	// set already produces heavily shared addresses; the deliberate 2-20 and
	// 50-user groups below are added in separate ranges on top of it.
	for u := 1; u <= userCount; u++ {
		count := 1 + u%3
		for slot := 0; slot < count; slot++ {
			var ip string
			switch slot {
			case 0:
				ip = fmt.Sprintf("192.0.2.%d", ((u-1)*53)%254+1)
			case 1:
				ip = fmt.Sprintf("198.51.100.%d", ((u-1)*53+97)%254+1)
			default:
				ip = fmt.Sprintf("192.0.2.%d", (((u-1)*53+127)%254)+1)
			}
			lastSeen := now - int64((u*37+slot*11)%259200)
			firstSeen := lastSeen - 86400 - int64(u%3600)
			if err := ipRecords.Add(u, ip, firstSeen, lastSeen); err != nil {
				return nil, err
			}
		}
	}
	for g := 0; g < 300; g++ {
		members := 2 + g%19
		ip := fmt.Sprintf("198.18.%d.%d", g/254, g%254+1)
		for k := 0; k < members; k++ {
			lastSeen := now - int64((g*53+k*17)%86400)
			firstSeen := lastSeen - 7200 - int64(k)
			if err := ipRecords.Add(1+(g*137+k*911)%userCount, ip, firstSeen, lastSeen); err != nil {
				return nil, err
			}
		}
	}
	for p := 0; p < 20; p++ {
		ip := fmt.Sprintf("198.18.2.%d", p+1)
		for k := 0; k < 50; k++ {
			lastSeen := now - int64((p*97+k*29)%86400)
			firstSeen := lastSeen - 7200 - int64(k)
			if err := ipRecords.Add(1+(p*101+k*997)%userCount, ip, firstSeen, lastSeen); err != nil {
				return nil, err
			}
		}
	}
	for group, members := range largeGroups {
		ip := fmt.Sprintf("203.0.113.%d", group+1)
		for id := 1; id <= members; id++ {
			if err := ipRecords.Add(id, ip, now-3600, now); err != nil {
				return nil, err
			}
		}
	}
	for n := 0; n < remainingRecords; n++ {
		ip := fmt.Sprintf("10.%d.%d.%d", n>>16, (n>>8)&255, n&255)
		lastSeen := now - int64(n%172800)
		firstSeen := lastSeen - 3600
		if err := ipRecords.Add(1+n%userCount, ip, firstSeen, lastSeen); err != nil {
			return nil, err
		}
	}
	if err := ipRecords.Flush(); err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "seeded %d user_ip_records\n", ipRecordTarget)

	topUps := newInsertBuffer(db, "top_ups",
		"user_id", "amount", "money", "trade_no", "payment_method",
		"create_time", "complete_time", "status")
	for i := 1; i <= topUpCount; i++ {
		status := "pending"
		completeTime := int64(0)
		if i%5 == 0 {
			status = common.TopUpStatusSuccess
			completeTime = int64(1700000000 + i + 60)
		}
		amount := int64(100 + i%900)
		if err := topUps.Add(
			1+i%userCount,
			amount,
			float64(amount)/100,
			fmt.Sprintf("BENCH-TOPUP-%010d", i),
			"bench",
			int64(1700000000+i),
			completeTime,
			status,
		); err != nil {
			return nil, err
		}
	}
	if err := topUps.Flush(); err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "seeded %d top_ups\n", topUpCount)

	redemptions := newInsertBuffer(db, "redemptions",
		"user_id", "`key`", "status", "name", "quota",
		"created_time", "redeemed_time", "used_user_id", "expired_time")
	for i := 1; i <= redemptionCount; i++ {
		if err := redemptions.Add(
			1,
			fmt.Sprintf("%032d", i),
			common.RedemptionCodeStatusUsed,
			"bench",
			100,
			int64(1700000000+i),
			int64(1700000000+i+60),
			1+i%userCount,
			0,
		); err != nil {
			return nil, err
		}
	}
	if err := redemptions.Flush(); err != nil {
		return nil, err
	}
	fmt.Fprintf(os.Stderr, "seeded %d redemptions\n", redemptionCount)

	counts := &datasetCounts{}
	for _, check := range []struct {
		table    string
		expected int64
		target   *int64
	}{
		{"users", userCount, &counts.Users},
		{"user_ip_records", ipRecordTarget, &counts.IPRecords},
		{"top_ups", topUpCount, &counts.TopUps},
		{"redemptions", redemptionCount, &counts.Redemptions},
	} {
		if err := db.Table(check.table).Count(check.target).Error; err != nil {
			return nil, fmt.Errorf("count %s: %w", check.table, err)
		}
		if *check.target != check.expected {
			return nil, fmt.Errorf("%s has %d rows, expected %d", check.table, *check.target, check.expected)
		}
	}
	return counts, nil
}

type benchResult struct {
	name string
	p50  time.Duration
	p95  time.Duration
	max  time.Duration
	err  error
}

func runBench(name string, fn func() error) benchResult {
	result := benchResult{name: name}
	for range benchWarmupRuns {
		if err := fn(); err != nil {
			result.err = err
			return result
		}
	}
	samples := make([]time.Duration, 0, benchTimedRuns)
	for range benchTimedRuns {
		start := time.Now()
		err := fn()
		samples = append(samples, time.Since(start))
		if err != nil {
			result.err = err
			return result
		}
	}
	sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
	result.p50 = percentile(samples, 50)
	result.p95 = percentile(samples, 95)
	result.max = samples[len(samples)-1]
	return result
}

func percentile(samples []time.Duration, p int) time.Duration {
	index := (len(samples)*p+99)/100 - 1
	if index < 0 {
		index = 0
	}
	if index >= len(samples) {
		index = len(samples) - 1
	}
	return samples[index]
}

func warnCell(d time.Duration) string {
	cell := fmt.Sprintf("%.1f", float64(d)/float64(time.Millisecond))
	if d > benchWarnThreshold {
		cell += " WARN"
	}
	return cell
}

func escapeTableCell(value string) string {
	value = strings.ReplaceAll(value, "\n", " ")
	return strings.ReplaceAll(value, "|", "\\|")
}

func renderBenchTable(results []benchResult) string {
	var b strings.Builder
	b.WriteString("| 接口 | P50 (ms) | P95 (ms) | Max (ms) | 结果 |\n")
	b.WriteString("| --- | ---: | ---: | ---: | --- |\n")
	for _, r := range results {
		if r.err != nil {
			fmt.Fprintf(&b, "| `%s` | - | - | - | ERROR: %s |\n", r.name, escapeTableCell(r.err.Error()))
			continue
		}
		status := "OK"
		if r.p50 > benchWarnThreshold || r.p95 > benchWarnThreshold || r.max > benchWarnThreshold {
			status = "WARN"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s | %s |\n",
			r.name, warnCell(r.p50), warnCell(r.p95), warnCell(r.max), status)
	}
	return b.String()
}

type cacheResult struct {
	name     string
	cold     time.Duration
	hotTotal time.Duration
	hotAvg   time.Duration
	err      error
}

func runCacheBench(name string, fn func() error) cacheResult {
	service.InvalidateRiskControlCache()
	start := time.Now()
	err := fn()
	cold := time.Since(start)
	if err != nil {
		return cacheResult{name: name, err: err}
	}
	hotStart := time.Now()
	for range benchCacheHotRuns {
		if err := fn(); err != nil {
			return cacheResult{name: name, cold: cold, err: err}
		}
	}
	hotTotal := time.Since(hotStart)
	return cacheResult{name: name, cold: cold, hotTotal: hotTotal, hotAvg: hotTotal / benchCacheHotRuns}
}

func renderCacheTable(results []cacheResult, concurrentCold time.Duration, concurrentErrors int, concurrentQueries int64) string {
	var b strings.Builder
	b.WriteString("| 接口 | 冷 (ms) | 热 40 次总耗时 (ms) | 热均 (ms) | 结果 |\n")
	b.WriteString("| --- | ---: | ---: | ---: | --- |\n")
	for _, r := range results {
		if r.err != nil {
			fmt.Fprintf(&b, "| `%s` | - | - | - | ERROR: %s |\n", r.name, escapeTableCell(r.err.Error()))
			continue
		}
		status := "OK"
		if r.cold > benchWarnThreshold || r.hotAvg > benchWarnThreshold {
			status = "WARN"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %.1f | %.3f | %s |\n",
			r.name, warnCell(r.cold),
			float64(r.hotTotal)/float64(time.Millisecond),
			float64(r.hotAvg)/float64(time.Millisecond),
			status)
	}
	fmt.Fprintf(&b, "| `%d 路并发同一 shared IP 页 (冷启动)` | %s | - | - | %s |\n",
		benchConcurrency, warnCell(concurrentCold), concurrentStatus(concurrentErrors))
	fmt.Fprintf(&b, "\n并发窗内执行 SQL 数：%d（singleflight 生效时应远小于 %d 次加载的查询总量）。\n",
		concurrentQueries, benchConcurrency)
	return b.String()
}

func concurrentStatus(errorCount int) string {
	if errorCount > 0 {
		return fmt.Sprintf("ERROR: %d requests failed", errorCount)
	}
	return "OK"
}

// registerQueryCounter counts executed SQL queries so the concurrent burst can
// show that singleflight collapsed 32 identical cache misses into one loader.
func registerQueryCounter(db *gorm.DB) *atomic.Int64 {
	counter := &atomic.Int64{}
	if err := db.Callback().Query().Before("gorm:query").Register("bench:query_counter", func(*gorm.DB) {
		counter.Add(1)
	}); err != nil {
		fmt.Fprintf(os.Stderr, "warn: register query counter failed: %v\n", err)
	}
	return counter
}

// dropBenchDatabase removes the benchmark database. Connections of the bench
// pool are closed first because MySQL keeps the selected database on every
// pooled connection; the drop then runs on a separate connection whose default
// database is `mysql`.
func dropBenchDatabase(db *gorm.DB, dsn string) {
	if db != nil {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	}

	adminDSN := strings.Replace(dsn, "/"+benchDatabase, "/mysql", 1)
	if adminDSN == dsn {
		fmt.Fprintf(os.Stderr, "cannot derive admin DSN for cleanup; database %s left in place\n", benchDatabase)
		return
	}
	adminDB, err := gorm.Open(mysql.Open(adminDSN), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "open admin connection for cleanup failed: %v\n", err)
		return
	}
	if err := adminDB.Exec("DROP DATABASE IF EXISTS " + benchDatabase).Error; err != nil {
		fmt.Fprintf(os.Stderr, "drop database %s failed: %v\n", benchDatabase, err)
	}
	if sqlDB, err := adminDB.DB(); err == nil {
		_ = sqlDB.Close()
	}
}

func run() error {
	dsn := os.Getenv("BENCH_DSN")
	if dsn == "" {
		return fmt.Errorf("BENCH_DSN is required")
	}

	// Open the database directly instead of calling model.InitDB so the
	// benchmark does not depend on deployment environment variables. The
	// schema still comes from the same CoreSchemaModels/AutoMigrate path used
	// in production.
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		PrepareStmt: true,
		Logger:      logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return fmt.Errorf("open mysql: %w", err)
	}
	defer dropBenchDatabase(db, dsn)

	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxIdleConns(10)
		sqlDB.SetMaxOpenConns(50)
		sqlDB.SetConnMaxLifetime(time.Minute)
	}

	model.DB = db
	model.LOG_DB = db
	common.UsingMySQL = true
	common.UsingSQLite = false
	common.UsingPostgreSQL = false
	common.LogSqlType = common.DatabaseTypeMySQL
	model.InitColumnDialect()

	// Align the benchmark database with the production charset so table and
	// index definitions match what new-api creates on MySQL deployments. This
	// is best-effort: a DSN that targets a differently named database must not
	// abort the run.
	if err := db.Exec("ALTER DATABASE " + benchDatabase + " CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci").Error; err != nil {
		fmt.Fprintf(os.Stderr, "warn: set database charset failed: %v\n", err)
	}

	fmt.Fprintln(os.Stderr, "running AutoMigrate(CoreSchemaModels) ...")
	if err := db.AutoMigrate(model.CoreSchemaModels()...); err != nil {
		return fmt.Errorf("automigrate: %w", err)
	}

	counts, err := seedBenchData(db)
	if err != nil {
		return fmt.Errorf("seed benchmark data: %w", err)
	}

	mysqlVersion := "unknown"
	if err := db.Raw("SELECT VERSION()").Scan(&mysqlVersion).Error; err != nil {
		mysqlVersion = "unknown"
	}

	cases := []struct {
		name string
		fn   func() error
	}{
		{"model.GetRiskOverview()", func() error {
			_, err := model.GetRiskOverview()
			return err
		}},
		{"model.GetRiskSharedIPs(min_users=2, active_24h=false, page=1/10)", func() error {
			_, _, err := model.GetRiskSharedIPs("", "", "", 2, false, "user_count", "desc", 1, 10)
			return err
		}},
		{"model.GetRiskSharedIPs(min_users=2, active_24h=true, page=1/10)", func() error {
			_, _, err := model.GetRiskSharedIPs("", "", "", 2, true, "user_count", "desc", 1, 10)
			return err
		}},
		{"model.GetRiskSharedIPs(min_users=50, active_24h=false, page=1/10)", func() error {
			_, _, err := model.GetRiskSharedIPs("", "", "", 50, false, "user_count", "desc", 1, 10)
			return err
		}},
		{"model.GetRiskSharedIPs(single IP groups: 30000/10000/5000)", func() error {
			rows, total, err := model.GetRiskSharedIPs("", "", "", 5000, false, "user_count", "desc", 1, 10)
			if err != nil {
				return err
			}
			if total != 3 || len(rows) != 3 {
				return fmt.Errorf("expected three concentrated IPs, got %d/%d", len(rows), total)
			}
			for i, size := range []int64{30000, 10000, 5000} {
				if rows[i].UserCount != size || len(rows[i].Users) != 50 || rows[i].Users[49].Id != 50 {
					return fmt.Errorf("incorrect group %d: total=%d preview=%d", i, rows[i].UserCount, len(rows[i].Users))
				}
			}
			return nil
		}},
		{"model.GetRiskInviters(min_invites=1, page=1/10)", func() error {
			_, _, err := model.GetRiskInviters("", "", 1, "invitee_count", "desc", 1, 10)
			return err
		}},
		{"model.GetRiskUsers(all, page=1/100)", func() error {
			_, _, err := model.GetRiskUsers("", "", "", 0, 0, 0, 1, 100)
			return err
		}},
		{"model.GetRiskUsers(keyword=u0001, page=1/10)", func() error {
			_, _, err := model.GetRiskUsers("u0001", "", "", 0, 0, 0, 1, 10)
			return err
		}},
		{"model.GetRiskUsers(ip=192.0.2.1, page=1/10)", func() error {
			_, _, err := model.GetRiskUsers("", "", "192.0.2.1", 0, 0, 0, 1, 10)
			return err
		}},
		{"model.GetRiskInviterInvitees(inviter=1, page=1/10)", func() error {
			_, _, err := model.GetRiskInviterInvitees(1, 1, 10)
			return err
		}},
		{"model.PreviewRiskFilter(window=10000, never, balance<1)", func() error {
			_, err := model.PreviewRiskFilter(model.RiskFilter{
				WindowLimit: 10000, Order: "asc", BalanceOp: "lt", BalanceQuota: 1,
				Recharge: "never", Status: common.UserStatusEnabled,
			})
			return err
		}},
		{"model.PreviewRiskFilter(window=30000, all, no balance filter)", func() error {
			_, err := model.PreviewRiskFilter(model.RiskFilter{
				WindowLimit: 30000, Order: "asc", BalanceOp: "none",
				Recharge: "all", Status: common.UserStatusEnabled,
			})
			return err
		}},
	}

	benchResults := make([]benchResult, 0, len(cases))
	for _, c := range cases {
		result := runBench(c.name, c.fn)
		benchResults = append(benchResults, result)
		if result.err != nil {
			fmt.Fprintf(os.Stderr, "BENCH ERROR %s: %v\n", c.name, result.err)
		} else {
			fmt.Fprintf(os.Stderr, "bench %s p50=%s p95=%s max=%s\n", c.name,
				result.p50, result.p95, result.max)
		}
	}

	cacheCases := []struct {
		name string
		fn   func() error
	}{
		{"service.GetRiskOverviewCached()", func() error {
			_, err := service.GetRiskOverviewCached()
			return err
		}},
		{"service.GetRiskSharedIPsCached(min_users=2, page=1/10)", func() error {
			_, _, err := service.GetRiskSharedIPsCached("", "", "", 2, false, "user_count", "desc", 1, 10)
			return err
		}},
		{"service.GetRiskInvitersCached(min_invites=1, page=1/10)", func() error {
			_, _, err := service.GetRiskInvitersCached("", "", 1, "invitee_count", "desc", 1, 10)
			return err
		}},
	}

	cacheResults := make([]cacheResult, 0, len(cacheCases))
	for _, c := range cacheCases {
		result := runCacheBench(c.name, c.fn)
		cacheResults = append(cacheResults, result)
		if result.err != nil {
			fmt.Fprintf(os.Stderr, "CACHE BENCH ERROR %s: %v\n", c.name, result.err)
		} else {
			fmt.Fprintf(os.Stderr, "cache %s cold=%s hot40=%s\n", c.name, result.cold, result.hotTotal)
		}
	}

	service.InvalidateRiskControlCache()
	queryCounter := registerQueryCounter(db)
	queriesBefore := queryCounter.Load()
	concurrentErrors := make([]error, benchConcurrency)
	var wg sync.WaitGroup
	concurrentStart := time.Now()
	for i := range benchConcurrency {
		wg.Go(func() {
			_, _, concurrentErrors[i] = service.GetRiskSharedIPsCached("", "", "", 2, false, "user_count", "desc", 1, 10)
		})
	}
	wg.Wait()
	concurrentCold := time.Since(concurrentStart)
	concurrentQueries := queryCounter.Load() - queriesBefore
	failedConcurrent := 0
	for _, err := range concurrentErrors {
		if err != nil {
			failedConcurrent++
		}
	}
	fmt.Fprintf(os.Stderr, "cache concurrent shared page: wall=%s queries=%d errors=%d\n",
		concurrentCold, concurrentQueries, failedConcurrent)

	var report strings.Builder
	report.WriteString("# Risk Control MySQL Bench\n\n")
	fmt.Fprintf(&report, "- MySQL: %s\n", mysqlVersion)
	fmt.Fprintf(&report, "- Dataset: users=%d, user_ip_records=%d, top_ups=%d, redemptions=%d\n",
		counts.Users, counts.IPRecords, counts.TopUps, counts.Redemptions)
	fmt.Fprintf(&report, "- Model queries: %d warmup runs then %d timed runs per case; any latency above %s is marked WARN.\n",
		benchWarmupRuns, benchTimedRuns, benchWarnThreshold)
	fmt.Fprintf(&report, "- Cache layer: 1 cold call plus %d hot calls per endpoint; %d concurrent cold requests for the same shared-IP page verify singleflight.\n\n",
		benchCacheHotRuns, benchConcurrency)
	report.WriteString("## Model queries\n\n")
	report.WriteString(renderBenchTable(benchResults))
	report.WriteString("\n## Service cache layer\n\n")
	report.WriteString(renderCacheTable(cacheResults, concurrentCold, failedConcurrent, concurrentQueries))

	output := report.String()
	fmt.Print(output)
	if err := os.WriteFile("bench-result.md", []byte(output), 0o644); err != nil {
		return fmt.Errorf("write bench-result.md: %w", err)
	}

	failed := 0
	for _, result := range benchResults {
		if result.err != nil {
			failed++
		}
	}
	for _, result := range cacheResults {
		if result.err != nil {
			failed++
		}
	}
	if failedConcurrent > 0 {
		failed++
	}
	if failed > 0 {
		return fmt.Errorf("%d benchmark checks failed", failed)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "riskbench: %v\n", err)
		os.Exit(1)
	}
}
