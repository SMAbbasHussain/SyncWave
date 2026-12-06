# SyncWave

Local-first real-time messaging platform featuring private chats, group chats, privacy-preserving anonymous topic rooms, and an AI assistant — powered by a **Go + embedded SQLite (WAL)** backend and a **React** frontend with **IndexedDB local browser caching** and **native WebSockets**.

## Highlights

- **100% Local Out-of-the-Box**: Zero external database, cloud storage, or API keys required. Data persists locally in `backend/data/syncwave.db` (SQLite WAL mode) and uploaded avatars/group photos are content-addressed in `backend/data/uploads/`.
- **High-Performance Go Backend**: Native HTTP + WebSocket hub, bounded LRU+TTL in-memory cache with pre-encoded ETag/304 responses, lazy gzip compression, zero-DB JWT verification hot path with persistent logout revocation, rate limiting, and security headers.
- **Browser Local Caching**: Two-tier L1 memory + L2 IndexedDB cache scoped per user with stale-while-revalidate, `If-None-Match` 304 revalidation, and local unsent draft persistence.
- **Real-Time Features**: Multi-device online/offline presence, live typing indicators, read receipts, emoji reactions, per-user mute settings, disappearing messages, and anonymous room isolation with ephemeral aliases.
- **Flexible Local AI**: Works immediately offline with a built-in local assistant (both standard and SSE streaming), or connect a local [Ollama](https://ollama.com) instance via `OLLAMA_URL=http://localhost:11434` (or `GROQ_API_KEY`).

## Quick Start (100% Local)

### 1. Run the Go Backend
```powershell
cd backend
go run ./cmd/server
```
The server starts on `http://localhost:5000` (health check: `GET /api/health`).

To serve the built frontend directly from the single Go binary on `http://localhost:5000`:
```powershell
cd frontend
npm run build
cd ..\backend
$env:STATIC_DIR="..\frontend\build"
go run ./cmd/server
```

### 2. Run the React Frontend (Dev Mode)
```powershell
cd frontend
npm start
```
Opens on `http://localhost:3000` and connects automatically to `http://localhost:5000`.

## Running Tests & Benchmarks

```powershell
# Backend tests & benchmarks
cd backend
go test -v ./...
go test -run=^$ "-bench=." -benchmem ./internal/handlers

# Frontend tests & strict production build
cd frontend
$env:CI="true"
npm test -- --watchAll=false
npm run build
```
