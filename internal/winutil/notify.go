//go:build windows

package winutil

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	procShellExecuteW      = shell32.NewProc("ShellExecuteW")
	kernel32Notify         = windows.NewLazySystemDLL("kernel32.dll")
	procGetDiskFreeSpaceEx = kernel32Notify.NewProc("GetDiskFreeSpaceExW")
)

const runRegKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const appRunName = "AniCatcher"

// SendToastNotification displays a native Windows Toast notification asynchronously.
func SendToastNotification(title, message string) {
	go func() {
		esc := func(s string) string {
			s = strings.ReplaceAll(s, "&", "&amp;")
			s = strings.ReplaceAll(s, "<", "&lt;")
			s = strings.ReplaceAll(s, ">", "&gt;")
			s = strings.ReplaceAll(s, "'", "''")
			return s
		}
		t := esc(title)
		m := esc(message)
		ps := fmt.Sprintf(`
[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null
[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null
$xml = New-Object Windows.Data.Xml.Dom.XmlDocument
$xml.LoadXml('<toast><visual><binding template="ToastGeneric"><text>%s</text><text>%s</text></binding></visual></toast>')
$toast = [Windows.UI.Notifications.ToastNotification]::new($xml)
$notifier = [Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('AniCatcher')
$notifier.Show($toast)
`, t, m)
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", ps)
		HideWindow(cmd)
		_ = cmd.Run()
	}()
}

// OpenPathInExplorer opens a folder or selects a file in Windows File Explorer.
// If a target directory does not exist yet, it safely walks up to the nearest existing ancestor.
func OpenPathInExplorer(targetPath string) error {
	clean := filepath.Clean(targetPath)
	info, err := os.Stat(clean)
	if err == nil && !info.IsDir() {
		cmd := exec.Command("explorer.exe", "/select,", clean)
		return cmd.Start()
	}
	if err != nil {
		// Walk up to nearest existing parent directory so Explorer doesn't open My Documents
		cur := clean
		for {
			parent := filepath.Dir(cur)
			if parent == cur {
				return fmt.Errorf("目录尚未创建：%s", clean)
			}
			cur = parent
			if st, statErr := os.Stat(cur); statErr == nil && st.IsDir() {
				clean = cur
				break
			}
		}
	}
	cmd := exec.Command("explorer.exe", clean)
	return cmd.Start()
}

// OpenFileWithPlayer opens a media file with a custom player executable if configured,
// otherwise falls back to ShellExecuteW default file association.
func OpenFileWithPlayer(filePath, customPlayer string) error {
	clean := filepath.Clean(filePath)
	if _, err := os.Stat(clean); err != nil {
		return fmt.Errorf("文件不存在: %w", err)
	}
	player := strings.TrimSpace(customPlayer)
	if player != "" {
		if _, err := os.Stat(player); err == nil {
			cmd := exec.Command(player, clean)
			return cmd.Start()
		}
	}
	return OpenFileDefault(clean)
}

// GetDiskFreeSpaceGB returns free and total disk space in GiB for the drive containing dir.
func GetDiskFreeSpaceGB(dir string) (freeGB, totalGB float64, err error) {
	checkPath := filepath.Clean(dir)
	for checkPath != "" {
		if _, statErr := os.Stat(checkPath); statErr == nil {
			break
		}
		parent := filepath.Dir(checkPath)
		if parent == checkPath {
			break
		}
		checkPath = parent
	}
	ptr, err := syscall.UTF16PtrFromString(checkPath)
	if err != nil {
		return 0, 0, err
	}
	var freeAvail, totalBytes, totalFree uint64
	r1, _, callErr := procGetDiskFreeSpaceEx.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&freeAvail)),
		uintptr(unsafe.Pointer(&totalBytes)),
		uintptr(unsafe.Pointer(&totalFree)),
	)
	if r1 == 0 {
		return 0, 0, callErr
	}
	const gib = 1024.0 * 1024.0 * 1024.0
	return float64(freeAvail) / gib, float64(totalBytes) / gib, nil
}

// PickFileDialog opens a native Windows OpenFileDialog and returns the selected file path.
func PickFileDialog(title, filter string) (string, error) {
	escTitle := strings.ReplaceAll(title, "'", "''")
	escFilter := strings.ReplaceAll(filter, "'", "''")
	if escFilter == "" {
		escFilter = "所有文件 (*.*)|*.*"
	}
	ps := fmt.Sprintf(`
Add-Type -AssemblyName System.Windows.Forms
$dlg = New-Object System.Windows.Forms.OpenFileDialog
$dlg.Title = '%s'
$dlg.Filter = '%s'
$top = New-Object System.Windows.Forms.Form
$top.TopMost = $true
if ($dlg.ShowDialog($top) -eq [System.Windows.Forms.DialogResult]::OK) {
    [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
    Write-Output $dlg.FileName
}
`, escTitle, escFilter)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-Command", ps)
	HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// OpenFileDefault opens a media file using the user's default player via ShellExecuteW
// to safely handle filenames containing &, ^, |, or spaces without cmd.exe shell parsing.
func OpenFileDefault(filePath string) error {
	clean := filepath.Clean(filePath)
	if _, err := os.Stat(clean); err != nil {
		return fmt.Errorf("文件不存在: %w", err)
	}
	verbPtr, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	filePtr, err := syscall.UTF16PtrFromString(clean)
	if err != nil {
		return err
	}
	const swShowNormal = 1
	r, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		0,
		0,
		swShowNormal,
	)
	if r <= 32 {
		return fmt.Errorf("打开文件失败 (code %d)", r)
	}
	return nil
}

// PickFolderDialog opens a native Windows folder picker dialog and returns the selected path.
func PickFolderDialog(initialDir string) (string, error) {
	escInit := strings.ReplaceAll(initialDir, "'", "''")
	ps := fmt.Sprintf(`
Add-Type -AssemblyName System.Windows.Forms
$dlg = New-Object System.Windows.Forms.FolderBrowserDialog
$dlg.Description = '选择番剧保存文件夹'
$dlg.UseDescriptionForTitle = $true
if (Test-Path '%s') { $dlg.SelectedPath = '%s' }
$top = New-Object System.Windows.Forms.Form
$top.TopMost = $true
if ($dlg.ShowDialog($top) -eq [System.Windows.Forms.DialogResult]::OK) {
    [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
    Write-Output $dlg.SelectedPath
}
`, escInit, escInit)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-STA", "-WindowStyle", "Hidden", "-Command", ps)
	HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// SetAutoStart toggles launch-at-login for the current executable.
func SetAutoStart(enable bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runRegKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !enable {
		err := k.DeleteValue(appRunName)
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue(appRunName, fmt.Sprintf(`"%s" --minimized`, exePath))
}

// IsAutoStartEnabled checks whether auto-start is currently registered.
func IsAutoStartEnabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runRegKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	val, _, err := k.GetStringValue(appRunName)
	return err == nil && strings.TrimSpace(val) != ""
}
