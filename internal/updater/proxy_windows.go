//go:build windows

package updater

import (
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const windowsInternetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// systemProxyForRequest resolves the Windows system proxy configured in the
// current user's Internet Settings.
func systemProxyForRequest(req *http.Request) (*url.URL, error) {
	if req == nil || req.URL == nil {
		return nil, nil
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, windowsInternetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return nil, nil
	}
	defer func() { _ = key.Close() }()
	enabled, _, err := key.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 {
		return nil, nil
	}
	proxyServer, _, err := key.GetStringValue("ProxyServer")
	if err != nil || strings.TrimSpace(proxyServer) == "" {
		return nil, nil
	}
	proxyOverride, _, _ := key.GetStringValue("ProxyOverride")
	return parseWindowsProxy(req.URL, proxyServer, proxyOverride)
}
