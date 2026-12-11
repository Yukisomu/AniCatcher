package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	sql     *sql.DB
	DataDir string
}

type Settings struct {
	Theme            string  `json:"theme"`              // "system" | "light" | "dark"
	DownloadDir      string  `json:"download_dir"`
	NamingMode       string  `json:"naming_mode"`        // "media" (S01E01) | "fansub" ([01] [specs] [fansub])
	TransferMode     string  `json:"transfer_mode"`      // "move" | "hardlink" | "copy"
	PreferredLang    string  `json:"preferred_lang"`     // "chs_jp" | "chs" | "cht_jp" | "any"
	PreferredRes     string  `json:"preferred_res"`      // "1080p" | "4k" | "720p" | "any"
	ExcludeBatch     bool    `json:"exclude_batch"`
	ExcludeSpecials  bool    `json:"exclude_specials"`
	AutoDownload     bool    `json:"auto_download"`
	PollIntervalMin  int     `json:"poll_interval_min"`
	ProxyMode        string  `json:"proxy_mode"`         // "auto" | "custom" | "none"
	CustomProxy      string  `json:"custom_proxy"`
	MaxConcurrent    int     `json:"max_concurrent"`
	SeedMinutes      int     `json:"seed_minutes"`
	SeedRatio        float64 `json:"seed_ratio"`
	SpeedLimitKB     int     `json:"speed_limit_kb"`     // 0 = unlimited
	UploadLimitKB    int     `json:"upload_limit_kb"`    // 0 = unlimited
	BTListenPort     int     `json:"bt_listen_port"`
	BTMaxConnections int     `json:"bt_max_connections"`
	BTMaxPeers       int     `json:"bt_max_peers"`
	BTTransport      string  `json:"bt_transport"`       // "both" | "tcp" | "utp"
	BTEncryption     string  `json:"bt_encryption"`      // "preferred" | "required" | "disabled"
	BTPortMapping    bool    `json:"bt_port_mapping"`
	BTPeerIDPrefix   string  `json:"bt_peer_id_prefix"`
	BTUserAgent      string  `json:"bt_user_agent"`
	FileAllocation   string  `json:"file_allocation"`    // "trunc" | "none" | "prealloc"
	NotifyOnComplete bool    `json:"notify_on_complete"`
	MinimizeToTray   bool    `json:"minimize_to_tray"`
	AutoStart        bool    `json:"auto_start"`
	Onboarded        bool    `json:"onboarded"`
	MikanMirror      string  `json:"mikan_mirror"`       // default https://mikanani.me
	CustomTrackers   string  `json:"custom_trackers"`
	CustomPlayerPath string  `json:"custom_player_path"` // optional PotPlayer/mpv executable
	LowDiskWarnGB    int     `json:"low_disk_warn_gb"`   // pause auto-download below threshold (0=off)
	WriteNFO         bool    `json:"write_nfo"`          // write tvshow.nfo & poster.jpg on archive
	WebhookURL       string  `json:"webhook_url"`        // optional Emby/Jellyfin/custom webhook
	AutoReplaceV2    bool    `json:"auto_replace_v2"`    // allow v2/v3 revisions to replace older ep
}

func DefaultSettings() Settings {
	defaultDir := `D:\Downloads\Ani`
	if _, err := os.Stat(`D:\`); err != nil {
		home, _ := os.UserHomeDir()
		defaultDir = filepath.Join(home, "Downloads", "AniCatcher")
	}
	return Settings{
		Theme:            "system",
		DownloadDir:      defaultDir,
		NamingMode:       "media",
		TransferMode:     "move",
		PreferredLang:    "chs_jp",
		PreferredRes:     "1080p",
		ExcludeBatch:     true,
		ExcludeSpecials:  true,
		AutoDownload:     false,
		PollIntervalMin:  15,
		ProxyMode:        "auto",
		CustomProxy:      "",
		MaxConcurrent:    3,
		SeedMinutes:      0,
		SeedRatio:        0,
		SpeedLimitKB:     0,
		UploadLimitKB:    0,
		BTListenPort:     29125,
		BTMaxConnections: 500,
		BTMaxPeers:       128,
		BTTransport:      "both",
		BTEncryption:     "preferred",
		BTPortMapping:    true,
		BTPeerIDPrefix:   "-qB5230-",
		BTUserAgent:      "qBittorrent/5.2.3",
		FileAllocation:   "trunc",
		NotifyOnComplete: true,
		MinimizeToTray:   true,
		AutoStart:        false,
		Onboarded:        false,
		MikanMirror:      "https://mikanani.me",
		CustomTrackers:   "",
		CustomPlayerPath: "",
		LowDiskWarnGB:    5,
		WriteNFO:         false,
		WebhookURL:       "",
		AutoReplaceV2:    true,
	}
}

type FilterRule struct {
	UseGlobal       bool     `json:"use_global"`
	IncludeKeywords []string `json:"include_keywords"`
	ExcludeKeywords []string `json:"exclude_keywords"`
	PreferredLang   string   `json:"preferred_lang"`
	PreferredRes    string   `json:"preferred_res"`
	ExcludeBatch    bool     `json:"exclude_batch"`
	ExcludeSpecials bool     `json:"exclude_specials"`
}

type Subscription struct {
	ID              int64      `json:"id"`
	MikanID         string     `json:"mikan_id"`
	BgmID           int        `json:"bgm_id"`
	Title           string     `json:"title"`
	TitleCN         string     `json:"title_cn"`
	CoverURL        string     `json:"cover_url"`
	Season          int        `json:"season"`
	EpisodeOffset   int        `json:"episode_offset"`
	TotalEpisodes   int        `json:"total_episodes"`
	Weekday         int        `json:"weekday"` // 0=Sun, 1=Mon ... 6=Sat, -1=Unknown
	SubgroupID      string     `json:"subgroup_id"`
	SubgroupName    string     `json:"subgroup_name"`
	RSSURL          string     `json:"rss_url"`
	Status          string     `json:"status"` // watching | completed | paused
	SeasonTag       string     `json:"season_tag"`
	AutoDownload    string     `json:"auto_download"`   // inherit | on | off
	StartEpisode    int        `json:"start_episode"`   // 0 = all episodes
	WatchedEpisode  int        `json:"watched_episode"` // user watched progress
	Filter          FilterRule `json:"filter"`
	DownloadedCount int        `json:"downloaded_count"`
	LatestEpisode   string     `json:"latest_episode"`
	LastCheckedAt   string     `json:"last_checked_at"`
	CreatedAt       string     `json:"created_at"`
}

type Episode struct {
	ID             int64   `json:"id"`
	SubID          int64   `json:"sub_id"`
	SubTitle       string  `json:"sub_title"`
	Title          string  `json:"title"`
	EpisodeNum     string  `json:"episode_num"`
	Fansub         string  `json:"fansub"`
	TorrentHash    string  `json:"torrent_hash"`
	TorrentURL     string  `json:"torrent_url"`
	GID            string  `json:"gid"`
	Status         string  `json:"status"` // pending | downloading | paused | completed | archived | archive_failed | failed | skipped
	Progress       float64 `json:"progress"`
	Speed          int64   `json:"speed"`
	CompletedBytes int64   `json:"completed_bytes"`
	SizeBytes      int64   `json:"size_bytes"`
	Connections    int     `json:"connections"`
	Seeders        int     `json:"seeders"`
	SrcPath        string  `json:"src_path"`
	DestPath       string  `json:"dest_path"`
	ErrorMsg       string  `json:"error_msg"`
	Version        int     `json:"version"`
	Hidden         bool    `json:"hidden"`
	CreatedAt      string  `json:"created_at"`
	UpdatedAt      string  `json:"updated_at"`
}

type ArchiveRecord struct {
	ID           int64  `json:"id"`
	EpisodeID    int64  `json:"episode_id"`
	SubID        int64  `json:"sub_id"`
	AnimeTitle   string `json:"anime_title"`
	EpisodeNum   string `json:"episode_num"`
	OriginalPath string `json:"original_path"`
	ArchivedPath string `json:"archived_path"`
	Mode         string `json:"mode"`
	Reverted     bool   `json:"reverted"`
	CreatedAt    string `json:"created_at"`
}

type BackupPayload struct {
	Version       int            `json:"version"`
	ExportedAt    string         `json:"exported_at"`
	Settings      Settings       `json:"settings"`
	Subscriptions []Subscription `json:"subscriptions"`
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	dbPath := filepath.Join(dataDir, "anicatcher.db")
	conn, err := sql.Open("sqlite", dbPath+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)")
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	conn.SetMaxOpenConns(1) // SQLite single-writer safety
	s := &Store{sql: conn, DataDir: dataDir}
	if err := s.migrate(); err != nil {
		conn.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	if s.sql != nil {
		return s.sql.Close()
	}
	return nil
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS schema_version (
			version INTEGER PRIMARY KEY,
			applied_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS subscriptions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			mikan_id TEXT NOT NULL DEFAULT '',
			bgm_id INTEGER NOT NULL DEFAULT 0,
			title TEXT NOT NULL,
			title_cn TEXT NOT NULL DEFAULT '',
			cover_url TEXT NOT NULL DEFAULT '',
			season INTEGER NOT NULL DEFAULT 1,
			episode_offset INTEGER NOT NULL DEFAULT 0,
			total_episodes INTEGER NOT NULL DEFAULT 0,
			weekday INTEGER NOT NULL DEFAULT -1,
			subgroup_id TEXT NOT NULL DEFAULT '',
			subgroup_name TEXT NOT NULL DEFAULT '',
			rss_url TEXT NOT NULL,
			status TEXT NOT NULL DEFAULT 'watching',
			season_tag TEXT NOT NULL DEFAULT '',
			filter_json TEXT NOT NULL DEFAULT '{}',
			last_checked_at TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS episodes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			sub_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			episode_num TEXT NOT NULL DEFAULT '',
			fansub TEXT NOT NULL DEFAULT '',
			torrent_hash TEXT NOT NULL DEFAULT '',
			torrent_url TEXT NOT NULL DEFAULT '',
			gid TEXT NOT NULL DEFAULT '',
			status TEXT NOT NULL DEFAULT 'pending',
			progress REAL NOT NULL DEFAULT 0,
			speed INTEGER NOT NULL DEFAULT 0,
			size_bytes INTEGER NOT NULL DEFAULT 0,
			src_path TEXT NOT NULL DEFAULT '',
			dest_path TEXT NOT NULL DEFAULT '',
			error_msg TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			FOREIGN KEY(sub_id) REFERENCES subscriptions(id) ON DELETE CASCADE
		);`,
		`CREATE INDEX IF NOT EXISTS idx_episodes_sub ON episodes(sub_id);`,
		`CREATE INDEX IF NOT EXISTS idx_episodes_hash ON episodes(torrent_hash);`,
		`CREATE INDEX IF NOT EXISTS idx_episodes_gid ON episodes(gid);`,
		`CREATE TABLE IF NOT EXISTS archive_history (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			episode_id INTEGER NOT NULL DEFAULT 0,
			sub_id INTEGER NOT NULL DEFAULT 0,
			anime_title TEXT NOT NULL DEFAULT '',
			episode_num TEXT NOT NULL DEFAULT '',
			original_path TEXT NOT NULL,
			archived_path TEXT NOT NULL,
			mode TEXT NOT NULL DEFAULT 'move',
			reverted INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS season_cache (
			season_key TEXT PRIMARY KEY,
			payload TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS title_dict (
			key TEXT PRIMARY KEY,
			canonical_cn TEXT NOT NULL DEFAULT '',
			canonical_romaji TEXT NOT NULL DEFAULT '',
			bgm_id INTEGER NOT NULL DEFAULT 0,
			updated_at TEXT NOT NULL
		);`,
	}
	for _, stmt := range stmts {
		if _, err := s.sql.Exec(stmt); err != nil {
			return fmt.Errorf("migrate stmt failed: %w", err)
		}
	}
	// Incremental v1.1.0 schema upgrades (idempotent: ignore duplicate column errors)
	alterStmts := []string{
		`ALTER TABLE subscriptions ADD COLUMN auto_download TEXT NOT NULL DEFAULT 'inherit';`,
		`ALTER TABLE subscriptions ADD COLUMN start_episode INTEGER NOT NULL DEFAULT 0;`,
		`ALTER TABLE subscriptions ADD COLUMN watched_episode INTEGER NOT NULL DEFAULT 0;`,
		`ALTER TABLE episodes ADD COLUMN version INTEGER NOT NULL DEFAULT 1;`,
		`ALTER TABLE episodes ADD COLUMN hidden INTEGER NOT NULL DEFAULT 0;`,
		`CREATE INDEX IF NOT EXISTS idx_episodes_sub_ep ON episodes(sub_id, episode_num);`,
	}
	for _, stmt := range alterStmts {
		_, _ = s.sql.Exec(stmt)
	}
	_, _ = s.sql.Exec(`INSERT OR IGNORE INTO schema_version(version, applied_at) VALUES (2, ?)`, time.Now().Format(time.RFC3339))
	return nil
}

// Settings operations
func (s *Store) GetSettings() Settings {
	def := DefaultSettings()
	var raw string
	err := s.sql.QueryRow(`SELECT value FROM settings WHERE key = 'app_settings'`).Scan(&raw)
	if err != nil {
		return def
	}
	if err := json.Unmarshal([]byte(raw), &def); err != nil {
		return DefaultSettings()
	}
	if def.Theme == "" {
		def.Theme = "system"
	}
	if def.PollIntervalMin < 5 {
		def.PollIntervalMin = 15
	}
	if def.MaxConcurrent < 1 {
		def.MaxConcurrent = 3
	}
	if def.MikanMirror == "" {
		def.MikanMirror = "https://mikanani.me"
	}
	if def.BTListenPort <= 0 {
		def.BTListenPort = 29125
	}
	if def.BTMaxConnections <= 0 {
		def.BTMaxConnections = 500
	}
	if def.BTMaxPeers <= 0 {
		def.BTMaxPeers = 128
	}
	if def.BTTransport == "" {
		def.BTTransport = "both"
	}
	if def.BTEncryption == "" {
		def.BTEncryption = "preferred"
	}
	if def.BTPeerIDPrefix == "" {
		def.BTPeerIDPrefix = "-qB5230-"
	}
	if def.BTUserAgent == "" {
		def.BTUserAgent = "qBittorrent/5.2.3"
	}
	if def.FileAllocation == "" {
		def.FileAllocation = "trunc"
	}
	return def
}

func (s *Store) SaveSettings(cfg Settings) error {
	b, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = s.sql.Exec(`INSERT INTO settings(key, value) VALUES('app_settings', ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, string(b))
	return err
}

// Subscriptions operations
func (s *Store) ListSubscriptions(statusFilter string) ([]Subscription, error) {
	query := `
	SELECT s.id, s.mikan_id, s.bgm_id, s.title, s.title_cn, s.cover_url, s.season, s.episode_offset,
	       s.total_episodes, s.weekday, s.subgroup_id, s.subgroup_name, s.rss_url, s.status, s.season_tag,
	       s.auto_download, s.start_episode, s.watched_episode,
	       s.filter_json, s.last_checked_at, s.created_at,
	       COALESCE((SELECT COUNT(DISTINCT CASE WHEN e.episode_num != '' THEN e.episode_num ELSE CAST(e.id AS TEXT) END) FROM episodes e WHERE e.sub_id = s.id AND e.status IN ('completed','archived')), 0),
	       COALESCE((SELECT e.episode_num FROM episodes e WHERE e.sub_id = s.id AND e.status IN ('completed','archived','downloading') ORDER BY e.id DESC LIMIT 1), '')
	FROM subscriptions s`
	var args []any
	if statusFilter != "" && statusFilter != "all" {
		query += ` WHERE s.status = ?`
		args = append(args, statusFilter)
	}
	query += ` ORDER BY CASE s.status WHEN 'watching' THEN 0 WHEN 'paused' THEN 1 ELSE 2 END, s.id DESC`

	rows, err := s.sql.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Subscription, 0)
	for rows.Next() {
		var sub Subscription
		var filterJSON string
		if err := rows.Scan(
			&sub.ID, &sub.MikanID, &sub.BgmID, &sub.Title, &sub.TitleCN, &sub.CoverURL,
			&sub.Season, &sub.EpisodeOffset, &sub.TotalEpisodes, &sub.Weekday,
			&sub.SubgroupID, &sub.SubgroupName, &sub.RSSURL, &sub.Status, &sub.SeasonTag,
			&sub.AutoDownload, &sub.StartEpisode, &sub.WatchedEpisode,
			&filterJSON, &sub.LastCheckedAt, &sub.CreatedAt, &sub.DownloadedCount, &sub.LatestEpisode,
		); err != nil {
			return nil, err
		}
		if sub.AutoDownload == "" {
			sub.AutoDownload = "inherit"
		}
		_ = json.Unmarshal([]byte(filterJSON), &sub.Filter)
		list = append(list, sub)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Store) GetSubscription(id int64) (*Subscription, error) {
	var sub Subscription
	var filterJSON string
	err := s.sql.QueryRow(`
		SELECT id, mikan_id, bgm_id, title, title_cn, cover_url, season, episode_offset,
		       total_episodes, weekday, subgroup_id, subgroup_name, rss_url, status, season_tag,
		       auto_download, start_episode, watched_episode,
		       filter_json, last_checked_at, created_at
		FROM subscriptions WHERE id = ?`, id).Scan(
		&sub.ID, &sub.MikanID, &sub.BgmID, &sub.Title, &sub.TitleCN, &sub.CoverURL,
		&sub.Season, &sub.EpisodeOffset, &sub.TotalEpisodes, &sub.Weekday,
		&sub.SubgroupID, &sub.SubgroupName, &sub.RSSURL, &sub.Status, &sub.SeasonTag,
		&sub.AutoDownload, &sub.StartEpisode, &sub.WatchedEpisode,
		&filterJSON, &sub.LastCheckedAt, &sub.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	if sub.AutoDownload == "" {
		sub.AutoDownload = "inherit"
	}
	_ = json.Unmarshal([]byte(filterJSON), &sub.Filter)
	return &sub, nil
}

func (s *Store) FindSubscriptionByMikanID(mikanID string) (*Subscription, error) {
	if mikanID == "" {
		return nil, sql.ErrNoRows
	}
	var id int64
	if err := s.sql.QueryRow(`SELECT id FROM subscriptions WHERE mikan_id = ? ORDER BY id DESC LIMIT 1`, mikanID).Scan(&id); err != nil {
		return nil, err
	}
	return s.GetSubscription(id)
}

func (s *Store) FindSubscriptionByRSS(rssURL string) (*Subscription, error) {
	if rssURL == "" {
		return nil, sql.ErrNoRows
	}
	var id int64
	if err := s.sql.QueryRow(`SELECT id FROM subscriptions WHERE rss_url = ? ORDER BY id DESC LIMIT 1`, rssURL).Scan(&id); err != nil {
		return nil, err
	}
	return s.GetSubscription(id)
}

func (s *Store) CreateSubscription(sub Subscription) (int64, error) {
	if sub.Season <= 0 {
		sub.Season = 1
	}
	if sub.Status == "" {
		sub.Status = "watching"
	}
	if sub.AutoDownload == "" {
		sub.AutoDownload = "inherit"
	}
	if sub.CreatedAt == "" {
		sub.CreatedAt = time.Now().Format(time.RFC3339)
	}
	fb, _ := json.Marshal(sub.Filter)
	res, err := s.sql.Exec(`
		INSERT INTO subscriptions(
			mikan_id, bgm_id, title, title_cn, cover_url, season, episode_offset,
			total_episodes, weekday, subgroup_id, subgroup_name, rss_url, status,
			season_tag, auto_download, start_episode, watched_episode, filter_json, last_checked_at, created_at
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		sub.MikanID, sub.BgmID, sub.Title, sub.TitleCN, sub.CoverURL, sub.Season, sub.EpisodeOffset,
		sub.TotalEpisodes, sub.Weekday, sub.SubgroupID, sub.SubgroupName, sub.RSSURL, sub.Status,
		sub.SeasonTag, sub.AutoDownload, sub.StartEpisode, sub.WatchedEpisode, string(fb), sub.LastCheckedAt, sub.CreatedAt,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateSubscription(sub Subscription) error {
	if sub.AutoDownload == "" {
		sub.AutoDownload = "inherit"
	}
	fb, _ := json.Marshal(sub.Filter)
	_, err := s.sql.Exec(`
		UPDATE subscriptions SET
			title=?, title_cn=?, cover_url=?, season=?, episode_offset=?, total_episodes=?,
			weekday=?, subgroup_id=?, subgroup_name=?, rss_url=?, status=?, season_tag=?,
			auto_download=?, start_episode=?, watched_episode=?, filter_json=?
		WHERE id=?`,
		sub.Title, sub.TitleCN, sub.CoverURL, sub.Season, sub.EpisodeOffset, sub.TotalEpisodes,
		sub.Weekday, sub.SubgroupID, sub.SubgroupName, sub.RSSURL, sub.Status, sub.SeasonTag,
		sub.AutoDownload, sub.StartEpisode, sub.WatchedEpisode, string(fb), sub.ID,
	)
	return err
}

func (s *Store) UpdateSubscriptionStatus(id int64, status string) error {
	_, err := s.sql.Exec(`UPDATE subscriptions SET status=? WHERE id=?`, status, id)
	return err
}

func (s *Store) UpdateSubscriptionWatched(id int64, watchedEp int) error {
	if watchedEp < 0 {
		watchedEp = 0
	}
	_, err := s.sql.Exec(`UPDATE subscriptions SET watched_episode=? WHERE id=?`, watchedEp, id)
	return err
}

func (s *Store) TouchSubscriptionChecked(id int64) {
	_, _ = s.sql.Exec(`UPDATE subscriptions SET last_checked_at=? WHERE id=?`, time.Now().Format(time.RFC3339), id)
}

func (s *Store) DeleteSubscription(id int64) error {
	_, err := s.sql.Exec(`DELETE FROM subscriptions WHERE id=?`, id)
	return err
}

// Episode operations
func (s *Store) EpisodeExists(subID int64, torrentHash, torrentURL, epNum string, version int, allowV2Replace bool) bool {
	if version <= 0 {
		version = 1
	}
	var cnt int
	if torrentHash != "" {
		_ = s.sql.QueryRow(`SELECT COUNT(*) FROM episodes WHERE torrent_hash = ? AND status NOT IN ('failed','archive_failed')`, torrentHash).Scan(&cnt)
		if cnt > 0 {
			return true
		}
	}
	if torrentURL != "" {
		_ = s.sql.QueryRow(`SELECT COUNT(*) FROM episodes WHERE torrent_url = ? AND status NOT IN ('failed','archive_failed')`, torrentURL).Scan(&cnt)
		if cnt > 0 {
			return true
		}
	}
	if subID > 0 && epNum != "" {
		var maxVer int
		err := s.sql.QueryRow(`SELECT COALESCE(MAX(version), 0) FROM episodes WHERE sub_id = ? AND episode_num = ? AND status IN ('downloading','completed','archived','pending','paused')`, subID, epNum).Scan(&maxVer)
		if err == nil && maxVer > 0 {
			if allowV2Replace && version > maxVer {
				return false
			}
			return true
		}
	}
	return false
}

func (s *Store) CountDistinctCompletedEpisodes(subID int64) int {
	var cnt int
	_ = s.sql.QueryRow(`
		SELECT COUNT(DISTINCT CASE WHEN episode_num != '' THEN episode_num ELSE CAST(id AS TEXT) END)
		FROM episodes WHERE sub_id = ? AND status IN ('completed','archived')`, subID).Scan(&cnt)
	return cnt
}

func (s *Store) GetEpisode(id int64) (*Episode, error) {
	var ep Episode
	var hidden int
	err := s.sql.QueryRow(`
		SELECT e.id, e.sub_id, COALESCE(NULLIF(s.title_cn,''), s.title, ''), e.title, e.episode_num, e.fansub,
		       e.torrent_hash, e.torrent_url, e.gid, e.status, e.progress, e.speed, e.size_bytes,
		       e.src_path, e.dest_path, e.error_msg, e.version, e.hidden, e.created_at, e.updated_at
		FROM episodes e
		LEFT JOIN subscriptions s ON e.sub_id = s.id
		WHERE e.id = ?`, id).Scan(
		&ep.ID, &ep.SubID, &ep.SubTitle, &ep.Title, &ep.EpisodeNum, &ep.Fansub,
		&ep.TorrentHash, &ep.TorrentURL, &ep.GID, &ep.Status, &ep.Progress, &ep.Speed,
		&ep.SizeBytes, &ep.SrcPath, &ep.DestPath, &ep.ErrorMsg, &ep.Version, &hidden, &ep.CreatedAt, &ep.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	ep.Hidden = hidden != 0
	return &ep, nil
}

func (s *Store) CreateEpisode(ep Episode) (int64, error) {
	now := time.Now().Format(time.RFC3339)
	if ep.CreatedAt == "" {
		ep.CreatedAt = now
	}
	if ep.Version <= 0 {
		ep.Version = 1
	}
	ep.UpdatedAt = now
	hiddenInt := 0
	if ep.Hidden {
		hiddenInt = 1
	}
	res, err := s.sql.Exec(`
		INSERT INTO episodes(
			sub_id, title, episode_num, fansub, torrent_hash, torrent_url, gid,
			status, progress, speed, size_bytes, src_path, dest_path, error_msg, version, hidden, created_at, updated_at
		) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		ep.SubID, ep.Title, ep.EpisodeNum, ep.Fansub, ep.TorrentHash, ep.TorrentURL, ep.GID,
		ep.Status, ep.Progress, ep.Speed, ep.SizeBytes, ep.SrcPath, ep.DestPath, ep.ErrorMsg, ep.Version, hiddenInt, ep.CreatedAt, ep.UpdatedAt,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) UpdateEpisodeDownload(id int64, gid, status string, progress float64, speed, sizeBytes int64, srcPath, errMsg string) error {
	_, err := s.sql.Exec(`
		UPDATE episodes SET gid=?, status=?, progress=?, speed=?, size_bytes=?, src_path=?, error_msg=?, hidden=0, updated_at=?
		WHERE id=?`,
		gid, status, progress, speed, sizeBytes, srcPath, errMsg, time.Now().Format(time.RFC3339), id,
	)
	return err
}

func (s *Store) MarkEpisodeArchived(id int64, destPath string) error {
	_, err := s.sql.Exec(`
		UPDATE episodes SET status='archived', progress=100, speed=0, dest_path=?, error_msg='', updated_at=?
		WHERE id=?`,
		destPath, time.Now().Format(time.RFC3339), id,
	)
	return err
}

func (s *Store) ListEpisodes(subID int64, limit int, includeHidden ...bool) ([]Episode, error) {
	if limit <= 0 {
		limit = 200
	}
	showHidden := false
	if len(includeHidden) > 0 {
		showHidden = includeHidden[0]
	}
	q := `
		SELECT e.id, e.sub_id, COALESCE(NULLIF(s.title_cn,''), s.title, ''), e.title, e.episode_num, e.fansub,
		       e.torrent_hash, e.torrent_url, e.gid, e.status, e.progress, e.speed, e.size_bytes,
		       e.src_path, e.dest_path, e.error_msg, e.version, e.hidden, e.created_at, e.updated_at
		FROM episodes e
		LEFT JOIN subscriptions s ON e.sub_id = s.id`
	var where []string
	var args []any
	if subID > 0 {
		where = append(where, `e.sub_id = ?`)
		args = append(args, subID)
	}
	if !showHidden {
		where = append(where, `e.hidden = 0`)
	}
	if len(where) > 0 {
		q += ` WHERE ` + where[0]
		for _, w := range where[1:] {
			q += ` AND ` + w
		}
	}
	q += ` ORDER BY e.id DESC LIMIT ?`
	args = append(args, limit)

	rows, err := s.sql.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Episode, 0)
	for rows.Next() {
		var ep Episode
		var hidden int
		if err := rows.Scan(
			&ep.ID, &ep.SubID, &ep.SubTitle, &ep.Title, &ep.EpisodeNum, &ep.Fansub,
			&ep.TorrentHash, &ep.TorrentURL, &ep.GID, &ep.Status, &ep.Progress, &ep.Speed,
			&ep.SizeBytes, &ep.SrcPath, &ep.DestPath, &ep.ErrorMsg, &ep.Version, &hidden, &ep.CreatedAt, &ep.UpdatedAt,
		); err != nil {
			return nil, err
		}
		ep.Hidden = hidden != 0
		list = append(list, ep)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Store) ListActiveDownloads() ([]Episode, error) {
	rows, err := s.sql.Query(`
		SELECT e.id, e.sub_id, COALESCE(NULLIF(s.title_cn,''), s.title, ''), e.title, e.episode_num, e.fansub,
		       e.torrent_hash, e.torrent_url, e.gid, e.status, e.progress, e.speed, e.size_bytes,
		       e.src_path, e.dest_path, e.error_msg, e.version, e.hidden, e.created_at, e.updated_at
		FROM episodes e
		LEFT JOIN subscriptions s ON e.sub_id = s.id
		WHERE e.status IN ('pending','downloading','paused')
		ORDER BY e.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]Episode, 0)
	for rows.Next() {
		var ep Episode
		var hidden int
		if err := rows.Scan(
			&ep.ID, &ep.SubID, &ep.SubTitle, &ep.Title, &ep.EpisodeNum, &ep.Fansub,
			&ep.TorrentHash, &ep.TorrentURL, &ep.GID, &ep.Status, &ep.Progress, &ep.Speed,
			&ep.SizeBytes, &ep.SrcPath, &ep.DestPath, &ep.ErrorMsg, &ep.Version, &hidden, &ep.CreatedAt, &ep.UpdatedAt,
		); err != nil {
			return nil, err
		}
		ep.Hidden = hidden != 0
		list = append(list, ep)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Store) DeleteEpisode(id int64) error {
	_, err := s.sql.Exec(`DELETE FROM episodes WHERE id=?`, id)
	return err
}

// ClearFinishedEpisodes soft-hides finished/failed tasks from the Downloads view
// while preserving deduplication history and downloaded episode counts.
func (s *Store) ClearFinishedEpisodes() error {
	_, err := s.sql.Exec(`UPDATE episodes SET hidden = 1 WHERE status IN ('archived','completed','archive_failed','failed')`)
	return err
}

// Archive history
func (s *Store) AddArchiveRecord(rec ArchiveRecord) (int64, error) {
	res, err := s.sql.Exec(`
		INSERT INTO archive_history(episode_id, sub_id, anime_title, episode_num, original_path, archived_path, mode, reverted, created_at)
		VALUES (?,?,?,?,?,?,?,0,?)`,
		rec.EpisodeID, rec.SubID, rec.AnimeTitle, rec.EpisodeNum, rec.OriginalPath, rec.ArchivedPath, rec.Mode, time.Now().Format(time.RFC3339),
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ListArchiveHistory(limit int) ([]ArchiveRecord, error) {
	if limit <= 0 {
		limit = 200
	}
	rows, err := s.sql.Query(`
		SELECT id, episode_id, sub_id, anime_title, episode_num, original_path, archived_path, mode, reverted, created_at
		FROM archive_history ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]ArchiveRecord, 0)
	for rows.Next() {
		var r ArchiveRecord
		var rev int
		if err := rows.Scan(&r.ID, &r.EpisodeID, &r.SubID, &r.AnimeTitle, &r.EpisodeNum, &r.OriginalPath, &r.ArchivedPath, &r.Mode, &rev, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.Reverted = rev != 0
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Store) GetArchiveRecord(id int64) (*ArchiveRecord, error) {
	var r ArchiveRecord
	var rev int
	err := s.sql.QueryRow(`
		SELECT id, episode_id, sub_id, anime_title, episode_num, original_path, archived_path, mode, reverted, created_at
		FROM archive_history WHERE id=?`, id).Scan(
		&r.ID, &r.EpisodeID, &r.SubID, &r.AnimeTitle, &r.EpisodeNum, &r.OriginalPath, &r.ArchivedPath, &r.Mode, &rev, &r.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	r.Reverted = rev != 0
	return &r, nil
}

func (s *Store) MarkArchiveReverted(id int64) error {
	_, err := s.sql.Exec(`UPDATE archive_history SET reverted=1 WHERE id=?`, id)
	return err
}

// Season cache
func (s *Store) GetSeasonCache(key string, maxAge time.Duration) (string, bool) {
	var payload, updatedAt string
	err := s.sql.QueryRow(`SELECT payload, updated_at FROM season_cache WHERE season_key=?`, key).Scan(&payload, &updatedAt)
	if err != nil {
		return "", false
	}
	t, err := time.Parse(time.RFC3339, updatedAt)
	if err != nil || time.Since(t) > maxAge {
		return "", false
	}
	return payload, true
}

func (s *Store) SaveSeasonCache(key, payload string) {
	_, _ = s.sql.Exec(`
		INSERT INTO season_cache(season_key, payload, updated_at) VALUES (?,?,?)
		ON CONFLICT(season_key) DO UPDATE SET payload=excluded.payload, updated_at=excluded.updated_at`,
		key, payload, time.Now().Format(time.RFC3339),
	)
}

// Backup export / import
func (s *Store) ExportBackup() (BackupPayload, error) {
	subs, err := s.ListSubscriptions("all")
	if err != nil {
		return BackupPayload{}, err
	}
	return BackupPayload{
		Version:       1,
		ExportedAt:    time.Now().Format(time.RFC3339),
		Settings:      s.GetSettings(),
		Subscriptions: subs,
	}, nil
}

func (s *Store) ImportBackup(p BackupPayload) (int, error) {
	if p.Settings.DownloadDir != "" {
		_ = s.SaveSettings(p.Settings)
	}
	imported := 0
	existing, _ := s.ListSubscriptions("all")
	seen := make(map[string]bool)
	for _, ex := range existing {
		seen[ex.RSSURL] = true
	}
	for _, sub := range p.Subscriptions {
		if sub.RSSURL == "" || seen[sub.RSSURL] {
			continue
		}
		if _, err := s.CreateSubscription(sub); err == nil {
			seen[sub.RSSURL] = true
			imported++
		}
	}
	return imported, nil
}
