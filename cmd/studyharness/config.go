package main

import (
	"errors"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/LCZcoding/StudyHarness-go/internal/configenv"
	"github.com/LCZcoding/StudyHarness-go/internal/platform"
)

const (
	dbMaxOpenConns    = 16
	dbMaxIdleConns    = 8
	dbConnMaxIdleTime = 5 * time.Minute
	dbStartupTimeout  = 30 * time.Second

	httpReadHeaderTimeout = 10 * time.Second
	httpReadTimeout       = 30 * time.Second
	httpIdleTimeout       = 90 * time.Second
	httpShutdownTimeout   = 15 * time.Second
)

// Config 保存 StudyHarness 启动时读取并校验后的配置。
type Config struct {
	DatabaseURL   string
	InitDB        bool
	VectorEnabled bool

	Addr                string
	CORSOrigins         string
	SecureCookies       bool
	HTTPSProxyIP        netip.Addr
	RegistrationEnabled bool
	FrontendDir         string
	AnalyticsAdmin      string
	FriendName          string
	FriendURL           string

	DeepSeekBYOK           bool
	AI                     platform.Client
	HistoryChars           int
	SMTPUser, SMTPPassword string
	TavilyKey              string
	DataDir                string
	ImagesMCPURL           string
	PDFFont                string
	OfficeCommand          string
}

func loadConfig() (Config, error) {
	local, err := configenv.Load(".env")
	if err != nil {
		return Config{}, err
	}
	cfg := Config{DatabaseURL: local.Get("DATABASE_URL")}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}

	if cfg.InitDB, err = local.Bool("STUDY_INIT_DB", true); err != nil {
		return Config{}, err
	}
	if cfg.VectorEnabled, err = local.Bool("STUDY_PGVECTOR_ENABLED", false); err != nil {
		return Config{}, err
	}
	if cfg.DeepSeekBYOK, err = local.Bool("STUDY_DEEPSEEK_BYOK", true); err != nil {
		return Config{}, err
	}
	if cfg.SecureCookies, err = local.Bool("STUDY_SECURE_COOKIES", false); err != nil {
		return Config{}, err
	}
	if cfg.RegistrationEnabled, err = local.Bool("STUDY_REGISTRATION_ENABLED", true); err != nil {
		return Config{}, err
	}
	if raw := strings.TrimSpace(local.Get("STUDY_HTTPS_PROXY_IP")); raw != "" {
		cfg.HTTPSProxyIP, err = netip.ParseAddr(raw)
		if err != nil {
			return Config{}, errors.New("STUDY_HTTPS_PROXY_IP 需要反向代理连接 Go 时的 IP 地址")
		}
	}
	cfg.HistoryChars, err = strconv.Atoi(local.Text("STUDY_HISTORY_CHARS", "8000"))
	if err != nil || cfg.HistoryChars < 1 {
		return Config{}, errors.New("STUDY_HISTORY_CHARS must be a positive integer")
	}

	// 完整监听地址优先，只有未配置地址时才使用平台注入的 PORT。
	cfg.Addr = local.Text("STUDY_ADDR", ":"+local.Text("PORT", "8123"))
	cfg.CORSOrigins = local.Text("STUDY_CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")
	cfg.FrontendDir = local.Text("STUDY_FRONTEND_DIR", "ai-agent-frontend/dist")
	cfg.AnalyticsAdmin = strings.TrimSpace(local.Get("STUDY_ANALYTICS_ADMIN"))
	const notesURL = "https://www.bitfoundrynest.xyz/notes"
	cfg.FriendURL = local.Text("STUDY_FRIEND_URL", notesURL)
	if cfg.FriendURL != "" {
		link, parseErr := url.Parse(cfg.FriendURL)
		if parseErr != nil || link.Scheme != "https" || link.Hostname() == "" || link.User != nil {
			return Config{}, errors.New("STUDY_FRIEND_URL 必须是完整的 HTTPS 网址")
		}
		cfg.FriendName = local.Text("STUDY_FRIEND_NAME", strings.TrimPrefix(link.Hostname(), "www."))
		if cfg.FriendURL == notesURL {
			cfg.FriendName = local.Text("STUDY_FRIEND_NAME", "Notes 学习笔记站")
		}
	}
	cfg.DataDir = local.Text("STUDY_DATA_DIR", "data")
	cfg.ImagesMCPURL = local.Get("STUDY_IMAGES_MCP_URL")
	cfg.PDFFont = local.Get("STUDY_PDF_FONT")
	cfg.OfficeCommand = local.Text("STUDY_SOFFICE", "soffice")
	cfg.SMTPUser = local.Get("STUDY_SMTP_USER")
	cfg.SMTPPassword = local.Get("STUDY_SMTP_PASSWORD")
	cfg.TavilyKey = local.Get("TAVILY_API_KEY")
	cfg.AI = aiConfig(local)
	return cfg, nil
}

func aiConfig(local configenv.Values) platform.Client {
	dashScopeURL := local.Text("DASHSCOPE_BASE_URL", "https://dashscope.aliyuncs.com/compatible-mode/v1")
	dashScopeKey := local.Get("DASHSCOPE_API_KEY")
	chatURL, chatKey, chatModel := dashScopeURL, dashScopeKey, "qwen-plus"
	if key := local.Get("DEEPSEEK_API_KEY"); key != "" {
		chatURL, chatKey, chatModel = "https://api.deepseek.com/v1", key, "deepseek-flash"
	}
	chatURL = local.Text("AI_BASE_URL", chatURL)
	chatKey = local.Text("AI_API_KEY", chatKey)
	embURL := local.Text("AI_EMBEDDING_BASE_URL", dashScopeURL)
	embKey := local.Text("AI_EMBEDDING_API_KEY", dashScopeKey)
	// 沿用单服务配置的回退规则，让兼容服务同时提供对话和向量化。
	if local.Get("AI_BASE_URL") != "" && local.Get("AI_EMBEDDING_BASE_URL") == "" && dashScopeKey == "" {
		embURL, embKey = chatURL, chatKey
	}
	return platform.Client{
		BaseURL: chatURL, APIKey: chatKey, Model: local.Text("AI_CHAT_MODEL", chatModel),
		EmbeddingURL: embURL, EmbeddingKey: embKey,
		EmbeddingModel: local.Text("AI_EMBEDDING_MODEL", "text-embedding-v3"), EmbeddingDims: 1024,
	}
}
