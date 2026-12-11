package aria2

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"anicatcher/internal/winutil"
)

const defaultTrackers = "udp://tracker.opentrackr.org:1337/announce,udp://open.stealth.si:80/announce,udp://tracker.torrent.eu.org:451/announce,udp://open.tracker.cl:1337/announce,udp://open.demonii.com:1337/announce,udp://exodus.desync.com:6969/announce,udp://tracker.qu.ax:6969/announce,udp://tracker-udp.gbitt.info:80/announce,udp://tracker.theoks.net:6969/announce,udp://tracker.corpscorp.online:80/announce,udp://tracker.bittor.pw:1337/announce,udp://tracker.startwork.cv:1337/announce,http://tracker.dler.org:6969/announce,udp://tracker2.dler.org:80/announce,http://tracker.dler.com:6969/announce,udp://retracker01-msk-virt.corbina.net:80/announce,udp://explodie.org:6969/announce,udp://tracker.tryhackx.org:6969/announce,udp://tracker.t-rb.org:6969/announce,udp://tracker.ixuexi.click:6969/announce,http://1337.abcvg.info:80/announce,http://bt1.archive.org:6969/announce,http://bt2.archive.org:6969/announce,http://nyaa.tracker.wf:7777/announce,http://torrentsmd.com:8080/announce,http://tracker.23794.top:6969/announce,http://tracker.dhitechnical.com:6969/announce,http://tracker.internetwarriors.net:1337/announce,http://tracker.mywaifu.best:6969/announce,http://tracker.renfei.net:8080/announce,https://004430.xyz:443/announce,https://1.tracker.eu.org:443/announce,https://1337.abcvg.info:443/announce,https://t.213891.xyz:443/announce,https://tr.abiir.top:443/announce,https://tr.burnabyhighstar.com:443/announce,https://tracker.7471.top:443/announce,https://tracker.augrains.com:443/announce,https://tracker.foreverpirates.co:443/announce,https://tracker.kuroy.me:443/announce,https://tracker.nekomi.cn:443/announce,https://tracker.qingwapt.org:443/announce,https://tracker.vectahosting.eu:443/announce,https://tracker.yume-hatsuyuki.moe:443/announce,https://tracker1.520.jp:443/announce,udp://announce.augrains.com:6969/announce,udp://bittorrent-tracker.e-n-c-r-y-p-t.net:1337/announce,udp://evan.im:6969/announce,udp://open.ftorrent.com:443/announce,udp://open.tracker.ink:6969/announce,udp://opentor.org:2710/announce,udp://p4p.arenabg.com:1337/announce,udp://seedpeer.net:6969/announce,udp://tracker.alt.cx:6969/announce,udp://tracker.bunk.im:6969/announce,udp://tracker.cn.nyaa.net:6969/announce,udp://tracker.cyberia.is:6969/announce,udp://tracker.dler.com:6969/announce,udp://tracker.ducks.party:1984/announce,udp://tracker.evergarden.uk:1914/announce,udp://tracker.ilibr.org:6969/announce,udp://tracker.nyaa.net:6969/announce,udp://tracker.nyaa.vc:6969/announce,udp://tracker.okade.pro:1337/announce,udp://tracker.opentrackr.com:6969/announce,udp://tracker.peerfect.org:6969/announce,udp://tracker.skyts.net:6969/announce,udp://tracker.torrents.observer:80/announce,udp://tracker.transfur.org:6969/announce,udp://tracker.wildkat.net:6969/announce,udp://tracker.willy.pro:6969/announce,wss://tracker.openwebtorrent.com:443/announce,http://open.tracker.cl:1337/announce,http://static.nyap2p.com:8080/announce,http://tr.nyacat.pw:80/announce,http://tracker.edkj.club:6969/announce,http://tracker.opentrackr.org:1337/announce,http://tracker.qu.ax:6969/announce,http://tracker1.itzmx.com:8080/announce,http://tracker2.dler.org:80/announce,http://tracker3.itzmx.com:6961/announce,https://ht.therarbg.to:443/announce,https://open.ftorrent.com:443/announce,https://t1.hloli.org:443/announce,https://tr.nyacat.pw:443/announce,https://tracker.aburaya.live:443/announce,https://tracker.jdx3.org:443/announce,https://tracker.pmman.tech:443/announce"

type Manager struct {
	mu          sync.Mutex
	binPath     string
	dataDir     string
	downloadDir string
	port        int
	secret      string
	cmd         *exec.Cmd
	job         *winutil.JobObject
	httpClient  *http.Client
	running     bool
	lastCfg     EngineConfig
	hasCfg      bool
}

type TaskStatus struct {
	GID             string  `json:"gid"`
	Status          string  `json:"status"` // active | waiting | paused | error | complete | removed
	TotalLength     int64   `json:"total_length"`
	CompletedLength int64   `json:"completed_length"`
	DownloadSpeed   int64   `json:"download_speed"`
	UploadSpeed     int64   `json:"upload_speed"`
	Connections     int     `json:"connections"`
	NumSeeders      int     `json:"num_seeders"`
	Progress        float64 `json:"progress"`
	ErrorMessage    string  `json:"error_message"`
	Dir             string  `json:"dir"`
	Files           []string `json:"files"`
	FollowedBy      []string `json:"followed_by"`
}

type GlobalStat struct {
	DownloadSpeed int64 `json:"download_speed"`
	UploadSpeed   int64 `json:"upload_speed"`
	NumActive     int   `json:"num_active"`
	NumWaiting    int   `json:"num_waiting"`
	NumStopped    int   `json:"num_stopped"`
}

func NewManager(binPath, dataDir, downloadDir string) *Manager {
	return &Manager{
		binPath:     binPath,
		dataDir:     dataDir,
		downloadDir: downloadDir,
		httpClient:  &http.Client{Timeout: 8 * time.Second},
	}
}

func pickFreePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func randomSecret() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

type EngineConfig struct {
	DownloadDir      string
	MaxConcurrent    int
	SeedMinutes      int
	SeedRatio        float64
	SpeedLimitKB     int
	UploadLimitKB    int
	BTListenPort     int
	BTMaxConnections int
	BTMaxPeers       int
	BTTransport      string
	BTEncryption     string
	BTPortMapping    bool
	BTPeerIDPrefix   string
	BTUserAgent      string
	FileAllocation   string
	CustomTrackers   string
}

func (m *Manager) StartWithConfig(cfg EngineConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastCfg = cfg
	m.hasCfg = true
	if m.running {
		return nil
	}
	if cfg.DownloadDir != "" {
		m.downloadDir = cfg.DownloadDir
	}
	if _, err := os.Stat(m.binPath); err != nil {
		return fmt.Errorf("未找到下载引擎 (%s)", m.binPath)
	}
	port, err := pickFreePort()
	if err != nil {
		return err
	}
	m.port = port
	m.secret = randomSecret()

	tempDir := filepath.Join(m.downloadDir, "_downloading")
	stateDir := filepath.Join(m.dataDir, "engine_state")
	_ = os.MkdirAll(tempDir, 0o755)
	_ = os.MkdirAll(m.dataDir, 0o755)
	_ = os.MkdirAll(stateDir, 0o755)

	sessionFile := filepath.Join(m.dataDir, "aria2.session")
	if _, err := os.Stat(sessionFile); os.IsNotExist(err) {
		_ = os.WriteFile(sessionFile, []byte{}, 0o644)
	}
	logFile := filepath.Join(m.dataDir, "aria2-next.log")

	trackers := mergeTrackers(defaultTrackers, cfg.CustomTrackers)
	if cfg.MaxConcurrent < 1 {
		cfg.MaxConcurrent = 3
	}
	if cfg.BTListenPort <= 0 {
		cfg.BTListenPort = 29125
	}
	if cfg.BTMaxConnections <= 0 {
		cfg.BTMaxConnections = 500
	}
	if cfg.BTMaxPeers <= 0 {
		cfg.BTMaxPeers = 128
	}
	if cfg.BTTransport == "" {
		cfg.BTTransport = "both"
	}
	if cfg.BTEncryption == "" {
		cfg.BTEncryption = "preferred"
	}
	if cfg.BTPeerIDPrefix == "" {
		cfg.BTPeerIDPrefix = "-qB5230-"
	}
	if cfg.BTUserAgent == "" {
		cfg.BTUserAgent = "qBittorrent/5.2.3"
	}
	if cfg.FileAllocation == "" {
		cfg.FileAllocation = "trunc"
	}

	speedLimitStr := "0"
	if cfg.SpeedLimitKB > 0 {
		speedLimitStr = fmt.Sprintf("%dK", cfg.SpeedLimitKB)
	}
	uploadLimitStr := "0"
	if cfg.UploadLimitKB > 0 {
		uploadLimitStr = fmt.Sprintf("%dK", cfg.UploadLimitKB)
	}

	blocklistPath := filepath.Join(filepath.Dir(m.binPath), "bt-peer-blocklist.txt")
	blocklistLines := ""
	if _, err := os.Stat(blocklistPath); err == nil {
		blocklistLines = fmt.Sprintf("bt-blocklist-scope=peers\nbt-peer-blocklist=%s\n", blocklistPath)
	}

	confContent := fmt.Sprintf(`# Generated by AniCatcher before every aria2-next launch
all-proxy=
http-proxy=
https-proxy=
no-proxy=
bt-anonymous-mode=false
bt-enable-lpd=true
bt-encryption=%s
bt-external-port=0
bt-first-last-piece-first=false
bt-max-connections=%d
bt-max-peers=%d
bt-max-uploads=20
bt-max-uploads-per-torrent=4
%sbt-peer-id-prefix=%s
bt-port-mapping=%t
bt-rate-limit-overhead=true
bt-tracker=%s
bt-transport=%s
bt-user-agent=%s
check-certificate=true
connect-timeout=10
continue=true
detach-share-only=true
dir=%s
enable-dht=true
enable-peer-exchange=true
enable-rpc=true
file-allocation=%s
follow-torrent=true
http-accept-gzip=true
input-file=%s
listen-port=%d
log=%s
log-level=info
log-max-files=2
log-max-size=5242880
max-concurrent-downloads=%d
max-connection-per-server=32
max-overall-download-limit=%s
max-overall-upload-limit=%s
max-tries=0
quiet=true
retry-wait=5
rpc-allow-origin-all=true
rpc-listen-all=false
rpc-listen-port=%d
rpc-max-request-size=16M
rpc-secret=%s
save-session=%s
save-session-interval=30
seed-ratio=%.2f
seed-time=%d
split=32
state-dir=%s
state-save-interval=10
stop-with-process=%d
timeout=10
user-agent=Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36
`,
		cfg.BTEncryption,
		cfg.BTMaxConnections,
		cfg.BTMaxPeers,
		blocklistLines,
		cfg.BTPeerIDPrefix,
		cfg.BTPortMapping,
		trackers,
		cfg.BTTransport,
		cfg.BTUserAgent,
		tempDir,
		cfg.FileAllocation,
		sessionFile,
		cfg.BTListenPort,
		logFile,
		cfg.MaxConcurrent,
		speedLimitStr,
		uploadLimitStr,
		m.port,
		m.secret,
		sessionFile,
		cfg.SeedRatio,
		cfg.SeedMinutes,
		stateDir,
		os.Getpid(),
	)

	confPath := filepath.Join(m.dataDir, "aria2.conf")
	if err := os.WriteFile(confPath, []byte(confContent), 0o644); err != nil {
		return fmt.Errorf("write aria2.conf: %w", err)
	}

	job, err := winutil.NewKillOnCloseJob()
	if err != nil {
		return err
	}
	cmd := exec.Command(m.binPath, "--conf-path="+confPath)
	winutil.HideWindow(cmd)
	if err := cmd.Start(); err != nil {
		job.Close()
		return fmt.Errorf("start aria2c: %w", err)
	}
	_ = job.AssignCmd(cmd)
	m.cmd = cmd
	m.job = job
	m.running = true

	// Wait until RPC responds (up to 4s)
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := m.callUnlocked("aria2.getVersion"); err == nil {
			return nil
		}
		time.Sleep(150 * time.Millisecond)
	}
	m.running = false
	if m.job != nil {
		m.job.Close()
		m.job = nil
	}
	return fmt.Errorf("aria2c 启动超时，未能连接本地 RPC 端口 %d", m.port)
}

func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.running {
		return
	}
	_, _ = m.callUnlocked("aria2.saveSession")
	_, _ = m.callUnlocked("aria2.shutdown")
	time.Sleep(250 * time.Millisecond)
	if m.job != nil {
		m.job.Close()
		m.job = nil
	}
	if m.cmd != nil && m.cmd.Process != nil {
		_ = m.cmd.Process.Kill()
		_, _ = m.cmd.Process.Wait()
		m.cmd = nil
	}
	m.running = false
}

func (m *Manager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

// HealthCheckAndRecover checks if the aria2 RPC is alive and auto-restarts if it crashed.
func (m *Manager) HealthCheckAndRecover() bool {
	if _, err := m.call("aria2.getVersion"); err == nil {
		return true
	}
	m.mu.Lock()
	hasCfg := m.hasCfg
	cfg := m.lastCfg
	m.mu.Unlock()
	if !hasCfg {
		return false
	}
	m.Stop()
	return m.StartWithConfig(cfg) == nil
}

func mergeTrackers(base, custom string) string {
	seen := make(map[string]struct{}, 128)
	out := make([]string, 0, 128)
	addFrom := func(raw string) {
		for _, tok := range strings.FieldsFunc(raw, func(r rune) bool {
			return r == ',' || r == '\n' || r == '\r' || r == ' ' || r == '\t'
		}) {
			t := strings.TrimSpace(tok)
			if t == "" {
				continue
			}
			if _, ok := seen[t]; !ok {
				seen[t] = struct{}{}
				out = append(out, t)
			}
		}
	}
	addFrom(base)
	addFrom(custom)
	return strings.Join(out, ",")
}

func (m *Manager) rpcRequest(port int, secret string, client *http.Client, method string, params ...any) (json.RawMessage, error) {
	fullParams := make([]any, 0, len(params)+1)
	fullParams = append(fullParams, "token:"+secret)
	fullParams = append(fullParams, params...)
	reqBody := map[string]any{
		"jsonrpc": "2.0",
		"id":      "ac",
		"method":  method,
		"params":  fullParams,
	}
	b, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}
	resp, err := client.Post(fmt.Sprintf("http://127.0.0.1:%d/jsonrpc", port), "application/json", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	var rpcResp struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &rpcResp); err != nil {
		return nil, err
	}
	if rpcResp.Error != nil {
		return nil, fmt.Errorf("aria2 rpc error %d: %s", rpcResp.Error.Code, rpcResp.Error.Message)
	}
	return rpcResp.Result, nil
}

func (m *Manager) callUnlocked(method string, params ...any) (json.RawMessage, error) {
	if !m.running {
		return nil, fmt.Errorf("aria2c not running")
	}
	return m.rpcRequest(m.port, m.secret, m.httpClient, method, params...)
}

func (m *Manager) call(method string, params ...any) (json.RawMessage, error) {
	m.mu.Lock()
	running := m.running
	port := m.port
	secret := m.secret
	client := m.httpClient
	m.mu.Unlock()
	if !running {
		return nil, fmt.Errorf("aria2c not running")
	}
	return m.rpcRequest(port, secret, client, method, params...)
}

func (m *Manager) AddURI(uri string, saveDir string) (string, error) {
	opts := map[string]string{}
	if saveDir != "" {
		_ = os.MkdirAll(saveDir, 0o755)
		opts["dir"] = saveDir
	}
	raw, err := m.call("aria2.addUri", []string{uri}, opts)
	if err != nil {
		return "", err
	}
	var gid string
	_ = json.Unmarshal(raw, &gid)
	return gid, nil
}

func (m *Manager) AddTorrentBytes(torrentData []byte, saveDir string) (string, error) {
	b64 := base64.StdEncoding.EncodeToString(torrentData)
	opts := map[string]string{}
	if saveDir != "" {
		_ = os.MkdirAll(saveDir, 0o755)
		opts["dir"] = saveDir
	}
	raw, err := m.call("aria2.addTorrent", b64, []string{}, opts)
	if err != nil {
		return "", err
	}
	var gid string
	_ = json.Unmarshal(raw, &gid)
	return gid, nil
}

func (m *Manager) Pause(gid string) error {
	_, err := m.call("aria2.pause", gid)
	return err
}

func (m *Manager) PauseAll() error {
	_, err := m.call("aria2.pauseAll")
	return err
}

func (m *Manager) Unpause(gid string) error {
	_, err := m.call("aria2.unpause", gid)
	return err
}

func (m *Manager) UnpauseAll() error {
	_, err := m.call("aria2.unpauseAll")
	return err
}

func (m *Manager) Remove(gid string) error {
	_, err := m.call("aria2.forceRemove", gid)
	if err != nil {
		_, err = m.call("aria2.removeDownloadResult", gid)
	}
	return err
}

func (m *Manager) TellStatus(gid string) (*TaskStatus, error) {
	raw, err := m.call("aria2.tellStatus", gid)
	if err != nil {
		return nil, err
	}
	return parseTaskStatus(raw)
}

func (m *Manager) TellActiveMap() map[string]*TaskStatus {
	out := make(map[string]*TaskStatus)
	parseList := func(raw json.RawMessage) {
		var arr []json.RawMessage
		if err := json.Unmarshal(raw, &arr); err != nil {
			return
		}
		for _, item := range arr {
			if st, err := parseTaskStatus(item); err == nil && st.GID != "" {
				out[st.GID] = st
			}
		}
	}
	if raw, err := m.call("aria2.tellActive"); err == nil {
		parseList(raw)
	}
	if raw, err := m.call("aria2.tellWaiting", 0, 100); err == nil {
		parseList(raw)
	}
	return out
}

func (m *Manager) GetGlobalStat() (GlobalStat, error) {
	raw, err := m.call("aria2.getGlobalStat")
	if err != nil {
		return GlobalStat{}, err
	}
	var r map[string]string
	if err := json.Unmarshal(raw, &r); err != nil {
		return GlobalStat{}, err
	}
	parseI := func(k string) int64 { v, _ := strconv.ParseInt(r[k], 10, 64); return v }
	return GlobalStat{
		DownloadSpeed: parseI("downloadSpeed"),
		UploadSpeed:   parseI("uploadSpeed"),
		NumActive:     int(parseI("numActive")),
		NumWaiting:    int(parseI("numWaiting")),
		NumStopped:    int(parseI("numStopped")),
	}, nil
}

func (m *Manager) RestartWithConfig(cfg EngineConfig) error {
	m.Stop()
	return m.StartWithConfig(cfg)
}

func (m *Manager) ChangeGlobalOptions(maxConcurrent, speedLimitKB, uploadLimitKB int) error {
	opts := map[string]string{
		"max-concurrent-downloads": strconv.Itoa(maxConcurrent),
	}
	if speedLimitKB > 0 {
		opts["max-overall-download-limit"] = fmt.Sprintf("%dK", speedLimitKB)
	} else {
		opts["max-overall-download-limit"] = "0"
	}
	if uploadLimitKB > 0 {
		opts["max-overall-upload-limit"] = fmt.Sprintf("%dK", uploadLimitKB)
	} else {
		opts["max-overall-upload-limit"] = "0"
	}
	_, err := m.call("aria2.changeGlobalOption", opts)
	return err
}

func parseTaskStatus(raw json.RawMessage) (*TaskStatus, error) {
	var r struct {
		GID             string   `json:"gid"`
		Status          string   `json:"status"`
		TotalLength     string   `json:"totalLength"`
		CompletedLength string   `json:"completedLength"`
		DownloadSpeed   string   `json:"downloadSpeed"`
		UploadSpeed     string   `json:"uploadSpeed"`
		Connections     string   `json:"connections"`
		NumSeeders      string   `json:"numSeeders"`
		ErrorMessage    string   `json:"errorMessage"`
		Dir             string   `json:"dir"`
		FollowedBy      []string `json:"followedBy"`
		Files           []struct {
			Path string `json:"path"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, err
	}
	total, _ := strconv.ParseInt(r.TotalLength, 10, 64)
	comp, _ := strconv.ParseInt(r.CompletedLength, 10, 64)
	dlSpd, _ := strconv.ParseInt(r.DownloadSpeed, 10, 64)
	ulSpd, _ := strconv.ParseInt(r.UploadSpeed, 10, 64)
	conns, _ := strconv.Atoi(r.Connections)
	seeders, _ := strconv.Atoi(r.NumSeeders)
	prog := 0.0
	if total > 0 {
		prog = float64(comp) / float64(total) * 100.0
	} else if r.Status == "complete" {
		prog = 100.0
	}
	files := make([]string, 0, len(r.Files))
	for _, f := range r.Files {
		if f.Path != "" {
			files = append(files, f.Path)
		}
	}
	return &TaskStatus{
		GID:             r.GID,
		Status:          r.Status,
		TotalLength:     total,
		CompletedLength: comp,
		DownloadSpeed:   dlSpd,
		UploadSpeed:     ulSpd,
		Connections:     conns,
		NumSeeders:      seeders,
		Progress:        prog,
		ErrorMessage:    r.ErrorMessage,
		Dir:             r.Dir,
		Files:           files,
		FollowedBy:      r.FollowedBy,
	}, nil
}
