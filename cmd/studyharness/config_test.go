package main

import (
	"os"
	"strings"
	"testing"
)

func TestLoadConfigUsesLocalEnv(t *testing.T) {
	setConfigTestDatabase(t)
	if err := os.Unsetenv("DATABASE_URL"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STUDY_ADDR", "")
	t.Setenv("PORT", "9011")
	t.Setenv("TAVILY_API_KEY", "")
	t.Setenv("STUDY_PDF_FONT", "")
	if err := os.Unsetenv("STUDY_PDF_FONT"); err != nil {
		t.Fatal(err)
	}

	const dsn = "postgres://config-test@localhost/test?sslmode=disable"
	const font = `C:\Fonts\$test.ttf`
	content := "\ufeff# 本地配置\r\n\r\nDATABASE_URL=\"" + dsn +
		"\"\r\nPORT=9010\r\nTAVILY_API_KEY=test-key\r\nSTUDY_PDF_FONT='" + font + "'\r\n"
	if err := os.WriteFile(".env", []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DatabaseURL != dsn || cfg.PDFFont != font {
		t.Error("expected unset environment variables to use the .env values")
	}
	if cfg.Addr != ":9011" || cfg.TavilyKey != "" {
		t.Error("expected process variables to take precedence, including explicit empty values")
	}
}

func TestLoadConfigReportsInvalidLocalEnvWithoutValue(t *testing.T) {
	setConfigTestDatabase(t)
	const invalid = "# 本地配置\nAI_API_KEY=\"value-to-keep-private\n"
	if err := os.WriteFile(".env", []byte(invalid), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := loadConfig()
	if err == nil || !strings.Contains(err.Error(), ".env 第 2 行") ||
		strings.Contains(err.Error(), "value-to-keep-private") {
		t.Errorf("expected a line-specific error without a configuration value, got %v", err)
	}
}

func TestLoadConfigAddressPrecedence(t *testing.T) {
	setConfigTestDatabase(t)
	for _, test := range []struct {
		name, addr, port, want string
	}{
		{name: "default", want: ":8123"},
		{name: "platform port", port: " 9000 ", want: ":9000"},
		{name: "explicit address", addr: "127.0.0.1:9001", port: "9000", want: "127.0.0.1:9001"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("STUDY_ADDR", test.addr)
			t.Setenv("PORT", test.port)
			cfg, err := loadConfig()
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Addr != test.want {
				t.Errorf("listen address = %q, want %q", cfg.Addr, test.want)
			}
			if !cfg.InitDB || cfg.VectorEnabled || !cfg.DeepSeekBYOK || cfg.SecureCookies || !cfg.RegistrationEnabled ||
				cfg.HTTPSProxyIP.IsValid() || cfg.HistoryChars != 8000 {
				t.Error("unexpected startup defaults")
			}
		})
	}
}

func TestLoadConfigRejectsInvalidEnvironment(t *testing.T) {
	setConfigTestDatabase(t)
	for _, test := range []struct {
		name, value string
	}{
		{"DATABASE_URL", ""},
		{"STUDY_INIT_DB", "invalid"},
		{"STUDY_PGVECTOR_ENABLED", "invalid"},
		{"STUDY_DEEPSEEK_BYOK", "invalid"},
		{"STUDY_SECURE_COOKIES", "invalid"},
		{"STUDY_REGISTRATION_ENABLED", "invalid"},
		{"STUDY_HTTPS_PROXY_IP", "127.0.0.1:443"},
		{"STUDY_HISTORY_CHARS", "0"},
		{"STUDY_HISTORY_CHARS", "many"},
	} {
		t.Run(test.name+"="+test.value, func(t *testing.T) {
			t.Setenv(test.name, test.value)
			_, err := loadConfig()
			if err == nil || !strings.Contains(err.Error(), test.name) {
				t.Errorf("want validation error for %s, got %v", test.name, err)
			}
		})
	}
}

func TestLoadConfigAIProviderFallbacks(t *testing.T) {
	setConfigTestDatabase(t)
	for _, name := range []string{
		"DASHSCOPE_BASE_URL", "DASHSCOPE_API_KEY", "DEEPSEEK_API_KEY",
		"AI_BASE_URL", "AI_API_KEY", "AI_CHAT_MODEL",
		"AI_EMBEDDING_BASE_URL", "AI_EMBEDDING_API_KEY", "AI_EMBEDDING_MODEL",
	} {
		t.Setenv(name, "")
	}
	t.Setenv("DASHSCOPE_BASE_URL", "https://dashscope.example/v1")
	t.Setenv("DASHSCOPE_API_KEY", "dashscope-test-key")
	t.Setenv("DEEPSEEK_API_KEY", "deepseek-test-key")
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AI.BaseURL != "https://api.deepseek.com/v1" || cfg.AI.APIKey != "deepseek-test-key" ||
		cfg.AI.Model != "deepseek-flash" || cfg.AI.EmbeddingURL != "https://dashscope.example/v1" ||
		cfg.AI.EmbeddingKey != "dashscope-test-key" {
		t.Error("expected DeepSeek for chat and DashScope for embeddings")
	}

	t.Setenv("DASHSCOPE_API_KEY", "")
	t.Setenv("AI_BASE_URL", "https://models.example/v1")
	t.Setenv("AI_API_KEY", "compatible-test-key")
	t.Setenv("AI_CHAT_MODEL", "compatible-model")
	cfg, err = loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AI.BaseURL != "https://models.example/v1" || cfg.AI.APIKey != "compatible-test-key" ||
		cfg.AI.Model != "compatible-model" || cfg.AI.EmbeddingURL != cfg.AI.BaseURL ||
		cfg.AI.EmbeddingKey != cfg.AI.APIKey {
		t.Error("expected the single compatible service to supply chat and embeddings")
	}
}

func setConfigTestDatabase(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("DATABASE_URL", "postgres://config-test@localhost/test")
	for _, name := range []string{
		"STUDY_INIT_DB", "STUDY_PGVECTOR_ENABLED", "STUDY_DEEPSEEK_BYOK",
		"STUDY_SECURE_COOKIES", "STUDY_REGISTRATION_ENABLED", "STUDY_HTTPS_PROXY_IP", "STUDY_HISTORY_CHARS",
	} {
		t.Setenv(name, "")
	}
}
