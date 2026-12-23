package updater

import (
	"net/url"
	"testing"
)

func TestParseWindowsProxy(t *testing.T) {
	cases := []struct {
		name          string
		reqURL        string
		proxyServer   string
		proxyOverride string
		want          string
	}{
		{name: "empty server", reqURL: "https://github.com/x", proxyServer: "", want: ""},
		{name: "bare host port for http", reqURL: "http://example.com/x", proxyServer: "127.0.0.1:7890", want: "http://127.0.0.1:7890"},
		{name: "bare host port for https", reqURL: "https://example.com/x", proxyServer: "127.0.0.1:7890", want: "http://127.0.0.1:7890"},
		{name: "full proxy url", reqURL: "https://example.com/x", proxyServer: "http://proxy.example.com:8080", want: "http://proxy.example.com:8080"},
		{name: "scheme pairs choose https", reqURL: "https://example.com/x", proxyServer: "http=127.0.0.1:8080;https=127.0.0.1:8443", want: "http://127.0.0.1:8443"},
		{name: "scheme pairs choose http", reqURL: "http://example.com/x", proxyServer: "http=127.0.0.1:8080;https=127.0.0.1:8443", want: "http://127.0.0.1:8080"},
		{name: "scheme pairs fall back to http", reqURL: "https://example.com/x", proxyServer: "http=127.0.0.1:8080", want: "http://127.0.0.1:8080"},
		{name: "socks pair normalizes scheme", reqURL: "https://example.com/x", proxyServer: "socks=127.0.0.1:1080", want: "socks5://127.0.0.1:1080"},
		{name: "socks pair upgrades socks scheme", reqURL: "https://example.com/x", proxyServer: "socks=socks://127.0.0.1:1080", want: "socks5://127.0.0.1:1080"},
		{name: "override local skips dotless host", reqURL: "http://intranet/x", proxyServer: "127.0.0.1:7890", proxyOverride: "<local>;*.example.com", want: ""},
		{name: "override local keeps dotted host", reqURL: "https://github.com/x", proxyServer: "127.0.0.1:7890", proxyOverride: "<local>;*.example.com", want: "http://127.0.0.1:7890"},
		{name: "override exact host skips", reqURL: "https://github.com/x", proxyServer: "127.0.0.1:7890", proxyOverride: "github.com;example.com", want: ""},
		{name: "override wildcard prefix skips", reqURL: "http://127.0.0.1:8080/x", proxyServer: "127.0.0.1:7890", proxyOverride: "127.*", want: ""},
		{name: "override wildcard suffix skips", reqURL: "http://api.internal.local/x", proxyServer: "127.0.0.1:7890", proxyOverride: "*.local", want: ""},
		{name: "override wildcard no match", reqURL: "https://github.com/x", proxyServer: "127.0.0.1:7890", proxyOverride: "*.local;127.*", want: "http://127.0.0.1:7890"},
		{name: "override star skips all", reqURL: "https://github.com/x", proxyServer: "127.0.0.1:7890", proxyOverride: "*", want: ""},
		{name: "override is case insensitive", reqURL: "https://GitHub.com/x", proxyServer: "127.0.0.1:7890", proxyOverride: "github.com", want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reqURL, err := url.Parse(tc.reqURL)
			if err != nil {
				t.Fatal(err)
			}
			got, err := parseWindowsProxy(reqURL, tc.proxyServer, tc.proxyOverride)
			if err != nil {
				t.Fatalf("parseWindowsProxy() error = %v", err)
			}
			if tc.want == "" {
				if got != nil {
					t.Fatalf("parseWindowsProxy() = %q, want nil", got)
				}
				return
			}
			if got == nil || got.String() != tc.want {
				t.Fatalf("parseWindowsProxy() = %v, want %q", got, tc.want)
			}
		})
	}
}
