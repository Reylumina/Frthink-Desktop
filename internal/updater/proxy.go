package updater

import (
	"net/http"
	"net/url"
	"strings"
)

// hasActiveProxy reports whether requests to rawURL are routed through a
// proxy. Tests replace it to simulate a system proxy.
var hasActiveProxy = defaultHasActiveProxy

// proxyFunc prefers the standard proxy environment variables and falls back
// to the operating system proxy configuration, which Windows exposes through
// the registry and other platforms do not.
func proxyFunc(req *http.Request) (*url.URL, error) {
	if proxyURL, err := http.ProxyFromEnvironment(req); err != nil || proxyURL != nil {
		return proxyURL, err
	}
	return systemProxyForRequest(req)
}

func defaultHasActiveProxy(client *http.Client, rawURL string) bool {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return false
	}
	proxy := proxyFunc
	if client != nil {
		if transport, ok := client.Transport.(*http.Transport); ok && transport.Proxy != nil {
			proxy = transport.Proxy
		}
	}
	proxyURL, err := proxy(req)
	return err == nil && proxyURL != nil
}

// parseWindowsProxy converts the Windows Internet Settings values into the
// proxy URL for reqURL. It returns nil when no proxy applies or the request
// matches ProxyOverride.
func parseWindowsProxy(reqURL *url.URL, proxyServer, proxyOverride string) (*url.URL, error) {
	proxyServer = strings.TrimSpace(proxyServer)
	if proxyServer == "" || reqURL == nil {
		return nil, nil
	}
	if bypassWindowsProxy(reqURL.Hostname(), proxyOverride) {
		return nil, nil
	}
	scheme := strings.ToLower(reqURL.Scheme)
	if scheme == "" {
		scheme = "http"
	}
	address, key := selectWindowsProxy(proxyServer, scheme)
	if address == "" {
		return nil, nil
	}
	return url.Parse(normalizeWindowsProxyAddress(address, key))
}

func bypassWindowsProxy(hostname, proxyOverride string) bool {
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	if hostname == "" {
		return false
	}
	for entry := range strings.SplitSeq(proxyOverride, ";") {
		rule := strings.ToLower(strings.TrimSpace(entry))
		if rule == "" {
			continue
		}
		if rule == "<local>" {
			if !strings.Contains(hostname, ".") {
				return true
			}
			continue
		}
		if wildcardMatchProxyHost(rule, hostname) {
			return true
		}
	}
	return false
}

// wildcardMatchProxyHost matches host against a Windows ProxyOverride entry,
// where "*" matches any sequence of characters.
func wildcardMatchProxyHost(pattern, host string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == host
	}
	if !strings.HasPrefix(host, parts[0]) {
		return false
	}
	host = host[len(parts[0]):]
	for _, part := range parts[1 : len(parts)-1] {
		index := strings.Index(host, part)
		if index < 0 {
			return false
		}
		host = host[index+len(part):]
	}
	return strings.HasSuffix(host, parts[len(parts)-1])
}

// selectWindowsProxy picks the proxy address for scheme from either a single
// proxy server or a "http=...;https=...;socks=..." list.
func selectWindowsProxy(proxyServer, scheme string) (address, key string) {
	if !strings.Contains(proxyServer, "=") {
		return proxyServer, ""
	}
	var httpProxy, socksProxy string
	for entry := range strings.SplitSeq(proxyServer, ";") {
		entryKey, entryValue, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		entryKey = strings.ToLower(strings.TrimSpace(entryKey))
		entryValue = strings.TrimSpace(entryValue)
		if entryValue == "" {
			continue
		}
		switch entryKey {
		case scheme:
			return entryValue, entryKey
		case "http":
			httpProxy = entryValue
		case "socks":
			socksProxy = entryValue
		}
	}
	if httpProxy != "" {
		return httpProxy, "http"
	}
	if socksProxy != "" {
		return socksProxy, "socks"
	}
	return "", ""
}

func normalizeWindowsProxyAddress(address, key string) string {
	address = strings.TrimSpace(address)
	lower := strings.ToLower(address)
	if strings.HasPrefix(lower, "socks://") {
		return "socks5://" + address[len("socks://"):]
	}
	if strings.Contains(address, "://") {
		return address
	}
	if key == "socks" {
		return "socks5://" + address
	}
	return "http://" + address
}
