package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	dbschema "github.com/LCZcoding/StudyHarness-go/db"
	"github.com/LCZcoding/StudyHarness-go/internal/chat"
	"github.com/LCZcoding/StudyHarness-go/internal/core"
	"github.com/LCZcoding/StudyHarness-go/internal/learning"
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
	vector, err := envBool("STUDY_PGVECTOR_ENABLED", true)
	if err != nil {
		return err
	}
	secureCookies, err := envBool("STUDY_SECURE_COOKIES", false)
	if err != nil {
		return err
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
		HistoryChars: historyChars, VectorEnabled: vector, SecureCookies: secureCookies,
	}
	if err := initialize(ctx, app, initDB); err != nil {
		return err
	}

	mux := http.NewServeMux()
	core.Register(mux, app)
	chat.Register(mux, app)
	learning.Register(mux, app)
	materials.Register(mux, app)
	core.RegisterLegacy(mux, app, chat.GuidePrompt, env("STUDY_DATA_DIR", "data"), os.Getenv("STUDY_IMAGES_MCP_URL"))
	setupAPIIndex(mux)
	mux.Handle("GET /", frontend(env("STUDY_FRONTEND_DIR", "ai-agent-frontend/dist")))
	server := &http.Server{
		Addr:              env("STUDY_ADDR", ":"+env("PORT", "8123")),
		Handler:           cors(mux, env("STUDY_CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")),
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
		chatURL, chatKey, chatModel = "https://api.deepseek.com/v1", key, "deepseek-chat"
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
		if _, err := app.DB.ExecContext(startup, dbschema.Schema); err != nil {
			return fmt.Errorf("initialize database schema: %w", err)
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
