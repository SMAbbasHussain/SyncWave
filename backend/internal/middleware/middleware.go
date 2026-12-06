package middleware

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"syncwave/backend/internal/store"
)

type ctxKey string

const (
	ctxUserID    ctxKey = "userID"
	ctxTokenRaw  ctxKey = "tokenRaw"
	ctxTokenExp  ctxKey = "tokenExp"
)

// Claims defines the JWT claims payload compatible with SyncWave tokens.
type Claims struct {
	UserID string `json:"userId"`
	jwt.RegisteredClaims
}

// AuthManager issues, verifies, and revokes HS256 JWT tokens with a zero-DB hot path.
type AuthManager struct {
	secret []byte
	ttl    time.Duration
	store  *store.Store

	mu          sync.RWMutex
	revoked     map[string]time.Time // tokenHash -> expiresAt
	activeUsers map[string]time.Time // userID -> verifiedUntil
}

func NewAuthManager(secret string, ttl time.Duration, st *store.Store) *AuthManager {
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	am := &AuthManager{
		secret:      []byte(secret),
		ttl:         ttl,
		store:       st,
		revoked:     make(map[string]time.Time),
		activeUsers: make(map[string]time.Time),
	}
	if st != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if existing, err := st.ListActiveRevokedTokens(ctx); err == nil {
			am.revoked = existing
		}
		cancel()
	}
	return am
}

// GenerateToken mints a signed JWT with expiration and unique ID.
func (a *AuthManager) GenerateToken(userID string) (string, error) {
	now := time.Now().UTC()
	claims := Claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			ID:        store.NewID(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(a.ttl)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString(a.secret)
}

// VerifyToken validates signature, algorithm, expiration, and revocation status.
func (a *AuthManager) VerifyToken(ctx context.Context, rawToken string) (*Claims, error) {
	clean := strings.TrimSpace(rawToken)
	if strings.HasPrefix(strings.ToLower(clean), "bearer ") {
		clean = strings.TrimSpace(clean[7:])
	}
	if clean == "" {
		return nil, errors.New("missing token")
	}

	parsed, err := jwt.ParseWithClaims(clean, &Claims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok || t.Method.Alg() != jwt.SigningMethodHS256.Alg() {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return a.secret, nil
	})
	if err != nil || !parsed.Valid {
		return nil, errors.New("invalid or expired token")
	}

	claims, ok := parsed.Claims.(*Claims)
	if !ok || claims.UserID == "" {
		return nil, errors.New("invalid token claims")
	}

	hash := HashToken(clean)
	a.mu.RLock()
	_, isRevoked := a.revoked[hash]
	a.mu.RUnlock()
	if isRevoked {
		return nil, errors.New("token has been revoked")
	}
	return claims, nil
}

// Revoke adds the token's SHA-256 hash to both the in-memory set and persistent SQLite denylist.
func (a *AuthManager) Revoke(ctx context.Context, rawToken string, exp time.Time) error {
	if rawToken == "" {
		return nil
	}
	if exp.IsZero() {
		exp = time.Now().UTC().Add(a.ttl)
	}
	hash := HashToken(rawToken)
	a.mu.Lock()
	a.revoked[hash] = exp
	a.mu.Unlock()
	if a.store == nil {
		return nil
	}
	return a.store.RevokeToken(ctx, hash, exp)
}

// PruneMemory removes expired entries from the in-memory revocation and user caches.
func (a *AuthManager) PruneMemory() {
	now := time.Now().UTC()
	a.mu.Lock()
	for k, exp := range a.revoked {
		if exp.Before(now) {
			delete(a.revoked, k)
		}
	}
	for k, exp := range a.activeUsers {
		if exp.Before(now) {
			delete(a.activeUsers, k)
		}
	}
	a.mu.Unlock()
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

// RequireAuth is the single unified JWT middleware used by all protected routes.
func (a *AuthManager) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := extractBearerToken(r)
		if token == "" {
			WriteError(w, http.StatusUnauthorized, "Authentication required")
			return
		}
		claims, err := a.VerifyToken(r.Context(), token)
		if err != nil {
			WriteError(w, http.StatusUnauthorized, "Invalid or expired token")
			return
		}
		if a.store != nil {
			now := time.Now().UTC()
			a.mu.RLock()
			until, cached := a.activeUsers[claims.UserID]
			a.mu.RUnlock()
			if !cached || now.After(until) {
				if _, err := a.store.GetUserByID(r.Context(), claims.UserID); err != nil {
					WriteError(w, http.StatusUnauthorized, "User not found")
					return
				}
				a.mu.Lock()
				a.activeUsers[claims.UserID] = now.Add(60 * time.Second)
				a.mu.Unlock()
			}
		}

		ctx := context.WithValue(r.Context(), ctxUserID, claims.UserID)
		ctx = context.WithValue(ctx, ctxTokenRaw, token)
		if claims.ExpiresAt != nil {
			ctx = context.WithValue(ctx, ctxTokenExp, claims.ExpiresAt.Time)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func extractBearerToken(r *http.Request) string {
	if auth := r.Header.Get("Authorization"); auth != "" {
		if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			return strings.TrimSpace(auth[7:])
		}
		return strings.TrimSpace(auth)
	}
	if q := r.URL.Query().Get("token"); q != "" {
		return strings.TrimSpace(q)
	}
	return ""
}

// UserIDFromContext returns the authenticated user ID attached by RequireAuth.
func UserIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(ctxUserID).(string)
	return v
}

// TokenFromContext returns the raw bearer token and expiry attached by RequireAuth.
func TokenFromContext(ctx context.Context) (string, time.Time) {
	raw, _ := ctx.Value(ctxTokenRaw).(string)
	exp, _ := ctx.Value(ctxTokenExp).(time.Time)
	return raw, exp
}

// SecurityHeaders adds hardened HTTP response headers.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-XSS-Protection", "0")
		h.Set("Cross-Origin-Resource-Policy", "cross-origin")
		next.ServeHTTP(w, r)
	})
}

// CORS configures origin allowlisting with credentials and caching headers.
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[strings.TrimRight(strings.TrimSpace(o), "/")] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := strings.TrimRight(r.Header.Get("Origin"), "/")
			if origin != "" && (allowed[origin] || allowed["*"] || isLocalOrigin(origin)) {
				h := w.Header()
				h.Set("Access-Control-Allow-Origin", origin)
				h.Set("Vary", "Origin")
				h.Set("Access-Control-Allow-Credentials", "true")
				h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, If-None-Match, X-Requested-With")
				h.Set("Access-Control-Expose-Headers", "ETag, X-Cache, X-RateLimit-Remaining")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func isLocalOrigin(origin string) bool {
	return strings.HasPrefix(origin, "http://localhost:") ||
		strings.HasPrefix(origin, "http://127.0.0.1:") ||
		origin == "http://localhost" ||
		origin == "http://127.0.0.1"
}

// RateLimiter implements a bounded per-IP fixed-window rate limiter.
type RateLimiter struct {
	mu      sync.Mutex
	max     int
	window  time.Duration
	buckets map[string]*bucket
	lastGC  time.Time
}

type bucket struct {
	count   int
	resetAt time.Time
}

func NewRateLimiter(max int, window time.Duration) *RateLimiter {
	if max <= 0 {
		max = 1000
	}
	if window <= 0 {
		window = 15 * time.Minute
	}
	return &RateLimiter{
		max:     max,
		window:  window,
		buckets: make(map[string]*bucket),
		lastGC:  time.Now(),
	}
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip WebSocket upgrades and static uploads.
		if strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || strings.HasPrefix(r.URL.Path, "/uploads/") {
			next.ServeHTTP(w, r)
			return
		}

		ip := ClientIP(r)
		now := time.Now()

		rl.mu.Lock()
		if now.Sub(rl.lastGC) > rl.window {
			for k, b := range rl.buckets {
				if now.After(b.resetAt) {
					delete(rl.buckets, k)
				}
			}
			rl.lastGC = now
		}

		b, ok := rl.buckets[ip]
		if !ok || now.After(b.resetAt) {
			b = &bucket{count: 0, resetAt: now.Add(rl.window)}
			rl.buckets[ip] = b
		}
		b.count++
		remaining := rl.max - b.count
		exceeded := b.count > rl.max
		rl.mu.Unlock()

		if remaining < 0 {
			remaining = 0
		}
		w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", remaining))
		if exceeded {
			WriteError(w, http.StatusTooManyRequests, "Too many requests from this IP, please try again later")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ClientIP extracts a clean remote IP from the request.
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if first != "" {
			return first
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

// Gzip lazily compresses responses when the client accepts gzip, excluding WS, SSE, 204, and 304.
func Gzip(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") ||
			strings.EqualFold(r.Header.Get("Upgrade"), "websocket") ||
			strings.HasSuffix(r.URL.Path, "/stream") {
			next.ServeHTTP(w, r)
			return
		}
		grw := &gzipResponseWriter{ResponseWriter: w}
		defer grw.close()
		next.ServeHTTP(grw, r)
	})
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz          *gzip.Writer
	wroteHeader bool
	skipGzip    bool
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	if g.wroteHeader {
		return
	}
	g.wroteHeader = true
	if code == http.StatusNoContent || code == http.StatusNotModified || code < 200 {
		g.skipGzip = true
		g.ResponseWriter.WriteHeader(code)
		return
	}
	g.Header().Set("Content-Encoding", "gzip")
	g.Header().Add("Vary", "Accept-Encoding")
	g.Header().Del("Content-Length")
	g.ResponseWriter.WriteHeader(code)
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if !g.wroteHeader {
		g.WriteHeader(http.StatusOK)
	}
	if g.skipGzip {
		return g.ResponseWriter.Write(b)
	}
	if g.gz == nil {
		gz, err := gzip.NewWriterLevel(g.ResponseWriter, gzip.BestSpeed)
		if err != nil {
			g.skipGzip = true
			return g.ResponseWriter.Write(b)
		}
		g.gz = gz
	}
	return g.gz.Write(b)
}

func (g *gzipResponseWriter) Flush() {
	if g.gz != nil {
		_ = g.gz.Flush()
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (g *gzipResponseWriter) close() {
	if g.gz != nil {
		_ = g.gz.Close()
	}
}

// Recover catches panics and returns a clean JSON 500 error.
func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic recovered", "panic", rec, "method", r.Method, "path", r.URL.Path)
				WriteError(w, http.StatusInternalServerError, "Internal Server Error")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// WriteJSON serializes v as JSON with the given HTTP status code.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"Failed to encode response"}`))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

// CachedJSON stores pre-encoded JSON bytes and their precomputed weak ETag for zero-allocation cache hits.
type CachedJSON struct {
	Body []byte
	ETag string
}

// EncodeCachedJSON marshals v once and precomputes its weak ETag.
func EncodeCachedJSON(v any) (*CachedJSON, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	return &CachedJSON{
		Body: data,
		ETag: `W/"` + hex.EncodeToString(sum[:12]) + `"`,
	}, nil
}

// WriteCachedJSON serves a pre-encoded JSON entry with ETag 304 support and zero JSON re-marshaling.
func WriteCachedJSON(w http.ResponseWriter, r *http.Request, status int, entry *CachedJSON) {
	w.Header().Set("ETag", entry.ETag)
	w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
	if inm := strings.TrimSpace(r.Header.Get("If-None-Match")); inm == entry.ETag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(entry.Body)
}

// WriteJSONWithETag computes a weak ETag for cacheable GET responses and returns
// 304 Not Modified when the client's If-None-Match header matches.
func WriteJSONWithETag(w http.ResponseWriter, r *http.Request, status int, v any) {
	entry, err := EncodeCachedJSON(v)
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "Failed to encode response")
		return
	}
	WriteCachedJSON(w, r, status, entry)
}

// WriteError returns a consistent JSON error body compatible with both error and message readers.
func WriteError(w http.ResponseWriter, status int, msg string) {
	WriteJSON(w, status, map[string]any{
		"success": false,
		"error":   msg,
		"message": msg,
	})
}

// DecodeJSON decodes a bounded JSON request body (max 10MB for image data URIs).
func DecodeJSON(r *http.Request, dst any) error {
	limited := io.LimitReader(r.Body, 10<<20)
	dec := json.NewDecoder(limited)
	return dec.Decode(dst)
}
