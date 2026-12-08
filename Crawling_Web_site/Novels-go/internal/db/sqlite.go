package db

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite" // SQLiteドライバの登録
)

// NovelRecord は novels テーブルの1行を表す構造体
type NovelRecord struct {
	NovelID    string
	SiteType   string
	Flag       int
	Title      string
	LastUpdate string
	AuthorName string
	SeriesName string
}

// Repository は DB 操作をまとめる構造体
type Repository struct {
	conn *sql.DB
}

// Open は SQLite データベースに接続する
func Open(dbPath string) (*Repository, error) {
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("DB接続エラー: %w", err)
	}
	if err := conn.Ping(); err != nil {
		return nil, fmt.Errorf("DB疎通エラー: %w", err)
	}
	return &Repository{conn: conn}, nil
}

// Close は DB 接続を閉じる
func (r *Repository) Close() error {
	return r.conn.Close()
}

// ListNovels は登録されている作品一覧を取得する（siteFilter が空なら全件）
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
		return nil, fmt.Errorf("クエリ実行エラー: %w", err)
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
			return nil, fmt.Errorf("レコード読み取りエラー: %w", err)
		}
		records = append(records, rec)
	}

	return records, rows.Err()
}

