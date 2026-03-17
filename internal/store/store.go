package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const timeLayout = time.RFC3339Nano

const (
	readOnlySQLTimeout = 15 * time.Second
	readOnlySQLRowCap  = 50000
)

type Store struct {
	db   *sql.DB
	path string
}

type ChatRecord struct {
	ID          string
	Name        string
	Description string
	OwnerID     string
	External    bool
	TenantKey   string
	ChatStatus  string
	RawJSON     string
	UpdatedAt   time.Time
}

type UserRecord struct {
	ID        string
	Name      string
	TenantKey string
	RawJSON   string
	UpdatedAt time.Time
}

type ChatMemberRecord struct {
	ChatID    string
	UserID    string
	Name      string
	RawJSON   string
	UpdatedAt time.Time
}

type MessageRecord struct {
	ID         string
	ChatID     string
	SenderID   string
	RootID     string
	ParentID   string
	ThreadID   string
	MsgType    string
	CreateTime time.Time
	UpdateTime *time.Time
	Deleted    bool
	Content    string
	BodyJSON   string
	RawJSON    string
	UpdatedAt  time.Time
}

type SyncState struct {
	ScopeKind       string
	ScopeID         string
	LastCursor      string
	LastMessageTime *time.Time
	LastSyncAt      *time.Time
}

type SearchOptions struct {
	Query  string
	Chat   string
	Author string
	Limit  int
}

type MessagesOptions struct {
	Chat   string
	Author string
	Since  *time.Time
	Limit  int
}

type Status struct {
	DBPath        string     `json:"db_path"`
	ChatCount     int        `json:"chat_count"`
	UserCount     int        `json:"user_count"`
	MessageCount  int        `json:"message_count"`
	LastSyncAt    *time.Time `json:"last_sync_at,omitempty"`
	DefaultChatID string     `json:"default_chat_id,omitempty"`
}

type SearchResult struct {
	MessageID  string    `json:"message_id"`
	ChatID     string    `json:"chat_id"`
	ChatName   string    `json:"chat_name"`
	SenderID   string    `json:"sender_id"`
	SenderName string    `json:"sender_name,omitempty"`
	MsgType    string    `json:"msg_type"`
	Content    string    `json:"content"`
	CreateTime time.Time `json:"create_time"`
}

type ChatRow struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	OwnerID     string    `json:"owner_id,omitempty"`
	External    bool      `json:"external"`
	ChatStatus  string    `json:"chat_status,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type UserRow struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	TenantKey string    `json:"tenant_key,omitempty"`
	UpdatedAt time.Time `json:"updated_at"`
}

func Open(ctx context.Context, path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("mkdir db dir: %w", err)
	}
	if err := ensureDBFile(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", readWriteDSN(path))
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(path, 0o600)
	}
	s := &Store{db: db, path: path}
	if err := s.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func readWriteDSN(path string) string {
	return fmt.Sprintf("file:%s?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)", path)
}

func readOnlyDSN(path string) string {
	return fmt.Sprintf("file:%s?mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)", path)
}

func ensureDBFile(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat db file: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil && !os.IsExist(err) {
		return fmt.Errorf("create db file: %w", err)
	}
	if file != nil {
		if closeErr := file.Close(); closeErr != nil {
			return fmt.Errorf("close db file: %w", closeErr)
		}
	}
	return nil
}

func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate(ctx context.Context) error {
	stmts := []string{
		`create table if not exists chats (
			id text primary key,
			name text not null,
			description text not null default '',
			owner_id text not null default '',
			external integer not null default 0,
			tenant_key text not null default '',
			chat_status text not null default '',
			raw_json text not null,
			updated_at text not null
		);`,
		`create table if not exists users (
			id text primary key,
			name text not null default '',
			tenant_key text not null default '',
			raw_json text not null,
			updated_at text not null
		);`,
		`create table if not exists chat_members (
			chat_id text not null,
			user_id text not null,
			name text not null default '',
			raw_json text not null,
			updated_at text not null,
			primary key (chat_id, user_id)
		);`,
		`create table if not exists messages (
			id text primary key,
			chat_id text not null,
			sender_id text not null default '',
			root_id text not null default '',
			parent_id text not null default '',
			thread_id text not null default '',
			msg_type text not null,
			create_time text not null,
			update_time text,
			deleted integer not null default 0,
			content text not null,
			body_json text not null,
			raw_json text not null,
			updated_at text not null
		);`,
		`create table if not exists sync_state (
			scope_kind text not null,
			scope_id text not null,
			last_cursor text not null default '',
			last_message_time text,
			last_sync_at text,
			primary key (scope_kind, scope_id)
		);`,
		`create virtual table if not exists message_fts using fts5(
			message_id unindexed,
			chat_id unindexed,
			sender_id unindexed,
			content
		);`,
		`create index if not exists idx_messages_chat_time on messages(chat_id, create_time desc);`,
		`create index if not exists idx_messages_sender_time on messages(sender_id, create_time desc);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}

func (s *Store) UpsertChat(ctx context.Context, rec ChatRecord) error {
	_, err := s.db.ExecContext(ctx, `
		insert into chats (id, name, description, owner_id, external, tenant_key, chat_status, raw_json, updated_at)
		values (?, ?, ?, ?, ?, ?, ?, ?, ?)
		on conflict(id) do update set
			name = excluded.name,
			description = excluded.description,
			owner_id = excluded.owner_id,
			external = excluded.external,
			tenant_key = excluded.tenant_key,
			chat_status = excluded.chat_status,
			raw_json = excluded.raw_json,
			updated_at = excluded.updated_at
	`, rec.ID, rec.Name, rec.Description, rec.OwnerID, boolInt(rec.External), rec.TenantKey, rec.ChatStatus, rec.RawJSON, rec.UpdatedAt.Format(timeLayout))
	return err
}

func (s *Store) UpsertUser(ctx context.Context, rec UserRecord) error {
	_, err := s.db.ExecContext(ctx, `
		insert into users (id, name, tenant_key, raw_json, updated_at)
		values (?, ?, ?, ?, ?)
		on conflict(id) do update set
			name = case when excluded.name <> '' then excluded.name else users.name end,
			tenant_key = case when excluded.tenant_key <> '' then excluded.tenant_key else users.tenant_key end,
			raw_json = excluded.raw_json,
			updated_at = excluded.updated_at
	`, rec.ID, rec.Name, rec.TenantKey, rec.RawJSON, rec.UpdatedAt.Format(timeLayout))
	return err
}

func (s *Store) UpsertChatMember(ctx context.Context, rec ChatMemberRecord) error {
	_, err := s.db.ExecContext(ctx, `
		insert into chat_members (chat_id, user_id, name, raw_json, updated_at)
		values (?, ?, ?, ?, ?)
		on conflict(chat_id, user_id) do update set
			name = excluded.name,
			raw_json = excluded.raw_json,
			updated_at = excluded.updated_at
	`, rec.ChatID, rec.UserID, rec.Name, rec.RawJSON, rec.UpdatedAt.Format(timeLayout))
	return err
}

func (s *Store) UpsertMessages(ctx context.Context, records []MessageRecord) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.PrepareContext(ctx, `
		insert into messages (id, chat_id, sender_id, root_id, parent_id, thread_id, msg_type, create_time, update_time, deleted, content, body_json, raw_json, updated_at)
		values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		on conflict(id) do update set
			chat_id = excluded.chat_id,
			sender_id = excluded.sender_id,
			root_id = excluded.root_id,
			parent_id = excluded.parent_id,
			thread_id = excluded.thread_id,
			msg_type = excluded.msg_type,
			create_time = excluded.create_time,
			update_time = excluded.update_time,
			deleted = excluded.deleted,
			content = excluded.content,
			body_json = excluded.body_json,
			raw_json = excluded.raw_json,
			updated_at = excluded.updated_at
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	ftsDelete, err := tx.PrepareContext(ctx, `delete from message_fts where message_id = ?`)
	if err != nil {
		return err
	}
	defer ftsDelete.Close()

	ftsInsert, err := tx.PrepareContext(ctx, `insert into message_fts (message_id, chat_id, sender_id, content) values (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer ftsInsert.Close()

	for _, rec := range records {
		var updateTime any
		if rec.UpdateTime != nil {
			updateTime = rec.UpdateTime.Format(timeLayout)
		}
		if _, err := stmt.ExecContext(ctx,
			rec.ID, rec.ChatID, rec.SenderID, rec.RootID, rec.ParentID, rec.ThreadID, rec.MsgType,
			rec.CreateTime.Format(timeLayout), updateTime, boolInt(rec.Deleted), rec.Content, rec.BodyJSON, rec.RawJSON, rec.UpdatedAt.Format(timeLayout),
		); err != nil {
			return err
		}
		if _, err := ftsDelete.ExecContext(ctx, rec.ID); err != nil {
			return err
		}
		if _, err := ftsInsert.ExecContext(ctx, rec.ID, rec.ChatID, rec.SenderID, rec.Content); err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) GetSyncState(ctx context.Context, scopeKind, scopeID string) (SyncState, error) {
	row := s.db.QueryRowContext(ctx, `
		select scope_kind, scope_id, last_cursor, last_message_time, last_sync_at
		from sync_state where scope_kind = ? and scope_id = ?
	`, scopeKind, scopeID)
	var (
		state              SyncState
		lastMessageTimeRaw sql.NullString
		lastSyncAtRaw      sql.NullString
	)
	if err := row.Scan(&state.ScopeKind, &state.ScopeID, &state.LastCursor, &lastMessageTimeRaw, &lastSyncAtRaw); err != nil {
		if err == sql.ErrNoRows {
			return SyncState{ScopeKind: scopeKind, ScopeID: scopeID}, nil
		}
		return SyncState{}, err
	}
	if lastMessageTimeRaw.Valid {
		if ts, err := time.Parse(timeLayout, lastMessageTimeRaw.String); err == nil {
			state.LastMessageTime = &ts
		}
	}
	if lastSyncAtRaw.Valid {
		if ts, err := time.Parse(timeLayout, lastSyncAtRaw.String); err == nil {
			state.LastSyncAt = &ts
		}
	}
	return state, nil
}

func (s *Store) PutSyncState(ctx context.Context, state SyncState) error {
	var lastMessageTime any
	var lastSyncAt any
	if state.LastMessageTime != nil {
		lastMessageTime = state.LastMessageTime.Format(timeLayout)
	}
	if state.LastSyncAt != nil {
		lastSyncAt = state.LastSyncAt.Format(timeLayout)
	}
	_, err := s.db.ExecContext(ctx, `
		insert into sync_state (scope_kind, scope_id, last_cursor, last_message_time, last_sync_at)
		values (?, ?, ?, ?, ?)
		on conflict(scope_kind, scope_id) do update set
			last_cursor = excluded.last_cursor,
			last_message_time = excluded.last_message_time,
			last_sync_at = excluded.last_sync_at
	`, state.ScopeKind, state.ScopeID, state.LastCursor, lastMessageTime, lastSyncAt)
	return err
}

func (s *Store) ResolveChat(ctx context.Context, value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", nil
	}
	row := s.db.QueryRowContext(ctx, `select id from chats where id = ? or lower(name) = lower(?) limit 1`, trimmed, trimmed)
	var id string
	if err := row.Scan(&id); err == nil {
		return id, nil
	}
	row = s.db.QueryRowContext(ctx, `select id from chats where lower(name) like lower(?) order by name limit 1`, "%"+trimmed+"%")
	if err := row.Scan(&id); err != nil {
		return "", fmt.Errorf("resolve chat %q: %w", trimmed, err)
	}
	return id, nil
}

func (s *Store) ResolveAuthor(ctx context.Context, value string) (string, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", nil
	}
	row := s.db.QueryRowContext(ctx, `select id from users where id = ? or lower(name) = lower(?) limit 1`, trimmed, trimmed)
	var id string
	if err := row.Scan(&id); err == nil {
		return id, nil
	}
	row = s.db.QueryRowContext(ctx, `select id from users where lower(name) like lower(?) order by name limit 1`, "%"+trimmed+"%")
	if err := row.Scan(&id); err != nil {
		return "", fmt.Errorf("resolve author %q: %w", trimmed, err)
	}
	return id, nil
}

func (s *Store) Search(ctx context.Context, opts SearchOptions) ([]SearchResult, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 20
	}
	chatID, err := s.ResolveChat(ctx, opts.Chat)
	if err != nil && opts.Chat != "" {
		return nil, err
	}
	authorID, err := s.ResolveAuthor(ctx, opts.Author)
	if err != nil && opts.Author != "" {
		return nil, err
	}
	query := `
		select m.id, m.chat_id, c.name, m.sender_id, coalesce(u.name, ''), m.msg_type, m.content, m.create_time
		from message_fts f
		join messages m on m.id = f.message_id
		left join chats c on c.id = m.chat_id
		left join users u on u.id = m.sender_id
		where f.content match ?
	`
	args := []any{normalizeFTSQuery(opts.Query)}
	if chatID != "" {
		query += ` and m.chat_id = ?`
		args = append(args, chatID)
	}
	if authorID != "" {
		query += ` and m.sender_id = ?`
		args = append(args, authorID)
	}
	query += ` order by m.create_time desc limit ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		fallbackQuery := `
			select m.id, m.chat_id, c.name, m.sender_id, coalesce(u.name, ''), m.msg_type, m.content, m.create_time
			from messages m
			left join chats c on c.id = m.chat_id
			left join users u on u.id = m.sender_id
			where lower(m.content) like lower(?)
		`
		fallbackArgs := []any{"%" + opts.Query + "%"}
		if chatID != "" {
			fallbackQuery += ` and m.chat_id = ?`
			fallbackArgs = append(fallbackArgs, chatID)
		}
		if authorID != "" {
			fallbackQuery += ` and m.sender_id = ?`
			fallbackArgs = append(fallbackArgs, authorID)
		}
		fallbackQuery += ` order by m.create_time desc limit ?`
		fallbackArgs = append(fallbackArgs, limit)
		rows, err = s.db.QueryContext(ctx, fallbackQuery, fallbackArgs...)
		if err != nil {
			return nil, err
		}
	}
	defer rows.Close()
	return scanSearchResults(rows)
}

func (s *Store) Messages(ctx context.Context, opts MessagesOptions) ([]SearchResult, error) {
	limit := opts.Limit
	if limit <= 0 {
		limit = 200
	}
	chatID, err := s.ResolveChat(ctx, opts.Chat)
	if err != nil && opts.Chat != "" {
		return nil, err
	}
	authorID, err := s.ResolveAuthor(ctx, opts.Author)
	if err != nil && opts.Author != "" {
		return nil, err
	}
	query := `
		select m.id, m.chat_id, c.name, m.sender_id, coalesce(u.name, ''), m.msg_type, m.content, m.create_time
		from messages m
		left join chats c on c.id = m.chat_id
		left join users u on u.id = m.sender_id
		where 1 = 1
	`
	args := make([]any, 0, 4)
	if chatID != "" {
		query += ` and m.chat_id = ?`
		args = append(args, chatID)
	}
	if authorID != "" {
		query += ` and m.sender_id = ?`
		args = append(args, authorID)
	}
	if opts.Since != nil {
		query += ` and m.create_time >= ?`
		args = append(args, opts.Since.Format(timeLayout))
	}
	query += ` order by m.create_time desc limit ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSearchResults(rows)
}

func (s *Store) Chats(ctx context.Context) ([]ChatRow, error) {
	rows, err := s.db.QueryContext(ctx, `
		select id, name, description, owner_id, external, chat_status, updated_at
		from chats order by lower(name), id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []ChatRow
	for rows.Next() {
		var row ChatRow
		var updatedAt string
		var external int
		if err := rows.Scan(&row.ID, &row.Name, &row.Description, &row.OwnerID, &external, &row.ChatStatus, &updatedAt); err != nil {
			return nil, err
		}
		row.External = external == 1
		row.UpdatedAt = mustParseTime(updatedAt)
		result = append(result, row)
	}
	return result, rows.Err()
}

func (s *Store) Users(ctx context.Context) ([]UserRow, error) {
	rows, err := s.db.QueryContext(ctx, `select id, name, tenant_key, updated_at from users order by lower(name), id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []UserRow
	for rows.Next() {
		var row UserRow
		var updatedAt string
		if err := rows.Scan(&row.ID, &row.Name, &row.TenantKey, &updatedAt); err != nil {
			return nil, err
		}
		row.UpdatedAt = mustParseTime(updatedAt)
		result = append(result, row)
	}
	return result, rows.Err()
}

func (s *Store) Status(ctx context.Context, defaultChatID string) (Status, error) {
	status := Status{DBPath: s.path, DefaultChatID: defaultChatID}
	if err := s.db.QueryRowContext(ctx, `select count(*) from chats`).Scan(&status.ChatCount); err != nil {
		return Status{}, err
	}
	if err := s.db.QueryRowContext(ctx, `select count(*) from users`).Scan(&status.UserCount); err != nil {
		return Status{}, err
	}
	if err := s.db.QueryRowContext(ctx, `select count(*) from messages`).Scan(&status.MessageCount); err != nil {
		return Status{}, err
	}
	var lastSync sql.NullString
	if err := s.db.QueryRowContext(ctx, `select max(last_sync_at) from sync_state`).Scan(&lastSync); err != nil {
		return Status{}, err
	}
	if lastSync.Valid {
		ts := mustParseTime(lastSync.String)
		status.LastSyncAt = &ts
	}
	return status, nil
}

func (s *Store) RunReadOnlySQL(ctx context.Context, query string) ([]map[string]any, error) {
	trimmed, err := normalizeReadOnlySQL(query)
	if err != nil {
		return nil, err
	}
	if trimmed == "" {
		return nil, fmt.Errorf("sql query is empty")
	}

	queryCtx, cancel := context.WithTimeout(ctx, readOnlySQLTimeout)
	defer cancel()

	db, err := sql.Open("sqlite", readOnlyDSN(s.path))
	if err != nil {
		return nil, fmt.Errorf("open read-only sqlite: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.PingContext(queryCtx); err != nil {
		return nil, fmt.Errorf("ping read-only sqlite: %w", err)
	}

	rows, err := db.QueryContext(queryCtx, trimmed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var result []map[string]any
	for rows.Next() {
		if len(result) >= readOnlySQLRowCap {
			return nil, fmt.Errorf("sql query returned more than %d rows", readOnlySQLRowCap)
		}
		values := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(cols))
		for i, col := range cols {
			switch v := values[i].(type) {
			case []byte:
				row[col] = string(v)
			default:
				row[col] = v
			}
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func scanSearchResults(rows *sql.Rows) ([]SearchResult, error) {
	var result []SearchResult
	for rows.Next() {
		var row SearchResult
		var createTime string
		if err := rows.Scan(&row.MessageID, &row.ChatID, &row.ChatName, &row.SenderID, &row.SenderName, &row.MsgType, &row.Content, &createTime); err != nil {
			return nil, err
		}
		row.CreateTime = mustParseTime(createTime)
		result = append(result, row)
	}
	return result, rows.Err()
}

func mustParseTime(value string) time.Time {
	ts, _ := time.Parse(timeLayout, value)
	return ts
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func normalizeReadOnlySQL(query string) (string, error) {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return "", fmt.Errorf("sql query is empty")
	}
	statement, err := singleSQLStatement(trimmed)
	if err != nil {
		return "", err
	}
	keyword, err := leadingSQLKeyword(statement)
	if err != nil {
		return "", err
	}
	switch keyword {
	case "select", "explain":
		return statement, nil
	default:
		return "", fmt.Errorf("only SELECT and EXPLAIN queries are allowed")
	}
}

func singleSQLStatement(query string) (string, error) {
	for i := 0; i < len(query); i++ {
		switch query[i] {
		case '\'':
			next, err := skipSingleQuotedString(query, i)
			if err != nil {
				return "", err
			}
			i = next
		case '"':
			next, err := skipDoubleQuotedString(query, i)
			if err != nil {
				return "", err
			}
			i = next
		case '`':
			next, err := skipBacktickIdentifier(query, i)
			if err != nil {
				return "", err
			}
			i = next
		case '[':
			next, err := skipBracketIdentifier(query, i)
			if err != nil {
				return "", err
			}
			i = next
		case '-':
			if i+1 < len(query) && query[i+1] == '-' {
				i = skipLineComment(query, i+2)
			}
		case '/':
			if i+1 < len(query) && query[i+1] == '*' {
				next, err := skipBlockComment(query, i+2)
				if err != nil {
					return "", err
				}
				i = next
			}
		case ';':
			tail, err := skipSQLSpaceAndComments(query, i+1)
			if err != nil {
				return "", err
			}
			if tail != len(query) {
				return "", fmt.Errorf("sql query must contain exactly one statement")
			}
			return strings.TrimSpace(query[:i]), nil
		}
	}
	return strings.TrimSpace(query), nil
}

func leadingSQLKeyword(query string) (string, error) {
	start, err := skipSQLSpaceAndComments(query, 0)
	if err != nil {
		return "", err
	}
	if start >= len(query) {
		return "", fmt.Errorf("sql query is empty")
	}
	end := start
	for end < len(query) && isSQLKeywordChar(query[end]) {
		end++
	}
	if start == end {
		return "", fmt.Errorf("only SELECT and EXPLAIN queries are allowed")
	}
	return strings.ToLower(query[start:end]), nil
}

func skipSQLSpaceAndComments(query string, start int) (int, error) {
	i := start
	for i < len(query) {
		switch {
		case isSQLSpace(query[i]):
			i++
		case i+1 < len(query) && query[i] == '-' && query[i+1] == '-':
			i = skipLineComment(query, i+2) + 1
		case i+1 < len(query) && query[i] == '/' && query[i+1] == '*':
			next, err := skipBlockComment(query, i+2)
			if err != nil {
				return 0, err
			}
			i = next + 1
		default:
			return i, nil
		}
	}
	return i, nil
}

func skipSingleQuotedString(query string, start int) (int, error) {
	for i := start + 1; i < len(query); i++ {
		if query[i] != '\'' {
			continue
		}
		if i+1 < len(query) && query[i+1] == '\'' {
			i++
			continue
		}
		return i, nil
	}
	return 0, fmt.Errorf("unterminated string literal in sql query")
}

func skipDoubleQuotedString(query string, start int) (int, error) {
	for i := start + 1; i < len(query); i++ {
		if query[i] != '"' {
			continue
		}
		if i+1 < len(query) && query[i+1] == '"' {
			i++
			continue
		}
		return i, nil
	}
	return 0, fmt.Errorf("unterminated quoted identifier in sql query")
}

func skipBacktickIdentifier(query string, start int) (int, error) {
	for i := start + 1; i < len(query); i++ {
		if query[i] == '`' {
			return i, nil
		}
	}
	return 0, fmt.Errorf("unterminated quoted identifier in sql query")
}

func skipBracketIdentifier(query string, start int) (int, error) {
	for i := start + 1; i < len(query); i++ {
		if query[i] == ']' {
			return i, nil
		}
	}
	return 0, fmt.Errorf("unterminated quoted identifier in sql query")
}

func skipLineComment(query string, start int) int {
	for i := start; i < len(query); i++ {
		if query[i] == '\n' {
			return i
		}
	}
	return len(query) - 1
}

func skipBlockComment(query string, start int) (int, error) {
	for i := start; i+1 < len(query); i++ {
		if query[i] == '*' && query[i+1] == '/' {
			return i + 1, nil
		}
	}
	return 0, fmt.Errorf("unterminated block comment in sql query")
}

func isSQLKeywordChar(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func isSQLSpace(ch byte) bool {
	switch ch {
	case ' ', '\t', '\n', '\r', '\f':
		return true
	default:
		return false
	}
}

func normalizeFTSQuery(query string) string {
	parts := strings.Fields(strings.TrimSpace(query))
	if len(parts) == 0 {
		return `""`
	}
	for i, part := range parts {
		parts[i] = `"` + strings.ReplaceAll(part, `"`, `""`) + `"`
	}
	return strings.Join(parts, " AND ")
}
