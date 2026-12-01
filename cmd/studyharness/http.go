package main

import (
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

func cors(next http.Handler, allowed string) http.Handler {
	origins := make(map[string]bool)
	for _, origin := range strings.Split(allowed, ",") {
		origins[strings.TrimSpace(origin)] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		origin := r.Header.Get("Origin")
		if origin == "" {
			next.ServeHTTP(w, r)
			return
		}
		parsed, err := url.Parse(origin)
		sameHost := err == nil && parsed.Host != "" && strings.EqualFold(parsed.Host, r.Host)
		if !sameHost && !origins["*"] && !origins[origin] {
			platform.Error(w, http.StatusForbidden, "Invalid CORS request")
			return
		}
		headers := w.Header()
		headers.Set("Access-Control-Allow-Origin", origin)
		headers.Set("Access-Control-Allow-Credentials", "true")
		headers.Set("Access-Control-Expose-Headers", "Location")
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			headers.Add("Vary", "Access-Control-Request-Method")
			headers.Add("Vary", "Access-Control-Request-Headers")
			headers.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			headers.Set("Access-Control-Allow-Headers", r.Header.Get("Access-Control-Request-Headers"))
			headers.Set("Access-Control-Max-Age", "1800")
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func frontend(dir string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			platform.Error(w, http.StatusNotFound, "接口不存在")
			return
		}
		relative := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if relative != "" {
			if strings.ContainsAny(relative, "\\:") || !filepath.IsLocal(filepath.FromSlash(relative)) {
				http.NotFound(w, r)
				return
			}
			name := filepath.Join(dir, filepath.FromSlash(relative))
			if info, err := os.Stat(name); err == nil && info.Mode().IsRegular() {
				http.ServeFile(w, r, name)
				return
			}
			if path.Ext(relative) != "" {
				http.NotFound(w, r)
				return
			}
		}
		http.ServeFile(w, r, filepath.Join(dir, "index.html"))
	})
}
