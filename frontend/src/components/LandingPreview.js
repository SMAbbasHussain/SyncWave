import React, { useState } from 'react';
import {
  FiMessageSquare,
  FiShield,
  FiCpu,
  FiSend,
  FiCheck,
  FiClock,
  FiLock,
} from 'react-icons/fi';

const INITIAL_THREADS = {
  private: {
    title: 'Maya Lin',
    subtitle: 'Online · Disappearing timer 24h',
    badge: '24h TTL',
    messages: [
      {
        id: 'p1',
        author: 'Maya Lin',
        side: 'in',
        time: '21:14',
        text: 'Pushed the WebSocket reconnect patch to big-arm. Latency dropped to 18ms.',
        reaction: '2',
      },
      {
        id: 'p2',
        author: 'You',
        side: 'out',
        time: '21:15',
        text: 'Confirmed on desktop — typing indicators and ETag cache sync cleanly.',
        read: true,
      },
    ],
    autoReply: {
      author: 'Maya Lin',
      text: 'Received. Pinned the test checklist in our release group.',
    },
    placeholder: 'Message Maya Lin...',
  },
  anonymous: {
    title: '#late-night-builds',
    subtitle: 'Your alias: Midnight Fox #42 · Identity isolated',
    badge: '50-msg ring',
    messages: [
      {
        id: 'a1',
        author: 'Silver Owl #19',
        side: 'in',
        time: '21:11',
        text: 'Anyone benchmarking pure-Go SQLite WAL writes under concurrent room joins?',
      },
      {
        id: 'a2',
        author: 'Midnight Fox #42',
        side: 'out',
        time: '21:12',
        text: 'Yes — room-scoped HMAC keeps aliases consistent without storing real IDs.',
      },
    ],
    autoReply: {
      author: 'Cobalt Heron #07',
      text: 'Zero profile leaks in the payload — just verified the frame in DevTools.',
    },
    placeholder: 'Post as Midnight Fox #42...',
  },
  ai: {
    title: 'Built-in Assistant',
    subtitle: 'SSE stream · Ollama / Groq / Local fallback',
    badge: 'SSE live',
    messages: [
      {
        id: 'ai1',
        author: 'You',
        side: 'out',
        time: '21:16',
        text: 'Summarize how anonymous rooms isolate user identity.',
      },
      {
        id: 'ai2',
        author: 'Assistant',
        side: 'in',
        time: '21:16',
        text: 'Each room derives a deterministic HMAC-SHA256 sender token and alias. History stays in a 50-message memory ring and vanishes when the room empties.',
      },
    ],
    autoReply: {
      author: 'Assistant',
      text: 'Streaming over POST /api/ai/complete/stream with persisted per-user context.',
    },
    placeholder: 'Ask the assistant...',
  },
};

const TABS = [
  { id: 'private', label: 'Private', icon: FiMessageSquare },
  { id: 'anonymous', label: 'Anonymous', icon: FiShield },
  { id: 'ai', label: 'AI Stream', icon: FiCpu },
];

export default function LandingPreview() {
  const [activeTab, setActiveTab] = useState('private');
  const [threads, setThreads] = useState(INITIAL_THREADS);
  const [draft, setDraft] = useState('');

  const current = threads[activeTab];

  const handleSend = (e) => {
    e.preventDefault();
    const trimmed = draft.trim();
    if (!trimmed) return;

    const now = new Date();
    const timeLabel = `${String(now.getHours()).padStart(2, '0')}:${String(now.getMinutes()).padStart(2, '0')}`;
    const userAuthor = activeTab === 'anonymous' ? 'Midnight Fox #42' : 'You';
    const userMsg = {
      id: `u-${Date.now()}`,
      author: userAuthor,
      side: 'out',
      time: timeLabel,
      text: trimmed,
      read: activeTab === 'private',
    };

    const replyAuthor = current.autoReply.author;
    const replyText = current.autoReply.text;
    const targetTab = activeTab;

    setThreads((prev) => ({
      ...prev,
      [targetTab]: {
        ...prev[targetTab],
        messages: [...prev[targetTab].messages.slice(-3), userMsg],
      },
    }));
    setDraft('');

    window.setTimeout(() => {
      setThreads((prev) => ({
        ...prev,
        [targetTab]: {
          ...prev[targetTab],
          messages: [
            ...prev[targetTab].messages.slice(-3),
            {
              id: `r-${Date.now()}`,
              author: replyAuthor,
              side: 'in',
              time: timeLabel,
              text: replyText,
            },
          ],
        },
      }));
    }, 320);
  };

  return (
    <div className="sw-preview-frame" aria-label="Interactive messaging workspace preview">
      <div className="sw-preview-topbar">
        <div className="sw-preview-dots" aria-hidden="true">
          <span />
          <span />
          <span />
        </div>
        <span className="sw-preview-label">Interactive preview</span>
        <span className="sw-preview-badge sw-mono">{current.badge}</span>
      </div>

      <div className="sw-preview-tabs" role="tablist" aria-label="Preview chat modes">
        {TABS.map((tab) => {
          const Icon = tab.icon;
          const selected = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={selected}
              className={`sw-preview-tab ${selected ? 'is-active' : ''}`}
              onClick={() => setActiveTab(tab.id)}
            >
              <Icon size={14} aria-hidden="true" />
              <span>{tab.label}</span>
            </button>
          );
        })}
      </div>

      <div className="sw-preview-header">
        <div>
          <div className="sw-preview-room">{current.title}</div>
          <div className="sw-preview-sub">{current.subtitle}</div>
        </div>
        <span className="sw-preview-status">
          {activeTab === 'private' && <FiClock size={13} aria-hidden="true" />}
          {activeTab === 'anonymous' && <FiLock size={13} aria-hidden="true" />}
          {activeTab === 'ai' && <FiCpu size={13} aria-hidden="true" />}
          <span>{activeTab === 'anonymous' ? 'HMAC isolated' : activeTab === 'ai' ? 'Persisted thread' : 'Live sync'}</span>
        </span>
      </div>

      <div className="sw-preview-stream">
        {current.messages.map((msg) => (
          <div key={msg.id} className={`sw-preview-msg ${msg.side === 'out' ? 'is-out' : 'is-in'}`}>
            <div className="sw-preview-msg-meta">
              <span className="sw-preview-msg-author">{msg.author}</span>
              <span className="sw-preview-msg-time sw-tabular">{msg.time}</span>
            </div>
            <div className="sw-preview-msg-bubble">
              <p>{msg.text}</p>
              {msg.read && (
                <span className="sw-preview-read" aria-label="Read">
                  <FiCheck size={12} aria-hidden="true" />
                  <FiCheck size={12} aria-hidden="true" className="sw-preview-read-second" />
                </span>
              )}
            </div>
          </div>
        ))}
      </div>

      <form className="sw-preview-composer" onSubmit={handleSend}>
        <input
          type="text"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          placeholder={current.placeholder}
          aria-label={current.placeholder}
        />
        <button type="submit" aria-label="Send preview message" className="sw-preview-send">
          <FiSend size={15} aria-hidden="true" />
        </button>
      </form>
    </div>
  );
}
