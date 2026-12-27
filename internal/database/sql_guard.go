package database

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	ErrReadOnlyViolation = errors.New("read-only mode active: modifying statements (INSERT, UPDATE, DELETE, DROP, ALTER, etc.) are blocked")
	ErrEmptyQuery        = errors.New("query is empty")
)

// SQLGuard checks queries for safety rules
type SQLGuard struct {
	readOnly bool
}

func NewSQLGuard(readOnly bool) *SQLGuard {
	return &SQLGuard{readOnly: readOnly}
}

func (g *SQLGuard) SetReadOnly(ro bool) {
	g.readOnly = ro
}

func (g *SQLGuard) IsReadOnly() bool {
	return g.readOnly
}

var forbiddenInReadOnly = []string{
	"INSERT", "UPDATE", "DELETE", "DROP", "ALTER", "TRUNCATE",
	"CREATE", "REPLACE", "EXEC", "EXECUTE", "MERGE", "GRANT",
	"REVOKE", "CALL", "LOCK", "RENAME",
	"BEGIN", "DECLARE", "LOAD", "COPY", "ATTACH", "DETACH", "VACUUM",
	"UTL_HTTP", "UTL_TCP", "UTL_FILE", "UTL_SMTP", "UTL_INADDR", "HTTPURITYPE",
	"DBMS_LDAP", "DBMS_SCHEDULER", "DBMS_JOB", "DBMS_SYS_SQL",
	"XP_CMDSHELL", "SP_OACREATE", "OPENROWSET", "OPENDATASOURCE",
}

// hasMultipleStatements returns true if there is a semicolon outside single-quoted strings
// followed by non-whitespace characters.
func hasMultipleStatements(sql string) bool {
	inSingleQuote := false
	for i := 0; i < len(sql); i++ {
		ch := sql[i]
		if ch == '\'' {
			// Handle escaped single quote ''
			if inSingleQuote && i+1 < len(sql) && sql[i+1] == '\'' {
				i++
				continue
			}
			inSingleQuote = !inSingleQuote
			continue
		}
		if !inSingleQuote && ch == ';' {
			rest := strings.TrimSpace(sql[i+1:])
			if rest != "" {
				return true
			}
		}
	}
	return false
}

// CleanQuery removes comments and trims query
func CleanQuery(query string) string {
	// Remove single line comments (-- ...)
	reSingle := regexp.MustCompile(`--.*`)
	q := reSingle.ReplaceAllString(query, "")

	// Remove multi line comments (/* ... */)
	reMulti := regexp.MustCompile(`/\*[\s\S]*?\*/`)
	q = reMulti.ReplaceAllString(q, "")

	return strings.TrimSpace(q)
}

// CheckValidate checks whether the query is permissible
func (g *SQLGuard) CheckValidate(query string) error {
	cleaned := CleanQuery(query)
	if cleaned == "" {
		return ErrEmptyQuery
	}

	if !g.readOnly {
		return nil
	}

	// In read-only mode, only SELECT, WITH (common table expressions), SHOW, DESCRIBE, EXPLAIN, PRAGMA (read-only) are allowed
	// We extract words or check forbidden keywords
	upper := strings.ToUpper(cleaned)

	// First verify the statement starts with an allowed query verb
	allowedPrefixes := []string{"SELECT", "WITH", "SHOW", "DESC", "DESCRIBE", "EXPLAIN", "PRAGMA"}
	hasAllowedPrefix := false
	for _, prefix := range allowedPrefixes {
		if strings.HasPrefix(upper, prefix) {
			hasAllowedPrefix = true
			break
		}
	}

	if !hasAllowedPrefix {
		return fmt.Errorf("%w: statement must begin with SELECT, WITH, SHOW, DESCRIBE, or EXPLAIN", ErrReadOnlyViolation)
	}

	if hasMultipleStatements(cleaned) {
		return fmt.Errorf("%w: multiple statements separated by ';' are forbidden in read-only mode", ErrReadOnlyViolation)
	}

	if strings.HasPrefix(upper, "PRAGMA") && strings.Contains(upper, "=") {
		return fmt.Errorf("%w: modifying PRAGMA statements are forbidden in read-only mode", ErrReadOnlyViolation)
	}

	// Check if any forbidden keyword appears as a standalone word (to catch e.g. "SELECT ...; DROP TABLE ...")
	for _, keyword := range forbiddenInReadOnly {
		pattern := fmt.Sprintf(`\b%s\b`, keyword)
		matched, _ := regexp.MatchString(pattern, upper)
		if matched {
			// Special case: check if it's "INTO" with INSERT or SELECT INTO which modifies database
			return fmt.Errorf("%w: detected forbidden keyword '%s'", ErrReadOnlyViolation, keyword)
		}
	}

	// Also block SELECT ... INTO
	if regexp.MustCompile(`\bINTO\b`).MatchString(upper) {
		return fmt.Errorf("%w: 'INTO' clause is forbidden in read-only mode", ErrReadOnlyViolation)
	}

	return nil
}
