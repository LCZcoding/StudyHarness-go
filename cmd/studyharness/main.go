package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	dbschema "github.com/LCZcoding/StudyHarness-go/db"
	"github.com/LCZcoding/StudyHarness-go/internal/materials"
	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	_ "github.com/lib/pq"
)

func main() {
	if err := run(); err != nil {
		slog.Error("StudyHarness stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return errors.New("DATABASE_URL is required")
	}
	initDB, err := envBool("STUDY_INIT_DB", true)
	if err != nil {
		return err
	}
	vector, err := envBool("STUDY_PGVECTOR_ENABLED", false)
	if err != nil {
		return err
	}
	byok, err := envBool("STUDY_DEEPSEEK_BYOK", true)
	if err != nil {
		return err
	}
	secureCookies, err := envBool("STUDY_SECURE_COOKIES", false)
	if err != nil {
		return err
	}
	var httpsProxyIP netip.Addr
	if raw := strings.TrimSpace(os.Getenv("STUDY_HTTPS_PROXY_IP")); raw != "" {
		httpsProxyIP, err = netip.ParseAddr(raw)
		if err != nil {
			return errors.New("STUDY_HTTPS_PROXY_IP 需要反向代理连接 Go 时的 IP 地址")
		}
	}
	historyChars, err := strconv.Atoi(env("STUDY_HISTORY_CHARS", "8000"))
	if err != nil || historyChars < 1 {
		return errors.New("STUDY_HISTORY_CHARS must be a positive integer")
	}

	database, err := sql.Open("postgres", dsn)
	if err != nil {
		return err
	}
	defer database.Close()
	database.SetMaxOpenConns(16)
	database.SetMaxIdleConns(8)
	database.SetConnMaxIdleTime(5 * time.Minute)

	app := &platform.App{
		DB: database, AI: configureAI(), TavilyKey: os.Getenv("TAVILY_API_KEY"),
		HistoryChars: historyChars, VectorEnabled: vector, SecureCookies: secureCookies, HTTPSProxyIP: httpsProxyIP,
	}
	if byok {
		app.DeepSeekKeys, err = platform.NewDeepSeekKeys(database, os.Getenv("STUDY_DEEPSEEK_KEY_ENCRYPTION_KEY"), nil)
		if err != nil {
			return err
		}
	}
	if err := initialize(ctx, app, initDB); err != nil {
		return err
	}
	go app.RunSessionCleanup(ctx)

	router := newRouter(app, env("STUDY_FRONTEND_DIR", "ai-agent-frontend/dist"),
		env("STUDY_DATA_DIR", "data"), os.Getenv("STUDY_IMAGES_MCP_URL"))
	server := &http.Server{
		Addr:              env("STUDY_ADDR", ":"+env("PORT", "8123")),
		Handler:           cors(router, env("STUDY_CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	done := make(chan error, 1)
	go func() {
		slog.Info("StudyHarness listening", "address", server.Addr)
		done <- server.ListenAndServe()
	}()
	select {
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func configureAI() *platform.Client {
	dashScopeURL := env("DASHSCOPE_BASE_URL", "https://dashscope.aliyuncs.com/compatible-mode/v1")
	dashScopeKey := os.Getenv("DASHSCOPE_API_KEY")
	chatURL, chatKey, chatModel := dashScopeURL, dashScopeKey, "qwen-plus"
	if key := os.Getenv("DEEPSEEK_API_KEY"); key != "" {
		chatURL, chatKey, chatModel = "https://api.deepseek.com/v1", key, "deepseek-flash"
	}
	chatURL = env("AI_BASE_URL", chatURL)
	chatKey = env("AI_API_KEY", chatKey)
	embURL := env("AI_EMBEDDING_BASE_URL", dashScopeURL)
	embKey := env("AI_EMBEDDING_API_KEY", dashScopeKey)
	if os.Getenv("AI_BASE_URL") != "" && os.Getenv("AI_EMBEDDING_BASE_URL") == "" && dashScopeKey == "" {
		embURL, embKey = chatURL, chatKey
	}
	return &platform.Client{
		BaseURL: chatURL, APIKey: chatKey, Model: env("AI_CHAT_MODEL", chatModel),
		EmbeddingURL: embURL, EmbeddingKey: embKey,
		EmbeddingModel: env("AI_EMBEDDING_MODEL", "text-embedding-v3"), EmbeddingDims: 1024,
	}
}

func initialize(ctx context.Context, app *platform.App, initDB bool) error {
	startup, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := app.DB.PingContext(startup); err != nil {
		return fmt.Errorf("connect PostgreSQL: %w", err)
	}
	if initDB {
		// 全量 schema 用于空库。旧库的列和约束由对应版本迁移脚本升级。
		if _, err := app.DB.ExecContext(startup, dbschema.Schema); err != nil {
			return fmt.Errorf("initialize database schema: %w", err)
		}
		var needsV4 bool
		err := app.DB.QueryRowContext(startup, `SELECT NOT EXISTS (
			SELECT 1 FROM pg_attribute WHERE attrelid='t_knowledge_item'::regclass
			  AND attname='document_id' AND NOT attisdropped
		)`).Scan(&needsV4)
		if err != nil {
			return fmt.Errorf("check study document schema: %w", err)
		}
		if needsV4 {
			if _, err := app.DB.ExecContext(startup, dbschema.MigrationV3); err != nil {
				return fmt.Errorf("migrate study schema to V3: %w", err)
			}
			if _, err := app.DB.ExecContext(startup, dbschema.MigrationV4); err != nil {
				return fmt.Errorf("migrate study schema to V4: %w", err)
			}
		}
		if _, err := app.DB.ExecContext(startup, dbschema.AccountSchema); err != nil {
			return fmt.Errorf("initialize account schema: %w", err)
		}
	}
	if initDB && app.VectorEnabled {
		if err := materials.InitVector(startup, app); err != nil {
			return fmt.Errorf("initialize pgvector: %w", err)
		}
	}
	return nil
}

func env(name, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func envBool(name string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false", name)
	}
	return value, nil
}
