package db

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// NovelRecord represents a single row in the novels table.
type NovelRecord struct {
	NovelID    string
	SiteType   string
	Flag       int
	Title      string
	LastUpdate string
	AuthorName string
	SeriesName string
}

// Repository manages SQLite database operations.
type Repository struct {
	conn *sql.DB
}

// Open connects to the SQLite database and initializes the schema if needed.
func Open(dbPath string) (*Repository, error) {
	if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, fmt.Errorf("failed to create db directory: %w", err)
		}
	}

	slashPath := filepath.ToSlash(dbPath)

	// 並行アクセス時のロック待機タイムアウト(5000ms)を付与
	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(5000)", dbPath)
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open db: %w", err)
	}
	// SQLiteでの書き込み競合を防ぐため最大接続数を1に制限
	conn.SetMaxOpenConns(1)

	if err := conn.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping db: %w", err)
	}

	repo := &Repository{conn: conn}
	if err := repo.initSchema(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return repo, nil
}

// Close closes the database connection.
func (r *Repository) Close() error {
	return r.conn.Close()
}

func (r *Repository) initSchema() error {
	query := `
	CREATE TABLE IF NOT EXISTS novels (
		novel_id TEXT PRIMARY KEY,
		site_type TEXT NOT NULL,
		flag INTEGER NOT NULL DEFAULT 1,
		title TEXT,
		last_update TEXT,
		author_name TEXT,
		series_name TEXT
	)`
	if _, err := r.conn.Exec(query); err != nil {
		return fmt.Errorf("failed to init schema: %w", err)
	}
	return nil
}

// ListNovels returns registered novels filtered by siteType (all if empty).
func (r *Repository) ListNovels(siteFilter string) ([]NovelRecord, error) {
	query := `
		SELECT novel_id, site_type, flag, COALESCE(title, ''), COALESCE(last_update, ''),
		       COALESCE(author_name, ''), COALESCE(series_name, '')
		FROM novels`
	var args []any

	if siteFilter != "" {
		query += " WHERE site_type = ?"
		args = append(args, siteFilter)
	}
	query += " ORDER BY site_type, flag DESC, novel_id"

	rows, err := r.conn.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query novels: %w", err)
	}
	defer rows.Close()

	var records []NovelRecord
	for rows.Next() {
		var rec NovelRecord
		if err := rows.Scan(
			&rec.NovelID,
			&rec.SiteType,
			&rec.Flag,
			&rec.Title,
			&rec.LastUpdate,
			&rec.AuthorName,
			&rec.SeriesName,
		); err != nil {
			return nil, fmt.Errorf("failed to scan row: %w", err)
		}
		records = append(records, rec)
	}

	return records, rows.Err()
}

// AddNovel registers a new novel ID with flag=1 (or enables it if already registered).
func (r *Repository) AddNovel(siteType, novelID string) error {
	siteType = strings.ToLower(strings.TrimSpace(siteType))
	novelID = strings.TrimSpace(novelID)
	if siteType == "narou" {
		novelID = strings.ToLower(novelID)
	}

	_, err := r.conn.Exec(
		`INSERT INTO novels (novel_id, site_type, flag)
		 VALUES (?, ?, 1)
		 ON CONFLICT(novel_id) DO UPDATE SET flag = 1, site_type = excluded.site_type`,
		novelID, siteType,
	)
	if err != nil {
		return fmt.Errorf("failed to add novel: %w", err)
	}
	return nil
}

// SetFlag updates the active flag (1=ON, 0=OFF) for a given novel ID.
func (r *Repository) SetFlag(novelID string, flag int) (int64, error) {
	res, err := r.conn.Exec("UPDATE novels SET flag = ? WHERE novel_id = ?", flag, strings.TrimSpace(novelID))
	if err != nil {
		return 0, fmt.Errorf("failed to update flag: %w", err)
	}
	return res.RowsAffected()
}

// SyncParams holds parameters for syncing novel status.
type SyncParams struct {
	NovelID    string
	SiteType   string
	Title      string
	LastUpdate string
	AuthorName string
	SeriesName string
	IsDeleted  bool
}

// SyncNovelStatus updates or inserts a novel record and returns true if updated.
func (r *Repository) SyncNovelStatus(p SyncParams) (bool, error) {
	var prevLastUpdate sql.NullString
	var prevTitle sql.NullString

	err := r.conn.QueryRow(
		"SELECT last_update, title FROM novels WHERE novel_id = ?",
		p.NovelID,
	).Scan(&prevLastUpdate, &prevTitle)

	if p.IsDeleted {
		if err == nil {
			_, execErr := r.conn.Exec("UPDATE novels SET flag = 0 WHERE novel_id = ?", p.NovelID)
			if execErr != nil {
				return false, fmt.Errorf("failed to update deleted flag: %w", execErr)
			}
		}
		return false, nil
	}

	if errors.Is(err, sql.ErrNoRows) {
		_, execErr := r.conn.Exec(
			`INSERT INTO novels (novel_id, site_type, flag, title, last_update, author_name, series_name)
			 VALUES (?, ?, 1, ?, ?, ?, ?)`,
			p.NovelID, p.SiteType, p.Title, p.LastUpdate, p.AuthorName, p.SeriesName,
		)
		if execErr != nil {
			return false, fmt.Errorf("failed to insert novel: %w", execErr)
		}
		return true, nil
	}
	if err != nil {
		return false, fmt.Errorf("failed to query novel: %w", err)
	}

	isUpdated := prevLastUpdate.String != p.LastUpdate

	newTitle := p.Title
	if newTitle == "" {
		newTitle = prevTitle.String
	}

	_, execErr := r.conn.Exec(
		`UPDATE novels
		 SET title = ?, last_update = ?, author_name = ?, series_name = ?
		 WHERE novel_id = ?`,
		newTitle, p.LastUpdate, p.AuthorName, p.SeriesName, p.NovelID,
	)
	if execErr != nil {
		return false, fmt.Errorf("failed to update novel: %w", execErr)
	}

	return isUpdated, nil
}

// GetNovelLastUpdate returns the stored last_update and true if the record exists.
func (r *Repository) GetNovelLastUpdate(novelID string) (string, bool, error) {
	var storedLastUpdate sql.NullString
	err := r.conn.QueryRow(
		"SELECT last_update FROM novels WHERE novel_id = ?",
		strings.TrimSpace(novelID),
	).Scan(&storedLastUpdate)

	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("failed to query last_update: %w", err)
	}
	return storedLastUpdate.String, true, nil
}
