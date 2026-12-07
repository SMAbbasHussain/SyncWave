package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_LocalDefaultsAndDotEnv(t *testing.T) {
	tmp := t.TempDir()
	envFile := filepath.Join(tmp, ".env")
	if err := os.WriteFile(envFile, []byte("PORT=6123\nCLIENT_URLS=http://localhost:3000, http://127.0.0.1:3000/\n"), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	t.Setenv("DATA_DIR", filepath.Join(tmp, "data"))
	t.Setenv("PORT", "")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("CLIENT_URLS", "")
	os.Unsetenv("PORT")
	os.Unsetenv("JWT_SECRET")
	os.Unsetenv("CLIENT_URLS")

	cfg, err := Load(envFile)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.Port != "6123" {
		t.Fatalf("expected port 6123, got %s", cfg.Port)
	}
	if len(cfg.ClientURLs) != 2 || cfg.ClientURLs[1] != "http://127.0.0.1:3000" {
		t.Fatalf("unexpected client URLs: %#v", cfg.ClientURLs)
	}
	if len(cfg.JWTSecret) < 32 {
		t.Fatalf("expected auto-generated local JWT secret >= 32 chars, got len=%d", len(cfg.JWTSecret))
	}

	// Re-loading should reuse the persisted local secret.
	os.Unsetenv("JWT_SECRET")
	cfg2, err := Load(envFile)
	if err != nil {
		t.Fatalf("second Load failed: %v", err)
	}
	if cfg2.JWTSecret != cfg.JWTSecret {
		t.Fatalf("expected persisted local JWT secret to remain stable across restarts")
	}
	if cfg.AIModel != DefaultGroqModel {
		t.Fatalf("expected default AIModel %q, got %q", DefaultGroqModel, cfg.AIModel)
	}
	if cfg.OllamaModel != DefaultOllamaModel {
		t.Fatalf("expected default OllamaModel %q, got %q", DefaultOllamaModel, cfg.OllamaModel)
	}
}

func TestLoad_AIModelAliases(t *testing.T) {
	tmp := t.TempDir()
	envFile := filepath.Join(tmp, ".env")
	content := "GROQ_MODEL=qwen/qwen3.8-27b\nGROQ_API_URL=https://custom.groq.local/v1/chat/completions\nOLLAMA_MODEL=gemma3:4b\n"
	if err := os.WriteFile(envFile, []byte(content), 0o600); err != nil {
		t.Fatalf("write env: %v", err)
	}

	t.Setenv("DATA_DIR", filepath.Join(tmp, "data"))
	for _, k := range []string{"AI_MODEL", "GROQ_MODEL", "GROQ_API_URL", "GROK_API", "OLLAMA_MODEL"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}

	cfg, err := Load(envFile)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.AIModel != "qwen/qwen3.8-27b" {
		t.Fatalf("expected GROQ_MODEL alias to populate AIModel, got %q", cfg.AIModel)
	}
	if cfg.GroqAPIURL != "https://custom.groq.local/v1/chat/completions" {
		t.Fatalf("expected GROQ_API_URL override, got %q", cfg.GroqAPIURL)
	}
	if cfg.OllamaModel != "gemma3:4b" {
		t.Fatalf("expected OLLAMA_MODEL override, got %q", cfg.OllamaModel)
	}
}
