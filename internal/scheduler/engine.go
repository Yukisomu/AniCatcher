package scheduler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"anicatcher/internal/aria2"
	"anicatcher/internal/bangumi"
	"anicatcher/internal/db"
	"anicatcher/internal/mikan"
	"anicatcher/internal/renamer"
	"anicatcher/internal/winutil"
)

type Engine struct {
	Store *db.Store
	Aria  *aria2.Manager

	OnSpeedUpdate func(dlSpeed int64, activeCount int)

	mu            sync.Mutex
	ctx           context.Context
	cancel        context.CancelFunc
	checking      bool
	lastRun       time.Time
	lastErr       string
	lastDiskWarn  time.Time
	healthTicks   int

	subChMu sync.Mutex
	subChs  map[chan string]struct{}
}

func NewEngine(store *db.Store, ariaMgr *aria2.Manager) *Engine {
	return &Engine{
		Store:  store,
		Aria:   ariaMgr,
		subChs: make(map[chan string]struct{}),
	}
}

func (e *Engine) Start() {
	e.mu.Lock()
	if e.cancel != nil {
		e.mu.Unlock()
		return
	}
	e.ctx, e.cancel = context.WithCancel(context.Background())
	e.mu.Unlock()

	go e.pollLoop()
	go e.downloadWatchLoop()
}

func (e *Engine) Stop() {
	e.mu.Lock()
	if e.cancel != nil {
		e.cancel()
		e.cancel = nil
	}
	e.mu.Unlock()
}

func (e *Engine) SubscribeEvents() (chan string, func()) {
	ch := make(chan string, 16)
	e.subChMu.Lock()
	e.subChs[ch] = struct{}{}
	e.subChMu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			e.subChMu.Lock()
			delete(e.subChs, ch)
			close(ch)
			e.subChMu.Unlock()
		})
	}
}

func (e *Engine) Broadcast(eventType string) {
	e.subChMu.Lock()
	defer e.subChMu.Unlock()
	for ch := range e.subChs {
		select {
		case ch <- eventType:
		default:
		}
	}
}

func (e *Engine) Status() map[string]any {
	e.mu.Lock()
	checking := e.checking
	lastRun := e.lastRun
	lastErr := e.lastErr
	e.mu.Unlock()

	stat, _ := e.Aria.GetGlobalStat()
	cfg := e.Store.GetSettings()
	freeGB, totalGB, diskErr := winutil.GetDiskFreeSpaceGB(cfg.DownloadDir)
	lowDisk := diskErr == nil && cfg.LowDiskWarnGB > 0 && freeGB < float64(cfg.LowDiskWarnGB)

	return map[string]any{
		"checking":       checking,
		"last_run":       lastRun.Format(time.RFC3339),
		"last_err":       lastErr,
		"aria2_running":  e.Aria.IsRunning(),
		"download_speed": stat.DownloadSpeed,
		"upload_speed":   stat.UploadSpeed,
		"num_active":     stat.NumActive,
		"num_waiting":    stat.NumWaiting,
		"disk_free_gb":   freeGB,
		"disk_total_gb":  totalGB,
		"disk_low":       lowDisk,
	}
}

func (e *Engine) shouldAutoDownload(sub db.Subscription, cfg db.Settings) bool {
	switch sub.AutoDownload {
	case "on":
		return true
	case "off":
		return false
	default:
		return cfg.AutoDownload
	}
}

func (e *Engine) isDiskLow(cfg db.Settings) (bool, float64) {
	if cfg.LowDiskWarnGB <= 0 {
		return false, 0
	}
	freeGB, _, err := winutil.GetDiskFreeSpaceGB(cfg.DownloadDir)
	if err != nil {
		return false, 0
	}
	return freeGB < float64(cfg.LowDiskWarnGB), freeGB
}

func parseEpInt(ep string) (int, bool) {
	ep = strings.TrimSpace(ep)
	if ep == "" {
		return 0, false
	}
	// Strip decimal or suffix
	if idx := strings.IndexAny(ep, ".vV"); idx > 0 {
		ep = ep[:idx]
	}
	n, err := strconv.Atoi(ep)
	if err != nil {
		return 0, false
	}
	return n, true
}

func (e *Engine) pollLoop() {
	select {
	case <-e.ctx.Done():
		return
	case <-time.After(5 * time.Second):
	}
	e.CheckAllSubscriptions()

	for {
		cfg := e.Store.GetSettings()
		interval := time.Duration(cfg.PollIntervalMin) * time.Minute
		if interval < 5*time.Minute {
			interval = 15 * time.Minute
		}
		select {
		case <-e.ctx.Done():
			return
		case <-time.After(interval):
			e.CheckAllSubscriptions()
		}
	}
}

// CheckAllSubscriptions polls all subscriptions with status == "watching".
func (e *Engine) CheckAllSubscriptions() int {
	e.mu.Lock()
	if e.checking {
		e.mu.Unlock()
		return 0
	}
	e.checking = true
	e.lastErr = ""
	e.mu.Unlock()

	defer func() {
		e.mu.Lock()
		e.checking = false
		e.lastRun = time.Now()
		e.mu.Unlock()
		e.Broadcast("refresh")
	}()

	subs, err := e.Store.ListSubscriptions("watching")
	if err != nil {
		log.Printf("[scheduler] list subs err: %v", err)
		return 0
	}
	totalAdded := 0
	for _, sub := range subs {
		added, err := e.CheckOneSubscription(sub)
		if err != nil {
			log.Printf("[scheduler] check sub %s err: %v", sub.Title, err)
			e.mu.Lock()
			e.lastErr = err.Error()
			e.mu.Unlock()
			continue
		}
		totalAdded += added
	}
	return totalAdded
}

func (e *Engine) CheckOneSubscription(sub db.Subscription) (int, error) {
	cfg := e.Store.GetSettings()
	if !e.shouldAutoDownload(sub, cfg) {
		e.Store.TouchSubscriptionChecked(sub.ID)
		return 0, nil
	}
	if low, freeGB := e.isDiskLow(cfg); low {
		e.mu.Lock()
		shouldNotify := time.Since(e.lastDiskWarn) > 30*time.Minute
		if shouldNotify {
			e.lastDiskWarn = time.Now()
		}
		e.mu.Unlock()
		if shouldNotify {
			winutil.SendToastNotification(
				"磁盘空间不足，已暂停自动下载",
				fmt.Sprintf("下载目录仅剩 %.1f GB（阈值 %d GB），请清理空间后继续。", freeGB, cfg.LowDiskWarnGB),
			)
		}
		return 0, fmt.Errorf("下载目录剩余空间不足（%.1f GB < %d GB）", freeGB, cfg.LowDiskWarnGB)
	}

	mc := mikan.NewClient(cfg)
	items, err := mc.FetchRSS(sub.RSSURL)
	if err != nil {
		return 0, err
	}
	e.Store.TouchSubscriptionChecked(sub.ID)

	added := 0
	// Iterate oldest-first so episodes queue in natural order
	for i := len(items) - 1; i >= 0; i-- {
		it := items[i]
		ok, _ := mikan.MatchItem(it.Title, cfg, sub.Filter)
		if !ok {
			continue
		}
		if sub.StartEpisode > 0 {
			if epNum, okNum := parseEpInt(it.EpisodeNum); okNum && epNum < sub.StartEpisode {
				continue
			}
		}
		ver := it.Version
		if ver <= 0 {
			ver = renamer.ParseVersion(it.Title)
		}
		if e.Store.EpisodeExists(sub.ID, it.TorrentHash, it.TorrentURL, it.EpisodeNum, ver, cfg.AutoReplaceV2) {
			continue
		}
		if err := e.EnqueueItem(sub, it); err != nil {
			log.Printf("[scheduler] enqueue %s failed: %v", it.Title, err)
			continue
		}
		added++
	}
	return added, nil
}

func (e *Engine) submitTorrentToAria(cfg db.Settings, torrentURL string, saveDir string) (string, error) {
	if !e.Aria.IsRunning() {
		if !e.Aria.HealthCheckAndRecover() {
			return "", fmt.Errorf("下载引擎未运行，请尝试在设置页重启引擎")
		}
	}
	lowURL := strings.ToLower(strings.TrimSpace(torrentURL))
	if strings.HasPrefix(lowURL, "magnet:") {
		return e.Aria.AddURI(torrentURL, saveDir)
	}
	if torrentURL == "" {
		return "", fmt.Errorf("缺少有效的种子或磁力链接")
	}
	mc := mikan.NewClient(cfg)
	var tBytes []byte
	var dlErr error
	for attempt := 0; attempt < 3; attempt++ {
		tBytes, dlErr = mc.DownloadTorrent(torrentURL)
		if dlErr == nil && len(tBytes) > 0 {
			return e.Aria.AddTorrentBytes(tBytes, saveDir)
		}
		time.Sleep(time.Duration(attempt+1) * 700 * time.Millisecond)
	}
	// Only fallback to direct aria2 URI if user explicitly uses direct mode
	if strings.EqualFold(cfg.ProxyMode, "none") {
		return e.Aria.AddURI(torrentURL, saveDir)
	}
	return "", fmt.Errorf("通过代理拉取种子失败: %w", dlErr)
}

// EnqueueItem downloads the torrent via proxy (or passes magnet) into aria2 and records it in SQLite.
func (e *Engine) EnqueueItem(sub db.Subscription, it mikan.RSSItem) error {
	cfg := e.Store.GetSettings()
	tempDir := filepath.Join(cfg.DownloadDir, "_downloading", fmt.Sprintf("sub_%d", sub.ID))
	_ = os.MkdirAll(tempDir, 0o755)

	gid, err := e.submitTorrentToAria(cfg, it.TorrentURL, tempDir)
	if err != nil {
		return fmt.Errorf("提交下载失败: %w", err)
	}

	ver := it.Version
	if ver <= 0 {
		ver = renamer.ParseVersion(it.Title)
	}
	_, err = e.Store.CreateEpisode(db.Episode{
		SubID:       sub.ID,
		Title:       it.Title,
		EpisodeNum:  it.EpisodeNum,
		Fansub:      it.Fansub,
		TorrentHash: it.TorrentHash,
		TorrentURL:  it.TorrentURL,
		GID:         gid,
		Status:      "downloading",
		SizeBytes:   it.SizeBytes,
		Version:     ver,
	})
	e.Broadcast("downloads")
	return err
}

// EnqueueDirect submits a user-provided magnet URI or raw .torrent bytes directly.
// If subID > 0, completed video(s) will auto-rename & archive under that subscription;
// if subID == 0, files download directly into cfg.DownloadDir/Direct.
func (e *Engine) EnqueueDirect(subID int64, title, magnetOrURL string, torrentBytes []byte) error {
	cfg := e.Store.GetSettings()
	var saveDir string
	if subID > 0 {
		saveDir = filepath.Join(cfg.DownloadDir, "_downloading", fmt.Sprintf("sub_%d", subID))
	} else {
		saveDir = filepath.Join(cfg.DownloadDir, "Direct")
	}
	_ = os.MkdirAll(saveDir, 0o755)

	var gid string
	var err error
	if len(torrentBytes) > 0 {
		if !e.Aria.IsRunning() {
			e.Aria.HealthCheckAndRecover()
		}
		gid, err = e.Aria.AddTorrentBytes(torrentBytes, saveDir)
	} else {
		gid, err = e.submitTorrentToAria(cfg, strings.TrimSpace(magnetOrURL), saveDir)
	}
	if err != nil {
		return fmt.Errorf("提交下载失败: %w", err)
	}

	if strings.TrimSpace(title) == "" {
		if len(torrentBytes) > 0 {
			title = "本地种子任务"
		} else {
			title = magnetOrURL
			if len(title) > 80 {
				title = title[:80] + "..."
			}
		}
	}
	parsed := renamer.ParseTitle(title)
	_, err = e.Store.CreateEpisode(db.Episode{
		SubID:      subID,
		Title:      title,
		EpisodeNum: parsed.Episode,
		Fansub:     parsed.Fansub,
		TorrentURL: strings.TrimSpace(magnetOrURL),
		GID:        gid,
		Status:     "downloading",
		Version:    renamer.ParseVersion(title),
	})
	e.Broadcast("downloads")
	return err
}

// RetryDownload re-submits a failed download task.
func (e *Engine) RetryDownload(episodeID int64) error {
	ep, err := e.Store.GetEpisode(episodeID)
	if err != nil {
		return fmt.Errorf("未找到该下载任务")
	}
	if ep.TorrentURL == "" {
		return fmt.Errorf("该任务缺少种子或磁力链接，无法重试")
	}
	cfg := e.Store.GetSettings()
	var tempDir string
	if ep.SubID > 0 {
		tempDir = filepath.Join(cfg.DownloadDir, "_downloading", fmt.Sprintf("sub_%d", ep.SubID))
	} else {
		tempDir = filepath.Join(cfg.DownloadDir, "Direct")
	}
	_ = os.MkdirAll(tempDir, 0o755)

	if ep.GID != "" {
		_ = e.Aria.Remove(ep.GID)
	}
	gid, err := e.submitTorrentToAria(cfg, ep.TorrentURL, tempDir)
	if err != nil {
		return err
	}
	if err := e.Store.UpdateEpisodeDownload(ep.ID, gid, "downloading", 0, 0, ep.SizeBytes, "", ""); err != nil {
		return err
	}
	e.Broadcast("downloads")
	return nil
}

// RetryArchive attempts to archive an episode whose previous archive step failed.
func (e *Engine) RetryArchive(episodeID int64) error {
	ep, err := e.Store.GetEpisode(episodeID)
	if err != nil {
		return fmt.Errorf("未找到该任务")
	}
	var files []string
	if ep.GID != "" {
		if st, stErr := e.Aria.TellStatus(ep.GID); stErr == nil && len(st.Files) > 0 {
			files = st.Files
		}
	}
	if len(files) == 0 && ep.SrcPath != "" {
		files = []string{ep.SrcPath}
	}
	if len(files) == 0 && ep.SubID > 0 {
		cfg := e.Store.GetSettings()
		subDir := filepath.Join(cfg.DownloadDir, "_downloading", fmt.Sprintf("sub_%d", ep.SubID))
		_ = filepath.WalkDir(subDir, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				files = append(files, p)
			}
			return nil
		})
	}
	if len(files) == 0 {
		return fmt.Errorf("未找到可重新归档的本地文件")
	}
	e.handleCompletedEpisode(*ep, &aria2.TaskStatus{
		GID:         ep.GID,
		TotalLength: ep.SizeBytes,
		Files:       files,
	})
	return nil
}

// ScanLocalSubscription scans existing videos in an anime's archive folder and registers missing ones in DB.
func (e *Engine) ScanLocalSubscription(subID int64) (int, error) {
	sub, err := e.Store.GetSubscription(subID)
	if err != nil {
		return 0, fmt.Errorf("未找到对应追番")
	}
	cfg := e.Store.GetSettings()
	displayTitle := sub.TitleCN
	if displayTitle == "" {
		displayTitle = sub.Title
	}
	files, err := renamer.ScanLocalEpisodes(cfg.DownloadDir, displayTitle, sub.Season)
	if err != nil {
		return 0, err
	}
	added := 0
	for _, f := range files {
		if e.Store.EpisodeExists(sub.ID, "", "", f.EpisodeNum, 1, false) {
			continue
		}
		_, cErr := e.Store.CreateEpisode(db.Episode{
			SubID:      sub.ID,
			Title:      f.FileName,
			EpisodeNum: f.EpisodeNum,
			Fansub:     sub.SubgroupName,
			Status:     "archived",
			Progress:   100,
			SizeBytes:  f.SizeBytes,
			DestPath:   f.FilePath,
			Version:    1,
			Hidden:     true, // Don't clutter Downloads view with scanned historical episodes
		})
		if cErr == nil {
			added++
		}
	}
	if added > 0 {
		e.Broadcast("refresh")
	}
	return added, nil
}

func (e *Engine) downloadWatchLoop() {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-e.ctx.Done():
			return
		case <-ticker.C:
			e.healthTicks++
			if e.healthTicks%15 == 0 {
				if !e.Aria.HealthCheckAndRecover() {
					log.Printf("[scheduler] aria2 health check failed")
				}
			}
			e.syncDownloads()
			if e.OnSpeedUpdate != nil {
				if stat, err := e.Aria.GetGlobalStat(); err == nil {
					e.OnSpeedUpdate(stat.DownloadSpeed, stat.NumActive)
				}
			}
		}
	}
}

// EnrichDownloads attaches live completed bytes, peer count, and seeder count from aria2.
func (e *Engine) EnrichDownloads(list []db.Episode) []db.Episode {
	liveMap := e.Aria.TellActiveMap()
	for i := range list {
		if list[i].GID == "" {
			continue
		}
		if list[i].Status != "downloading" && list[i].Status != "paused" && list[i].Status != "pending" {
			continue
		}
		st, ok := liveMap[list[i].GID]
		if !ok {
			if fetched, err := e.Aria.TellStatus(list[i].GID); err == nil {
				st = fetched
				ok = true
			}
		}
		if ok && st != nil {
			list[i].CompletedBytes = st.CompletedLength
			if st.TotalLength > 0 {
				list[i].SizeBytes = st.TotalLength
			}
			list[i].Speed = st.DownloadSpeed
			list[i].Progress = st.Progress
			list[i].Connections = st.Connections
			list[i].Seeders = st.NumSeeders
		}
	}
	return list
}

func (e *Engine) syncDownloads() {
	active, err := e.Store.ListActiveDownloads()
	if err != nil || len(active) == 0 {
		return
	}
	liveMap := e.Aria.TellActiveMap()
	changed := false
	for _, ep := range active {
		if ep.GID == "" {
			continue
		}
		st, ok := liveMap[ep.GID]
		if !ok {
			fetched, fetchErr := e.Aria.TellStatus(ep.GID)
			if fetchErr != nil {
				continue
			}
			st = fetched
		}
		// Handle magnet/torrent metadata followedBy transition
		if len(st.FollowedBy) > 0 && st.FollowedBy[0] != "" {
			newGID := st.FollowedBy[0]
			_ = e.Store.UpdateEpisodeDownload(ep.ID, newGID, "downloading", 0, 0, st.TotalLength, "", "")
			changed = true
			continue
		}

		switch st.Status {
		case "active", "waiting":
			nextStatus := "downloading"
			if st.Status == "waiting" {
				nextStatus = "pending"
			}
			progChanged := int(st.Progress*10) != int(ep.Progress*10)
			if ep.Status != nextStatus || progChanged || ep.Speed != st.DownloadSpeed || (st.TotalLength > 0 && ep.SizeBytes != st.TotalLength) {
				_ = e.Store.UpdateEpisodeDownload(ep.ID, ep.GID, nextStatus, st.Progress, st.DownloadSpeed, st.TotalLength, "", "")
				changed = true
			}
		case "paused":
			if ep.Status != "paused" || ep.Speed != 0 {
				_ = e.Store.UpdateEpisodeDownload(ep.ID, ep.GID, "paused", st.Progress, 0, st.TotalLength, "", "")
				changed = true
			}
		case "error":
			if ep.Status != "failed" || ep.ErrorMsg != st.ErrorMessage {
				_ = e.Store.UpdateEpisodeDownload(ep.ID, ep.GID, "failed", st.Progress, 0, st.TotalLength, "", st.ErrorMessage)
				changed = true
			}
		case "complete":
			e.handleCompletedEpisode(ep, st)
			changed = true
		}
	}
	if changed {
		e.Broadcast("downloads")
	}
}

func (e *Engine) handleCompletedEpisode(ep db.Episode, st *aria2.TaskStatus) {
	cfg := e.Store.GetSettings()

	// Direct unlinked download (sub_id == 0): keep file in Direct folder and mark archived
	if ep.SubID <= 0 {
		dest := ""
		for _, f := range st.Files {
			if renamer.IsVideoFile(f) {
				dest = f
				break
			}
		}
		if dest == "" && len(st.Files) > 0 {
			dest = st.Files[0]
		}
		_ = e.Store.MarkEpisodeArchived(ep.ID, dest)
		if cfg.SeedMinutes == 0 && ep.GID != "" {
			_ = e.Aria.Remove(ep.GID)
		}
		if cfg.NotifyOnComplete && dest != "" {
			winutil.SendToastNotification("直投任务下载完成", filepath.Base(dest))
		}
		e.Broadcast("archived")
		return
	}

	sub, err := e.Store.GetSubscription(ep.SubID)
	if err != nil {
		_ = e.Store.UpdateEpisodeDownload(ep.ID, ep.GID, "archive_failed", 100, 0, st.TotalLength, "", "未找到对应追番订阅")
		return
	}

	displayTitle := sub.TitleCN
	if displayTitle == "" {
		displayTitle = sub.Title
	}

	// Avoid breaking active seeding: when seed_minutes > 0 and mode is "move", safely use hardlink (cross-drive fallback copy).
	effectiveTransfer := cfg.TransferMode
	if cfg.SeedMinutes > 0 && effectiveTransfer == "move" {
		effectiveTransfer = "hardlink"
	}

	archivedItems, err := renamer.ArchiveAllEpisodeFiles(
		st.Files,
		cfg.DownloadDir,
		displayTitle,
		sub.Season,
		sub.EpisodeOffset,
		sub.SubgroupName,
		cfg.NamingMode,
		effectiveTransfer,
	)
	if err != nil || len(archivedItems) == 0 {
		errText := "归档失败"
		if err != nil {
			errText = err.Error()
		}
		srcHint := ""
		if len(st.Files) > 0 {
			srcHint = st.Files[0]
		}
		log.Printf("[archive] failed for %s: %v", ep.Title, errText)
		_ = e.Store.UpdateEpisodeDownload(ep.ID, ep.GID, "archive_failed", 100, 0, st.TotalLength, srcHint, errText)
		return
	}

	firstDest := archivedItems[0].DestVideo
	_ = e.Store.MarkEpisodeArchived(ep.ID, firstDest)

	for idx, item := range archivedItems {
		epLabel := item.EpisodeNum
		if epLabel == "" {
			epLabel = ep.EpisodeNum
		}
		_, _ = e.Store.AddArchiveRecord(db.ArchiveRecord{
			EpisodeID:    ep.ID,
			SubID:        sub.ID,
			AnimeTitle:   displayTitle,
			EpisodeNum:   epLabel,
			OriginalPath: item.SrcVideo,
			ArchivedPath: item.DestVideo,
			Mode:         effectiveTransfer,
		})
		// For multi-episode batch packs, register extra episodes in DB so episode badges & counts stay accurate
		if idx > 0 && epLabel != "" && !e.Store.EpisodeExists(sub.ID, "", "", epLabel, ep.Version, false) {
			_, _ = e.Store.CreateEpisode(db.Episode{
				SubID:      sub.ID,
				Title:      filepath.Base(item.SrcVideo),
				EpisodeNum: epLabel,
				Fansub:     ep.Fansub,
				Status:     "archived",
				Progress:   100,
				SrcPath:    item.SrcVideo,
				DestPath:   item.DestVideo,
				Version:    ep.Version,
				Hidden:     true,
			})
		}
	}

	// Clean up aria2 result record and empty temp folders when done moving
	if cfg.SeedMinutes == 0 && ep.GID != "" {
		_ = e.Aria.Remove(ep.GID)
	}
	if effectiveTransfer == "move" {
		stopRoot := filepath.Join(cfg.DownloadDir, "_downloading")
		for _, item := range archivedItems {
			renamer.CleanupEmptyDirs(filepath.Dir(item.SrcVideo), stopRoot)
		}
	}

	// Optional Emby/Jellyfin tvshow.nfo & poster.jpg generation
	if cfg.WriteNFO {
		go e.writeMetadataAsync(*sub, displayTitle, cfg)
	}

	// Optional Webhook notification
	if strings.TrimSpace(cfg.WebhookURL) != "" {
		go e.TriggerWebhook(cfg.WebhookURL, map[string]any{
			"event":        "episode_archived",
			"anime_title":  displayTitle,
			"season":       sub.Season,
			"episode_num":  ep.EpisodeNum,
			"file_count":   len(archivedItems),
			"archived_path": firstDest,
			"timestamp":    time.Now().Format(time.RFC3339),
		})
	}

	// Auto-complete subscription using distinct episode count
	if sub.TotalEpisodes > 0 {
		distinctDone := e.Store.CountDistinctCompletedEpisodes(sub.ID)
		if distinctDone >= sub.TotalEpisodes {
			_ = e.Store.UpdateSubscriptionStatus(sub.ID, "completed")
		}
	}

	if cfg.NotifyOnComplete {
		var heading, body string
		if len(archivedItems) > 1 {
			heading = fmt.Sprintf("《%s》合集下载完成", displayTitle)
			body = fmt.Sprintf("已自动归档 %d 个剧集文件", len(archivedItems))
		} else {
			epLabel := ep.EpisodeNum
			if epLabel != "" {
				epLabel = "第 " + epLabel + " 集"
			} else {
				epLabel = "新剧集"
			}
			heading = fmt.Sprintf("《%s》%s 下载完成", displayTitle, epLabel)
			body = fmt.Sprintf("已归档：%s", filepath.Base(firstDest))
		}
		winutil.SendToastNotification(heading, body)
	}
	e.Broadcast("archived")
}

func (e *Engine) writeMetadataAsync(sub db.Subscription, displayTitle string, cfg db.Settings) {
	animeDir := renamer.BuildAnimeDir(cfg.DownloadDir, displayTitle)
	summary := ""
	score := 0.0
	if sub.BgmID > 0 {
		if info, err := bangumi.FetchSubject(sub.BgmID, cfg); err == nil && info != nil {
			summary = info.Summary
			score = info.Score
		}
	}
	fetchCover := func(rawURL string) ([]byte, error) {
		client := winutil.NewHTTPClient(cfg.ProxyMode, cfg.CustomProxy, 15*time.Second)
		req, err := http.NewRequest("GET", rawURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")
		resp, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, fmt.Errorf("status %d", resp.StatusCode)
		}
		return io.ReadAll(io.LimitReader(resp.Body, 5*1024*1024))
	}
	renamer.WriteShowMetadata(animeDir, displayTitle, sub.Title, summary, sub.CoverURL, sub.BgmID, score, fetchCover)
}

func (e *Engine) TriggerWebhook(webhookURL string, payload map[string]any) error {
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("POST", strings.TrimSpace(webhookURL), bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "AniCatcher/1.1")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("Webhook 返回 HTTP %d", resp.StatusCode)
	}
	return nil
}

// RevertArchive restores an archived file back to its original path.
func (e *Engine) RevertArchive(recordID int64) error {
	rec, err := e.Store.GetArchiveRecord(recordID)
	if err != nil {
		return err
	}
	if rec.Reverted {
		return fmt.Errorf("该记录已撤销过")
	}
	if _, err := os.Stat(rec.ArchivedPath); err != nil {
		return fmt.Errorf("目标文件不存在，无法撤销")
	}
	if err := renamer.TransferFile(rec.ArchivedPath, rec.OriginalPath, "move"); err != nil {
		return err
	}
	return e.Store.MarkArchiveReverted(recordID)
}
