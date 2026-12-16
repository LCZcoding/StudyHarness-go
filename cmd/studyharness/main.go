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
	"syscall"

	dbschema "github.com/LCZcoding/StudyHarness-go/db"
	"github.com/LCZcoding/StudyHarness-go/internal/materials"
	"github.com/LCZcoding/StudyHarness-go/internal/platform"
	_ "github.com/lib/pq"
)

// 仅 Azure 正式发布构建通过 -ldflags 设置，独立于全量初始化开关。
var releaseMigrations string

func main() {
	if err := run(); err != nil {
		slog.Error("StudyHarness stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	database, err := sql.Open("postgres", cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()
	database.SetMaxOpenConns(dbMaxOpenConns)
	database.SetMaxIdleConns(dbMaxIdleConns)
	database.SetConnMaxIdleTime(dbConnMaxIdleTime)

	app := &platform.App{
		DB:            database,
		AI:            &cfg.AI,
		HistoryChars:  cfg.HistoryChars,
		VectorEnabled: cfg.VectorEnabled,
		SMTPUser:      cfg.SMTPUser, SMTPPassword: cfg.SMTPPassword,
		TavilyKey:          cfg.TavilyKey,
		PDFFont:            cfg.PDFFont,
		OfficeCommand:      cfg.OfficeCommand,
		SecureCookies:      cfg.SecureCookies,
		HTTPSProxyIP:       cfg.HTTPSProxyIP,
		RegistrationClosed: !cfg.RegistrationEnabled,
		AnalyticsAdmin:     cfg.AnalyticsAdmin,
		FriendName:         cfg.FriendName,
		FriendURL:          cfg.FriendURL,
	}
	if cfg.DeepSeekBYOK {
		app.DeepSeekKeys = platform.NewDeepSeekKeys(nil)
	}
	if err := initialize(ctx, app, cfg.InitDB); err != nil {
		return err
	}
	go app.RunSessionCleanup(ctx)

	router := newRouter(app, cfg.FrontendDir, cfg.DataDir, cfg.ImagesMCPURL)
	server := &http.Server{
		Addr:              cfg.Addr,
		Handler:           cors(router, cfg.CORSOrigins),
		ReadHeaderTimeout: httpReadHeaderTimeout,
		ReadTimeout:       httpReadTimeout,
		IdleTimeout:       httpIdleTimeout,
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
		shutdown, cancel := context.WithTimeout(context.Background(), httpShutdownTimeout)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func initialize(ctx context.Context, app *platform.App, initDB bool) error {
	startup, cancel := context.WithTimeout(ctx, dbStartupTimeout)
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
	}
	if initDB || releaseMigrations == "enabled" {
		if err := dbschema.Migrate(startup, app.DB); err != nil {
			return fmt.Errorf("apply database migrations: %w", err)
		}
	}
	if initDB && app.VectorEnabled {
		if err := materials.InitVector(startup, app); err != nil {
			return fmt.Errorf("initialize pgvector: %w", err)
		}
	}
	if app.AnalyticsAdmin != "" {
		if initDB {
			if _, err := app.DB.ExecContext(startup, dbschema.SiteAnalytics); err != nil {
				return fmt.Errorf("initialize site analytics: %w", err)
			}
		}
		var exists bool
		if err := app.DB.QueryRowContext(startup, `SELECT to_regclass('t_site_visit') IS NOT NULL`).Scan(&exists); err != nil {
			return fmt.Errorf("check site analytics schema: %w", err)
		}
		if !exists {
			return errors.New("STUDY_ANALYTICS_ADMIN requires db/site-analytics.sql when STUDY_INIT_DB=false")
		}
	}
	return nil
}
