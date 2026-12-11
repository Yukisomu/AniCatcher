package api

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"anicatcher/internal/aria2"
	"anicatcher/internal/bangumi"
	"anicatcher/internal/db"
	"anicatcher/internal/mikan"
	"anicatcher/internal/renamer"
	"anicatcher/internal/scheduler"
	"anicatcher/internal/winutil"
)

type Server struct {
	Store          *db.Store
	Engine         *scheduler.Engine
	Frontend       fs.FS
	OnThemeChange  func(theme string)
	OnTitleBarDark func(dark bool)
}

func EngineConfigFromSettings(cfg db.Settings) aria2.EngineConfig {
	return aria2.EngineConfig{
		DownloadDir:      cfg.DownloadDir,
		MaxConcurrent:    cfg.MaxConcurrent,
		SeedMinutes:      cfg.SeedMinutes,
		SeedRatio:        cfg.SeedRatio,
		SpeedLimitKB:     cfg.SpeedLimitKB,
		UploadLimitKB:    cfg.UploadLimitKB,
		BTListenPort:     cfg.BTListenPort,
		BTMaxConnections: cfg.BTMaxConnections,
		BTMaxPeers:       cfg.BTMaxPeers,
		BTTransport:      cfg.BTTransport,
		BTEncryption:     cfg.BTEncryption,
		BTPortMapping:    cfg.BTPortMapping,
		BTPeerIDPrefix:   cfg.BTPeerIDPrefix,
		BTUserAgent:      cfg.BTUserAgent,
		FileAllocation:   cfg.FileAllocation,
		CustomTrackers:   cfg.CustomTrackers,
	}
}

func NewServer(store *db.Store, engine *scheduler.Engine, frontend fs.FS) *Server {
	return &Server{Store: store, Engine: engine, Frontend: frontend}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Status & SSE
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/events", s.handleSSE)

	// Settings & System utilities
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/system/pick-folder", s.handlePickFolder)
	mux.HandleFunc("/api/system/pick-file", s.handlePickFile)
	mux.HandleFunc("/api/system/open-path", s.handleOpenPath)
	mux.HandleFunc("/api/system/play-file", s.handlePlayFile)
	mux.HandleFunc("/api/system/proxy-detect", s.handleProxyDetect)
	mux.HandleFunc("/api/system/disk-space", s.handleDiskSpace)
	mux.HandleFunc("/api/system/titlebar-theme", s.handleTitleBarTheme)
	mux.HandleFunc("/api/backup/export", s.handleExportBackup)
	mux.HandleFunc("/api/backup/import", s.handleImportBackup)
	mux.HandleFunc("/api/engine/restart", s.handleEngineRestart)
	mux.HandleFunc("/api/trackers/sync", s.handleSyncTrackers)
	mux.HandleFunc("/api/webhook/test", s.handleTestWebhook)

	// Discover (Seasonal anime, global search & subgroups)
	mux.HandleFunc("/api/discover/seasons", s.handleSeasons)
	mux.HandleFunc("/api/discover/season", s.handleSeasonAnime)
	mux.HandleFunc("/api/discover/search", s.handleDiscoverSearch)
	mux.HandleFunc("/api/discover/detail/", s.handleBangumiDetail)
	mux.HandleFunc("/api/cover", s.handleCoverProxy)

	// Subscriptions
	mux.HandleFunc("/api/subscriptions", s.handleSubscriptions)
	mux.HandleFunc("/api/subscriptions/", s.handleSubscriptionByID)
	mux.HandleFunc("/api/rss/preview", s.handleRSSPreview)
	mux.HandleFunc("/api/check-now", s.handleCheckNow)

	// Downloads
	mux.HandleFunc("/api/downloads", s.handleDownloads)
	mux.HandleFunc("/api/downloads/action", s.handleDownloadAction)
	mux.HandleFunc("/api/downloads/bulk", s.handleDownloadBulk)
	mux.HandleFunc("/api/downloads/manual", s.handleManualDownload)
	mux.HandleFunc("/api/downloads/batch", s.handleBatchDownload)
	mux.HandleFunc("/api/downloads/direct", s.handleDirectDownload)

	// Archive history
	mux.HandleFunc("/api/history", s.handleHistory)
	mux.HandleFunc("/api/history/revert", s.handleRevertHistory)

	// Static SPA fallback
	if s.Frontend != nil {
		fileServer := http.FileServer(http.FS(s.Frontend))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.NotFound(w, r)
				return
			}
			clean := strings.TrimPrefix(r.URL.Path, "/")
			if clean == "" {
				clean = "index.html"
			}
			if _, err := fs.Stat(s.Frontend, clean); err != nil {
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/"
				fileServer.ServeHTTP(w, r2)
				return
			}
			fileServer.ServeHTTP(w, r)
		})
	}

	return withCORS(mux)
}

func isLocalOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "127.0.0.1" || host == "localhost"
}

func withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if isLocalOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requireMethod(w http.ResponseWriter, r *http.Request, method string) bool {
	if r.Method != method {
		writeErr(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
	}
	return true
}

func decodeJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	return json.NewDecoder(r.Body).Decode(dst)
}

func isSafeRemoteURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	host := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return false
		}
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	st := s.Engine.Status()
	subs, _ := s.Store.ListSubscriptions("all")
	watching, completed, paused := 0, 0, 0
	for _, sub := range subs {
		switch sub.Status {
		case "watching":
			watching++
		case "completed":
			completed++
		case "paused":
			paused++
		}
	}
	st["watching_count"] = watching
	st["completed_count"] = completed
	st["paused_count"] = paused
	st["current_season"] = mikan.CurrentSeason()
	writeJSON(w, 200, st)
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch, unsub := s.Engine.SubscribeEvents()
	defer unsub()

	fmt.Fprintf(w, "data: connected\n\n")
	flusher.Flush()

	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", ev)
			flusher.Flush()
		case <-keepalive.C:
			fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cfg := s.Store.GetSettings()
		cfg.AutoStart = winutil.IsAutoStartEnabled()
		writeJSON(w, 200, cfg)
	case http.MethodPut, http.MethodPost:
		var cfg db.Settings
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeErr(w, 400, "参数格式有误")
			return
		}
		prevAutoStart := winutil.IsAutoStartEnabled()
		if err := s.Store.SaveSettings(cfg); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		if cfg.AutoStart != prevAutoStart {
			_ = winutil.SetAutoStart(cfg.AutoStart)
		}
		_ = s.Engine.Aria.ChangeGlobalOptions(cfg.MaxConcurrent, cfg.SpeedLimitKB, cfg.UploadLimitKB)
		if s.OnThemeChange != nil {
			s.OnThemeChange(cfg.Theme)
		}
		writeJSON(w, 200, cfg)
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handlePickFolder(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	cfg := s.Store.GetSettings()
	path, err := winutil.PickFolderDialog(cfg.DownloadDir)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"path": path})
}

func (s *Server) handleOpenPath(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Path string `json:"path"`
	}
	if err := decodeJSON(w, r, 1<<20, &body); err != nil || strings.TrimSpace(body.Path) == "" {
		writeErr(w, 400, "路径不能为空")
		return
	}
	if err := winutil.OpenPathInExplorer(body.Path); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handlePickFile(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Title  string `json:"title"`
		Filter string `json:"filter"`
	}
	_ = decodeJSON(w, r, 1<<16, &body)
	if body.Title == "" {
		body.Title = "选择文件"
	}
	path, err := winutil.PickFileDialog(body.Title, body.Filter)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"path": path})
}

func (s *Server) handleDiskSpace(w http.ResponseWriter, r *http.Request) {
	cfg := s.Store.GetSettings()
	freeGB, totalGB, err := winutil.GetDiskFreeSpaceGB(cfg.DownloadDir)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"dir":         cfg.DownloadDir,
		"free_gb":     freeGB,
		"total_gb":    totalGB,
		"low_warning": cfg.LowDiskWarnGB > 0 && freeGB < float64(cfg.LowDiskWarnGB),
	})
}

func (s *Server) handleTitleBarTheme(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Dark bool `json:"dark"`
	}
	if err := decodeJSON(w, r, 1<<12, &body); err != nil {
		writeErr(w, 400, "参数有误")
		return
	}
	if s.OnTitleBarDark != nil {
		s.OnTitleBarDark(body.Dark)
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleTestWebhook(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		URL string `json:"url"`
	}
	if err := decodeJSON(w, r, 1<<16, &body); err != nil || strings.TrimSpace(body.URL) == "" {
		writeErr(w, 400, "请先填写 Webhook 地址")
		return
	}
	if err := s.Engine.TriggerWebhook(body.URL, map[string]any{
		"event":     "test",
		"app":       "AniCatcher",
		"timestamp": time.Now().Format(time.RFC3339),
	}); err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleDiscoverSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, 200, map[string]any{"query": "", "items": []mikan.SeasonAnime{}})
		return
	}
	cfg := s.Store.GetSettings()
	mc := mikan.NewClient(cfg)
	items, err := mc.SearchAnime(q)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"query": q, "items": items})
}

func (s *Server) handlePlayFile(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Path       string `json:"path"`
		SubID      int64  `json:"sub_id"`
		EpisodeNum string `json:"episode_num"`
	}
	if err := decodeJSON(w, r, 1<<20, &body); err != nil || strings.TrimSpace(body.Path) == "" {
		writeErr(w, 400, "文件路径不能为空")
		return
	}
	cfg := s.Store.GetSettings()
	if err := winutil.OpenFileWithPlayer(body.Path, cfg.CustomPlayerPath); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	// Auto-advance watched episode progress when playing an episode
	if body.SubID > 0 && body.EpisodeNum != "" {
		epStr := body.EpisodeNum
		if idx := strings.IndexAny(epStr, ".vV"); idx > 0 {
			epStr = epStr[:idx]
		}
		if n, err := strconv.Atoi(strings.TrimSpace(epStr)); err == nil && n > 0 {
			if sub, subErr := s.Store.GetSubscription(body.SubID); subErr == nil && n > sub.WatchedEpisode {
				_ = s.Store.UpdateSubscriptionWatched(body.SubID, n)
				s.Engine.Broadcast("refresh")
			}
		}
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleProxyDetect(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]string{"system_proxy": winutil.DetectSystemProxy()})
}

func (s *Server) handleExportBackup(w http.ResponseWriter, r *http.Request) {
	payload, err := s.Store.ExportBackup()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, payload)
}

func (s *Server) handleImportBackup(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var payload db.BackupPayload
	if err := decodeJSON(w, r, 10<<20, &payload); err != nil {
		writeErr(w, 400, "备份文件格式无效")
		return
	}
	cnt, err := s.Store.ImportBackup(payload)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "imported": cnt})
}

func (s *Server) handleEngineRestart(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	cfg := s.Store.GetSettings()
	if err := s.Engine.Aria.RestartWithConfig(EngineConfigFromSettings(cfg)); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.Engine.Broadcast("refresh")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleSyncTrackers(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	cfg := s.Store.GetSettings()
	client := winutil.NewHTTPClient(cfg.ProxyMode, cfg.CustomProxy, 15*time.Second)
	urls := []string{
		"https://cf.trackerslist.com/best.txt",
		"https://cdn.jsdelivr.net/gh/XIU2/TrackersListCollection/best.txt",
	}
	var raw string
	for _, u := range urls {
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "AniCatcher/1.0")
		resp, err := client.Do(req)
		if err == nil && resp.StatusCode == 200 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
			resp.Body.Close()
			if len(b) > 50 {
				raw = string(b)
				break
			}
		}
		if resp != nil {
			resp.Body.Close()
		}
	}
	if raw == "" {
		writeErr(w, 502, "拉取公共 Trackers 失败，请检查网络或代理设置")
		return
	}
	lines := make([]string, 0, 80)
	for _, line := range strings.Split(raw, "\n") {
		l := strings.TrimSpace(line)
		if l != "" && (strings.HasPrefix(l, "udp://") || strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "wss://")) {
			lines = append(lines, l)
		}
	}
	writeJSON(w, 200, map[string]any{"count": len(lines), "trackers": strings.Join(lines, "\n")})
}

func (s *Server) handleSeasons(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"current": mikan.CurrentSeason(),
		"options": mikan.RecentSeasons(12),
	})
}

func (s *Server) handleSeasonAnime(w http.ResponseWriter, r *http.Request) {
	cur := mikan.CurrentSeason()
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))
	seasonStr := r.URL.Query().Get("season")
	force := r.URL.Query().Get("refresh") == "1"
	if year <= 0 {
		year = cur.Year
	}
	if seasonStr == "" {
		seasonStr = cur.SeasonStr
	}
	cacheKey := fmt.Sprintf("%d-%s", year, seasonStr)

	if !force {
		if cached, ok := s.Store.GetSeasonCache(cacheKey, 6*time.Hour); ok {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_, _ = w.Write([]byte(cached))
			return
		}
	}

	cfg := s.Store.GetSettings()
	mc := mikan.NewClient(cfg)
	list, err := mc.FetchSeason(year, seasonStr)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	b, _ := json.Marshal(map[string]any{
		"year":   year,
		"season": seasonStr,
		"items":  list,
	})
	s.Store.SaveSeasonCache(cacheKey, string(b))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(b)
}

func (s *Server) handleBangumiDetail(w http.ResponseWriter, r *http.Request) {
	mikanID := strings.TrimPrefix(r.URL.Path, "/api/discover/detail/")
	mikanID = strings.Trim(mikanID, "/")
	if mikanID == "" {
		writeErr(w, 400, "缺少番剧 ID")
		return
	}
	cfg := s.Store.GetSettings()
	mc := mikan.NewClient(cfg)
	detail, err := mc.FetchBangumiDetail(mikanID)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	var bgmInfo *bangumi.SubjectInfo
	if detail.BgmID > 0 {
		if info, err := bangumi.FetchSubject(detail.BgmID, cfg); err == nil {
			bgmInfo = info
		}
	}
	writeJSON(w, 200, map[string]any{
		"detail":  detail,
		"bangumi": bgmInfo,
	})
}

// handleCoverProxy proxies and caches anime cover images locally so campus network / proxy never breaks images.
func (s *Server) handleCoverProxy(w http.ResponseWriter, r *http.Request) {
	rawURL := strings.TrimSpace(r.URL.Query().Get("url"))
	if !isSafeRemoteURL(rawURL) {
		http.NotFound(w, r)
		return
	}
	sum := sha1.Sum([]byte(rawURL))
	cacheDir := filepath.Join(s.Store.DataDir, "covers")
	_ = os.MkdirAll(cacheDir, 0o755)
	cacheFile := filepath.Join(cacheDir, hex.EncodeToString(sum[:])+".img")

	if data, err := os.ReadFile(cacheFile); err == nil && len(data) > 0 {
		w.Header().Set("Cache-Control", "public, max-age=604800")
		w.Header().Set("Content-Type", http.DetectContentType(data))
		_, _ = w.Write(data)
		return
	}

	cfg := s.Store.GetSettings()
	client := winutil.NewHTTPClient(cfg.ProxyMode, cfg.CustomProxy, 15*time.Second)
	req, err := http.NewRequest("GET", rawURL, nil)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")
	resp, err := client.Do(req)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		http.NotFound(w, r)
		return
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024))
	if err != nil || len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	if tmpFile, err := os.CreateTemp(cacheDir, "cover-*.tmp"); err == nil {
		tmpName := tmpFile.Name()
		_, wErr := tmpFile.Write(data)
		cErr := tmpFile.Close()
		if wErr == nil && cErr == nil {
			_ = os.Rename(tmpName, cacheFile)
		} else {
			_ = os.Remove(tmpName)
		}
	}
	w.Header().Set("Cache-Control", "public, max-age=604800")
	w.Header().Set("Content-Type", http.DetectContentType(data))
	_, _ = w.Write(data)
}

func (s *Server) handleSubscriptions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		status := r.URL.Query().Get("status")
		subs, err := s.Store.ListSubscriptions(status)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, subs)
	case http.MethodPost:
		var req struct {
			db.Subscription
			UpsertByMikan bool `json:"upsert_by_mikan"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeErr(w, 400, "订阅参数有误")
			return
		}
		sub := req.Subscription
		if strings.TrimSpace(sub.RSSURL) == "" {
			writeErr(w, 400, "缺少订阅源地址")
			return
		}
		if sub.Title == "" {
			sub.Title = sub.TitleCN
		}
		if sub.TitleCN == "" {
			sub.TitleCN = sub.Title
		}
		if sub.Season <= 0 {
			sub.Season = 1
		}
		if sub.AutoDownload == "" {
			sub.AutoDownload = "inherit"
		}
		if !sub.Filter.UseGlobal && len(sub.Filter.IncludeKeywords) == 0 && len(sub.Filter.ExcludeKeywords) == 0 && sub.Filter.PreferredLang == "" && sub.Filter.PreferredRes == "" {
			sub.Filter.UseGlobal = true
		}

		// Prevent accidental duplicate subscription or switch subgroup cleanly in-place
		if req.UpsertByMikan && sub.MikanID != "" {
			if existing, err := s.Store.FindSubscriptionByMikanID(sub.MikanID); err == nil && existing != nil {
				existing.SubgroupID = sub.SubgroupID
				existing.SubgroupName = sub.SubgroupName
				existing.RSSURL = sub.RSSURL
				if sub.Season > 0 {
					existing.Season = sub.Season
				}
				if sub.TotalEpisodes > 0 && existing.TotalEpisodes == 0 {
					existing.TotalEpisodes = sub.TotalEpisodes
				}
				if sub.CoverURL != "" {
					existing.CoverURL = sub.CoverURL
				}
				if err := s.Store.UpdateSubscription(*existing); err != nil {
					writeErr(w, 500, err.Error())
					return
				}
				s.Engine.Broadcast("refresh")
				writeJSON(w, 200, existing)
				return
			}
		}
		if existing, err := s.Store.FindSubscriptionByRSS(sub.RSSURL); err == nil && existing != nil {
			writeErr(w, 409, fmt.Sprintf("该 RSS 源已存在于订阅《%s》中", existing.TitleCN))
			return
		}

		id, err := s.Store.CreateSubscription(sub)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		sub.ID = id
		cfg := s.Store.GetSettings()
		if sub.AutoDownload == "on" || (sub.AutoDownload != "off" && cfg.AutoDownload) {
			go func(target db.Subscription) {
				_, _ = s.Engine.CheckOneSubscription(target)
				s.Engine.Broadcast("refresh")
			}(sub)
		}
		writeJSON(w, 201, sub)
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleSubscriptionByID(w http.ResponseWriter, r *http.Request) {
	tail := strings.TrimPrefix(r.URL.Path, "/api/subscriptions/")
	parts := strings.Split(strings.Trim(tail, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		writeErr(w, 400, "缺少 ID")
		return
	}
	id, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		writeErr(w, 400, "无效的 ID")
		return
	}

	// Sub-actions: /api/subscriptions/{id}/check | episodes | status | watched | open-folder | scan-local
	if len(parts) == 2 {
		switch parts[1] {
		case "check":
			sub, err := s.Store.GetSubscription(id)
			if err != nil {
				writeErr(w, 404, "未找到该追番")
				return
			}
			added, err := s.Engine.CheckOneSubscription(*sub)
			if err != nil {
				writeErr(w, 502, err.Error())
				return
			}
			writeJSON(w, 200, map[string]any{"ok": true, "added": added})
			return
		case "episodes":
			// Include soft-hidden episodes so the episode workbench accurately shows archived/downloaded status
			eps, err := s.Store.ListEpisodes(id, 300, true)
			if err != nil {
				writeErr(w, 500, err.Error())
				return
			}
			writeJSON(w, 200, s.Engine.EnrichDownloads(eps))
			return
		case "status":
			var body struct {
				Status string `json:"status"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeErr(w, 400, "参数有误")
				return
			}
			if err := s.Store.UpdateSubscriptionStatus(id, body.Status); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		case "watched":
			var body struct {
				WatchedEpisode int `json:"watched_episode"`
			}
			if err := decodeJSON(w, r, 1<<12, &body); err != nil {
				writeErr(w, 400, "参数有误")
				return
			}
			if err := s.Store.UpdateSubscriptionWatched(id, body.WatchedEpisode); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
			s.Engine.Broadcast("refresh")
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		case "open-folder":
			sub, err := s.Store.GetSubscription(id)
			if err != nil {
				writeErr(w, 404, "未找到该追番")
				return
			}
			cfg := s.Store.GetSettings()
			title := sub.TitleCN
			if title == "" {
				title = sub.Title
			}
			animeDir := renamer.BuildAnimeDir(cfg.DownloadDir, title)
			if err := winutil.OpenPathInExplorer(animeDir); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
			writeJSON(w, 200, map[string]any{"ok": true, "path": animeDir})
			return
		case "scan-local":
			added, err := s.Engine.ScanLocalSubscription(id)
			if err != nil {
				writeErr(w, 500, err.Error())
				return
			}
			writeJSON(w, 200, map[string]any{"ok": true, "added": added})
			return
		}
	}

	switch r.Method {
	case http.MethodGet:
		sub, err := s.Store.GetSubscription(id)
		if err != nil {
			writeErr(w, 404, "未找到该追番")
			return
		}
		writeJSON(w, 200, sub)
	case http.MethodPut:
		var sub db.Subscription
		if err := json.NewDecoder(r.Body).Decode(&sub); err != nil {
			writeErr(w, 400, "参数有误")
			return
		}
		sub.ID = id
		if err := s.Store.UpdateSubscription(sub); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, sub)
	case http.MethodDelete:
		if err := s.Store.DeleteSubscription(id); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		writeJSON(w, 200, map[string]bool{"ok": true})
	default:
		writeErr(w, 405, "method not allowed")
	}
}

func (s *Server) handleRSSPreview(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RSSURL string        `json:"rss_url"`
		Filter db.FilterRule `json:"filter"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.RSSURL) == "" {
		writeErr(w, 400, "请提供有效的订阅地址")
		return
	}
	cfg := s.Store.GetSettings()
	mc := mikan.NewClient(cfg)
	items, err := mc.FetchRSS(req.RSSURL)
	if err != nil {
		writeErr(w, 502, err.Error())
		return
	}
	for i := range items {
		ok, reason := mikan.MatchItem(items[i].Title, cfg, req.Filter)
		items[i].Matched = ok
		items[i].Reason = reason
	}
	writeJSON(w, 200, items)
}

func (s *Server) handleCheckNow(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	go s.Engine.CheckAllSubscriptions()
	writeJSON(w, 200, map[string]bool{"started": true})
}

func (s *Server) handleDownloads(w http.ResponseWriter, r *http.Request) {
	eps, err := s.Store.ListEpisodes(0, 100)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, s.Engine.EnrichDownloads(eps))
}

func (s *Server) handleDownloadBulk(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Action string `json:"action"` // pause_all | resume_all | clear_finished
	}
	if err := decodeJSON(w, r, 1<<20, &body); err != nil {
		writeErr(w, 400, "参数有误")
		return
	}
	switch body.Action {
	case "pause_all":
		_ = s.Engine.Aria.PauseAll()
	case "resume_all":
		_ = s.Engine.Aria.UnpauseAll()
	case "clear_finished":
		_ = s.Store.ClearFinishedEpisodes()
	default:
		writeErr(w, 400, "未知操作")
		return
	}
	s.Engine.Broadcast("downloads")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleDownloadAction(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		EpisodeID int64  `json:"episode_id"`
		GID       string `json:"gid"`
		Action    string `json:"action"` // pause | resume | delete | retry | rearchive
	}
	if err := decodeJSON(w, r, 1<<20, &body); err != nil {
		writeErr(w, 400, "参数有误")
		return
	}
	switch body.Action {
	case "pause":
		if body.GID != "" {
			_ = s.Engine.Aria.Pause(body.GID)
		}
	case "resume":
		if body.GID != "" {
			_ = s.Engine.Aria.Unpause(body.GID)
		}
	case "retry":
		if body.EpisodeID <= 0 {
			writeErr(w, 400, "缺少任务 ID")
			return
		}
		if err := s.Engine.RetryDownload(body.EpisodeID); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	case "rearchive":
		if body.EpisodeID <= 0 {
			writeErr(w, 400, "缺少任务 ID")
			return
		}
		if err := s.Engine.RetryArchive(body.EpisodeID); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	case "delete":
		if body.GID != "" {
			_ = s.Engine.Aria.Remove(body.GID)
		}
		if body.EpisodeID > 0 {
			_ = s.Store.DeleteEpisode(body.EpisodeID)
		}
	default:
		writeErr(w, 400, "未知操作")
		return
	}
	s.Engine.Broadcast("downloads")
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleManualDownload(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		SubID int64         `json:"sub_id"`
		Item  mikan.RSSItem `json:"item"`
		Force bool          `json:"force"`
	}
	if err := decodeJSON(w, r, 2<<20, &body); err != nil {
		writeErr(w, 400, "参数有误")
		return
	}
	sub, err := s.Store.GetSubscription(body.SubID)
	if err != nil {
		writeErr(w, 404, "未找到对应追番")
		return
	}
	ver := body.Item.Version
	if ver <= 0 {
		ver = renamer.ParseVersion(body.Item.Title)
	}
	if !body.Force && s.Store.EpisodeExists(sub.ID, body.Item.TorrentHash, body.Item.TorrentURL, "", ver, true) {
		writeErr(w, 409, "该种子已在下载队列或已归档")
		return
	}
	if err := s.Engine.EnqueueItem(*sub, body.Item); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleBatchDownload(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		SubID int64           `json:"sub_id"`
		Items []mikan.RSSItem `json:"items"`
	}
	if err := decodeJSON(w, r, 5<<20, &body); err != nil {
		writeErr(w, 400, "参数有误")
		return
	}
	sub, err := s.Store.GetSubscription(body.SubID)
	if err != nil {
		writeErr(w, 404, "未找到对应追番")
		return
	}
	added, skipped, failed := 0, 0, 0
	// Queue oldest-first if items come newest-first
	for i := len(body.Items) - 1; i >= 0; i-- {
		it := body.Items[i]
		ver := it.Version
		if ver <= 0 {
			ver = renamer.ParseVersion(it.Title)
		}
		if s.Store.EpisodeExists(sub.ID, it.TorrentHash, it.TorrentURL, "", ver, true) {
			skipped++
			continue
		}
		if err := s.Engine.EnqueueItem(*sub, it); err != nil {
			failed++
			continue
		}
		added++
	}
	writeJSON(w, 200, map[string]any{"ok": true, "added": added, "skipped": skipped, "failed": failed})
}

func (s *Server) handleDirectDownload(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		SubID         int64  `json:"sub_id"`
		Title         string `json:"title"`
		URI           string `json:"uri"`
		TorrentBase64 string `json:"torrent_base64"`
		TorrentPath   string `json:"torrent_path"`
	}
	if err := decodeJSON(w, r, 10<<20, &body); err != nil {
		writeErr(w, 400, "参数有误")
		return
	}
	var tBytes []byte
	if body.TorrentBase64 != "" {
		dec, err := base64.StdEncoding.DecodeString(body.TorrentBase64)
		if err != nil {
			writeErr(w, 400, "种子文件内容无效")
			return
		}
		tBytes = dec
	} else if strings.TrimSpace(body.TorrentPath) != "" {
		b, err := os.ReadFile(strings.TrimSpace(body.TorrentPath))
		if err != nil {
			writeErr(w, 400, "读取本地种子文件失败")
			return
		}
		tBytes = b
		if strings.TrimSpace(body.Title) == "" {
			body.Title = strings.TrimSuffix(filepath.Base(body.TorrentPath), filepath.Ext(body.TorrentPath))
		}
	}
	if len(tBytes) == 0 && strings.TrimSpace(body.URI) == "" {
		writeErr(w, 400, "请填写磁力链接或选择种子文件")
		return
	}
	if err := s.Engine.EnqueueDirect(body.SubID, body.Title, body.URI, tBytes); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListArchiveHistory(200)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) handleRevertHistory(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		ID int64 `json:"id"`
	}
	if err := decodeJSON(w, r, 1<<20, &body); err != nil || body.ID <= 0 {
		writeErr(w, 400, "缺少记录 ID")
		return
	}
	if err := s.Engine.RevertArchive(body.ID); err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]bool{"ok": true})
}
