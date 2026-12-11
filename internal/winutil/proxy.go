//go:build windows

package winutil

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"
)

// DetectSystemProxy reads Windows Internet Settings to auto-detect Clash/system proxy.
func DetectSystemProxy() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()

	enabled, _, err := k.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 {
		return ""
	}
	server, _, err := k.GetStringValue("ProxyServer")
	if err != nil || strings.TrimSpace(server) == "" {
		return ""
	}
	server = strings.TrimSpace(server)
	// Handle formats like "http=127.0.0.1:7897;https=127.0.0.1:7897" or "127.0.0.1:7897"
	if strings.Contains(server, "=") {
		for _, part := range strings.Split(server, ";") {
			kv := strings.SplitN(strings.TrimSpace(part), "=", 2)
			if len(kv) == 2 && (strings.EqualFold(kv[0], "https") || strings.EqualFold(kv[0], "http")) {
				server = kv[1]
				break
			}
		}
	}
	if !strings.Contains(server, "://") {
		server = "http://" + server
	}
	return server
}

// ResolveProxyURL returns the effective proxy URL according to mode ("auto", "custom", "none").
func ResolveProxyURL(mode, custom string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "none", "off", "direct":
		return ""
	case "custom":
		c := strings.TrimSpace(custom)
		if c != "" && !strings.Contains(c, "://") {
			c = "http://" + c
		}
		return c
	default: // "auto"
		return DetectSystemProxy()
	}
}

// NewHTTPClient creates an HTTP client with sensible timeouts and proxy support.
func NewHTTPClient(proxyMode, customProxy string, timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 25 * time.Second
	}
	tr := &http.Transport{
		MaxIdleConns:        20,
		IdleConnTimeout:     60 * time.Second,
		TLSHandshakeTimeout: 15 * time.Second,
	}
	if p := ResolveProxyURL(proxyMode, customProxy); p != "" {
		if u, err := url.Parse(p); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	} else if strings.ToLower(strings.TrimSpace(proxyMode)) == "auto" {
		tr.Proxy = http.ProxyFromEnvironment
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}
}
