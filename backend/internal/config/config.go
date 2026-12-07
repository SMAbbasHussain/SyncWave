package config

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// DefaultGroqModel is Groq's current flagship production text/reasoning model.
	// Note: llama-3.3-70b-versatile was decommissioned for free/dev tiers in Aug 2026.
	DefaultGroqModel = "openai/gpt-oss-120b"
	// DefaultOllamaModel is the default local chat model tag for Ollama.
	DefaultOllamaModel = "qwen3:8b"
)

// DefaultGroqFallbackModels lists current Groq production models tried if the primary
// configured model returns a model-not-found or deprecation error.
var DefaultGroqFallbackModels = []string{
	"openai/gpt-oss-20b",
	"qwen/qwen3.8-27b",
	"llama-3.1-8b-instant",
}

// Config holds all runtime settings for the SyncWave Go backend.
// Every value has a safe local-first default so the server runs out-of-the-box
// without external cloud services.
type Config struct {
	Port               string
	Env                string
	DBPath             string
	UploadDir          string
	StaticDir          string
	JWTSecret          string
	TokenTTL           time.Duration
	ClientURLs         []string
	RateLimitMax       int
	RateLimitWindow    time.Duration
	RecaptchaSecretKey string
	GoogleClientID     string
	GoogleClientSecret string
	GoogleCallbackURL  string
	VAPIDSubject       string
	VAPIDPublicKey     string
	VAPIDPrivateKey    string
	GroqAPIURL         string
	GroqAPIKey         string
	AIModel            string
	OllamaURL          string
	OllamaModel        string
	CacheTTL           time.Duration
	CacheMaxEntries    int
}

// Load reads an optional .env file and environment variables with local defaults.
func Load(envPaths ...string) (*Config, error) {
	if len(envPaths) == 0 {
		envPaths = []string{".env"}
	}
	for _, p := range envPaths {
		_ = loadDotEnv(p)
	}

	dataDir := getEnv("DATA_DIR", "data")
	dbPath := getEnv("DB_PATH", filepath.Join(dataDir, "syncwave.db"))
	uploadDir := getEnv("UPLOAD_DIR", filepath.Join(dataDir, "uploads"))
	staticDir := strings.TrimSpace(os.Getenv("STATIC_DIR"))

	jwtSecret := os.Getenv("JWT_SECRET")
	if strings.TrimSpace(jwtSecret) == "" {
		var err error
		jwtSecret, err = loadOrCreateLocalSecret(filepath.Join(dataDir, ".jwt_secret"))
		if err != nil {
			return nil, err
		}
	}

	rawClients := getEnv("CLIENT_URLS", "http://localhost:3000")
	var clientURLs []string
	for _, u := range strings.Split(rawClients, ",") {
		trimmed := strings.TrimSpace(strings.TrimRight(u, "/"))
		if trimmed != "" {
			clientURLs = append(clientURLs, trimmed)
		}
	}
	if len(clientURLs) == 0 {
		clientURLs = []string{"http://localhost:3000"}
	}

	tokenHours := getEnvInt("TOKEN_TTL_HOURS", 168) // 7 days
	rateMax := getEnvInt("RATE_LIMIT_MAX", 1000)
	rateWindowMins := getEnvInt("RATE_LIMIT_WINDOW_MINS", 15)
	cacheTTLSecs := getEnvInt("CACHE_TTL_SECONDS", 30)
	cacheMax := getEnvInt("CACHE_MAX_ENTRIES", 2048)

	return &Config{
		Port:               getEnv("PORT", "5000"),
		Env:                getEnv("NODE_ENV", getEnv("APP_ENV", "development")),
		DBPath:             dbPath,
		UploadDir:          uploadDir,
		StaticDir:          staticDir,
		JWTSecret:          jwtSecret,
		TokenTTL:           time.Duration(tokenHours) * time.Hour,
		ClientURLs:         clientURLs,
		RateLimitMax:       rateMax,
		RateLimitWindow:    time.Duration(rateWindowMins) * time.Minute,
		RecaptchaSecretKey: strings.TrimSpace(os.Getenv("RECAPTCHA_SECRET_KEY")),
		GoogleClientID:     strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")),
		GoogleClientSecret: strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_SECRET")),
		GoogleCallbackURL:  getEnv("GOOGLE_CALLBACK_URL", "http://localhost:5000/api/auth/google/callback"),
		VAPIDSubject:       strings.TrimSpace(os.Getenv("VAPID_SUBJECT")),
		VAPIDPublicKey:     strings.TrimSpace(os.Getenv("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey:    strings.TrimSpace(os.Getenv("VAPID_PRIVATE_KEY")),
		GroqAPIURL:         getEnv("GROQ_API_URL", getEnv("GROK_API", "https://api.groq.com/openai/v1/chat/completions")),
		GroqAPIKey:         strings.TrimSpace(os.Getenv("GROQ_API_KEY")),
		AIModel:            getEnv("AI_MODEL", getEnv("GROQ_MODEL", DefaultGroqModel)),
		OllamaURL:          strings.TrimSpace(os.Getenv("OLLAMA_URL")),
		OllamaModel:        getEnv("OLLAMA_MODEL", DefaultOllamaModel),
		CacheTTL:           time.Duration(cacheTTLSecs) * time.Second,
		CacheMaxEntries:    cacheMax,
	}, nil
}

// PrimaryClientURL returns the first configured frontend origin.
func (c *Config) PrimaryClientURL() string {
	if len(c.ClientURLs) > 0 {
		return c.ClientURLs[0]
	}
	return "http://localhost:3000"
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
	return scanner.Err()
}

func loadOrCreateLocalSecret(path string) (string, error) {
	if data, err := os.ReadFile(path); err == nil {
		if s := strings.TrimSpace(string(data)); len(s) >= 32 {
			return s, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	secret := hex.EncodeToString(buf)
	if err := os.WriteFile(path, []byte(secret), 0o600); err != nil {
		return "", err
	}
	return secret, nil
}

func getEnv(key, fallback string) string {
	if val := strings.TrimSpace(os.Getenv(key)); val != "" {
		return val
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}
