import React from 'react';
import { Link, useNavigate } from 'react-router';
import {
  FiArrowRight,
  FiCheck,
  FiCpu,
  FiDatabase,
  FiKey,
  FiLayers,
  FiLock,
  FiMessageSquare,
  FiShield,
  FiUsers,
  FiZap,
} from 'react-icons/fi';
import { SyncWaveMark } from '../components/SyncWaveMark';
import LandingPreview from '../components/LandingPreview';
import '../styles/publicSurface.css';
import '../styles/LandingPage.css';

const ARCHITECTURE_SPECS = [
  {
    icon: FiLayers,
    title: 'Single Go binary',
    detail: 'HTTP/WebSocket server with embedded SQLite WAL storage and zero external database dependency.',
  },
  {
    icon: FiDatabase,
    title: 'Two-tier local cache',
    detail: 'L1 memory map paired with L2 IndexedDB and weak ETag revalidation for instant thread switching.',
  },
  {
    icon: FiZap,
    title: 'Native WebSockets',
    detail: 'Sub-second presence, live typing indicators, read receipts, and automatic reconnect backoff.',
  },
  {
    icon: FiLock,
    title: 'Self-contained assets',
    detail: 'Local SHA-256 content-addressed uploads and bundled fonts with zero external CDN dependencies.',
  },
];

const LandingPage = () => {
  const navigate = useNavigate();

  return (
    <div className="sw-public sw-landing">
      <header className="sw-nav-wrap">
        <div className="sw-shell sw-nav">
          <Link to="/" className="sw-nav-brand" aria-label="Home">
            <SyncWaveMark showText={true} size={30} />
          </Link>

          <nav className="sw-nav-links" aria-label="Primary navigation">
            <a href="#anonymous">Anonymous Rooms</a>
            <a href="#messaging">Messaging & AI</a>
            <a href="#architecture">Architecture</a>
          </nav>

          <div className="sw-nav-actions">
            <Link to="/login" className="sw-btn sw-btn-ghost sw-btn-sm">
              Sign in
            </Link>
            <Link to="/signup" className="sw-btn sw-btn-primary sw-btn-sm">
              Get started
            </Link>
          </div>
        </div>
      </header>

      <main>
        <section className="sw-hero">
          <div className="sw-shell sw-hero-grid">
            <div className="sw-hero-copy">
              <h1 className="sw-hero-title">
                Real-time messaging without the baggage.
              </h1>
              <p className="sw-hero-lead">
                Direct 1:1 chats, role-managed group channels, privacy-isolated anonymous rooms,
                and a built-in streaming AI assistant — backed by local-first caching for instant loads.
              </p>

              <div className="sw-hero-actions">
                <button
                  type="button"
                  className="sw-btn sw-btn-primary sw-btn-lg"
                  onClick={() => navigate('/signup')}
                >
                  <span>Sign Up</span>
                  <FiArrowRight size={17} aria-hidden="true" />
                </button>
                <button
                  type="button"
                  className="sw-btn sw-btn-secondary sw-btn-lg"
                  onClick={() => navigate('/login')}
                >
                  Login
                </button>
              </div>

              <ul className="sw-hero-facts" aria-label="Core capabilities">
                <li>
                  <FiMessageSquare size={15} aria-hidden="true" />
                  <span>Direct & role-based groups</span>
                </li>
                <li>
                  <FiShield size={15} aria-hidden="true" />
                  <span>HMAC-isolated anonymous rooms</span>
                </li>
                <li>
                  <FiCpu size={15} aria-hidden="true" />
                  <span>Streaming SSE AI assistant</span>
                </li>
                <li>
                  <FiZap size={15} aria-hidden="true" />
                  <span>IndexedDB + ETag sync</span>
                </li>
              </ul>
            </div>

            <div className="sw-hero-visual">
              <LandingPreview />
            </div>
          </div>
        </section>

        <section id="anonymous" className="sw-section sw-section--ruled">
          <div className="sw-shell sw-split-section">
            <div className="sw-section-copy">
              <h2 className="sw-section-title">
                Anonymous topic rooms with zero identity bleed.
              </h2>
              <p className="sw-section-lead">
                Join open interest rooms or spin up a temporary space without exposing your username or account ID.
                Every participant receives a room-scoped HMAC-SHA256 sender token and a generated alias.
              </p>
              <ul className="sw-check-list">
                <li>
                  <FiCheck size={16} aria-hidden="true" />
                  <span>Deterministic per-room alias — consistent inside the room, unlinkable across rooms.</span>
                </li>
                <li>
                  <FiCheck size={16} aria-hidden="true" />
                  <span>Recent history lives strictly inside a 50-message in-memory ring buffer.</span>
                </li>
                <li>
                  <FiCheck size={16} aria-hidden="true" />
                  <span>Temporary rooms purge automatically the moment the last participant leaves.</span>
                </li>
              </ul>
            </div>

            <div className="sw-isolation-panel" aria-label="Anonymous room identity isolation diagram">
              <div className="sw-isolation-stage">
                <div className="sw-isolation-node">
                  <span className="sw-isolation-icon">
                    <FiUsers size={16} aria-hidden="true" />
                  </span>
                  <div>
                    <div className="sw-isolation-label">Authenticated Session</div>
                    <div className="sw-isolation-value sw-mono">Never broadcast to room</div>
                  </div>
                </div>

                <div className="sw-isolation-connector" aria-hidden="true">
                  <span className="sw-isolation-line" />
                  <span className="sw-isolation-pill sw-mono">
                    <FiKey size={12} />
                    HMAC-SHA256(roomId, userId)
                  </span>
                  <span className="sw-isolation-line" />
                </div>

                <div className="sw-isolation-node is-accent">
                  <span className="sw-isolation-icon">
                    <FiShield size={16} aria-hidden="true" />
                  </span>
                  <div>
                    <div className="sw-isolation-label">Room Alias & Opaque Token</div>
                    <div className="sw-isolation-value sw-mono">Midnight Fox #42 · 0x9f4a…c2</div>
                  </div>
                </div>
              </div>

              <div className="sw-ring-meter">
                <div className="sw-ring-header">
                  <span>In-memory ring buffer</span>
                  <span className="sw-mono sw-tabular">18 / 50 messages</span>
                </div>
                <div className="sw-ring-bar" aria-hidden="true">
                  <span style={{ width: '36%' }} />
                </div>
                <p className="sw-ring-note">
                  Zero SQLite persistence for ephemeral room messages. Auto-cleared on empty room exit.
                </p>
              </div>
            </div>
          </div>
        </section>

        <section id="messaging" className="sw-section sw-section--ruled">
          <div className="sw-shell">
            <div className="sw-editorial-row">
              <div className="sw-section-copy">
                <h2 className="sw-section-title">
                  Direct messaging and group rooms built for daily signal.
                </h2>
                <p className="sw-section-lead">
                  Keep 1:1 conversations focused with friend-gated requests, disappearing message timers,
                  unsend-for-everyone, emoji reactions, and granular mute controls.
                </p>
                <div className="sw-spec-pairs">
                  <div>
                    <strong>Role-based groups</strong>
                    <span>Admin-only posting mode, join requests, pinned messages, and @mentions.</span>
                  </div>
                  <div>
                    <strong>Instant thread recovery</strong>
                    <span>Unread counters, read receipts, and live typing state synced over WebSockets.</span>
                  </div>
                </div>
              </div>

              <div className="sw-specimen-card" aria-label="Group chat capabilities preview">
                <div className="sw-specimen-bar">
                  <span className="sw-specimen-title">Product Architecture</span>
                  <span className="sw-specimen-meta sw-mono">12 members · Admin mode</span>
                </div>
                <div className="sw-specimen-pin">
                  <FiLock size={13} aria-hidden="true" />
                  <span>Pinned: Release checklist & migration notes</span>
                </div>
                <div className="sw-specimen-thread">
                  <div className="sw-specimen-item">
                    <span className="sw-specimen-who">Elena</span>
                    <p>Updated group invite permissions and pushed media upload limits to 10MB.</p>
                  </div>
                  <div className="sw-specimen-item is-self">
                    <span className="sw-specimen-who">You</span>
                    <p>Verified disappearing message sweep and read receipts across tabs.</p>
                  </div>
                </div>
              </div>
            </div>

            <div className="sw-editorial-row sw-editorial-row--reverse">
              <div className="sw-specimen-card sw-specimen-card--ai" aria-label="Streaming AI assistant preview">
                <div className="sw-specimen-bar">
                  <span className="sw-specimen-title">AI Assistant</span>
                  <span className="sw-specimen-meta sw-mono">POST /api/ai/complete/stream</span>
                </div>
                <div className="sw-ai-prompt">
                  <span>Prompt</span>
                  <p>Draft a concise status update for tonight&apos;s server migration.</p>
                </div>
                <div className="sw-ai-output">
                  <div className="sw-ai-stream-head">
                    <FiCpu size={14} aria-hidden="true" />
                    <span>Streaming response</span>
                    <span className="sw-mono">Ollama · Groq · Local</span>
                  </div>
                  <p>
                    Migration complete: API and WebSocket traffic now route through Caddy TLS to the
                    single Go binary with SQLite WAL persistence and Google OAuth active.
                  </p>
                </div>
              </div>

              <div className="sw-section-copy">
                <h2 className="sw-section-title">
                  An AI partner that streams right alongside your chats.
                </h2>
                <p className="sw-section-lead">
                  Switch between local Ollama models, Groq inference, or the offline fallback without
                  leaving your workspace. Conversations persist per user and stream token-by-token over SSE.
                </p>
                <ul className="sw-check-list">
                  <li>
                    <FiCheck size={16} aria-hidden="true" />
                    <span>Real-time Server-Sent Events streaming with automatic JSON completion fallback.</span>
                  </li>
                  <li>
                    <FiCheck size={16} aria-hidden="true" />
                    <span>Persisted conversation history stored alongside your local-first workspace.</span>
                  </li>
                </ul>
              </div>
            </div>
          </div>
        </section>

        <section id="architecture" className="sw-section sw-section--ruled">
          <div className="sw-shell">
            <div className="sw-arch-header">
              <h2 className="sw-section-title">
                Engineered for instant response.
              </h2>
              <p className="sw-section-lead">
                Fast on cold load, resilient on flaky networks, and self-contained from fonts to storage.
              </p>
            </div>

            <div className="sw-arch-grid">
              {ARCHITECTURE_SPECS.map((item) => {
                const Icon = item.icon;
                return (
                  <div key={item.title} className="sw-arch-item">
                    <span className="sw-arch-icon">
                      <Icon size={18} aria-hidden="true" />
                    </span>
                    <h3>{item.title}</h3>
                    <p>{item.detail}</p>
                  </div>
                );
              })}
            </div>
          </div>
        </section>

        <section className="sw-closing">
          <div className="sw-shell sw-closing-box">
            <div>
              <h2 className="sw-closing-title">Ready for faster, quieter conversations?</h2>
              <p className="sw-closing-lead">
                Create an account with email or continue with Google in seconds.
              </p>
            </div>
            <div className="sw-closing-actions">
              <Link to="/signup" className="sw-btn sw-btn-primary sw-btn-lg">
                <span>Create free account</span>
                <FiArrowRight size={17} aria-hidden="true" />
              </Link>
              <Link to="/login" className="sw-btn sw-btn-secondary sw-btn-lg">
                Sign in
              </Link>
            </div>
          </div>
        </section>
      </main>

      <footer className="sw-footer">
        <div className="sw-shell sw-footer-inner">
          <div className="sw-footer-brand">
            <SyncWaveMark showText={false} size={26} />
            <span>Local-first real-time messaging, anonymous rooms, and streaming AI.</span>
          </div>
          <div className="sw-footer-links">
            <a href="#anonymous">Anonymous Rooms</a>
            <a href="#messaging">Messaging & AI</a>
            <Link to="/login">Sign in</Link>
            <Link to="/signup">Create account</Link>
          </div>
        </div>
      </footer>
    </div>
  );
};

export default LandingPage;
