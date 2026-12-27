package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type ColumnInfo struct {
	Name         string `json:"name"`
	DataType     string `json:"data_type"`
	IsNullable   bool   `json:"is_nullable"`
	IsPrimaryKey bool   `json:"is_primary_key"`
	DefaultValue string `json:"default_value,omitempty"`
	Comment      string `json:"comment,omitempty"`
}

type TableDetail struct {
	TableName  string                 `json:"table_name"`
	Columns    []ColumnInfo           `json:"columns"`
	SampleRows []map[string]interface{} `json:"sample_rows,omitempty"`
}

type Introspector struct {
	mgr *Manager
}

func NewIntrospector(mgr *Manager) *Introspector {
	return &Introspector{mgr: mgr}
}

func (intro *Introspector) resolveMasterDefaultDB(ctx context.Context, db *sql.DB) string {
	var targetDB string
	_ = db.QueryRowContext(ctx, "SELECT TOP 1 name FROM sys.databases WHERE database_id > 4 AND state_desc = 'ONLINE' ORDER BY create_date DESC").Scan(&targetDB)
	return strings.TrimSpace(targetDB)
}

// ListAllTables returns list of all user table names in the connected database
func (intro *Introspector) ListAllTables() ([]string, error) {
	db := intro.mgr.DB()
	if db == nil {
		return nil, fmt.Errorf("no database connected")
	}

	dbType := intro.mgr.DBType()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var query string
	switch dbType {
	case "mysql", "mariadb":
		query = "SHOW FULL TABLES WHERE Table_type = 'BASE TABLE'"
	case "postgres", "postgresql":
		query = `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name`
	case "sqlserver", "mssql":
		var curDB string
		_ = db.QueryRowContext(ctx, "SELECT DB_NAME()").Scan(&curDB)
		if strings.EqualFold(curDB, "master") {
			targetDB := intro.resolveMasterDefaultDB(ctx, db)
			if targetDB != "" {
				query = fmt.Sprintf("SELECT '%s.dbo.' + TABLE_NAME FROM [%s].INFORMATION_SCHEMA.TABLES WHERE TABLE_TYPE = 'BASE TABLE' ORDER BY TABLE_NAME", targetDB, targetDB)
			} else {
				query = "SELECT TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_TYPE = 'BASE TABLE' ORDER BY TABLE_NAME"
			}
		} else {
			query = "SELECT TABLE_NAME FROM INFORMATION_SCHEMA.TABLES WHERE TABLE_TYPE = 'BASE TABLE' ORDER BY TABLE_NAME"
		}
	case "oracle":
		activeSchema := intro.mgr.ActiveSchema()
		if activeSchema != "" {
			query = fmt.Sprintf("SELECT table_name FROM all_tables WHERE owner = '%s' ORDER BY table_name", activeSchema)
		} else {
			query = `
				SELECT table_name FROM all_tables 
				WHERE owner NOT IN (
					'SYS', 'SYSTEM', 'AUDSYS', 'ANONYMOUS', 'APEX_040000', 'APEX_PUBLIC_USER',
					'APPQOSSYS', 'CTXSYS', 'DBSNMP', 'DIP', 'FLOWS_FILES', 'GSMADMIN_INTERNAL',
					'GSMCATUSER', 'GSMUSER', 'MDDATA', 'MDSYS', 'MGMT_VIEW', 'OJVMSYS', 'OLAPSYS',
					'ORDDATA', 'ORDPLUGINS', 'ORDSYS', 'OUTLN', 'SI_INFORMTN_SCHEMA', 'SPATIAL_CSW_ADMIN_USR',
					'SPATIAL_WFS_ADMIN_USR', 'WMSYS', 'XDB', 'XS$NULL', 'LBACSYS', 'DVSYS', 'DVF', 'DBSFWUSER',
					'GGSYS', 'ORACLE_OCM', 'REMOTE_SCHEDULER_AGENT'
				)
				UNION
				SELECT table_name FROM user_tables 
				WHERE USER NOT IN ('SYS', 'SYSTEM')
				ORDER BY table_name
			`
		}
	case "sqlite", "sqlite3":
		query = `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`
	default:
		return nil, fmt.Errorf("unsupported db type for introspection: %s", dbType)
	}

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list tables: %w", err)
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var name string
		// For MySQL SHOW FULL TABLES, there are 2 columns: Tables_in_xxx, Table_type
		if dbType == "mysql" || dbType == "mariadb" {
			var tableType string
			if err := rows.Scan(&name, &tableType); err != nil {
				return nil, err
			}
		} else {
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
		}
		tables = append(tables, name)
	}

	return tables, rows.Err()
}

// InspectTableColumns returns detailed column definitions and sample data
func (intro *Introspector) InspectTableColumns(tableName string) (*TableDetail, error) {
	db := intro.mgr.DB()
	if db == nil {
		return nil, fmt.Errorf("no database connected")
	}

	dbType := intro.mgr.DBType()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var columns []ColumnInfo

	switch dbType {
	case "sqlite", "sqlite3":
		// PRAGMA table_info(tableName)
		// cid, name, type, notnull, dflt_value, pk
		safeTable := strings.ReplaceAll(tableName, `"`, `""`)
		pragmaQuery := fmt.Sprintf(`PRAGMA table_info("%s")`, safeTable)
		rows, err := db.QueryContext(ctx, pragmaQuery)
		if err != nil {
			return nil, fmt.Errorf("sqlite pragma failed: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var cid int
			var name, colType string
			var notNull, pk int
			var dfltValue sql.NullString
			if err := rows.Scan(&cid, &name, &colType, &notNull, &dfltValue, &pk); err != nil {
				return nil, err
			}
			columns = append(columns, ColumnInfo{
				Name:         name,
				DataType:     colType,
				IsNullable:   notNull == 0,
				IsPrimaryKey: pk > 0,
				DefaultValue: dfltValue.String,
			})
		}

	case "mysql", "mariadb":
		// SHOW FULL COLUMNS FROM tableName
		safeTable := strings.ReplaceAll(tableName, "`", "``")
		query := fmt.Sprintf("SHOW FULL COLUMNS FROM `%s`", safeTable)
		rows, err := db.QueryContext(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("mysql show columns failed: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var field, colType, collation, null, key, extra, privileges, comment string
			var defaultVal sql.NullString
			if err := rows.Scan(&field, &colType, &collation, &null, &key, &defaultVal, &extra, &privileges, &comment); err != nil {
				return nil, err
			}
			columns = append(columns, ColumnInfo{
				Name:         field,
				DataType:     colType,
				IsNullable:   strings.EqualFold(null, "YES"),
				IsPrimaryKey: strings.Contains(strings.ToUpper(key), "PRI"),
				DefaultValue: defaultVal.String,
				Comment:      comment,
			})
		}

	case "postgres", "postgresql":
		query := `
			SELECT column_name, data_type, is_nullable, column_default
			FROM information_schema.columns
			WHERE table_name = $1 AND table_schema = 'public'
			ORDER BY ordinal_position
		`
		rows, err := db.QueryContext(ctx, query, tableName)
		if err != nil {
			return nil, fmt.Errorf("postgres columns query failed: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var colName, dataType, isNullable string
			var colDefault sql.NullString
			if err := rows.Scan(&colName, &dataType, &isNullable, &colDefault); err != nil {
				return nil, err
			}
			columns = append(columns, ColumnInfo{
				Name:         colName,
				DataType:     dataType,
				IsNullable:   strings.EqualFold(isNullable, "YES"),
				DefaultValue: colDefault.String,
			})
		}

	case "sqlserver", "mssql":
		dbQualifier := ""
		pureTable := strings.TrimSpace(tableName)
		pureTable = strings.ReplaceAll(pureTable, "[", "")
		pureTable = strings.ReplaceAll(pureTable, "]", "")
		parts := strings.Split(pureTable, ".")
		if len(parts) == 3 {
			dbQualifier = "[" + parts[0] + "]."
			pureTable = parts[2]
		} else if len(parts) == 2 {
			pureTable = parts[1]
		}
		if dbQualifier == "" {
			var curDB string
			_ = db.QueryRowContext(ctx, "SELECT DB_NAME()").Scan(&curDB)
			if strings.EqualFold(curDB, "master") {
				if targetDB := intro.resolveMasterDefaultDB(ctx, db); targetDB != "" {
					dbQualifier = "[" + targetDB + "]."
				}
			}
		}
		query := fmt.Sprintf(`
			SELECT COLUMN_NAME, DATA_TYPE, IS_NULLABLE, COLUMN_DEFAULT
			FROM %sINFORMATION_SCHEMA.COLUMNS
			WHERE TABLE_NAME = @p1
			ORDER BY ORDINAL_POSITION
		`, dbQualifier)
		rows, err := db.QueryContext(ctx, query, pureTable)
		if err != nil {
			return nil, fmt.Errorf("mssql columns query failed: %w", err)
		}
		defer rows.Close()

		for rows.Next() {
			var colName, dataType, isNullable string
			var colDefault sql.NullString
			if err := rows.Scan(&colName, &dataType, &isNullable, &colDefault); err != nil {
				return nil, err
			}
			columns = append(columns, ColumnInfo{
				Name:         colName,
				DataType:     dataType,
				IsNullable:   strings.EqualFold(isNullable, "YES"),
				DefaultValue: colDefault.String,
			})
		}

	case "oracle":
		activeSchema := intro.mgr.ActiveSchema()
		var rows *sql.Rows
		var err error
		if activeSchema != "" {
			query := `
				SELECT column_name, data_type, nullable, data_default
				FROM all_tab_columns
				WHERE table_name = UPPER(:1)
				  AND owner = UPPER(:2)
				ORDER BY column_id
			`
			rows, err = db.QueryContext(ctx, query, tableName, activeSchema)
		} else {
			query := `
				SELECT column_name, data_type, nullable, data_default
				FROM all_tab_columns
				WHERE table_name = UPPER(:1)
				  AND (owner = SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') OR owner NOT IN ('SYS', 'SYSTEM', 'AUDSYS', 'XDB', 'WMSYS', 'MDSYS', 'CTXSYS'))
				ORDER BY CASE WHEN owner = SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA') THEN 0 ELSE 1 END, column_id
			`
			rows, err = db.QueryContext(ctx, query, tableName)
		}
		if err != nil {
			return nil, fmt.Errorf("oracle columns query failed: %w", err)
		}
		defer rows.Close()

		seenCol := make(map[string]bool)
		for rows.Next() {
			var colName, dataType, nullable string
			var dataDefault sql.NullString
			if err := rows.Scan(&colName, &dataType, &nullable, &dataDefault); err != nil {
				return nil, err
			}
			if seenCol[colName] {
				continue
			}
			seenCol[colName] = true
			columns = append(columns, ColumnInfo{
				Name:         colName,
				DataType:     dataType,
				IsNullable:   strings.EqualFold(nullable, "Y"),
				DefaultValue: dataDefault.String,
			})
		}

		// Fetch primary keys for Oracle
		pkQuery := `
			SELECT cols.column_name
			FROM all_constraints cons
			JOIN all_cons_columns cols ON cons.constraint_name = cols.constraint_name AND cons.owner = cols.owner
			WHERE cons.constraint_type = 'P'
			  AND cons.table_name = UPPER(:1)
			  AND cons.owner NOT IN ('SYS', 'SYSTEM')
		`
		if pkRows, pkErr := db.QueryContext(ctx, pkQuery, tableName); pkErr == nil {
			pkMap := make(map[string]bool)
			for pkRows.Next() {
				var pkCol string
				if err := pkRows.Scan(&pkCol); err == nil {
					pkMap[pkCol] = true
				}
			}
			pkRows.Close()
			for i := range columns {
				if pkMap[columns[i].Name] {
					columns[i].IsPrimaryKey = true
				}
			}
		}
	}

	detail := &TableDetail{
		TableName: tableName,
		Columns:   columns,
	}

	// Try fetching 2 sample rows to provide context to the agent
	sampleQuery := fmt.Sprintf("SELECT * FROM %s", tableName)
	switch dbType {
	case "mysql", "mariadb", "postgres", "postgresql", "sqlite", "sqlite3":
		sampleQuery += " LIMIT 2"
	case "sqlserver", "mssql":
		sampleQuery = fmt.Sprintf("SELECT TOP 2 * FROM %s", tableName)
	case "oracle":
		sampleQuery += " FETCH FIRST 2 ROWS ONLY"
	}

	sampleRes, err := intro.mgr.ExecuteQuery(sampleQuery, 2)
	if err == nil && sampleRes != nil {
		detail.SampleRows = sampleRes.Rows
	}

	return detail, nil
}

func (td *TableDetail) ToJSON() string {
	b, err := json.MarshalIndent(td, "", "  ")
	if err != nil {
		return "{}"
	}
	return string(b)
}

// TableRelationship represents a foreign key relationship between two tables
type TableRelationship struct {
	ConstraintName string `json:"constraint_name"`
	FromTable      string `json:"from_table"`
	FromColumn     string `json:"from_column"`
	ToTable        string `json:"to_table"`
	ToColumn       string `json:"to_column"`
}

// CatalogSearchResult represents a match from database catalog search
type CatalogSearchResult struct {
	TableName      string   `json:"table_name"`
	Description    string   `json:"description,omitempty"`
	MatchReason    string   `json:"match_reason"`
	MatchedColumns []string `json:"matched_columns,omitempty"`
}

// ColumnValueFreq represents a distinct value and its occurrence count in a table
type ColumnValueFreq struct {
	Value string `json:"value"`
	Count int64  `json:"count"`
}

// GetTableRelationships returns foreign key relationships for a table (or all key relations if table is empty)
func (intro *Introspector) GetTableRelationships(tableName string) ([]TableRelationship, error) {
	db := intro.mgr.DB()
	if db == nil {
		return nil, fmt.Errorf("no database connected")
	}

	dbType := intro.mgr.DBType()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var rels []TableRelationship
	cleanName := strings.TrimSpace(tableName)

	switch dbType {
	case "oracle":
		query := `
			SELECT 
				NVL(c.constraint_name, '') AS constraint_name,
				a.table_name AS from_table,
				a.column_name AS from_column,
				c_pk.table_name AS to_table,
				b.column_name AS to_column
			FROM all_cons_columns a
			JOIN all_constraints c ON a.owner = c.owner AND a.constraint_name = c.constraint_name
			JOIN all_constraints c_pk ON c.r_owner = c_pk.owner AND c.r_constraint_name = c_pk.constraint_name
			JOIN all_cons_columns b ON c_pk.owner = b.owner AND c_pk.constraint_name = b.constraint_name AND a.position = b.position
			WHERE c.constraint_type = 'R'
			  AND (:1 IS NULL OR :1 = '' OR UPPER(a.table_name) = UPPER(:1) OR UPPER(c_pk.table_name) = UPPER(:1))
			  AND a.owner NOT IN ('SYS', 'SYSTEM', 'AUDSYS', 'XDB', 'WMSYS', 'MDSYS', 'CTXSYS')
			  AND ROWNUM <= 50
			ORDER BY a.table_name
		`
		rows, err := db.QueryContext(ctx, query, cleanName)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var r TableRelationship
			if err := rows.Scan(&r.ConstraintName, &r.FromTable, &r.FromColumn, &r.ToTable, &r.ToColumn); err == nil {
				rels = append(rels, r)
			}
		}

	case "sqlserver", "mssql":
		query := `
			SELECT TOP 50
				fk.name AS constraint_name,
				tp.name AS from_table,
				cp.name AS from_column,
				tr.name AS to_table,
				cr.name AS to_column
			FROM sys.foreign_keys fk
			JOIN sys.tables tp ON fk.parent_object_id = tp.object_id
			JOIN sys.tables tr ON fk.referenced_object_id = tr.object_id
			JOIN sys.foreign_key_columns fkc ON fk.object_id = fkc.constraint_object_id
			JOIN sys.columns cp ON fkc.parent_object_id = cp.object_id AND fkc.parent_column_id = cp.column_id
			JOIN sys.columns cr ON fkc.referenced_object_id = cr.object_id AND fkc.referenced_column_id = cr.column_id
			WHERE @p1 = '' OR @p1 IS NULL OR tp.name = @p1 OR tr.name = @p1
			ORDER BY tp.name
		`
		rows, err := db.QueryContext(ctx, query, cleanName)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var r TableRelationship
			if err := rows.Scan(&r.ConstraintName, &r.FromTable, &r.FromColumn, &r.ToTable, &r.ToColumn); err == nil {
				rels = append(rels, r)
			}
		}

	case "mysql", "mariadb", "postgres", "postgresql":
		query := `
			SELECT 
				kcu.constraint_name,
				kcu.table_name AS from_table,
				kcu.column_name AS from_column,
				kcu.referenced_table_name AS to_table,
				kcu.referenced_column_name AS to_column
			FROM information_schema.key_column_usage kcu
			WHERE (? = '' OR kcu.table_name = ? OR kcu.referenced_table_name = ?)
			  AND kcu.referenced_table_name IS NOT NULL
			LIMIT 50
		`
		rows, err := db.QueryContext(ctx, query, cleanName, cleanName, cleanName)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		for rows.Next() {
			var r TableRelationship
			if err := rows.Scan(&r.ConstraintName, &r.FromTable, &r.FromColumn, &r.ToTable, &r.ToColumn); err == nil {
				rels = append(rels, r)
			}
		}

	case "sqlite", "sqlite3":
		if cleanName != "" {
			query := fmt.Sprintf(`PRAGMA foreign_key_list("%s")`, strings.ReplaceAll(cleanName, `"`, `""`))
			rows, err := db.QueryContext(ctx, query)
			if err == nil {
				defer rows.Close()
				for rows.Next() {
					var id, seq int
					var table, from, to, onUpdate, onDelete, match string
					if err := rows.Scan(&id, &seq, &table, &from, &to, &onUpdate, &onDelete, &match); err == nil {
						rels = append(rels, TableRelationship{
							ConstraintName: fmt.Sprintf("fk_%s_%s", cleanName, table),
							FromTable:      cleanName,
							FromColumn:     from,
							ToTable:        table,
							ToColumn:       to,
						})
					}
				}
			}
		}
	}

	return rels, nil
}

// SearchDatabaseCatalog performs fast semantic search over table names, column names, and comments
func (intro *Introspector) SearchDatabaseCatalog(keyword string) ([]CatalogSearchResult, error) {
	db := intro.mgr.DB()
	if db == nil {
		return nil, fmt.Errorf("no database connected")
	}

	cleanKw := strings.TrimSpace(keyword)
	if cleanKw == "" {
		return nil, fmt.Errorf("keyword cannot be empty")
	}

	// Expand Arabic/English business terms to common schema abbreviations
	var searchTerms []string
	searchTerms = append(searchTerms, cleanKw)

	lowerKw := strings.ToLower(cleanKw)
	if strings.Contains(cleanKw, "عميل") || strings.Contains(cleanKw, "عملاء") || strings.Contains(lowerKw, "cust") {
		searchTerms = append(searchTerms, "CUST", "CLIENT")
	}
	if strings.Contains(cleanKw, "حساب") || strings.Contains(lowerKw, "acc") {
		searchTerms = append(searchTerms, "ACC", "ACCOUNT", "GLS")
	}
	if strings.Contains(cleanKw, "مورد") || strings.Contains(cleanKw, "موردين") || strings.Contains(cleanKw, "موردون") ||
		strings.Contains(cleanKw, "دائن") || strings.Contains(cleanKw, "دائنين") ||
		strings.Contains(cleanKw, "التزام") || strings.Contains(cleanKw, "التزامات") ||
		strings.Contains(cleanKw, "مشتريات") || strings.Contains(lowerKw, "vend") ||
		strings.Contains(lowerKw, "supp") || strings.Contains(lowerKw, "cred") {
		searchTerms = append(searchTerms, "VEND", "SUPP", "VENDOR", "V_CODE", "PURCH", "CRED")
	}
	if strings.Contains(cleanKw, "مدين") || strings.Contains(cleanKw, "مديونية") || strings.Contains(cleanKw, "مديونيات") ||
		strings.Contains(cleanKw, "ديون") || strings.Contains(cleanKw, "رصيد") || strings.Contains(cleanKw, "أرصدة") ||
		strings.Contains(lowerKw, "bal") || strings.Contains(lowerKw, "debt") {
		searchTerms = append(searchTerms, "POST_DTL", "BAL", "DEBT", "CUST", "VEND", "ACC")
	}
	if strings.Contains(cleanKw, "فاتورة") || strings.Contains(cleanKw, "فواتير") || strings.Contains(lowerKw, "bill") || strings.Contains(lowerKw, "inv") {
		searchTerms = append(searchTerms, "BILL", "INV", "SALES", "PURCH")
	}
	if strings.Contains(cleanKw, "صنف") || strings.Contains(cleanKw, "مخزن") || strings.Contains(cleanKw, "بضاعة") || strings.Contains(lowerKw, "item") {
		searchTerms = append(searchTerms, "ITEM", "ITM", "STORE", "WAREHOUSE", "STOCK", "PRODUCT")
	}
	if strings.Contains(cleanKw, "قيد") || strings.Contains(cleanKw, "سند") || strings.Contains(cleanKw, "يومية") || strings.Contains(lowerKw, "journal") {
		searchTerms = append(searchTerms, "JOURNAL", "ENTRY", "VOUCHER", "TRANS")
	}
	if strings.Contains(cleanKw, "موظف") || strings.Contains(cleanKw, "رواتب") || strings.Contains(lowerKw, "emp") {
		searchTerms = append(searchTerms, "EMP", "STAFF", "HR")
	}
	if strings.Contains(cleanKw, "عملة") || strings.Contains(cleanKw, "صرف") || strings.Contains(lowerKw, "curr") {
		searchTerms = append(searchTerms, "CURR", "EX_RATE", "RATE")
	}

	allTables, err := intro.ListAllTables()
	if err != nil {
		return nil, err
	}
	allViews, _ := intro.ListAllViews("")

	var results []CatalogSearchResult
	seen := make(map[string]bool)

	// 1. Direct Table Name Matches
	for _, t := range allTables {
		upperT := strings.ToUpper(t)
		for _, term := range searchTerms {
			if strings.Contains(upperT, strings.ToUpper(term)) {
				if !seen[t] {
					seen[t] = true
					results = append(results, CatalogSearchResult{
						TableName:   t,
						MatchReason: fmt.Sprintf("اسم الجدول يطابق المصطلح '%s'", term),
					})
				}
				break
			}
		}
		if len(results) >= 15 {
			break
		}
	}

	// Match Views
	for _, v := range allViews {
		upperV := strings.ToUpper(v)
		for _, term := range searchTerms {
			if strings.Contains(upperV, strings.ToUpper(term)) {
				if !seen[v] {
					seen[v] = true
					results = append(results, CatalogSearchResult{
						TableName:   v,
						MatchReason: fmt.Sprintf("عرض برمجي رسمي (View) يطابق '%s'", term),
					})
				}
				break
			}
		}
		if len(results) >= 20 {
			break
		}
	}

	// 2. If fewer than 8 tables found, search matching column names across catalog in a single metadata query
	if len(results) < 8 && len(results) < 15 {
		fastMatches := intro.searchColumnsFast(searchTerms, seen, 15-len(results))
		results = append(results, fastMatches...)
	}

	return results, nil
}

// searchColumnsFast searches column names directly in the DB engine's metadata catalog
// with a single query instead of scanning every table's constraints and sample rows.
func (intro *Introspector) searchColumnsFast(searchTerms []string, seen map[string]bool, maxTables int) []CatalogSearchResult {
	if maxTables <= 0 {
		return nil
	}
	db := intro.mgr.DB()
	if db == nil {
		return nil
	}

	var upperTerms []string
	termSeen := make(map[string]bool)
	for _, t := range searchTerms {
		ut := strings.ToUpper(strings.TrimSpace(t))
		if ut == "" || termSeen[ut] {
			continue
		}
		termSeen[ut] = true
		upperTerms = append(upperTerms, ut)
	}
	if len(upperTerms) == 0 {
		return nil
	}

	dbType := intro.mgr.DBType()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tableOrder := make([]string, 0, maxTables)
	matchedByTable := make(map[string][]string)
	colSeen := make(map[string]map[string]bool)
	recordCol := func(tbl, col string) {
		if seen[tbl] {
			return
		}
		if _, exists := matchedByTable[tbl]; !exists {
			if len(tableOrder) >= maxTables {
				return
			}
			tableOrder = append(tableOrder, tbl)
			colSeen[tbl] = make(map[string]bool)
		}
		if !colSeen[tbl][col] {
			colSeen[tbl][col] = true
			matchedByTable[tbl] = append(matchedByTable[tbl], col)
		}
	}

	switch dbType {
	case "oracle":
		activeSchema := intro.mgr.ActiveSchema()
		var args []interface{}
		conds := make([]string, 0, len(upperTerms))
		idx := 1
		var ownerFilter string
		if activeSchema != "" {
			ownerFilter = fmt.Sprintf("owner = UPPER(:%d)", idx)
			args = append(args, activeSchema)
			idx++
		} else {
			ownerFilter = "owner NOT IN ('SYS','SYSTEM','AUDSYS','XDB','WMSYS','MDSYS','CTXSYS','ORDSYS','ORDDATA','APEX_040000','OUTLN','DBSNMP')"
		}
		for _, ut := range upperTerms {
			conds = append(conds, fmt.Sprintf("UPPER(column_name) LIKE :%d", idx))
			args = append(args, "%"+ut+"%")
			idx++
		}
		query := fmt.Sprintf(
			"SELECT table_name, column_name FROM all_tab_columns WHERE %s AND (%s) FETCH FIRST 80 ROWS ONLY",
			ownerFilter, strings.Join(conds, " OR "),
		)
		if rows, err := db.QueryContext(ctx, query, args...); err == nil {
			for rows.Next() {
				var tbl, col string
				if err := rows.Scan(&tbl, &col); err == nil {
					recordCol(tbl, col)
				}
			}
			rows.Close()
		}

	case "postgres", "postgresql":
		args := make([]interface{}, 0, len(upperTerms))
		conds := make([]string, 0, len(upperTerms))
		for i, ut := range upperTerms {
			conds = append(conds, fmt.Sprintf("UPPER(column_name) LIKE $%d", i+1))
			args = append(args, "%"+ut+"%")
		}
		query := fmt.Sprintf(
			"SELECT table_name, column_name FROM information_schema.columns WHERE table_schema = 'public' AND (%s) LIMIT 80",
			strings.Join(conds, " OR "),
		)
		if rows, err := db.QueryContext(ctx, query, args...); err == nil {
			for rows.Next() {
				var tbl, col string
				if err := rows.Scan(&tbl, &col); err == nil {
					recordCol(tbl, col)
				}
			}
			rows.Close()
		}

	case "mysql", "mariadb":
		args := make([]interface{}, 0, len(upperTerms))
		conds := make([]string, 0, len(upperTerms))
		for _, ut := range upperTerms {
			conds = append(conds, "UPPER(column_name) LIKE ?")
			args = append(args, "%"+ut+"%")
		}
		query := fmt.Sprintf(
			"SELECT table_name, column_name FROM information_schema.columns WHERE table_schema = DATABASE() AND (%s) LIMIT 80",
			strings.Join(conds, " OR "),
		)
		if rows, err := db.QueryContext(ctx, query, args...); err == nil {
			for rows.Next() {
				var tbl, col string
				if err := rows.Scan(&tbl, &col); err == nil {
					recordCol(tbl, col)
				}
			}
			rows.Close()
		}

	case "sqlserver", "mssql":
		args := make([]interface{}, 0, len(upperTerms))
		conds := make([]string, 0, len(upperTerms))
		for i, ut := range upperTerms {
			conds = append(conds, fmt.Sprintf("UPPER(COLUMN_NAME) LIKE @p%d", i+1))
			args = append(args, "%"+ut+"%")
		}
		query := fmt.Sprintf(
			"SELECT TOP 80 TABLE_NAME, COLUMN_NAME FROM INFORMATION_SCHEMA.COLUMNS WHERE (%s)",
			strings.Join(conds, " OR "),
		)
		if rows, err := db.QueryContext(ctx, query, args...); err == nil {
			for rows.Next() {
				var tbl, col string
				if err := rows.Scan(&tbl, &col); err == nil {
					recordCol(tbl, col)
				}
			}
			rows.Close()
		}

	case "sqlite", "sqlite3":
		tables, _ := intro.ListAllTables()
		for idx, t := range tables {
			if idx >= 60 || len(tableOrder) >= maxTables {
				break
			}
			if seen[t] {
				continue
			}
			safeTable := strings.ReplaceAll(t, `"`, `""`)
			rows, err := db.QueryContext(ctx, fmt.Sprintf(`PRAGMA table_info("%s")`, safeTable))
			if err != nil {
				continue
			}
			for rows.Next() {
				var cid, notNull, pk int
				var colName, colType string
				var dfltValue sql.NullString
				if err := rows.Scan(&cid, &colName, &colType, &notNull, &dfltValue, &pk); err == nil {
					upCol := strings.ToUpper(colName)
					for _, ut := range upperTerms {
						if strings.Contains(upCol, ut) {
							recordCol(t, colName)
							break
						}
					}
				}
			}
			rows.Close()
		}
	}

	out := make([]CatalogSearchResult, 0, len(tableOrder))
	for _, tbl := range tableOrder {
		seen[tbl] = true
		out = append(out, CatalogSearchResult{
			TableName:      tbl,
			MatchReason:    "يحتوي على حقول مطابقة",
			MatchedColumns: matchedByTable[tbl],
		})
	}
	return out
}

// InspectColumnValues retrieves distinct values and their frequency for a specific column
func (intro *Introspector) InspectColumnValues(tableName, columnName string, limit int) ([]ColumnValueFreq, error) {
	db := intro.mgr.DB()
	if db == nil {
		return nil, fmt.Errorf("no database connected")
	}

	cleanTable := strings.TrimSpace(tableName)
	cleanCol := strings.TrimSpace(columnName)
	if cleanTable == "" || cleanCol == "" {
		return nil, fmt.Errorf("table_name and column_name are required")
	}

	if limit <= 0 || limit > 50 {
		limit = 15
	}

	dbType := intro.mgr.DBType()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	var query string
	switch dbType {
	case "oracle":
		query = fmt.Sprintf(`
			SELECT TO_CHAR(%s) AS val, COUNT(*) AS cnt 
			FROM %s 
			WHERE %s IS NOT NULL 
			GROUP BY TO_CHAR(%s) 
			ORDER BY cnt DESC 
			FETCH FIRST %d ROWS ONLY
		`, cleanCol, cleanTable, cleanCol, cleanCol, limit)

	case "sqlserver", "mssql":
		query = fmt.Sprintf(`
			SELECT TOP %d CAST(%s AS VARCHAR(255)) AS val, COUNT(*) AS cnt 
			FROM %s 
			WHERE %s IS NOT NULL 
			GROUP BY CAST(%s AS VARCHAR(255)) 
			ORDER BY cnt DESC
		`, limit, cleanCol, cleanTable, cleanCol, cleanCol)

	default:
		query = fmt.Sprintf(`
			SELECT CAST(%s AS CHAR) AS val, COUNT(*) AS cnt 
			FROM %s 
			WHERE %s IS NOT NULL 
			GROUP BY CAST(%s AS CHAR) 
			ORDER BY cnt DESC 
			LIMIT %d
		`, cleanCol, cleanTable, cleanCol, cleanCol, limit)
	}

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to inspect column values: %w", err)
	}
	defer rows.Close()

	var freqs []ColumnValueFreq
	for rows.Next() {
		var f ColumnValueFreq
		var val sql.NullString
		if err := rows.Scan(&val, &f.Count); err == nil {
			f.Value = val.String
			freqs = append(freqs, f)
		}
	}

	return freqs, nil
}



// GetOnlineUserDatabases discovers active user databases in the connected server (for SQL Server/MSSQL)
func (intro *Introspector) GetOnlineUserDatabases() []string {
	db := intro.mgr.DB()
	if db == nil {
		return nil
	}
	dbType := intro.mgr.DBType()
	if dbType != "sqlserver" && dbType != "mssql" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	rows, err := db.QueryContext(ctx, "SELECT name FROM sys.databases WHERE database_id > 4 AND state_desc = 'ONLINE' ORDER BY name")
	if err != nil {
		return nil
	}
	defer rows.Close()

	var dbs []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err == nil && name != "" {
			dbs = append(dbs, name)
		}
	}
	return dbs
}

// ListAllViews returns list of all user view names in the connected database
func (intro *Introspector) ListAllViews(filter string) ([]string, error) {
	db := intro.mgr.DB()
	if db == nil {
		return nil, fmt.Errorf("no database connected")
	}

	dbType := intro.mgr.DBType()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var query string
	switch dbType {
	case "mysql", "mariadb":
		query = "SHOW FULL TABLES WHERE Table_type = 'VIEW'"
	case "postgres", "postgresql":
		query = `SELECT table_name FROM information_schema.views WHERE table_schema = 'public' ORDER BY table_name`
	case "sqlserver", "mssql":
		var curDB string
		_ = db.QueryRowContext(ctx, "SELECT DB_NAME()").Scan(&curDB)
		if strings.EqualFold(curDB, "master") {
			targetDB := intro.resolveMasterDefaultDB(ctx, db)
			if targetDB != "" {
				query = fmt.Sprintf("SELECT '%s.dbo.' + TABLE_NAME FROM [%s].INFORMATION_SCHEMA.VIEWS ORDER BY TABLE_NAME", targetDB, targetDB)
			} else {
				query = "SELECT TABLE_NAME FROM INFORMATION_SCHEMA.VIEWS ORDER BY TABLE_NAME"
			}
		} else {
			query = "SELECT TABLE_NAME FROM INFORMATION_SCHEMA.VIEWS ORDER BY TABLE_NAME"
		}
	case "oracle":
		query = `SELECT view_name FROM all_views WHERE owner NOT IN ('SYS', 'SYSTEM', 'AUDSYS', 'XDB', 'WMSYS', 'MDSYS', 'CTXSYS') ORDER BY view_name`
	case "sqlite", "sqlite3":
		query = `SELECT name FROM sqlite_master WHERE type = 'view' ORDER BY name`
	default:
		return nil, fmt.Errorf("unsupported db type for view introspection: %s", dbType)
	}

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list views: %w", err)
	}
	defer rows.Close()

	var views []string
	cleanFilter := strings.ToLower(strings.TrimSpace(filter))
	for rows.Next() {
		var name string
		if dbType == "mysql" || dbType == "mariadb" {
			var tableType string
			if err := rows.Scan(&name, &tableType); err != nil {
				return nil, err
			}
		} else {
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
		}
		if cleanFilter == "" || strings.Contains(strings.ToLower(name), cleanFilter) {
			views = append(views, name)
		}
	}
	return views, rows.Err()
}

// InspectViewDefinition retrieves the SQL definition of a database view
func (intro *Introspector) InspectViewDefinition(viewName string) (string, error) {
	db := intro.mgr.DB()
	if db == nil {
		return "", fmt.Errorf("no database connected")
	}

	cleanView := strings.TrimSpace(viewName)
	if cleanView == "" {
		return "", fmt.Errorf("view_name is required")
	}

	dbType := intro.mgr.DBType()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var sqlDef string
	switch dbType {
	case "sqlserver", "mssql":
		dbQualifier := ""
		pureView := strings.ReplaceAll(cleanView, "[", "")
		pureView = strings.ReplaceAll(pureView, "]", "")
		parts := strings.Split(pureView, ".")
		if len(parts) == 3 {
			dbQualifier = "[" + parts[0] + "]."
			pureView = parts[2]
		} else if len(parts) == 2 {
			pureView = parts[1]
		}
		if dbQualifier == "" {
			var curDB string
			_ = db.QueryRowContext(ctx, "SELECT DB_NAME()").Scan(&curDB)
			if strings.EqualFold(curDB, "master") {
				targetDB := intro.resolveMasterDefaultDB(ctx, db)
				if targetDB != "" {
					dbQualifier = "[" + targetDB + "]."
				}
			}
		}
		query := fmt.Sprintf("SELECT VIEW_DEFINITION FROM %sINFORMATION_SCHEMA.VIEWS WHERE TABLE_NAME = @p1", dbQualifier)
		err := db.QueryRowContext(ctx, query, pureView).Scan(&sqlDef)
		if err != nil {
			return "", fmt.Errorf("failed to get view definition for %s: %w", viewName, err)
		}

	case "postgres", "postgresql":
		query := `SELECT view_definition FROM information_schema.views WHERE table_name = $1`
		err := db.QueryRowContext(ctx, query, cleanView).Scan(&sqlDef)
		if err != nil {
			return "", fmt.Errorf("failed to get view definition for %s: %w", viewName, err)
		}

	case "oracle":
		query := `SELECT text FROM all_views WHERE view_name = UPPER(:1)`
		err := db.QueryRowContext(ctx, query, cleanView).Scan(&sqlDef)
		if err != nil {
			return "", fmt.Errorf("failed to get view definition for %s: %w", viewName, err)
		}

	case "mysql", "mariadb":
		query := `SELECT VIEW_DEFINITION FROM information_schema.views WHERE TABLE_NAME = ?`
		err := db.QueryRowContext(ctx, query, cleanView).Scan(&sqlDef)
		if err != nil {
			return "", fmt.Errorf("failed to get view definition for %s: %w", viewName, err)
		}

	case "sqlite", "sqlite3":
		query := `SELECT sql FROM sqlite_master WHERE type = 'view' AND name = ?`
		err := db.QueryRowContext(ctx, query, cleanView).Scan(&sqlDef)
		if err != nil {
			return "", fmt.Errorf("failed to get view definition for %s: %w", viewName, err)
		}

	default:
		return "", fmt.Errorf("unsupported db type: %s", dbType)
	}

	return strings.TrimSpace(sqlDef), nil
}
