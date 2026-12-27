package database

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSQLGuard(t *testing.T) {
	guard := NewSQLGuard(true)

	// Safe queries should pass
	safeQueries := []string{
		"SELECT * FROM customers",
		"SELECT count(*) FROM orders WHERE total > 100",
		"WITH temp AS (SELECT id FROM users) SELECT * FROM temp",
		"EXPLAIN SELECT * FROM products",
		"SHOW TABLES",
	}

	for _, q := range safeQueries {
		if err := guard.CheckValidate(q); err != nil {
			t.Errorf("expected query '%s' to be allowed in read-only mode, got error: %v", q, err)
		}
	}

	// Unsafe queries should be blocked in read-only mode
	unsafeQueries := []string{
		"INSERT INTO customers VALUES (1, 'Test')",
		"UPDATE customers SET balance = 0",
		"DELETE FROM orders WHERE id = 1",
		"DROP TABLE secret",
		"ALTER TABLE users ADD COLUMN age INT",
		"TRUNCATE TABLE logs",
		"SELECT * INTO new_table FROM old_table",
		"SELECT * FROM users; DROP TABLE logs;",
	}

	for _, q := range unsafeQueries {
		if err := guard.CheckValidate(q); err == nil {
			t.Errorf("expected query '%s' to be blocked in read-only mode, but it passed", q)
		}
	}

	// In read-write mode, modifying queries should be allowed
	guard.SetReadOnly(false)
	if err := guard.CheckValidate("INSERT INTO customers (name) VALUES ('Acme')"); err != nil {
		t.Errorf("expected insert to be allowed in read-write mode, got error: %v", err)
	}
}

func TestDatabaseManagerAndIntrospector(t *testing.T) {
	dbFile := "test_introspect.db"
	defer os.Remove(dbFile)

	mgr := NewManager()
	cfg := DBConfig{
		Type:     "sqlite",
		FilePath: dbFile,
		ReadOnly: false,
	}

	if err := mgr.Connect(cfg); err != nil {
		t.Fatalf("failed to connect sqlite: %v", err)
	}
	defer mgr.Disconnect()

	// Create test tables and rows
	_, err := mgr.ExecuteQuery("CREATE TABLE employees (id INTEGER PRIMARY KEY, name TEXT, department TEXT, salary REAL)", 10)
	if err != nil {
		t.Fatalf("failed to create table: %v", err)
	}
	_, err = mgr.ExecuteQuery("INSERT INTO employees (name, department, salary) VALUES ('أحمد علي', 'المبيعات', 7500.0)", 10)
	if err != nil {
		t.Fatalf("failed to insert employee: %v", err)
	}

	// Switch to read-only
	mgr.SetReadOnly(true)

	// Verify executing insert is blocked
	_, err = mgr.ExecuteQuery("INSERT INTO employees (name, department, salary) VALUES ('خالد', 'IT', 9000)", 10)
	if err == nil {
		t.Fatalf("expected insert to be blocked in read-only mode")
	}

	// Verify introspector lists the table
	intro := NewIntrospector(mgr)
	tables, err := intro.ListAllTables()
	if err != nil {
		t.Fatalf("failed to list tables: %v", err)
	}

	found := false
	for _, tbl := range tables {
		if tbl == "employees" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected 'employees' in tables list, got %v", tables)
	}

	// Verify column inspection
	detail, err := intro.InspectTableColumns("employees")
	if err != nil {
		t.Fatalf("failed to inspect columns: %v", err)
	}
	if len(detail.Columns) != 4 {
		t.Fatalf("expected 4 columns, got %d", len(detail.Columns))
	}
	if len(detail.SampleRows) != 1 {
		t.Fatalf("expected 1 sample row, got %d", len(detail.SampleRows))
	}
}

func TestSQLGuardReadOnlyHardening(t *testing.T) {
	g := NewSQLGuard(true)

	blocked := []string{
		"BEGIN NULL; END;",
		"DECLARE x NUMBER; BEGIN x := 1; END;",
		"SELECT 1 FROM DUAL; SELECT 2 FROM DUAL",
		"SELECT UTL_HTTP.REQUEST('http://example.com') FROM DUAL",
		"PRAGMA writable_schema = ON",
	}
	for _, q := range blocked {
		if err := g.CheckValidate(q); err == nil {
			t.Fatalf("expected query to be blocked in read-only mode: %s", q)
		}
	}

	allowed := []string{
		"SELECT ';' AS semi, name FROM employees;",
		"WITH cte AS (SELECT id, name FROM employees) SELECT * FROM cte",
		"PRAGMA table_info(employees)",
	}
	for _, q := range allowed {
		if err := g.CheckValidate(q); err != nil {
			t.Fatalf("expected query to be allowed, got err=%v for: %s", err, q)
		}
	}
}

func TestSearchDatabaseCatalogFastColumnMatch(t *testing.T) {
	dbFile := filepath.Join(t.TempDir(), "catalog_fast.db")
	mgr := NewManager()
	if err := mgr.Connect(DBConfig{Type: "sqlite", FilePath: dbFile, ReadOnly: false}); err != nil {
		t.Fatalf("connect sqlite failed: %v", err)
	}
	defer mgr.Disconnect()

	_, err := mgr.ExecuteQuery("CREATE TABLE bills_ledger (id INTEGER PRIMARY KEY, v_code TEXT, cred_amt REAL)", 10)
	if err != nil {
		t.Fatalf("create bills_ledger failed: %v", err)
	}
	_, err = mgr.ExecuteQuery("CREATE TABLE suppliers_master (v_code TEXT PRIMARY KEY, s_name TEXT)", 10)
	if err != nil {
		t.Fatalf("create suppliers_master failed: %v", err)
	}
	mgr.SetReadOnly(true)

	intro := NewIntrospector(mgr)
	resCred, err := intro.SearchDatabaseCatalog("دائنين")
	if err != nil {
		t.Fatalf("SearchDatabaseCatalog(دائنين) failed: %v", err)
	}
	foundLedger := false
	for _, r := range resCred {
		if r.TableName == "bills_ledger" && strings.Contains(strings.Join(r.MatchedColumns, ","), "v_code") {
			foundLedger = true
		}
	}
	if !foundLedger {
		t.Fatalf("expected fast column match on bills_ledger.v_code for دائنين, got %+v", resCred)
	}

	resSupp, err := intro.SearchDatabaseCatalog("موردين")
	if err != nil {
		t.Fatalf("SearchDatabaseCatalog(موردين) failed: %v", err)
	}
	foundSupp := false
	for _, r := range resSupp {
		if r.TableName == "suppliers_master" {
			foundSupp = true
		}
	}
	if !foundSupp {
		t.Fatalf("expected suppliers_master match for موردين, got %+v", resSupp)
	}
}
