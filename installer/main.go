//go:build windows

package main

import (
	"archive/zip"
	"bytes"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed payload.zip setup.html logo.png hero-banner.jpg app.ico
var assets embed.FS

const (
	appName      = "AniCatcher"
	appVersion   = "1.1.0"
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\AniCatcher`
	runRegKey    = `Software\Microsoft\Windows\CurrentVersion\Run`
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procSetProcessDpiCtx = user32.NewProc("SetProcessDpiAwarenessContext")
	procGetDpiForSystem  = user32.NewProc("GetDpiForSystem")
	dwmapi               = windows.NewLazySystemDLL("dwmapi.dll")
	procDwmSetWindowAttr = dwmapi.NewProc("DwmSetWindowAttribute")
)

func enablePerMonitorDPI() {
	const perMonitorAwareV2 = ^uintptr(3)
	if procSetProcessDpiCtx.Find() == nil {
		_, _, _ = procSetProcessDpiCtx.Call(perMonitorAwareV2)
	}
}

func scaleForDPI(logical int) int {
	dpi := 96
	if procGetDpiForSystem.Find() == nil {
		if r, _, _ := procGetDpiForSystem.Call(); r >= 96 {
			dpi = int(r)
		}
	}
	return (logical*dpi + 48) / 96
}

func hideCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func defaultInstallDir() string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		home, _ := os.UserHomeDir()
		local = filepath.Join(home, "AppData", "Local")
	}
	return filepath.Join(local, appName)
}

func runUninstall(targetDir string) {
	// Stop running instance
	cmd := exec.Command("taskkill.exe", "/F", "/IM", "AniCatcher.exe")
	hideCmd(cmd)
	_ = cmd.Run()
	time.Sleep(400 * time.Millisecond)

	// Remove shortcuts (both current and legacy names)
	home, _ := os.UserHomeDir()
	_ = os.Remove(filepath.Join(home, "Desktop", "AniCatcher.lnk"))
	_ = os.Remove(filepath.Join(home, "Desktop", "AniCatcher 追番助手.lnk"))
	appData := os.Getenv("APPDATA")
	_ = os.Remove(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "AniCatcher.lnk"))
	_ = os.Remove(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "AniCatcher 追番助手.lnk"))

	// Remove registry entries
	_ = registry.DeleteKey(registry.CURRENT_USER, uninstallKey)
	if k, err := registry.OpenKey(registry.CURRENT_USER, runRegKey, registry.SET_VALUE); err == nil {
		_ = k.DeleteValue(appName)
		k.Close()
	}

	// Remove installed program files (keep %APPDATA%\AniCatcher user database safe)
	if targetDir != "" {
		_ = os.RemoveAll(filepath.Join(targetDir, "bin"))
		_ = os.Remove(filepath.Join(targetDir, "AniCatcher.exe"))
		_ = os.Remove(filepath.Join(targetDir, "app.ico"))
		// Schedule self-cleanup of Uninstall.exe and folder
		ps := fmt.Sprintf(`Start-Sleep -Seconds 1; Remove-Item -LiteralPath '%s' -Recurse -Force -ErrorAction SilentlyContinue`, strings.ReplaceAll(targetDir, "'", "''"))
		c := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-Command", ps)
		hideCmd(c)
		_ = c.Start()
	}

	// Friendly completion message
	msg := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-Command",
		`Add-Type -AssemblyName System.Windows.Forms; [System.Windows.Forms.MessageBox]::Show('AniCatcher 已卸载。订阅与归档数据仍保留在用户目录中。', 'AniCatcher')`)
	hideCmd(msg)
	_ = msg.Run()
}

func createShortcut(lnkPath, targetPath, workDir, iconPath, desc string) error {
	_ = os.MkdirAll(filepath.Dir(lnkPath), 0o755)
	esc := func(s string) string { return strings.ReplaceAll(s, "'", "''") }
	ps := fmt.Sprintf(`
$ws = New-Object -ComObject WScript.Shell
$sc = $ws.CreateShortcut('%s')
$sc.TargetPath = '%s'
$sc.WorkingDirectory = '%s'
$sc.IconLocation = '%s,0'
$sc.Description = '%s'
$sc.Save()
`, esc(lnkPath), esc(targetPath), esc(workDir), esc(iconPath), esc(desc))
	cmd := exec.Command("powershell.exe", "-NoProfile", "-WindowStyle", "Hidden", "-Command", ps)
	hideCmd(cmd)
	return cmd.Run()
}

func pickDir(initial string) string {
	esc := strings.ReplaceAll(initial, "'", "''")
	ps := fmt.Sprintf(`
Add-Type -AssemblyName System.Windows.Forms
$dlg = New-Object System.Windows.Forms.FolderBrowserDialog
$dlg.Description = '选择 AniCatcher 安装位置'
if (Test-Path '%s') { $dlg.SelectedPath = '%s' }
$top = New-Object System.Windows.Forms.Form
$top.TopMost = $true
if ($dlg.ShowDialog($top) -eq [System.Windows.Forms.DialogResult]::OK) {
  [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
  Write-Output $dlg.SelectedPath
}
`, esc, esc)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-Command", ps)
	hideCmd(cmd)
	out, _ := cmd.Output()
	return strings.TrimSpace(string(out))
}

func performInstall(installDir string, desktopSC, startMenuSC, launchAfter, autoStart bool) error {
	if installDir == "" {
		installDir = defaultInstallDir()
	}
	// Stop any running instance cleanly before overwriting
	killCmd := exec.Command("taskkill.exe", "/F", "/IM", "AniCatcher.exe")
	hideCmd(killCmd)
	_ = killCmd.Run()
	time.Sleep(350 * time.Millisecond)

	if err := os.MkdirAll(installDir, 0o755); err != nil {
		return fmt.Errorf("无法创建安装目录: %w", err)
	}

	zipBytes, err := assets.ReadFile("payload.zip")
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return err
	}
	cleanRoot := filepath.Clean(installDir) + string(os.PathSeparator)
	for _, f := range zr.File {
		dest := filepath.Clean(filepath.Join(installDir, filepath.FromSlash(f.Name)))
		if !strings.HasPrefix(strings.ToLower(dest), strings.ToLower(cleanRoot)) {
			return fmt.Errorf("非法的压缩包路径: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			_ = os.MkdirAll(dest, 0o755)
			continue
		}
		_ = os.MkdirAll(filepath.Dir(dest), 0o755)
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(dest)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		out.Close()
		rc.Close()
		if err != nil {
			return err
		}
	}

	// Copy installer itself as Uninstall.exe inside installDir
	selfExe, err := os.Executable()
	uninstExe := filepath.Join(installDir, "Uninstall.exe")
	if err == nil {
		if b, err := os.ReadFile(selfExe); err == nil {
			_ = os.WriteFile(uninstExe, b, 0o755)
		}
	}

	mainExe := filepath.Join(installDir, "AniCatcher.exe")
	icoPath := filepath.Join(installDir, "app.ico")

	if desktopSC {
		home, _ := os.UserHomeDir()
		_ = createShortcut(filepath.Join(home, "Desktop", "AniCatcher.lnk"), mainExe, installDir, icoPath, "AniCatcher")
	}
	if startMenuSC {
		appData := os.Getenv("APPDATA")
		_ = createShortcut(filepath.Join(appData, "Microsoft", "Windows", "Start Menu", "Programs", "AniCatcher.lnk"), mainExe, installDir, icoPath, "AniCatcher")
	}

	// Write Windows Apps & Features Uninstall Registry entry
	if k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE); err == nil {
		_ = k.SetStringValue("DisplayName", "AniCatcher")
		_ = k.SetStringValue("DisplayVersion", appVersion)
		_ = k.SetStringValue("Publisher", "AniCatcher")
		_ = k.SetStringValue("InstallLocation", installDir)
		_ = k.SetStringValue("DisplayIcon", icoPath)
		_ = k.SetStringValue("UninstallString", fmt.Sprintf(`"%s" --uninstall --dir "%s"`, uninstExe, installDir))
		_ = k.SetDWordValue("NoModify", 1)
		_ = k.SetDWordValue("NoRepair", 1)
		k.Close()
	}

	if autoStart {
		if k, _, err := registry.CreateKey(registry.CURRENT_USER, runRegKey, registry.SET_VALUE); err == nil {
			_ = k.SetStringValue(appName, fmt.Sprintf(`"%s" --minimized`, mainExe))
			k.Close()
		}
	}

	if launchAfter {
		c := exec.Command(mainExe)
		c.Dir = installDir
		_ = c.Start()
	}
	return nil
}

func main() {
	enablePerMonitorDPI()
	uninstall := flag.Bool("uninstall", false, "卸载 AniCatcher")
	dirFlag := flag.String("dir", "", "安装目录")
	flag.Parse()

	if *uninstall {
		target := *dirFlag
		if target == "" {
			if exe, err := os.Executable(); err == nil {
				target = filepath.Dir(exe)
			}
		}
		runUninstall(target)
		return
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return
	}
	port := ln.Addr().(*net.TCPAddr).Port

	var w webview2.WebView

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(rw http.ResponseWriter, r *http.Request) {
		data, _ := assets.ReadFile("setup.html")
		rw.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = rw.Write(data)
	})
	mux.HandleFunc("/logo.png", func(rw http.ResponseWriter, r *http.Request) {
		data, _ := assets.ReadFile("logo.png")
		rw.Header().Set("Content-Type", "image/png")
		_, _ = rw.Write(data)
	})
	mux.HandleFunc("/hero-banner.jpg", func(rw http.ResponseWriter, r *http.Request) {
		data, _ := assets.ReadFile("hero-banner.jpg")
		rw.Header().Set("Content-Type", "image/jpeg")
		_, _ = rw.Write(data)
	})
	mux.HandleFunc("/api/init", func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(map[string]string{"default_dir": defaultInstallDir()})
	})
	mux.HandleFunc("/api/pick-dir", func(rw http.ResponseWriter, r *http.Request) {
		p := pickDir(defaultInstallDir())
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(map[string]string{"path": p})
	})
	mux.HandleFunc("/api/install", func(rw http.ResponseWriter, r *http.Request) {
		var req struct {
			InstallDir        string `json:"install_dir"`
			DesktopShortcut   bool   `json:"desktop_shortcut"`
			StartMenuShortcut bool   `json:"start_menu_shortcut"`
			LaunchAfter       bool   `json:"launch_after"`
			AutoStart         bool   `json:"auto_start"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		rw.Header().Set("Content-Type", "application/json")
		if err := performInstall(req.InstallDir, req.DesktopShortcut, req.StartMenuShortcut, req.LaunchAfter, req.AutoStart); err != nil {
			rw.WriteHeader(500)
			_ = json.NewEncoder(rw).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(rw).Encode(map[string]bool{"ok": true})
	})
	mux.HandleFunc("/api/close", func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(200)
		if w != nil {
			w.Dispatch(func() { w.Terminate() })
		}
	})

	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)
	defer srv.Close()

	setupW := scaleForDPI(640)
	setupH := scaleForDPI(520)
	w = webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		DataPath:  filepath.Join(os.TempDir(), "AniCatcherSetupWV2"),
		WindowOptions: webview2.WindowOptions{
			Title:  "安装 AniCatcher",
			Width:  uint(setupW),
			Height: uint(setupH),
			Center: true,
		},
	})
	if w == nil {
		return
	}
	defer w.Destroy()

	hwnd := uintptr(w.Window())
	var val int32 = 1
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetIntegerValue("AppsUseLightTheme"); err == nil && v == 1 {
			val = 0
		}
		k.Close()
	}
	_, _, _ = procDwmSetWindowAttr.Call(hwnd, 20, uintptr(unsafe.Pointer(&val)), unsafe.Sizeof(val))

	w.SetSize(setupW, setupH, webview2.HintFixed)
	w.Navigate(fmt.Sprintf("http://127.0.0.1:%d/", port))
	w.Run()
}
