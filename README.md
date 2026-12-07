# SyncWave

**SyncWave** is a self-contained, local-first real-time messaging platform built around a single **Go 1.27** HTTP/WebSocket binary with embedded **SQLite (WAL)** storage and a **React 19** client backed by two-tier **IndexedDB** local caching.

It runs completely offline out of the box—requiring no external database server, cloud object store, font CDN, or third-party API key—while optionally supporting local [Ollama](https://ollama.com) models, Groq inference, Google OAuth 2.0, reCAPTCHA, and Web Push VAPID notifications when configured.

---

## Core Capabilities

- **Private 1:1 Messaging**: Friend-gated direct chats with single-query conversation aggregation, unread counters, read receipts, emoji reactions, delete-for-me / unsend-for-everyone, per-user notification muting, disappearing message TTLs, and real-time typing indicators.
- **Role-Based Group Chats**: Multi-member rooms with `admin`/`member` roles, join requests, admin-only posting mode, invite controls, pinned messages, mentions, per-user mutes, and message deletion/reactions.
- **Privacy-Isolated Anonymous Topic Rooms**: Ephemeral topic rooms categorized by interest where real user IDs and usernames are never broadcast. Each participant receives a deterministic room-scoped HMAC-SHA256 opaque `senderToken` and generated alias (e.g., `Midnight Fox #42`), recent history lives strictly in a 50-message in-memory ring buffer, and temporary rooms auto-delete once the last participant leaves.
- **Local-First AI Assistant**: Built-in local assistant supporting both standard JSON completions (`POST /api/ai/complete`) and Server-Sent Events streaming (`POST /api/ai/complete/stream`) with persisted per-user conversation history. Automatically upgrades to local **Ollama** (`OLLAMA_URL`) or **Groq** (`GROQ_API_KEY`) when configured.
- **Zero-Dependency Local Operation**: Auto-generates and persists a 256-bit local JWT signing secret (`data/.jwt_secret`), embeds SQLite via pure-Go `modernc.org/sqlite` (`CGO_ENABLED=0`), stores uploaded images locally with SHA-256 content addressing, uses system font stacks with zero external requests, and can serve the built React SPA directly from the Go binary (`STATIC_DIR`).

---

## Architecture

```mermaid
flowchart LR
    subgraph Browser["Browser Client (React 19)"]
        UI["Dashboard / ChatScreen / Modals"]
        Cache["localCache.js (L1 Map + L2 IndexedDB)"]
        API["apiClient.js (ETag If-None-Match SWR)"]
        WSClient["realtimeClient.js (Native WebSocket + Backoff)"]
        UI --> Cache
        UI --> API
        UI --> WSClient
        API --> Cache
    end

    subgraph Server["Go Single Binary (backend/cmd/server)"]
        MW["Middleware: Recover -> SecurityHeaders -> CORS -> RateLimit -> Lazy Gzip"]
        Auth["AuthManager (Zero-DB JWT Hot Path + Revocation Set)"]
        Handlers["HTTP Handlers (net/http ServeMux)"]
        MemCache["Bounded LRU+TTL Cache (Pre-Encoded JSON + Weak ETag)"]
        Hub["WebSocket Hub (Presence, Typing, Isolated Anon Rooms)"]
        Worker["Maintenance Loop (1m TTL Purge & Token Pruning)"]
        Store["SQLite WAL Store (modernc.org/sqlite, 22 Tables)"]
        Media["LocalMediaStore (SHA-256 Content-Addressed Uploads)"]
        SPA["Optional SPA Static File Server (STATIC_DIR)"]

        MW --> Handlers
        Handlers --> Auth
        Handlers --> MemCache
        Handlers --> Store
        Handlers --> Media
        Handlers --> Hub
        Handlers --> SPA
        Hub --> Store
        Hub -. "Presence Invalidation" .-> MemCache
        Worker --> Store
        Worker --> Auth
    end

    API -- "HTTP/JSON + ETag + Gzip" --> MW
    WSClient -- "GET /ws?token=..." --> Hub
```

### Request Middleware Pipeline

Every HTTP request passes through the middleware stack in outer-to-inner order ([`backend/internal/handlers/router.go`](backend/internal/handlers/router.go)):

1. **Recover**: Catches panics, logs stack traces via `log/slog`, and returns clean JSON `500` responses.
2. **SecurityHeaders**: Sets `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `X-XSS-Protection: 0`, and `Cross-Origin-Resource-Policy: cross-origin`.
3. **CORS**: Strict origin allowlist (`CLIENT_URLS`) with automatic `localhost`/`127.0.0.1` handling and exposed `ETag`, `X-Cache`, and `X-RateLimit-Remaining` headers.
4. **RateLimiter**: Bounded per-IP fixed-window limiter (`RATE_LIMIT_MAX` / `RATE_LIMIT_WINDOW_MINS`), automatically bypassing WebSocket upgrades and `/uploads/*`.
5. **Lazy Gzip**: Lazily compresses responses when accepted by the client while excluding WebSocket upgrades, SSE streams, and `1xx`/`204`/`304` responses (preventing empty-body trailer corruption).
6. **StripTrailingSlash**: Normalizes trailing slashes before routing through Go's standard `http.ServeMux`.

---

## Repository Layout

```text
SyncWave/
├── .github/workflows/
│   └── deploy-server.yml            # CI/CD: Go backend race tests + arm64 deploy to big-arm
├── backend/
│   ├── cmd/server/
│   │   └── main.go                  # Server wiring, HTTP timeouts, 1m maintenance worker, graceful SIGTERM shutdown
│   ├── internal/
│   │   ├── cache/                   # Thread-safe bounded LRU + TTL cache with prefix invalidation & hit/miss stats
│   │   ├── config/                  # .env loader, local defaults, auto-persisted 256-bit JWT secret
│   │   ├── handlers/                # REST handlers, SSE AI streaming, SPA fallback, E2E tests & benchmarks
│   │   ├── middleware/              # JWT auth + revocation set, pre-encoded CachedJSON/ETag, lazy gzip, rate limit
│   │   ├── models/                  # JSON wire structs shared across stores, handlers, and WebSocket events
│   │   ├── realtime/                # Native WebSocket hub, multi-device presence, typing, HMAC anonymous rooms
│   │   ├── storage/                 # SHA-256 content-addressed image store with magic-byte validation
│   │   └── store/                   # Pure-Go SQLite WAL schema (22 tables), single-query aggregations, transactions
│   ├── .env.example                 # Documented optional environment variables
│   └── go.mod
├── frontend/
│   ├── public/                      # Static assets, manifest, service worker (zero external font/CDN links)
│   └── src/
│       ├── components/              # Dashboard, ChatScreen, PrivateChats, Groups, AnonymousGroups, Friends, Settings
│       ├── services/
│       │   ├── apiClient.js         # Same-origin/dev API resolver, ETag stale-while-revalidate, media URL helper
│       │   ├── friendService.js     # Friend request & block API wrapper with cache invalidation
│       │   ├── localCache.js        # Two-tier L1 Map + L2 IndexedDB cache, per-user scoping, unsent draft storage
│       │   └── realtimeClient.js    # Native WebSocket client with exponential backoff, heartbeat & send queue
│       └── styles/                  # Responsive desktop/tablet/mobile CSS (master-detail <= 900px)
└── README.md
```

---

## Caching, Persistence & Real-Time Design

### Server-Side Caching & Auth Hot Path
- **Pre-Encoded `CachedJSON`**: Hot read endpoints (`/api/users/me`, `/api/friends`, `/api/chat/messages/allconversations`, `/api/groups`) serialize once into immutable JSON bytes paired with a SHA-256 weak ETag (`W/"..."`). Cache hits bypass SQLite and `encoding/json` entirely, serving `X-Cache: HIT` or `304 Not Modified`.
- **Presence-Driven Invalidation**: `Hub.OnPresenceChange` invalidates affected user profiles, friend lists, and conversation list prefixes whenever a user transitions online/offline across devices.
- **Zero-DB Auth Verification**: `AuthManager` keeps an in-memory revoked-token set synced with SQLite's `revoked_tokens` table plus a short-TTL user verification cache, avoiding per-request DB lookups while ensuring immediate revocation on logout (persisted across restarts).

### Browser Local Caching (`frontend/src/services/localCache.js`)
- **Two-Tier Store (`syncwave_local_cache_v1`)**: Synchronous L1 `Map` backed by persistent L2 `IndexedDB` (with automatic `localStorage` fallback when `indexedDB` is unavailable).
- **Per-User Isolation**: Every cache key is prefixed with the active user's `_id` and cleared cleanly on logout to prevent cross-account data bleed on shared browsers.
- **Stale-While-Revalidate + `If-None-Match`**: `cachedGet()` hydrates UI state immediately from local cache, revalidates in the background using the stored `ETag`, updates on `200`, and refreshes TTL on `304`.
- **Local Draft Persistence**: Unsent message inputs are saved per chat target so switching conversations or reloading never drops typed text.

### Embedded SQLite & Content-Addressed Uploads
- **SQLite Pragmas**: Configured with `journal_mode=WAL`, `foreign_keys=ON`, `busy_timeout=5000`, `synchronous=NORMAL`, and `temp_store=MEMORY` with serialized write pooling to eliminate `SQLITE_BUSY` errors.
- **Schema (22 Tables)**: `users`, `login_attempts`, `revoked_tokens`, `user_blocks`, `friendships`, `friend_requests`, `chats`, `chat_user_settings`, `messages`, `message_deletions`, `message_reactions`, `groups`, `group_members`, `group_join_requests`, `group_messages`, `group_message_deletions`, `group_message_reads`, `group_message_reactions`, `group_pinned_messages`, `anonymous_groups`, `ai_messages`, and `push_subscriptions`.
- **Media Storage**: Base64 or binary image uploads (JPEG, PNG, GIF, WebP) are sniffed via magic bytes, hashed with SHA-256 for automatic deduplication, written atomically to `UPLOAD_DIR`, and served from `GET /uploads/{filename}` with `Cache-Control: public, max-age=31536000, immutable` and `Content-Security-Policy: default-src 'none'; img-src 'self'; sandbox`.

### Native WebSocket Protocol (`GET /ws`)
- **Authentication**: Pass JWT via `?token=<jwt>` query parameter or `Authorization: Bearer <jwt>` header.
- **Wire Envelope**: All frames use `{ "event": "<name>", "data": <payload> }`, 25s server pings / 60s pong deadlines, 64 KB max frame size, and a bounded 128-frame per-client buffer so slow consumers never stall broadcasts.
- **Client → Server Events**: `ping`, `typing` (`private` | `group` | `anonymousGroup`), `joinAnonymousGroup`, `leaveAnonymousGroup`.
- **Server → Client Events**: `connected`, `pong`, `userStatus`, `typing`, `newMessage`, `messagesRead`, `messageDeleted`, `messageReaction`, `newGroupMessage`, `groupMessageDeleted`, `groupMessageReaction`, `anonymousIdentity`, `anonymousGroupCreated`, `anonymousGroupUpdated`, `newAnonymousGroupMessage`, `userLeft`, `groupDeleted`, `notification`.

---

## Quick Start

### Prerequisites
- **Go 1.24+** (developed and tested on Go 1.27; `CGO_ENABLED=0` pure Go)
- **Node.js 20+** and **npm** (for building or developing the React frontend)

### Option 1: Single-Binary Local Mode (Recommended)

Builds the React SPA once and serves the entire app (UI, REST API, WebSockets, SQLite DB, and local media) from one Go process on `http://localhost:5000`.

**Windows (PowerShell):**
```powershell
cd frontend
npm install
npm run build

cd ..\backend
go build -o syncwave.exe ./cmd/server
$env:STATIC_DIR="..\frontend\build"
.\syncwave.exe
```

**Linux / macOS (Bash):**
```bash
cd frontend && npm install && npm run build
cd ../backend && go build -o syncwave ./cmd/server
STATIC_DIR=../frontend/build ./syncwave
```

Open **`http://localhost:5000`** (health check: `GET http://localhost:5000/api/health`).

### Option 2: Split Development Mode (Hot Reload)

Run the Go backend in one terminal:
```bash
cd backend
go run ./cmd/server
```

Run the React dev server in another terminal:
```bash
cd frontend
npm install
npm start
```

The frontend starts on `http://localhost:3000` and connects to `http://localhost:5000`.

### Option 3: Cross-Compile a Zero-Dependency Static Linux Binary

Because SQLite is pure Go (`modernc.org/sqlite`), no C toolchain is needed to build portable Linux binaries (~12.8 MB stripped):

```powershell
# From backend/ on Windows PowerShell
$env:CGO_ENABLED="0"; $env:GOOS="linux"; $env:GOARCH="amd64"
go build -trimpath -ldflags="-s -w" -o syncwave-linux ./cmd/server
```

---

## Production Deployment (Vercel Frontend + Oracle Cloud ARM64 Backend)

In production, the React frontend is hosted on **Vercel** and talks to the standalone **Go `linux/arm64` backend** behind **Caddy** auto-HTTPS on the Oracle Cloud Always Free ARM64 host (`big-arm`, `140.245.24.255`):

| Component | Production Value |
| :--- | :--- |
| **Frontend (Vercel)** | `https://sync-wave-tan.vercel.app` (`VITE_API_URL=https://syncwave.140-245-24-255.sslip.io`) |
| **Backend API Base URL** | `https://syncwave.140-245-24-255.sslip.io` |
| **WebSocket Endpoint** | `wss://syncwave.140-245-24-255.sslip.io/ws` |
| **Health Check** | `GET https://syncwave.140-245-24-255.sslip.io/api/health` |
| **Process Manager** | PM2 (`syncwave`) on loopback port `8082`, reverse-proxied by Caddy (Let's Encrypt TLS) |
| **Host Paths** | Binary: `/home/ubuntu/SyncWave/backend/bin/syncwave` · SQLite & uploads: `/home/ubuntu/SyncWave/backend/data/` |

### Production Environment (`/home/ubuntu/SyncWave/backend/.env`)

```dotenv
PORT=8082
APP_ENV=production
DATA_DIR=/home/ubuntu/SyncWave/backend/data
DB_PATH=/home/ubuntu/SyncWave/backend/data/syncwave.db
UPLOAD_DIR=/home/ubuntu/SyncWave/backend/data/uploads
CLIENT_URLS=https://sync-wave-tan.vercel.app
```

SQLite WAL data, content-addressed uploads, and the auto-generated `data/.jwt_secret` persist across deploys. Optional integrations (`GROQ_API_KEY`, `OLLAMA_URL`, Google OAuth, reCAPTCHA, Web Push VAPID keys) can be added to `/home/ubuntu/SyncWave/backend/.env` and applied with `pm2 restart syncwave --update-env`.

### Automated CI/CD (`.github/workflows/deploy-server.yml`)

Pushes to `main` touching `backend/**` or `.github/workflows/deploy-server.yml` (or manual `workflow_dispatch` runs):
1. Run `go vet ./...`, `go test -race -count=1 ./...`, and cross-compile `CGO_ENABLED=0 GOOS=linux GOARCH=arm64`.
2. Atomically swap `backend/bin/syncwave` on `big-arm` over SSH with a pinned ED25519 host key (preserving `backend/.env` and `backend/data/`).
3. Restart PM2 (`syncwave`) and verify both `http://127.0.0.1:8082/api/health` and public HTTPS readiness (`https://syncwave.140-245-24-255.sslip.io/api/health`).

To enable automated deploys on GitHub, add the repository secret **`ORACLE_SSH_KEY`** (deploy private key authorized on `ubuntu@140.245.24.255`). Optional repository variables `ORACLE_HOST`, `ORACLE_USER`, `ORACLE_SERVER_DIR`, `ORACLE_HOST_KEY`, and `ORACLE_PUBLIC_URL` override the defaults.

---

## Configuration

Every variable is **optional**. Place overrides in `backend/.env` (see [`backend/.env.example`](backend/.env.example)) or export them in the shell:

| Variable | Default | Description |
| :--- | :--- | :--- |
| `PORT` | `5000` | HTTP/WebSocket listen port. |
| `APP_ENV` / `NODE_ENV` | `development` | Runtime mode (`production` enforces reCAPTCHA if secret is set). |
| `DATA_DIR` | `data` | Base directory for local DB, uploads, and auto-generated `.jwt_secret`. |
| `DB_PATH` | `data/syncwave.db` | SQLite database path (`:memory:` supported for ephemeral runs). |
| `UPLOAD_DIR` | `data/uploads` | Local directory for SHA-256 content-addressed uploads. |
| `STATIC_DIR` | *(empty)* | Path to built React SPA (`../frontend/build`) for single-binary serving. |
| `CLIENT_URLS` | `http://localhost:3000` | Comma-separated CORS & WebSocket allowed origins. |
| `JWT_SECRET` | *(auto-generated)* | HMAC-SHA256 signing key (auto-persisted to `data/.jwt_secret` if omitted). |
| `TOKEN_TTL_HOURS` | `168` | JWT expiration duration in hours (default 7 days). |
| `RATE_LIMIT_MAX` | `1000` | Maximum HTTP requests per IP per window. |
| `RATE_LIMIT_WINDOW_MINS` | `15` | Rate-limiter fixed-window duration in minutes. |
| `CACHE_TTL_SECONDS` | `30` | Default server-side LRU cache entry TTL. |
| `CACHE_MAX_ENTRIES` | `2048` | Maximum entries retained in the server-side LRU cache. |
| `OLLAMA_URL` | *(empty)* | Optional local Ollama server (e.g., `http://localhost:11434`). |
| `OLLAMA_MODEL` | `qwen3:8b` | Ollama model tag when `OLLAMA_URL` is configured (e.g., `qwen3:8b`, `gemma3:4b`, `llama3.3`). |
| `GROQ_API_KEY` | *(empty)* | Optional Groq OpenAI-compatible API key (used when `OLLAMA_URL` is unset or unreachable). |
| `GROQ_API_URL` | `https://api.groq.com/openai/v1/chat/completions` | Groq chat completions endpoint (`GROK_API` also supported as legacy alias). |
| `AI_MODEL` | `openai/gpt-oss-120b` | Primary Groq model (`GROQ_MODEL` alias supported; automatic fallback to `openai/gpt-oss-20b`, `qwen/qwen3.8-27b`, `llama-3.1-8b-instant`). |
| `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` | *(empty)* | Enables Google OAuth 2.0 login when both are provided. |
| `RECAPTCHA_SECRET_KEY` | *(empty)* | Enables server-side reCAPTCHA verification in production mode. |
| `VAPID_SUBJECT` / `VAPID_PUBLIC_KEY` / `VAPID_PRIVATE_KEY` | *(empty)* | Enables Web Push browser notifications when configured. |

---

## API Overview

All protected routes require `Authorization: Bearer <token>`.

| Domain | Endpoints |
| :--- | :--- |
| **System & Realtime** | `GET /api/health`, `GET /api/auth/config`, `GET /ws`, `GET /uploads/{filename}` |
| **Authentication** | `POST /api/auth/signup`, `POST /api/auth/login`, `POST /api/auth/logout`, `GET /api/auth/logout`, `POST /api/auth/verify-recaptcha`, `GET /api/auth/google`, `GET /api/auth/google/callback` |
| **Users & Blocking** | `GET /api/users/me`, `PUT /api/users/profile`, `GET /api/users/search?q=`, `PATCH /api/users/heartbeat`, `GET /api/users/blocked`, `POST /api/users/block/{userId}`, `POST /api/users/unblock/{userId}` |
| **Friends** | `GET /api/friends`, `DELETE /api/friends/{friendId}`, `POST /api/friends/requests`, `GET /api/friends/requests/incoming`, `GET /api/friends/requests/outgoing`, `POST /api/friends/requests/{requestId}/accept`, `POST /api/friends/requests/{requestId}/decline`, `DELETE /api/friends/requests/{requestId}` |
| **Private Chats** | `GET /api/chat/messages/allconversations`, `POST /api/chat/initialize`, `POST /api/chat/messages`, `GET /api/chat/{chatId}`, `GET /api/chat/{chatId}/messages`, `GET /api/chat/{chatId}/other-participant`, `GET /api/chat/messages/conversations/{userId}`, `PUT /api/chat/messages/{senderId}/read`, `PUT /api/chat/{chatId}/settings`, `PUT /api/chat/{chatId}/activity`, `POST/DELETE /api/chat/messages/{messageId}/reactions`, `DELETE /api/chat/messages/{messageId}`, `DELETE /api/chat/{chatId}/messages`, `DELETE /api/chat/{chatId}` |
| **Groups** | `POST /api/groups`, `GET /api/groups`, `GET /api/groups/{groupId}`, `PUT /api/groups/{groupId}`, `POST /api/groups/{groupId}/join-requests`, `POST /api/groups/{groupId}/members`, `DELETE /api/groups/{groupId}/members/{userId}`, `PUT /api/groups/{groupId}/members/role`, `POST /api/groups/{groupId}/leave`, `POST/DELETE /api/groups/{groupId}/pin`, `PUT /api/groups/{groupId}/mute`, `DELETE /api/groups/{groupId}/messages` |
| **Group Messages** | `POST /api/group-messages`, `GET /api/group-messages/{groupId}`, `POST /api/group-messages/{groupId}/read`, `DELETE /api/group-messages/{messageId}`, `POST/DELETE /api/group-messages/{messageId}/reactions` |
| **Anonymous Rooms** | `GET /api/anonymous-groups`, `POST /api/anonymous-groups`, `GET /api/anonymous-groups/{id}`, `POST /api/anonymous-groups/message`, `POST /api/anonymous-groups/{id}/leave`, `DELETE /api/anonymous-groups/{id}/messages`, `DELETE /api/anonymous-groups/{id}` |
| **AI Assistant** | `GET /api/ai/conversation`, `POST /api/ai/conversation/save`, `DELETE /api/ai/conversation`, `POST /api/ai/complete`, `POST /api/ai/complete/stream` |
| **Web Push** | `GET /api/notifications/vapid-public-key`, `POST /api/notifications/subscribe`, `POST /api/notifications/unsubscribe` |

---

## Security Model

- **Authentication & Sessions**: `bcrypt` password hashing with constant-time dummy verification on unknown emails to prevent user enumeration, per-email failed-login lockout, explicit JWT `exp` claims, and persistent SHA-256 token revocation surviving server restarts.
- **Authorization & IDOR Prevention**: Private chat initialization enforces friendship (`AreFriends`), message reactions and deletions verify chat/group membership, group administration checks member roles, and anonymous group deletion verifies creator ownership.
- **Anonymous Room Isolation**: Messages are broadcast strictly to WebSocket clients joined to the target room (never globally) and replace real user identities with room-salted HMAC-SHA256 tokens and aliases.
- **Input & Media Hardening**: Fully parameterized SQL queries, escaped `LIKE` user search (eliminating regex ReDoS), strict upload magic-byte inspection with size limits, and sandboxed CSP headers on uploaded assets.

---

## Testing & Performance

### Running Tests

```bash
# Backend static analysis, unit/integration tests, and HTTP hot-path benchmark
cd backend
go vet ./...
go test -count=1 ./...
go test -run=^$ -bench=. -benchmem ./internal/handlers

# Frontend unit tests (Vitest) and production build (Vite)
cd ../frontend
npm test
npm run build
```

*(On Windows PowerShell, quote `-bench=.` as `"-bench=."`.)*

### Measured Benchmarks

| Benchmark / Workload | Environment | Result |
| :--- | :--- | :--- |
| `BenchmarkGetAllConversationsCached` (initial Go baseline) | Windows 11, Intel i7-1185G7 | `87,392 ns/op` · `166 allocs/op` (~11.4k req/s) |
| `BenchmarkGetAllConversationsCached` (after zero-DB auth + pre-encoded ETag cache) | Windows 11, Intel i7-1185G7 | **`16,799 ns/op`** · `7,500 B/op` · `86 allocs/op` (~59.5k req/s, **5.2× faster**) |
| `BenchmarkGetAllConversationsCached` (static Linux binary) | Ubuntu Linux x86_64, Intel i7-7500U | **`19,910 ns/op`** · `7,495 B/op` · `86 allocs/op` (~50.2k req/s) |
| Live TCP Loopback Burst (`500 reqs`, `20` parallel Node `fetch` workers) | Ubuntu Linux x86_64, Intel i7-7500U | `504.8 ms` total · **`990 req/s`** · p50 `19.3 ms` · p95 `29.1 ms` · p99 `36.4 ms` |
| **Vite Production Build** (`frontend/build`, 133 npm packages, `0` vulnerabilities) | Vite 8.4.1 (Rolldown + Oxc) | `3.52 s` build · `152.9 kB` JS gzip · `23.1 kB` CSS gzip |
| Full Browser Cold Reload (`/homepage`, zero external font/CDN fetches) | Localhost SPA via `STATIC_DIR` | **`231 ms`** (`0` console errors, `0` failed requests) |
