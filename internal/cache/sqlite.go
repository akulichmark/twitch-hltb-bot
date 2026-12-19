// Package cache хранит найденные игры и промахи в SQLite.
package cache

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode"

	_ "modernc.org/sqlite"
)

type Game struct {
	Key       string
	Title     string
	Year      int
	MainStory float64
	HasTime   bool
	Source    string
	URL       string
}

type LookupResult struct {
	FoundInCache bool
	IsMiss       bool
	Game         Game
}

type Store struct {
	db        *sql.DB
	hitTTL    time.Duration
	missTTL   time.Duration
	maxMisses int
}

var spaceRe = regexp.MustCompile(`\s+`)

func NormalizeQuery(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = spaceRe.ReplaceAllString(s, " ")
	return strings.Trim(s, ".,!?\"'`~")
}

func IsGarbage(norm string) bool {
	runes := []rune(norm)
	if len(runes) < 2 || len(runes) > 80 {
		return true
	}
	for _, r := range runes {
		if unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func New(dbPath string, hitTTL, missTTL time.Duration, maxMisses int) (*Store, error) {
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
		"PRAGMA synchronous = NORMAL;",
	}
	for _, p := range pragmas {
		if _, err := db.Exec(p); err != nil {
			_ = db.Close()
			return nil, err
		}
	}

	initSQL := `
	CREATE TABLE IF NOT EXISTS games (
		game_key   TEXT PRIMARY KEY,
		title      TEXT NOT NULL,
		year       INTEGER NOT NULL DEFAULT 0,
		main_story REAL NOT NULL,
		has_time   INTEGER NOT NULL DEFAULT 0,
		source     TEXT NOT NULL DEFAULT '',
		url        TEXT NOT NULL DEFAULT '',
		expires_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS query_cache (
		query_key    TEXT PRIMARY KEY,
		game_key     TEXT NULL REFERENCES games(game_key) ON DELETE CASCADE,
		expires_at   INTEGER NOT NULL,
		last_used_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS known_titles (
		title TEXT PRIMARY KEY
	);

	CREATE INDEX IF NOT EXISTS idx_qc_expires ON query_cache(expires_at);
	CREATE INDEX IF NOT EXISTS idx_qc_misses  ON query_cache(last_used_at) WHERE game_key IS NULL;
	`
	if _, err := db.Exec(initSQL); err != nil {
		_ = db.Close()
		return nil, err
	}

	if hitTTL <= 0 {
		hitTTL = 30 * 24 * time.Hour
	}
	if missTTL <= 0 {
		missTTL = 12 * time.Hour
	}

	return &Store{
		db:        db,
		hitTTL:    hitTTL,
		missTTL:   missTTL,
		maxMisses: maxMisses,
	}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Get(ctx context.Context, queryKey string) (LookupResult, error) {
	now := time.Now().Unix()

	const q = `
	SELECT
		qc.expires_at,
		g.game_key, g.title, g.year, g.main_story, g.has_time, g.source, g.url, g.expires_at
	FROM query_cache qc
	LEFT JOIN games g ON g.game_key = qc.game_key
	WHERE qc.query_key = ?
	`
	var (
		qcExp     int64
		gKey      sql.NullString
		title     sql.NullString
		year      sql.NullInt64
		mainStory sql.NullFloat64
		hasTime   sql.NullInt64
		source    sql.NullString
		url       sql.NullString
		gExp      sql.NullInt64
	)

	err := s.db.QueryRowContext(ctx, q, queryKey).Scan(
		&qcExp, &gKey, &title, &year, &mainStory, &hasTime, &source, &url, &gExp,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return LookupResult{}, nil
	}
	if err != nil {
		return LookupResult{}, err
	}

	if qcExp <= now {
		return LookupResult{}, nil
	}

	_, _ = s.db.ExecContext(ctx, `UPDATE query_cache SET last_used_at = ? WHERE query_key = ?`, now, queryKey)

	if !gKey.Valid {
		return LookupResult{FoundInCache: true, IsMiss: true}, nil
	}

	if !gExp.Valid || gExp.Int64 <= now {
		return LookupResult{}, nil
	}

	return LookupResult{
		FoundInCache: true,
		Game: Game{
			Key:       gKey.String,
			Title:     title.String,
			Year:      int(year.Int64),
			MainStory: mainStory.Float64,
			HasTime:   hasTime.Int64 == 1,
			Source:    source.String,
			URL:       url.String,
		},
	}, nil
}

func (s *Store) SaveHit(ctx context.Context, g Game, aliasKeys ...string) error {
	return s.SaveHitTTL(ctx, g, s.hitTTL, aliasKeys...)
}

func (s *Store) SaveHitTTL(ctx context.Context, g Game, ttl time.Duration, aliasKeys ...string) error {
	now := time.Now()
	if ttl <= 0 {
		ttl = s.hitTTL
	}
	exp := now.Add(ttl).Unix()
	hasTime := 0
	if g.HasTime {
		hasTime = 1
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if strings.TrimSpace(g.Title) != "" {
		if _, err = tx.ExecContext(ctx, `INSERT INTO known_titles (title) VALUES (?) ON CONFLICT(title) DO NOTHING`, g.Title); err != nil {
			return err
		}
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO games (game_key, title, year, main_story, has_time, source, url, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(game_key) DO UPDATE SET
			title = excluded.title,
			year = excluded.year,
			main_story = excluded.main_story,
			has_time = excluded.has_time,
			source = excluded.source,
			url = excluded.url,
			expires_at = excluded.expires_at
	`, g.Key, g.Title, g.Year, g.MainStory, hasTime, g.Source, g.URL, exp)
	if err != nil {
		return err
	}

	for _, ak := range aliasKeys {
		if ak == "" {
			continue
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO query_cache (query_key, game_key, expires_at, last_used_at)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(query_key) DO UPDATE SET
				game_key = excluded.game_key,
				expires_at = excluded.expires_at,
				last_used_at = excluded.last_used_at
		`, ak, g.Key, exp, now.Unix())
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

func (s *Store) SaveMiss(ctx context.Context, queryKey string) error {
	now := time.Now()
	exp := now.Add(s.missTTL).Unix()

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO query_cache (query_key, game_key, expires_at, last_used_at)
		VALUES (?, NULL, ?, ?)
		ON CONFLICT(query_key) DO UPDATE SET
			game_key = NULL,
			expires_at = excluded.expires_at,
			last_used_at = excluded.last_used_at
	`, queryKey, exp, now.Unix())
	return err
}

func (s *Store) GetByTitle(ctx context.Context, title string) (Game, bool, error) {
	now := time.Now().Unix()
	row := s.db.QueryRowContext(ctx, `
		SELECT game_key, title, year, main_story, has_time, source, url
		FROM games
		WHERE lower(title) = lower(?) AND expires_at > ?
		ORDER BY expires_at DESC
		LIMIT 1
	`, strings.TrimSpace(title), now)

	var game Game
	var hasTime int
	err := row.Scan(&game.Key, &game.Title, &game.Year, &game.MainStory, &hasTime, &game.Source, &game.URL)
	if errors.Is(err, sql.ErrNoRows) {
		return Game{}, false, nil
	}
	if err != nil {
		return Game{}, false, err
	}
	game.HasTime = hasTime == 1
	return game, true, nil
}

func (s *Store) KnownTitles(ctx context.Context) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT title FROM known_titles
		UNION
		SELECT title FROM games WHERE expires_at > ?
	`, time.Now().Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	titles := make([]string, 0)
	for rows.Next() {
		var title string
		if err := rows.Scan(&title); err != nil {
			return nil, err
		}
		if strings.TrimSpace(title) != "" {
			titles = append(titles, title)
		}
	}
	return titles, rows.Err()
}

func (s *Store) SaveKnownTitles(ctx context.Context, titles []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, title := range titles {
		title = strings.TrimSpace(title)
		if title == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO known_titles (title) VALUES (?) ON CONFLICT(title) DO NOTHING`, title); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) Cleanup(ctx context.Context) error {
	now := time.Now().Unix()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM query_cache WHERE expires_at <= ?`, now); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM games WHERE expires_at <= ?`, now); err != nil {
		return err
	}
	if s.maxMisses > 0 {
		_, err := tx.ExecContext(ctx, `
			DELETE FROM query_cache
			WHERE game_key IS NULL
			  AND query_key NOT IN (
				SELECT query_key FROM (
					SELECT query_key FROM query_cache
					WHERE game_key IS NULL
					ORDER BY last_used_at DESC
					LIMIT ?
				)
			  )
		`, s.maxMisses)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}
