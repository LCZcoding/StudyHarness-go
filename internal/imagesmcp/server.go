package imagesmcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const searchEndpoint = "https://api.unsplash.com/search/photos"

var searchClient = &http.Client{Timeout: 15 * time.Second}

type searchInput struct {
	Query string `json:"query" jsonschema:"Search query keyword"`
}

func NewServer(accessKey string) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "images-search-mcp-server", Version: "0.0.1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "searchImage", Description: "search image from web"},
		func(ctx context.Context, _ *mcp.CallToolRequest, args searchInput) (*mcp.CallToolResult, any, error) {
			images, err := Search(ctx, accessKey, args.Query)
			text := strings.Join(images, ",")
			if err != nil {
				text = "Error search image: " + err.Error()
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
		})
	return server
}

func SSEHandler(server *mcp.Server) http.Handler {
	sse := mcp.NewSSEHandler(func(*http.Request) *mcp.Server { return server }, nil)
	mux := http.NewServeMux()
	mux.Handle("/sse", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" {
			scheme := "http://"
			if r.TLS != nil {
				scheme = "https://"
			}
			if origin != scheme+r.Host {
				http.Error(w, "invalid origin", http.StatusForbidden)
				return
			}
		}
		sse.ServeHTTP(w, r)
	}))
	return mux
}

// Search returns regular-size Unsplash photo URLs in provider order.
func Search(ctx context.Context, accessKey, query string) ([]string, error) {
	if strings.TrimSpace(accessKey) == "" {
		return nil, errors.New("UNSPLASH_ACCESS_KEY is missing")
	}
	params := url.Values{"query": {query}, "per_page": {"10"}}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, searchEndpoint+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Client-ID "+accessKey)
	request.Header.Set("Accept-Version", "v1")
	response, err := searchClient.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Unsplash returned HTTP %d", response.StatusCode)
	}
	var parsed struct {
		Results []struct {
			URLs struct {
				Regular string `json:"regular"`
			} `json:"urls"`
		} `json:"results"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("read Unsplash results: %w", err)
	}
	if parsed.Results == nil {
		return nil, errors.New("Unsplash response is missing results")
	}
	images := make([]string, 0, len(parsed.Results))
	for _, photo := range parsed.Results {
		if strings.TrimSpace(photo.URLs.Regular) != "" {
			images = append(images, photo.URLs.Regular)
		}
	}
	return images, nil
}
