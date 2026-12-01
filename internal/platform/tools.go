package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

func StringToolParam(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func ToolParams(properties map[string]any, required ...string) map[string]any {
	if properties == nil {
		properties = map[string]any{}
	}
	schema := map[string]any{"type": "object", "properties": properties}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func (a *App) ChatTools(enableWeb bool) []Tool {
	tools := []Tool{{
		Name: "getCurrentTime", Description: "获取当前时间，格式为yyyy-MM-dd HH:mm:ss",
		Parameters: ToolParams(nil),
		Run: func(context.Context, json.RawMessage) (string, error) {
			return time.Now().Format("2006-01-02 15:04:05"), nil
		},
	}}
	if !enableWeb {
		return tools
	}
	return append(tools, Tool{
		Name: "searchWeb", Description: "Search the web for the given query",
		Parameters: ToolParams(map[string]any{"query": StringToolParam("Search query keyword")}, "query"),
		Run: func(ctx context.Context, raw json.RawMessage) (string, error) {
			var args struct{ Query string }
			if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.Query) == "" {
				return "", errors.New("query is required")
			}
			return a.searchWeb(ctx, args.Query)
		},
	}, Tool{
		Name: "scrapeWebPage", Description: "Scrape the content of a public web page",
		Parameters: ToolParams(map[string]any{"url": StringToolParam("Public URL of the web page")}, "url"),
		Run: func(ctx context.Context, raw json.RawMessage) (string, error) {
			var args struct{ URL string }
			if err := json.Unmarshal(raw, &args); err != nil {
				return "", errors.New("url is required")
			}
			body, _, err := FetchPublic(ctx, args.URL, 256<<10)
			return string(body), err
		},
	})
}

var tavilyClient = &http.Client{Timeout: 20 * time.Second}

func (a *App) searchWeb(ctx context.Context, query string) (string, error) {
	if a.TavilyKey == "" {
		return "", errors.New("TAVILY_API_KEY is not configured")
	}
	body, err := json.Marshal(map[string]any{
		"query": query, "topic": "general", "search_depth": "basic", "max_results": 1,
		"include_answer": false, "include_raw_content": false, "include_images": false,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.tavily.com/search", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.TavilyKey)
	res, err := tavilyClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Tavily returned HTTP %d", res.StatusCode)
	}
	out, err := io.ReadAll(io.LimitReader(res.Body, 128<<10))
	return string(out), err
}

// Resolve and dial the same approved address to prevent a DNS change between
// validation and connection. Redirects go through the same checks.
var publicWebClient = &http.Client{
	Timeout: 20 * time.Second,
	Transport: &http.Transport{
		DialContext:            dialPublic,
		TLSHandshakeTimeout:    8 * time.Second,
		IdleConnTimeout:        30 * time.Second,
		MaxIdleConns:           16,
		MaxResponseHeaderBytes: 64 << 10,
	},
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return checkPublicURL(req.URL)
	},
}

func FetchPublic(ctx context.Context, rawURL string, limit int64) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", errors.New("invalid URL")
	}
	if err := checkPublicURL(req.URL); err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", "StudyHarness/1.0")
	res, err := publicWebClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, "", fmt.Errorf("web server returned HTTP %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if int64(len(data)) > limit {
		return nil, "", errors.New("web response exceeds the size limit")
	}
	return data, res.Header.Get("Content-Type"), err
}

func checkPublicURL(target *url.URL) error {
	port := target.Port()
	if target.Hostname() == "" || target.User != nil ||
		(target.Scheme != "http" && target.Scheme != "https") ||
		(port != "" && port != "80" && port != "443") {
		return errors.New("a public HTTP or HTTPS URL is required")
	}
	return nil
}

var blockedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}

func dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: 8 * time.Second}
	lastErr := errors.New("host has no public address")
	for _, rawIP := range ips {
		ip := rawIP.Unmap()
		if !isPublicIP(ip) {
			continue
		}
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func isPublicIP(ip netip.Addr) bool {
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return false
	}
	for _, block := range blockedNetworks {
		if block.Contains(ip) {
			return false
		}
	}
	return true
}
