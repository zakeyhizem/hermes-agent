package memory

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

type LocalStore struct {
	db *sql.DB
	mu sync.RWMutex
}

type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	Phone        string    `json:"phone"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"` // "admin" or "user"
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type SchemaItem struct {
	ID             int64     `json:"id"`
	TableName      string    `json:"table_name"`
	Summary        string    `json:"summary"`
	ColumnsJSON    string    `json:"columns_json"`
	SampleDataJSON string    `json:"sample_data_json,omitempty"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type LearnedInsight struct {
	ID        int64     `json:"id"`
	Category  string    `json:"category"`
	Title     string    `json:"title"`
	Insight   string    `json:"insight"`
	SampleSQL string    `json:"sample_sql,omitempty"`
	Source    string    `json:"source"` // "auto" or "manual"
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ChatMessage struct {
	ID               int64     `json:"id"`
	SessionID        string    `json:"session_id"`
	Role             string    `json:"role"`
	Content          string    `json:"content"`
	ThoughtStepsJSON string    `json:"thought_steps_json,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
}

type ChatSession struct {
	SessionID    string    `json:"session_id"`
	Title        string    `json:"title"`
	Channel      string    `json:"channel"`
	SenderLabel  string    `json:"sender_label,omitempty"`
	StartedAt    time.Time `json:"started_at,omitempty"`
	LastActivity time.Time `json:"last_activity"`
	IsPinned     bool      `json:"is_pinned"`
	IsArchived   bool      `json:"is_archived"`
}

type ScheduledTask struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	CronExpr        string     `json:"cron_expr"`
	Prompt          string     `json:"prompt"`
	Channel         string     `json:"channel"`          // "whatsapp" or "telegram"
	TargetRecipient string     `json:"target_recipient"` // phone number or chat ID
	Enabled         bool       `json:"enabled"`
	LastRun         *time.Time `json:"last_run,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type WhitelistEntry struct {
	ID         int64     `json:"id"`
	Channel    string    `json:"channel"`    // "whatsapp", "telegram", or "all"
	Identifier string    `json:"identifier"` // phone number or chat id
	Label      string    `json:"label"`
	CreatedAt  time.Time `json:"created_at"`
}

func parseTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	formats := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999",
		"2006-01-02 15:04:05",
		"2006-01-02T15:04:05",
	}
	for _, f := range formats {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Now()
}

func NewLocalStore(dbPath string) (*LocalStore, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=busy_timeout(15000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite store: %w", err)
	}
	db.SetMaxOpenConns(4)

	store := &LocalStore{db: db}
	if err := store.initMigrations(); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to run migrations: %w", err)
	}

	_ = store.EnsureDefaultAdmin()

	return store, nil
}

func (s *LocalStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.db.Close()
}

func (s *LocalStore) DB() *sql.DB {
	return s.db
}

func (s *LocalStore) initMigrations() error {
	queries := []string{
		`CREATE TABLE IF NOT EXISTS app_settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS schema_memory (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			table_name TEXT NOT NULL UNIQUE,
			summary TEXT NOT NULL,
			columns_json TEXT NOT NULL,
			sample_data_json TEXT DEFAULT '',
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS learned_insights (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			category TEXT NOT NULL,
			title TEXT NOT NULL,
			insight TEXT NOT NULL,
			sample_sql TEXT DEFAULT '',
			source TEXT DEFAULT 'auto',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS chat_messages (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id TEXT NOT NULL,
			role TEXT NOT NULL,
			content TEXT NOT NULL,
			thought_steps_json TEXT DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS scheduled_tasks (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			cron_expr TEXT NOT NULL,
			prompt TEXT NOT NULL,
			channel TEXT NOT NULL,
			target_recipient TEXT NOT NULL,
			enabled INTEGER NOT NULL DEFAULT 1,
			last_run TEXT,
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS whitelist (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			channel TEXT NOT NULL,
			identifier TEXT NOT NULL,
			label TEXT NOT NULL,
			created_at TEXT NOT NULL,
			UNIQUE(channel, identifier)
		);`,
		`CREATE TABLE IF NOT EXISTS users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			username TEXT NOT NULL UNIQUE,
			name TEXT NOT NULL,
			email TEXT DEFAULT '',
			phone TEXT DEFAULT '',
			password_hash TEXT NOT NULL,
			role TEXT NOT NULL DEFAULT 'user',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS chat_session_metadata (
			session_id TEXT PRIMARY KEY,
			custom_title TEXT DEFAULT '',
			is_pinned INTEGER DEFAULT 0,
			is_archived INTEGER DEFAULT 0,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS debt_campaigns (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			min_amount REAL NOT NULL DEFAULT 0,
			currency TEXT DEFAULT '',
			status TEXT NOT NULL DEFAULT 'draft',
			cron_expr TEXT NOT NULL DEFAULT '0 9 * * *',
			message_template TEXT NOT NULL,
			balance_query_sql TEXT DEFAULT '',
			statement_query_sql TEXT DEFAULT '',
			admin_phone TEXT DEFAULT '',
			last_run_at TEXT DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS debt_campaign_targets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			campaign_id INTEGER NOT NULL,
			account_id TEXT NOT NULL,
			customer_name TEXT NOT NULL,
			phone TEXT DEFAULT '',
			phone_normalized TEXT DEFAULT '',
			balance REAL NOT NULL DEFAULT 0,
			currency TEXT DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending',
			followup_count INTEGER NOT NULL DEFAULT 0,
			last_sent_at TEXT DEFAULT '',
			last_reply_at TEXT DEFAULT '',
			last_customer_message TEXT DEFAULT '',
			promise_date TEXT DEFAULT '',
			promise_amount TEXT DEFAULT '',
			promise_note TEXT DEFAULT '',
			statement_requested INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL,
			UNIQUE(campaign_id, account_id),
			FOREIGN KEY(campaign_id) REFERENCES debt_campaigns(id) ON DELETE CASCADE
		);`,
		`CREATE INDEX IF NOT EXISTS idx_debt_targets_phone ON debt_campaign_targets(phone_normalized);`,
	}

	for _, q := range queries {
		if _, err := s.db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

// ----------------- Settings -----------------

func (s *LocalStore) GetSetting(key string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var val string
	err := s.db.QueryRow("SELECT value FROM app_settings WHERE key = ?", key).Scan(&val)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return val, err
}

func (s *LocalStore) SetSetting(key, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec(
		"INSERT INTO app_settings (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		key, value,
	)
	return err
}

func (s *LocalStore) GetAllSettings() (map[string]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query("SELECT key, value FROM app_settings")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	res := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		res[k] = v
	}
	return res, rows.Err()
}

// ----------------- Schema Memory -----------------

func (s *LocalStore) SaveSchemaItem(item *SchemaItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	nowStr := now.Format(time.RFC3339)
	_, err := s.db.Exec(`
		INSERT INTO schema_memory (table_name, summary, columns_json, sample_data_json, updated_at)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(table_name) DO UPDATE SET
			summary = excluded.summary,
			columns_json = excluded.columns_json,
			sample_data_json = excluded.sample_data_json,
			updated_at = excluded.updated_at
	`, item.TableName, item.Summary, item.ColumnsJSON, item.SampleDataJSON, nowStr)
	if err == nil {
		item.UpdatedAt = now
	}
	return err
}

func (s *LocalStore) GetSchemaItem(tableName string) (*SchemaItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var item SchemaItem
	var timeStr string
	err := s.db.QueryRow(`
		SELECT id, table_name, summary, columns_json, sample_data_json, updated_at
		FROM schema_memory WHERE table_name = ?
	`, tableName).Scan(&item.ID, &item.TableName, &item.Summary, &item.ColumnsJSON, &item.SampleDataJSON, &timeStr)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item.UpdatedAt = parseTime(timeStr)
	return &item, nil
}

func (s *LocalStore) SearchSchemaMemory(keyword string) ([]SchemaItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	query := `
		SELECT id, table_name, summary, columns_json, sample_data_json, updated_at
		FROM schema_memory
		WHERE instr(lower(table_name), lower(?)) > 0
		   OR instr(lower(summary), lower(?)) > 0
		   OR instr(lower(columns_json), lower(?)) > 0
		ORDER BY updated_at DESC
	`
	rows, err := s.db.Query(query, keyword, keyword, keyword)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []SchemaItem
	for rows.Next() {
		var item SchemaItem
		var timeStr string
		if err := rows.Scan(&item.ID, &item.TableName, &item.Summary, &item.ColumnsJSON, &item.SampleDataJSON, &timeStr); err != nil {
			return nil, err
		}
		item.UpdatedAt = parseTime(timeStr)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *LocalStore) GetAllSchemaItems() ([]SchemaItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`
		SELECT id, table_name, summary, columns_json, sample_data_json, updated_at
		FROM schema_memory ORDER BY table_name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []SchemaItem
	for rows.Next() {
		var item SchemaItem
		var timeStr string
		if err := rows.Scan(&item.ID, &item.TableName, &item.Summary, &item.ColumnsJSON, &item.SampleDataJSON, &timeStr); err != nil {
			return nil, err
		}
		item.UpdatedAt = parseTime(timeStr)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *LocalStore) UpdateSchemaSummary(id int64, summary string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	nowStr := time.Now().Format(time.RFC3339)
	_, err := s.db.Exec("UPDATE schema_memory SET summary = ?, updated_at = ? WHERE id = ?", summary, nowStr, id)
	return err
}

func (s *LocalStore) DeleteSchemaItem(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec("DELETE FROM schema_memory WHERE id = ?", id)
	return err
}

func (s *LocalStore) ClearAllSchemaMemory() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec("DELETE FROM schema_memory")
	return err
}

// ----------------- Self-Learning (Learned Insights) -----------------

func (s *LocalStore) AddLearnedInsight(item *LearnedInsight) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	nowStr := now.Format(time.RFC3339)
	if item.Category == "" {
		item.Category = "قواعد عامة"
	}
	if item.Source == "" {
		item.Source = "auto"
	}

	res, err := s.db.Exec(`
		INSERT INTO learned_insights (category, title, insight, sample_sql, source, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, item.Category, item.Title, item.Insight, item.SampleSQL, item.Source, nowStr, nowStr)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err == nil {
		item.ID = id
		item.CreatedAt = now
		item.UpdatedAt = now
	}
	return nil
}

func (s *LocalStore) GetLearnedInsights(search string) ([]LearnedInsight, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var rows *sql.Rows
	var err error

	if strings.TrimSpace(search) != "" {
		query := `
			SELECT id, category, title, insight, sample_sql, source, created_at, updated_at
			FROM learned_insights
			WHERE instr(lower(title), lower(?)) > 0
			   OR instr(lower(category), lower(?)) > 0
			   OR instr(lower(insight), lower(?)) > 0
			   OR instr(lower(sample_sql), lower(?)) > 0
			ORDER BY id DESC
		`
		rows, err = s.db.Query(query, search, search, search, search)
	} else {
		query := `
			SELECT id, category, title, insight, sample_sql, source, created_at, updated_at
			FROM learned_insights
			ORDER BY id DESC
		`
		rows, err = s.db.Query(query)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []LearnedInsight
	for rows.Next() {
		var item LearnedInsight
		var cAtStr, uAtStr string
		var sampleSQL sql.NullString
		if err := rows.Scan(&item.ID, &item.Category, &item.Title, &item.Insight, &sampleSQL, &item.Source, &cAtStr, &uAtStr); err != nil {
			return nil, err
		}
		item.SampleSQL = sampleSQL.String
		item.CreatedAt, _ = time.Parse(time.RFC3339, cAtStr)
		item.UpdatedAt, _ = time.Parse(time.RFC3339, uAtStr)
		list = append(list, item)
	}
	return list, nil
}

func (s *LocalStore) UpdateLearnedInsight(item *LearnedInsight) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	nowStr := time.Now().Format(time.RFC3339)
	_, err := s.db.Exec(`
		UPDATE learned_insights 
		SET category = ?, title = ?, insight = ?, sample_sql = ?, updated_at = ?
		WHERE id = ?
	`, item.Category, item.Title, item.Insight, item.SampleSQL, nowStr, item.ID)
	return err
}

func (s *LocalStore) DeleteLearnedInsight(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec("DELETE FROM learned_insights WHERE id = ?", id)
	return err
}

func (s *LocalStore) ClearLearnedInsights() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec("DELETE FROM learned_insights")
	return err
}

// ----------------- Chat History -----------------

func (s *LocalStore) AddChatMessage(msg *ChatMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	nowStr := now.Format(time.RFC3339)
	res, err := s.db.Exec(`
		INSERT INTO chat_messages (session_id, role, content, thought_steps_json, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, msg.SessionID, msg.Role, msg.Content, msg.ThoughtStepsJSON, nowStr)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err == nil {
		msg.ID = id
		msg.CreatedAt = now
	}
	return err
}

func (s *LocalStore) GetChatHistory(sessionID string, limit int) ([]ChatMessage, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if limit <= 0 {
		limit = 50
	}
	rows, err := s.db.Query(`
		SELECT id, session_id, role, content, thought_steps_json, created_at
		FROM (
			SELECT id, session_id, role, content, thought_steps_json, created_at
			FROM chat_messages
			WHERE session_id = ?
			ORDER BY id DESC
			LIMIT ?
		)
		ORDER BY id ASC
	`, sessionID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var msgs []ChatMessage
	for rows.Next() {
		var m ChatMessage
		var timeStr string
		if err := rows.Scan(&m.ID, &m.SessionID, &m.Role, &m.Content, &m.ThoughtStepsJSON, &timeStr); err != nil {
			return nil, err
		}
		m.CreatedAt = parseTime(timeStr)
		msgs = append(msgs, m)
	}
	return msgs, rows.Err()
}

func (s *LocalStore) RollbackChatFromMessage(sessionID string, messageID int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec("DELETE FROM chat_messages WHERE session_id = ? AND id >= ?", sessionID, messageID)
	return err
}

func (s *LocalStore) ClearChatHistory(sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if sessionID == "" {
		s.db.Exec("DELETE FROM chat_session_metadata")
		_, err := s.db.Exec("DELETE FROM chat_messages")
		return err
	}
	s.db.Exec("DELETE FROM chat_session_metadata WHERE session_id = ?", sessionID)
	_, err := s.db.Exec("DELETE FROM chat_messages WHERE session_id = ?", sessionID)
	return err
}

func (s *LocalStore) UpdateSessionMetadata(sessionID string, customTitle *string, isPinned *bool, isArchived *bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC().Format(time.RFC3339)

	_, err := s.db.Exec(`
		INSERT INTO chat_session_metadata (session_id, custom_title, is_pinned, is_archived, updated_at)
		VALUES (?, '', 0, 0, ?)
		ON CONFLICT(session_id) DO NOTHING
	`, sessionID, now)
	if err != nil {
		return err
	}

	if customTitle != nil {
		_, err = s.db.Exec(`UPDATE chat_session_metadata SET custom_title = ?, updated_at = ? WHERE session_id = ?`, strings.TrimSpace(*customTitle), now, sessionID)
		if err != nil {
			return err
		}
	}
	if isPinned != nil {
		pVal := 0
		if *isPinned {
			pVal = 1
		}
		_, err = s.db.Exec(`UPDATE chat_session_metadata SET is_pinned = ?, updated_at = ? WHERE session_id = ?`, pVal, now, sessionID)
		if err != nil {
			return err
		}
	}
	if isArchived != nil {
		aVal := 0
		if *isArchived {
			aVal = 1
		}
		_, err = s.db.Exec(`UPDATE chat_session_metadata SET is_archived = ?, updated_at = ? WHERE session_id = ?`, aVal, now, sessionID)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *LocalStore) HasCustomSessionTitle(sessionID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var title string
	err := s.db.QueryRow(`SELECT COALESCE(custom_title, '') FROM chat_session_metadata WHERE session_id = ?`, sessionID).Scan(&title)
	if err != nil {
		return false
	}
	return strings.TrimSpace(title) != ""
}

func (s *LocalStore) getUserByIDInternal(id int64) (*User, error) {
	row := s.db.QueryRow(`
		SELECT id, username, name, email, phone, password_hash, role, created_at, updated_at
		FROM users WHERE id = ?
	`, id)

	var u User
	var cAt, uAt string
	if err := row.Scan(&u.ID, &u.Username, &u.Name, &u.Email, &u.Phone, &u.PasswordHash, &u.Role, &cAt, &uAt); err != nil {
		return nil, err
	}
	u.CreatedAt = parseTime(cAt)
	u.UpdatedAt = parseTime(uAt)
	return &u, nil
}

func (s *LocalStore) GetRecentChatSessions(limit int) ([]ChatSession, error) {
	return s.GetRecentChatSessionsForUser(nil, limit)
}

func (s *LocalStore) GetRecentChatSessionsForUser(user *User, limit int) ([]ChatSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if limit <= 0 {
		limit = 30
	}

	var rows *sql.Rows
	var err error

	if user != nil && user.Role != "admin" {
		// Strict BOLA/IDOR isolation: Regular user sees ONLY their own sessions!
		prefixPattern := fmt.Sprintf("web:u%d:%%", user.ID)
		exactPattern := fmt.Sprintf("web:u%d", user.ID)
		query := `
			SELECT m.session_id,
			       COALESCE(NULLIF(meta.custom_title, ''), (SELECT content FROM chat_messages WHERE session_id = m.session_id AND role = 'user' ORDER BY id ASC LIMIT 1), 'محادثة جديدة') as title,
			       MIN(m.created_at) as started_at,
			       MAX(m.created_at) as last_activity,
			       COALESCE(meta.is_pinned, 0) as is_pinned,
			       COALESCE(meta.is_archived, 0) as is_archived
			FROM chat_messages m
			LEFT JOIN chat_session_metadata meta ON m.session_id = meta.session_id
			WHERE m.session_id LIKE ? OR m.session_id = ?
			GROUP BY m.session_id
			ORDER BY is_pinned DESC, last_activity DESC
			LIMIT ?
		`
		rows, err = s.db.Query(query, prefixPattern, exactPattern, limit)
	} else {
		// Admin sees all sessions across web, whatsapp, telegram (excluding isolated debtor sessions)
		query := `
			SELECT m.session_id,
			       COALESCE(NULLIF(meta.custom_title, ''), (SELECT content FROM chat_messages WHERE session_id = m.session_id AND role = 'user' ORDER BY id ASC LIMIT 1), 'محادثة جديدة') as title,
			       MIN(m.created_at) as started_at,
			       MAX(m.created_at) as last_activity,
			       COALESCE(meta.is_pinned, 0) as is_pinned,
			       COALESCE(meta.is_archived, 0) as is_archived
			FROM chat_messages m
			LEFT JOIN chat_session_metadata meta ON m.session_id = meta.session_id
			WHERE m.session_id NOT LIKE 'debt_customer:%'
			GROUP BY m.session_id
			ORDER BY is_pinned DESC, last_activity DESC
			LIMIT ?
		`
		rows, err = s.db.Query(query, limit)
	}
	if err != nil {
		return nil, err
	}

	var sessions []ChatSession
	for rows.Next() {
		var cs ChatSession
		var startedStr, timeStr string
		var isPinnedInt, isArchivedInt int
		if err := rows.Scan(&cs.SessionID, &cs.Title, &startedStr, &timeStr, &isPinnedInt, &isArchivedInt); err != nil {
			rows.Close()
			return nil, err
		}
		cs.StartedAt = parseTime(startedStr)
		cs.LastActivity = parseTime(timeStr)
		cs.IsPinned = (isPinnedInt == 1)
		cs.IsArchived = (isArchivedInt == 1)
		cs.Channel = "web"

		title := strings.TrimSpace(cs.Title)
		for strings.HasPrefix(title, "[") {
			closeIdx := strings.Index(title, "]")
			if closeIdx == -1 {
				break
			}
			title = strings.TrimSpace(title[closeIdx+1:])
		}
		if lastBracket := strings.LastIndex(title, "["); lastBracket != -1 {
			tag := title[lastBracket:]
			if strings.Contains(tag, "تنبيه:") || strings.Contains(tag, "ملاحظة") {
				title = strings.TrimSpace(title[:lastBracket])
			}
		}
		title = strings.ReplaceAll(title, "\n", " ")
		title = strings.TrimSpace(title)
		if title == "" || strings.HasPrefix(title, "??") {
			title = "محادثة جديدة"
		}

		runes := []rune(title)
		if len(runes) > 40 {
			title = string(runes[:37]) + "..."
		}
		cs.Title = title
		sessions = append(sessions, cs)
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		return nil, rowsErr
	}

	// Enrich channel labels and user names only after closing rows so we never hold a cursor open across nested queries.
	for i := range sessions {
		sid := sessions[i].SessionID
		if strings.HasPrefix(sid, "whatsapp:") {
			sessions[i].Channel = "whatsapp"
			sender := strings.TrimPrefix(sid, "whatsapp:")
			if lbl := s.getWhitelistLabelInternal("whatsapp", sender); lbl != "" {
				sessions[i].SenderLabel = lbl
			}
		} else if strings.HasPrefix(sid, "telegram:") {
			sessions[i].Channel = "telegram"
			sender := strings.TrimPrefix(sid, "telegram:")
			if lbl := s.getWhitelistLabelInternal("telegram", sender); lbl != "" {
				sessions[i].SenderLabel = lbl
			}
		} else if strings.HasPrefix(sid, "web:u") {
			parts := strings.Split(sid, ":")
			if len(parts) >= 2 && strings.HasPrefix(parts[1], "u") {
				uidStr := strings.TrimPrefix(parts[1], "u")
				if uid, err := strconv.ParseInt(uidStr, 10, 64); err == nil {
					if u, err := s.getUserByIDInternal(uid); err == nil && u != nil {
						if user != nil && user.Role == "admin" {
							sessions[i].SenderLabel = "المستخدم: " + u.Name
						}
					}
				}
			}
		} else if sid == "web_dashboard" || strings.HasPrefix(sid, "session_") {
			if user != nil && user.Role == "admin" {
				sessions[i].SenderLabel = "لوحة التحكم (الرئيسية)"
			}
		}
	}
	return sessions, nil
}

// ----------------- Scheduled Tasks -----------------

func (s *LocalStore) AddScheduledTask(task *ScheduledTask) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	nowStr := now.Format(time.RFC3339)
	res, err := s.db.Exec(`
		INSERT INTO scheduled_tasks (name, cron_expr, prompt, channel, target_recipient, enabled, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, task.Name, task.CronExpr, task.Prompt, task.Channel, task.TargetRecipient, task.Enabled, nowStr)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err == nil {
		task.ID = id
		task.CreatedAt = now
	}
	return err
}

func (s *LocalStore) GetAllScheduledTasks() ([]ScheduledTask, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`
		SELECT id, name, cron_expr, prompt, channel, target_recipient, enabled, last_run, created_at
		FROM scheduled_tasks ORDER BY id DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tasks []ScheduledTask
	for rows.Next() {
		var t ScheduledTask
		var lastRunStr sql.NullString
		var createdStr string
		if err := rows.Scan(&t.ID, &t.Name, &t.CronExpr, &t.Prompt, &t.Channel, &t.TargetRecipient, &t.Enabled, &lastRunStr, &createdStr); err != nil {
			return nil, err
		}
		if lastRunStr.Valid && lastRunStr.String != "" {
			tt := parseTime(lastRunStr.String)
			t.LastRun = &tt
		}
		t.CreatedAt = parseTime(createdStr)
		tasks = append(tasks, t)
	}
	return tasks, rows.Err()
}

func (s *LocalStore) UpdateTaskLastRun(id int64, t time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	tStr := t.Format(time.RFC3339)
	_, err := s.db.Exec("UPDATE scheduled_tasks SET last_run = ? WHERE id = ?", tStr, id)
	return err
}

func (s *LocalStore) DeleteScheduledTask(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec("DELETE FROM scheduled_tasks WHERE id = ?", id)
	return err
}

func (s *LocalStore) ToggleScheduledTask(id int64, enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec("UPDATE scheduled_tasks SET enabled = ? WHERE id = ?", enabled, id)
	return err
}

// ----------------- Whitelist -----------------

func (s *LocalStore) AddWhitelistEntry(entry *WhitelistEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	nowStr := now.Format(time.RFC3339)
	res, err := s.db.Exec(`
		INSERT INTO whitelist (channel, identifier, label, created_at)
		VALUES (?, ?, ?, ?)
		ON CONFLICT(channel, identifier) DO UPDATE SET label = excluded.label
	`, entry.Channel, entry.Identifier, entry.Label, nowStr)
	if err != nil {
		return err
	}
	id, err := res.LastInsertId()
	if err == nil {
		entry.ID = id
		entry.CreatedAt = now
	}
	return err
}

func (s *LocalStore) GetAllWhitelistEntries() ([]WhitelistEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rows, err := s.db.Query(`SELECT id, channel, identifier, label, created_at FROM whitelist ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []WhitelistEntry
	for rows.Next() {
		var w WhitelistEntry
		var createdStr string
		if err := rows.Scan(&w.ID, &w.Channel, &w.Identifier, &w.Label, &createdStr); err != nil {
			return nil, err
		}
		w.CreatedAt = parseTime(createdStr)
		list = append(list, w)
	}
	return list, rows.Err()
}

func (s *LocalStore) DeleteWhitelistEntry(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := s.db.Exec("DELETE FROM whitelist WHERE id = ?", id)
	return err
}

func cleanDigits(str string) string {
	var b strings.Builder
	for _, r := range str {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (s *LocalStore) getWhitelistLabelInternal(channel, identifier string) string {
	cleanID := cleanDigits(identifier)
	rows, err := s.db.Query(`
		SELECT identifier, label FROM whitelist
		WHERE channel = ? OR channel = 'all'
	`, channel)
	if err != nil {
		return ""
	}
	defer rows.Close()

	for rows.Next() {
		var storedID, label string
		if err := rows.Scan(&storedID, &label); err != nil {
			continue
		}
		if storedID == identifier {
			return label
		}
		storedClean := cleanDigits(storedID)
		if storedClean != "" && cleanID != "" {
			if storedClean == cleanID || strings.HasSuffix(cleanID, storedClean) || strings.HasSuffix(storedClean, cleanID) {
				return label
			}
		}
	}
	return ""
}

func (s *LocalStore) GetWhitelistLabel(channel, identifier string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.getWhitelistLabelInternal(channel, identifier), nil
}

func (s *LocalStore) IsAllowed(channel, identifier string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM whitelist").Scan(&count); err != nil {
		return false, err
	}
	if count == 0 {
		return true, nil
	}

	cleanID := cleanDigits(identifier)
	rows, err := s.db.Query(`
		SELECT identifier FROM whitelist
		WHERE channel = ? OR channel = 'all'
	`, channel)
	if err != nil {
		return false, err
	}
	defer rows.Close()

	for rows.Next() {
		var storedID string
		if err := rows.Scan(&storedID); err != nil {
			continue
		}
		if storedID == identifier {
			return true, nil
		}
		storedClean := cleanDigits(storedID)
		if storedClean != "" && cleanID != "" {
			if storedClean == cleanID || strings.HasSuffix(cleanID, storedClean) || strings.HasSuffix(storedClean, cleanID) {
				return true, nil
			}
		}
	}
	return false, nil
}

func ToJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// ----------------- Users & Authentication -----------------

func (s *LocalStore) EnsureDefaultAdmin() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var count int
	err := s.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	if err != nil {
		return err
	}
	if count == 0 {
		defaultPass := strings.TrimSpace(os.Getenv("ORVIO_ADMIN_PASSWORD"))
		if defaultPass == "" {
			defaultPass = "admin123"
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(defaultPass), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		now := time.Now().Format(time.RFC3339)
		_, err = s.db.Exec(`
			INSERT INTO users (id, username, name, email, phone, password_hash, role, created_at, updated_at)
			VALUES (1, 'admin', 'System Admin', 'admin@orvio.local', '0000000000', ?, 'admin', ?, ?)
		`, string(hash), now, now)
		return err
	}
	return nil
}

func (s *LocalStore) AuthenticateUser(identifier, password string) (*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ident := strings.TrimSpace(identifier)
	if ident == "" || password == "" {
		return nil, fmt.Errorf("يرجى إدخال اسم المستخدم/البريد/الهاتف وكلمة المرور")
	}

	cleanPhone := cleanDigits(ident)

	row := s.db.QueryRow(`
		SELECT id, username, name, email, phone, password_hash, role, created_at, updated_at
		FROM users
		WHERE LOWER(username) = LOWER(?)
		   OR LOWER(email) = LOWER(?)
		   OR phone = ?
		   OR phone = ?
		   OR name = ?
		LIMIT 1
	`, ident, ident, ident, cleanPhone, ident)

	var u User
	var cAt, uAt string
	if err := row.Scan(&u.ID, &u.Username, &u.Name, &u.Email, &u.Phone, &u.PasswordHash, &u.Role, &cAt, &uAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("بيانات الدخول غير صحيحة")
		}
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, fmt.Errorf("بيانات الدخول غير صحيحة")
	}

	u.CreatedAt = parseTime(cAt)
	u.UpdatedAt = parseTime(uAt)
	return &u, nil
}

func (s *LocalStore) GetUserByID(id int64) (*User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	row := s.db.QueryRow(`
		SELECT id, username, name, email, phone, password_hash, role, created_at, updated_at
		FROM users WHERE id = ?
	`, id)

	var u User
	var cAt, uAt string
	if err := row.Scan(&u.ID, &u.Username, &u.Name, &u.Email, &u.Phone, &u.PasswordHash, &u.Role, &cAt, &uAt); err != nil {
		return nil, err
	}
	u.CreatedAt = parseTime(cAt)
	u.UpdatedAt = parseTime(uAt)
	return &u, nil
}

// GetUsers lists all users.
// User 1 is protected and NEVER visible to regular users ("وليكون المستخدم رقم 1 غير ظاهر للبقية").
func (s *LocalStore) GetUsers(callingUserID int64) ([]User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if callingUserID != 1 {
		return nil, fmt.Errorf("غير مصرح لك باستعراض قائمة المستخدمين")
	}

	// For User 1, list the added users (User 1 is hidden from the list as requested)
	rows, err := s.db.Query(`
		SELECT id, username, name, email, phone, role, created_at, updated_at
		FROM users
		WHERE id != 1
		ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var u User
		var cAt, uAt string
		if err := rows.Scan(&u.ID, &u.Username, &u.Name, &u.Email, &u.Phone, &u.Role, &cAt, &uAt); err != nil {
			return nil, err
		}
		u.CreatedAt = parseTime(cAt)
		u.UpdatedAt = parseTime(uAt)
		users = append(users, u)
	}
	return users, rows.Err()
}

func (s *LocalStore) CreateUser(u *User, plainPassword string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	username := strings.TrimSpace(u.Username)
	name := strings.TrimSpace(u.Name)
	if username == "" || name == "" {
		return fmt.Errorf("اسم المستخدم والاسم الكامل مطلوبان")
	}
	if len(plainPassword) < 4 {
		return fmt.Errorf("كلمة المرور يجب أن لا تقل عن 4 خانات")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(plainPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	now := time.Now().Format(time.RFC3339)
	role := u.Role
	if role != "admin" {
		role = "user"
	}

	res, err := s.db.Exec(`
		INSERT INTO users (username, name, email, phone, password_hash, role, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, username, name, strings.TrimSpace(u.Email), strings.TrimSpace(u.Phone), string(hash), role, now, now)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE") {
			return fmt.Errorf("اسم المستخدم مسجل مسبقاً، يرجى اختيار اسم آخر")
		}
		return err
	}

	id, err := res.LastInsertId()
	if err == nil {
		u.ID = id
	}
	return nil
}

func (s *LocalStore) UpdateUser(u *User, newPassword string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().Format(time.RFC3339)
	if newPassword != "" {
		if len(newPassword) < 4 {
			return fmt.Errorf("كلمة المرور يجب أن لا تقل عن 4 خانات")
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
		if err != nil {
			return err
		}
		_, err = s.db.Exec(`
			UPDATE users
			SET username = ?, name = ?, email = ?, phone = ?, password_hash = ?, role = ?, updated_at = ?
			WHERE id = ?
		`, strings.TrimSpace(u.Username), strings.TrimSpace(u.Name), strings.TrimSpace(u.Email), strings.TrimSpace(u.Phone), string(hash), u.Role, now, u.ID)
		return err
	}

	_, err := s.db.Exec(`
		UPDATE users
		SET username = ?, name = ?, email = ?, phone = ?, role = ?, updated_at = ?
		WHERE id = ?
	`, strings.TrimSpace(u.Username), strings.TrimSpace(u.Name), strings.TrimSpace(u.Email), strings.TrimSpace(u.Phone), u.Role, now, u.ID)
	return err
}

func (s *LocalStore) DeleteUser(id int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if id == 1 {
		return fmt.Errorf("لا يمكن حذف المستخدم الأساسي رقم 1")
	}

	_, err := s.db.Exec("DELETE FROM users WHERE id = ?", id)
	return err
}
