package database

import (
	"context"
	"log"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/lib/pq"
	_ "github.com/microsoft/go-mssqldb"
	_ "github.com/sijms/go-ora/v2"
	_ "modernc.org/sqlite"
)

type DBConfig struct {
	Type     string `json:"type"` // "mysql", "postgres", "sqlserver", "oracle", "sqlite"
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	Database string `json:"database"`
	SSLMode  string `json:"ssl_mode,omitempty"`
	FilePath string `json:"file_path,omitempty"` // For SQLite
	ReadOnly bool   `json:"read_only"`
}

// Fingerprint returns a unique normalized signature for the database connection
func (c DBConfig) Fingerprint() string {
	if c.Type == "sqlite" || c.Type == "sqlite3" {
		path := c.FilePath
		if path == "" {
			path = c.Database
		}
		return fmt.Sprintf("sqlite:%s", strings.ToLower(filepath.Clean(path)))
	}
	port := c.Port
	if port == 0 {
		switch c.Type {
		case "mysql":
			port = 3306
		case "postgres":
			port = 5432
		case "sqlserver":
			port = 1433
		case "oracle":
			port = 1521
		}
	}
	return fmt.Sprintf("%s://%s@%s:%d/%s", strings.ToLower(c.Type), strings.ToLower(c.User), strings.ToLower(c.Host), port, strings.ToLower(c.Database))
}

type QueryResult struct {
	Columns      []string                 `json:"columns"`
	Rows         []map[string]interface{} `json:"rows"`
	RowCount     int                      `json:"row_count"`
	ExecutionMs  int64                    `json:"execution_ms"`
	AffectedRows int64                    `json:"affected_rows,omitempty"`
}

type Manager struct {
	mu           sync.RWMutex
	config       DBConfig
	db           *sql.DB
	guard        *SQLGuard
	activeSchema string
}

func NewManager() *Manager {
	return &Manager{
		guard: NewSQLGuard(true),
	}
}

func (m *Manager) ActiveSchema() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.activeSchema
}

func (m *Manager) SetActiveSchema(s string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.activeSchema = s
}

func (m *Manager) BuildDSN(cfg DBConfig) (driverName string, dsn string, err error) {
	switch strings.ToLower(cfg.Type) {
	case "mysql", "mariadb":
		driverName = "mysql"
		port := cfg.Port
		if port == 0 {
			port = 3306
		}
		// username:password@tcp(host:port)/dbname?charset=utf8mb4&parseTime=true
		dsn = fmt.Sprintf("%s:%s@tcp(%s:%d)/%s?charset=utf8mb4&parseTime=true&timeout=10s",
			cfg.User, cfg.Password, cfg.Host, port, cfg.Database)

	case "postgres", "postgresql":
		driverName = "postgres"
		port := cfg.Port
		if port == 0 {
			port = 5432
		}
		ssl := cfg.SSLMode
		if ssl == "" {
			ssl = "disable"
		}
		dsn = fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s connect_timeout=10",
			cfg.Host, port, cfg.User, cfg.Password, cfg.Database, ssl)

	case "sqlserver", "mssql":
		driverName = "sqlserver"
		port := cfg.Port
		if port == 0 {
			port = 1433
		}
		query := url.Values{}
		query.Add("database", cfg.Database)
		query.Add("connection timeout", "10")
		query.Add("trustServerCertificate", "true")
		u := &url.URL{
			Scheme:   "sqlserver",
			User:     url.UserPassword(cfg.User, cfg.Password),
			Host:     fmt.Sprintf("%s:%d", cfg.Host, port),
			RawQuery: query.Encode(),
		}
		dsn = u.String()

	case "oracle":
		driverName = "oracle"
		port := cfg.Port
		if port == 0 {
			port = 1521
		}
		// oracle://user:pass@host:port/service_name
		dsn = fmt.Sprintf("oracle://%s:%s@%s:%d/%s",
			url.QueryEscape(cfg.User), url.QueryEscape(cfg.Password), cfg.Host, port, cfg.Database)

	case "sqlite", "sqlite3":
		driverName = "sqlite"
		path := cfg.FilePath
		if path == "" {
			path = cfg.Database
		}
		if path == "" {
			return "", "", fmt.Errorf("file path or database name is required for sqlite")
		}
		dsn = fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", path)

	default:
		return "", "", fmt.Errorf("unsupported database type: %s", cfg.Type)
	}

	return driverName, dsn, nil
}

// Connect sets the active DB connection
func (m *Manager) Connect(cfg DBConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	driverName, dsn, err := m.BuildDSN(cfg)
	if err != nil {
		return err
	}

	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return fmt.Errorf("failed to open database: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return fmt.Errorf("database ping failed: %w", err)
	}

	if m.db != nil {
		_ = m.db.Close()
	}

	m.db = db
	m.config = cfg
	m.guard.SetReadOnly(cfg.ReadOnly)

	if cfg.Type == "oracle" {
		// 1. If connected to an Oracle Container Database (CDB$ROOT), switch to active Pluggable Database (e.g. XEPDB1)
		var conName string
		conCtx, conCancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = db.QueryRowContext(conCtx, "SELECT SYS_CONTEXT('USERENV', 'CON_NAME') FROM DUAL").Scan(&conName)
		conCancel()

		if strings.EqualFold(conName, "CDB$ROOT") {
			var pdbName string
			pdbCtx, pdbCancel := context.WithTimeout(context.Background(), 3*time.Second)
			err := db.QueryRowContext(pdbCtx, `
				SELECT name FROM (
					SELECT name FROM v$pdbs 
					WHERE open_mode = 'READ WRITE' AND name NOT LIKE 'PDB$%' 
					ORDER BY name
				) WHERE ROWNUM = 1
			`).Scan(&pdbName)
			pdbCancel()

			if err == nil && pdbName != "" {
				alterPdbCtx, alterPdbCancel := context.WithTimeout(context.Background(), 3*time.Second)
				_, _ = db.ExecContext(alterPdbCtx, fmt.Sprintf("ALTER SESSION SET CONTAINER = %s", pdbName))
				alterPdbCancel()
				log.Printf("[Oracle] Automatically switched CONTAINER from CDB$ROOT to PDB: %s", pdbName)
			}
		}

		// 2. Automatically detect and switch to the primary application business schema (e.g. IAS20254)
		var appSchema string
		schemaCtx, schemaCancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := db.QueryRowContext(schemaCtx, `
			SELECT owner FROM (
				SELECT owner, count(*) as cnt 
				FROM all_tables 
				WHERE owner NOT IN (
					'SYS','SYSTEM','AUDSYS','ANONYMOUS','APEX_040000','APEX_PUBLIC_USER',
					'APPQOSSYS','CTXSYS','DBSNMP','DIP','FLOWS_FILES','GSMADMIN_INTERNAL',
					'GSMCATUSER','GSMUSER','MDDATA','MDSYS','MGMT_VIEW','OJVMSYS','OLAPSYS',
					'ORDDATA','ORDPLUGINS','ORDSYS','OUTLN','SI_INFORMTN_SCHEMA','SPATIAL_CSW_ADMIN_USR',
					'SPATIAL_WFS_ADMIN_USR','WMSYS','XDB','XS$NULL','LBACSYS','DVSYS','DVF','DBSFWUSER',
					'GGSYS','ORACLE_OCM','REMOTE_SCHEDULER_AGENT','IAS_SYS'
				)
				GROUP BY owner ORDER BY cnt DESC
			) WHERE ROWNUM = 1
		`).Scan(&appSchema)
		schemaCancel()
		if err == nil && appSchema != "" && !strings.EqualFold(cfg.User, appSchema) {
			m.activeSchema = appSchema
			log.Printf("[Oracle] Automatically detected and set application business schema: %s", appSchema)
		} else {
			m.activeSchema = ""
		}
	}

	return nil
}

// TestConnection tests a config without storing it
func (m *Manager) TestConnection(cfg DBConfig) error {
	driverName, dsn, err := m.BuildDSN(cfg)
	if err != nil {
		return err
	}

	db, err := sql.Open(driverName, dsn)
	if err != nil {
		return fmt.Errorf("failed to open connection: %w", err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		return fmt.Errorf("ping failed: %w", err)
	}

	return nil
}

// Disconnect closes current DB connection
func (m *Manager) Disconnect() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.db != nil {
		err := m.db.Close()
		m.db = nil
		return err
	}
	return nil
}

// IsConnected checks if DB is active
func (m *Manager) IsConnected() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.db == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return m.db.PingContext(ctx) == nil
}

func (m *Manager) GetConfig() DBConfig {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.config
}

func (m *Manager) SetReadOnly(ro bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.config.ReadOnly = ro
	m.guard.SetReadOnly(ro)
}

func (m *Manager) DB() *sql.DB {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.db
}

func (m *Manager) DBType() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return strings.ToLower(m.config.Type)
}

// ExecuteQuery runs a query, passing through SQLGuard, and returns max 300 rows by default
func (m *Manager) ExecuteQuery(query string, maxRows int) (*QueryResult, error) {
	m.mu.RLock()
	db := m.db
	guard := m.guard
	activeSchema := m.activeSchema
	dbType := strings.ToLower(m.config.Type)
	m.mu.RUnlock()

	if db == nil {
		return nil, fmt.Errorf("no database connected")
	}

	if maxRows <= 0 {
		maxRows = 200
	}

	if err := guard.CheckValidate(query); err != nil {
		return nil, err
	}

	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("database connection error: %w", err)
	}
	defer conn.Close()

	if dbType == "oracle" && activeSchema != "" {
		_, _ = conn.ExecContext(ctx, fmt.Sprintf("ALTER SESSION SET CURRENT_SCHEMA = %s", activeSchema))
	}

	cleaned := strings.TrimSpace(query)
	upper := strings.ToUpper(cleaned)

	// If it's an action query (INSERT, UPDATE, DELETE) and read-only is false
	if !guard.IsReadOnly() && (strings.HasPrefix(upper, "INSERT") || strings.HasPrefix(upper, "UPDATE") || strings.HasPrefix(upper, "DELETE")) {
		res, err := conn.ExecContext(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("execution error: %w", err)
		}
		affected, _ := res.RowsAffected()
		return &QueryResult{
			Columns:      []string{"affected_rows"},
			Rows:         []map[string]interface{}{{"affected_rows": affected}},
			RowCount:     1,
			ExecutionMs:  time.Since(start).Milliseconds(),
			AffectedRows: affected,
		}, nil
	}

	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query error: %w", err)
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, fmt.Errorf("failed to get columns: %w", err)
	}

	var results []map[string]interface{}
	colCount := len(cols)

	for rows.Next() {
		if len(results) >= maxRows {
			break
		}

		values := make([]interface{}, colCount)
		scanArgs := make([]interface{}, colCount)
		for i := range values {
			scanArgs[i] = &values[i]
		}

		if err := rows.Scan(scanArgs...); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}

		rowMap := make(map[string]interface{}, colCount)
		for i, colName := range cols {
			val := values[i]
			// Convert byte slice to string for JSON readability
			if b, ok := val.([]byte); ok {
				val = string(b)
			}
			rowMap[colName] = val
		}
		results = append(results, rowMap)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error reading rows: %w", err)
	}

	return &QueryResult{
		Columns:     cols,
		Rows:        results,
		RowCount:    len(results),
		ExecutionMs: time.Since(start).Milliseconds(),
	}, nil
}

func (res *QueryResult) ToJSON() string {
	b, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(b)
}
