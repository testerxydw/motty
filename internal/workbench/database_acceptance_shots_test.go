//go:build darwin || windows || linux

package workbench

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
	"motty/internal/dbclient"
)

// TestDatabaseAcceptanceShots 是一次性验收夹具：只在设置了
// MOTTY_DATABASE_ACCEPTANCE_DIR 时输出截图，状态由真实浏览/结构/键空间代码路径生成。
func TestDatabaseAcceptanceShots(t *testing.T) {
	dir := os.Getenv("MOTTY_DATABASE_ACCEPTANCE_DIR")
	if dir == "" {
		t.Skip("set MOTTY_DATABASE_ACCEPTANCE_DIR to write acceptance screenshots")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("mysql", func(t *testing.T) {
		client := &fakeDatabaseClient{kind: dbclient.MySQL}
		client.onQuery = func(statement string) dbclient.Result {
			switch {
			case strings.HasPrefix(statement, "SELECT COUNT(*)"):
				return dbclient.Result{Columns: []string{"count"}, Rows: [][]string{{"3"}}}
			case strings.HasPrefix(statement, "SELECT * FROM `motty_acc`.`users`"):
				return dbclient.Result{
					Columns: []string{"id", "name", "email", "note", "score", "created", "active"},
					Rows: [][]string{
						{"1", "Alice", "alice@example.test", "first", "12.50", "2026-01-02 03:04:05", "1"},
						{"2", "Bob, Jr.", "bob@example.test", "", "", "", "0"},
						{"3", "路径用户", "", "中文注释", "99.99", "2026-02-03 04:05:06", "1"},
					},
					Nulls: [][]bool{
						{false, false, false, false, false, false, false},
						{false, false, false, true, true, true, false},
						{false, false, true, false, false, false, false},
					},
				}
			case statement == "SHOW FULL COLUMNS FROM `motty_acc`.`users`":
				return dbclient.Result{Columns: []string{"Field", "Type", "Collation", "Null", "Key", "Default", "Extra", "Privileges", "Comment"}, Rows: [][]string{
					{"id", "bigint(20)", "", "NO", "PRI", "", "auto_increment", "select,insert,update,references", ""},
					{"name", "varchar(64)", "utf8mb4_general_ci", "NO", "MUL", "", "", "select,insert,update,references", ""},
					{"email", "varchar(128)", "utf8mb4_general_ci", "YES", "", "", "", "select,insert,update,references", ""},
					{"note", "text", "utf8mb4_general_ci", "YES", "", "", "", "select,insert,update,references", ""},
					{"score", "decimal(8,2)", "", "YES", "", "", "", "select,insert,update,references", ""},
					{"created", "datetime", "", "YES", "", "", "", "select,insert,update,references", ""},
					{"active", "tinyint(1)", "", "NO", "", "1", "", "select,insert,update,references", ""},
				}}
			case statement == "SHOW INDEX FROM `motty_acc`.`users`":
				return dbclient.Result{Columns: []string{"Table", "Non_unique", "Key_name", "Seq_in_index", "Column_name", "Collation", "Cardinality", "Sub_part", "Packed", "Null", "Index_type", "Comment", "Index_comment", "Ignored"}, Rows: [][]string{
					{"users", "0", "PRIMARY", "1", "id", "A", "3", "", "", "", "BTREE", "", "", "NO"},
					{"users", "1", "idx_name_prefix", "1", "name", "A", "3", "8", "", "", "BTREE", "", "", "NO"},
					{"users", "1", "idx_email", "1", "email", "A", "3", "", "", "YES", "BTREE", "", "", "NO"},
				}}
			case statement == "SHOW CREATE TABLE `motty_acc`.`users`":
				return dbclient.Result{Columns: []string{"Table", "Create Table"}, Rows: [][]string{{"users", "CREATE TABLE `users` (\n  `id` bigint(20) NOT NULL AUTO_INCREMENT,\n  `name` varchar(64) NOT NULL,\n  `email` varchar(128) DEFAULT NULL,\n  PRIMARY KEY (`id`),\n  KEY `idx_name_prefix` (`name`(8)),\n  KEY `idx_email` (`email`)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4"}}}
			}
			return dbclient.Result{Columns: []string{"note"}, Rows: [][]string{{"unexpected"}}}
		}
		window, posted := sessionFixture(t, dbclient.MySQL, client)
		state := window.owner
		state.setAppearance(appearanceLight)
		window.profile.ID, window.profile.Name = "accept", "motty_acc"
		window.profile.Address, window.profile.Database = "127.0.0.1:3306", "motty_acc"
		window.schemaDatabases = []string{"motty_acc"}
		window.schemaTables["motty_acc"] = []string{"users", "orders"}
		window.schemaLoaded["motty_acc"] = true
		window.schemaExpanded["motty_acc"] = true
		window.rebuildBrowserSchemaRows()
		window.selectBrowserTable("motty_acc", "users")
		drainDatabasePosts(t, posted, func() bool { return !window.running && len(window.result.Rows) == 3 })
		// 应用一条表头筛选，让条件 chips 与漏斗标记出现在截图里。
		window.filterConditions = []databaseFilterCondition{{enabled: true, column: "email", operator: "contains", joiner: "AND", value: "example"}}
		window.appliedConditions = slices.Clone(window.filterConditions)
		window.browseMySQLData(true)
		drainDatabasePosts(t, posted, func() bool { return !window.running })
		window.table.Select(1)
		window.previewRow = 1
		state.activateDatabaseTab(window.id)

		shotDatabaseState(t, state, dir, "01-database-data-1400x900", 1400, 900)

		window.showMySQLStructure("motty_acc", "users")
		drainDatabasePosts(t, posted, func() bool { return !window.running && window.structureCompleted })
		window.browserTab = databaseBrowserStructure
		window.structureView = databaseStructureFields
		shotDatabaseState(t, state, dir, "02-database-structure-fields-1400x900", 1400, 900)
		window.structureView = databaseStructureIndexes
		shotDatabaseState(t, state, dir, "03-database-structure-indexes-1400x900", 1400, 900)
		window.structureView = databaseStructureDDL
		shotDatabaseState(t, state, dir, "04-database-structure-ddl-1400x900", 1400, 900)

		window.browserTab = databaseBrowserSQL
		window.queryField.Bind(&window.query)
		window.setQuery("SELECT id, name, email\nFROM motty_acc.users\nWHERE note IS NOT NULL\nORDER BY id DESC;")
		shotDatabaseState(t, state, dir, "05-database-query-1400x900", 1400, 900)

		window.browserTab = databaseBrowserData
		shotDatabaseState(t, state, dir, "06-database-data-960x600", 960, 600)
		state.setAppearance(appearanceDark)
		shotDatabaseState(t, state, dir, "07-database-data-dark-1400x900", 1400, 900)
	})

	t.Run("redis", func(t *testing.T) {
		client := &fakeDatabaseClient{kind: dbclient.Redis}
		client.onQuery = func(statement string) dbclient.Result {
			switch {
			case strings.HasPrefix(statement, "EVAL "):
				return dbclient.Result{Rows: [][]string{
					{"string"}, {"-1"}, {"hash"}, {"9000"}, {"list"}, {"-1"},
					{"set"}, {"-1"}, {"zset"}, {"-1"}, {"string"}, {"86400000"},
				}}
			case strings.HasPrefix(statement, "TYPE "):
				if strings.Contains(statement, "queue:jobs") {
					return dbclient.Result{Rows: [][]string{{"set"}}}
				}
				return dbclient.Result{Rows: [][]string{{"string"}}}
			case strings.HasPrefix(statement, "SSCAN "):
				return dbclient.Result{Rows: [][]string{{"0"}, {"job:1"}, {"job:2"}}}
			case strings.HasPrefix(statement, "TTL "):
				return dbclient.Result{Rows: [][]string{{"-1"}}}
			case strings.HasPrefix(statement, "GET "):
				return dbclient.Result{Rows: [][]string{{"user-session-payload"}}}
			}
			return dbclient.Result{
				Columns: []string{"Cursor", "Key"}, Cursor: "0",
				Rows: [][]string{
					{"0", "session:1001"}, {"0", "session:1002"}, {"0", "session:1003"},
					{"0", "queue:jobs"}, {"0", "lock:order:9"}, {"0", "user:42:profile"},
				},
			}
		}
		window, posted := sessionFixture(t, dbclient.Redis, client)
		state := window.owner
		state.setAppearance(appearanceLight)
		window.profile.ID, window.profile.Name = "cache", "Cache"
		window.profile.Address, window.profile.Database = "127.0.0.1:6380", "0"
		window.resetRedisBrowser()
		window.redisMatchField.Bind(&window.redisBrowser.draftPattern)
		window.redisBrowser.draftPattern.ReplaceRange(text.Range{Start: 0, End: 0}, "session:*")
		window.loadRedisKeyspace("0", true)
		drainDatabasePosts(t, posted, func() bool { return !window.running && len(window.redisBrowser.keys) > 0 })
		// 未选键时的值面板空状态：居中图标 + 提示文字。
		state.activateDatabaseTab(window.id)
		shotDatabaseState(t, state, dir, "10-database-redis-value-empty-1400x900", 1400, 900)
		window.inspectRedisKey("session:1001")
		drainDatabasePosts(t, posted, func() bool { return !window.running && window.redisBrowser.detailSet })
		state.activateDatabaseTab(window.id)
		shotDatabaseState(t, state, dir, "08-database-redis-keys-1400x900", 1400, 900)
		window.inspectRedisKey("queue:jobs")
		drainDatabasePosts(t, posted, func() bool { return !window.running && window.redisBrowser.detailKey == "queue:jobs" })
		shotDatabaseState(t, state, dir, "09-database-redis-value-1400x900", 1400, 900)
	})
}

func shotDatabaseState(t *testing.T, state *State, dir, name string, width, height int) {
	t.Helper()
	session, err := headless.Open(app.Config{
		Title: name, Width: width, Height: height,
		Paint: state.Paint, OnPointer: state.Pointer, OnKey: state.Key,
		OnShortcut: state.Shortcut, OnResize: state.Resize,
	}, nil, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Wait(80 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if err := session.Screenshot(filepath.Join(dir, name+".png")); err != nil {
		t.Fatal(err)
	}
}
