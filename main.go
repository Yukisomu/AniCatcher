//go:build windows

package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/jchv/go-webview2"

	"anicatcher/internal/api"
	"anicatcher/internal/aria2"
	"anicatcher/internal/db"
	"anicatcher/internal/scheduler"
	"anicatcher/internal/winutil"
)

const windowTitle = "AniCatcher"

func resolvePaths() (exeDir, dataDir, ariaPath, iconPath string) {
	exe, err := os.Executable()
	if err != nil {
		exeDir, _ = os.Getwd()
	} else {
		exeDir = filepath.Dir(exe)
	}

	// Portable mode: if portable.flag or local data/ exists beside exe, keep all data self-contained
	if fileExists(filepath.Join(exeDir, "portable.flag")) {
		dataDir = filepath.Join(exeDir, "data")
	} else {
		// Persistent user data directory in %APPDATA%\AniCatcher (survives reinstalls & upgrades)
		appData := os.Getenv("APPDATA")
		if appData == "" {
			home, _ := os.UserHomeDir()
			appData = filepath.Join(home, "AppData", "Roaming")
		}
		dataDir = filepath.Join(appData, "AniCatcher")
	}
	_ = os.MkdirAll(dataDir, 0o755)

	// Prefer Rayburst-grade aria2-next.exe, fallback to aria2c.exe
	ariaPath = filepath.Join(exeDir, "bin", "aria2-next.exe")
	if !fileExists(ariaPath) {
		cwd, _ := os.Getwd()
		if alt := filepath.Join(cwd, "bin", "aria2-next.exe"); fileExists(alt) {
			ariaPath = alt
		} else if legacy := filepath.Join(exeDir, "bin", "aria2c.exe"); fileExists(legacy) {
			ariaPath = legacy
		}
	}

	iconPath = filepath.Join(exeDir, "app.ico")
	if !fileExists(iconPath) {
		cwd, _ := os.Getwd()
		if alt := filepath.Join(cwd, "assets_res", "app.ico"); fileExists(alt) {
			iconPath = alt
		}
	}
	return
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func rotateLogIfNeeded(logPath string, maxBytes int64) {
	info, err := os.Stat(logPath)
	if err != nil || info.Size() < maxBytes {
		return
	}
	bak := logPath + ".1"
	_ = os.Remove(bak)
	_ = os.Rename(logPath, bak)
}

func pruneCoverCache(cacheDir string, maxAge time.Duration, maxFiles int) {
	entries, err := os.ReadDir(cacheDir)
	if err != nil || len(entries) == 0 {
		return
	}
	type fileMeta struct {
		path    string
		modTime time.Time
	}
	cutoff := time.Now().Add(-maxAge)
	kept := make([]fileMeta, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		full := filepath.Join(cacheDir, e.Name())
		if info.ModTime().Before(cutoff) {
			_ = os.Remove(full)
			continue
		}
		kept = append(kept, fileMeta{path: full, modTime: info.ModTime()})
	}
	if len(kept) > maxFiles {
		sort.Slice(kept, func(i, j int) bool { return kept[i].modTime.Before(kept[j].modTime) })
		for _, f := range kept[:len(kept)-maxFiles] {
			_ = os.Remove(f.path)
		}
	}
}

func formatTraySpeed(bytesPerSec int64) string {
	if bytesPerSec <= 0 {
		return ""
	}
	const mb = 1024.0 * 1024.0
	if float64(bytesPerSec) >= mb {
		return fmt.Sprintf("%.1f MB/s", float64(bytesPerSec)/mb)
	}
	return fmt.Sprintf("%.0f KB/s", float64(bytesPerSec)/1024.0)
}

func main() {
	winutil.EnablePerMonitorDPI()
	startMinimized := flag.Bool("minimized", false, "启动后直接静默隐藏到系统托盘")
	headlessPort := flag.Int("headless-port", 0, "无界面仅运行后台服务端口（用于测试）")
	flag.Parse()

	// Ensure single instance (skip in headless test mode)
	if *headlessPort == 0 {
		mutex, ok := winutil.AcquireSingleInstance("Global\\AniCatcher_SingleInstance_Mutex_v1")
		if !ok {
			winutil.FocusExistingWindow(windowTitle, "AniCatcher · 全自动追番助手")
			return
		}
		defer func() { _ = mutex }()
	}

	_, dataDir, ariaPath, iconPath := resolvePaths()

	// Setup rotating simple log in dataDir (5 MB cap)
	logPath := filepath.Join(dataDir, "anicatcher.log")
	rotateLogIfNeeded(logPath, 5*1024*1024)
	if logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		log.SetOutput(logFile)
		defer logFile.Close()
	}
	go pruneCoverCache(filepath.Join(dataDir, "covers"), 30*24*time.Hour, 600)

	store, err := db.Open(dataDir)
	if err != nil {
		log.Fatalf("open db failed: %v", err)
	}
	defer store.Close()

	cfg := store.GetSettings()
	ariaMgr := aria2.NewManager(ariaPath, dataDir, cfg.DownloadDir)
	if err := ariaMgr.StartWithConfig(api.EngineConfigFromSettings(cfg)); err != nil {
		log.Printf("aria2 start warning: %v", err)
	}
	defer ariaMgr.Stop()

	engine := scheduler.NewEngine(store, ariaMgr)
	engine.Start()
	defer engine.Stop()

	srv := api.NewServer(store, engine, getFrontendFS())
	listenAddr := "127.0.0.1:0"
	if *headlessPort > 0 {
		listenAddr = fmt.Sprintf("127.0.0.1:%d", *headlessPort)
	}
	ln, err := net.Listen("tcp", listenAddr)
	if err != nil {
		log.Fatalf("listen failed: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)

	httpSrv := &http.Server{Handler: srv.Handler()}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && err != http.ErrServerClosed {
			log.Printf("http server error: %v", err)
		}
	}()
	defer httpSrv.Close()

	if *headlessPort > 0 {
		fmt.Printf("AniCatcher headless server listening on %s\n", baseURL)
		select {}
	}

	// Native WebView2 Desktop Window (DPI-scaled physical pixels)
	winW := winutil.ScaleForDPI(1240)
	winH := winutil.ScaleForDPI(800)
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		DataPath:  filepath.Join(dataDir, "webview2"),
		WindowOptions: webview2.WindowOptions{
			Title:  windowTitle,
			Width:  uint(winW),
			Height: uint(winH),
			IconId: 0,
			Center: true,
		},
	})
	if w == nil {
		log.Fatalf("failed to initialize WebView2 window")
	}
	defer w.Destroy()

	hwnd := uintptr(w.Window())
	applyTitleBarTheme := func(theme string) {
		dark := winutil.IsSystemDarkMode()
		if theme == "dark" {
			dark = true
		} else if theme == "light" {
			dark = false
		}
		winutil.SetTitleBarTheme(hwnd, dark)
	}
	applyTitleBarTheme(cfg.Theme)
	srv.OnThemeChange = func(theme string) {
		w.Dispatch(func() {
			applyTitleBarTheme(theme)
		})
	}
	srv.OnTitleBarDark = func(dark bool) {
		w.Dispatch(func() {
			winutil.SetTitleBarTheme(hwnd, dark)
		})
	}
	if hIcon := winutil.LoadIconFromFile(iconPath); hIcon != 0 {
		winutil.SetWindowIcon(hwnd, hIcon)
	}
	winutil.SubclassCloseToTray(hwnd, func() bool {
		return store.GetSettings().MinimizeToTray
	})

	tray := winutil.StartTray(
		iconPath,
		"AniCatcher",
		func() {
			w.Dispatch(func() {
				winutil.ShowWindowByHandle(hwnd)
			})
		},
		func() {
			go engine.CheckAllSubscriptions()
		},
		func() {
			go func() {
				_ = ariaMgr.PauseAll()
				engine.Broadcast("downloads")
			}()
		},
		func() {
			go func() {
				_ = ariaMgr.UnpauseAll()
				engine.Broadcast("downloads")
			}()
		},
		func() {
			w.Dispatch(func() {
				w.Terminate()
			})
		},
	)
	defer tray.Remove()

	engine.OnSpeedUpdate = func(dlSpeed int64, activeCount int) {
		if activeCount > 0 && dlSpeed > 0 {
			tray.UpdateTooltip(fmt.Sprintf("AniCatcher · %s (%d 任务)", formatTraySpeed(dlSpeed), activeCount))
		} else if activeCount > 0 {
			tray.UpdateTooltip(fmt.Sprintf("AniCatcher · %d 个下载任务进行中", activeCount))
		} else {
			tray.UpdateTooltip("AniCatcher")
		}
	}

	w.SetSize(winW, winH, webview2.HintNone)
	w.Navigate(baseURL)

	if *startMinimized {
		go func() {
			time.Sleep(300 * time.Millisecond)
			w.Dispatch(func() {
				winutil.HideWindowByHandle(hwnd)
			})
		}()
	}

	w.Run()
}
