import { WS_BASE_URL } from './apiClient';

/**
 * Lightweight native WebSocket realtime client with automatic exponential backoff,
 * heartbeat pings, event subscription, and send queuing while reconnecting.
 */
class RealtimeClient {
  constructor() {
    this.ws = null;
    this.token = null;
    this.listeners = new Map();
    this.pendingQueue = [];
    this.reconnectAttempts = 0;
    this.reconnectTimer = null;
    this.pingTimer = null;
    this.shouldReconnect = false;
    this.connected = false;
  }

  connect(token) {
    if (!token) return;
    if (this.ws && this.token === token && (this.ws.readyState === WebSocket.OPEN || this.ws.readyState === WebSocket.CONNECTING)) {
      return;
    }
    this.token = token;
    this.shouldReconnect = true;
    this._openSocket();
  }

  _openSocket() {
    if (!this.token || typeof WebSocket === 'undefined') return;
    this._clearTimers();
    if (this.ws) {
      try {
        this.ws.onclose = null;
        this.ws.close();
      } catch {
        // Ignore close errors
      }
    }

    const url = `${WS_BASE_URL}/ws?token=${encodeURIComponent(this.token)}`;
    const ws = new WebSocket(url);
    this.ws = ws;

    ws.onopen = () => {
      this.connected = true;
      this.reconnectAttempts = 0;
      this._dispatch('connect', { connected: true });
      this._flushQueue();
      this.pingTimer = setInterval(() => {
        this.emit('ping', {});
      }, 25000);
    };

    ws.onmessage = (evt) => {
      try {
        const frame = JSON.parse(evt.data);
        if (frame && frame.event) {
          this._dispatch(frame.event, frame.data);
        }
      } catch {
        // Ignore malformed frame
      }
    };

    ws.onerror = (err) => {
      this._dispatch('connect_error', err);
    };

    ws.onclose = (evt) => {
      this.connected = false;
      this._clearTimers();
      this._dispatch('disconnect', evt.reason || 'closed');
      if (this.shouldReconnect && evt.code !== 1008) {
        const delay = Math.min(500 * Math.pow(2, this.reconnectAttempts), 10000);
        this.reconnectAttempts += 1;
        this.reconnectTimer = setTimeout(() => this._openSocket(), delay);
      }
    };
  }

  disconnect() {
    this.shouldReconnect = false;
    this.connected = false;
    this.token = null;
    this.pendingQueue = [];
    this._clearTimers();
    if (this.ws) {
      try {
        this.ws.onclose = null;
        this.ws.close(1000, 'client logout');
      } catch {
        // Ignore
      }
      this.ws = null;
    }
  }

  emit(event, data) {
    const payload = JSON.stringify({ event, data });
    if (this.ws && this.ws.readyState === WebSocket.OPEN) {
      this.ws.send(payload);
    } else if (event !== 'ping') {
      // Queue important state frames (e.g. joinAnonymousGroup) until socket opens.
      if (this.pendingQueue.length > 32) {
        this.pendingQueue.shift();
      }
      this.pendingQueue.push(payload);
    }
  }

  on(event, handler) {
    if (!this.listeners.has(event)) {
      this.listeners.set(event, new Set());
    }
    this.listeners.get(event).add(handler);
    return () => this.off(event, handler);
  }

  off(event, handler) {
    const set = this.listeners.get(event);
    if (!set) return;
    if (!handler) {
      this.listeners.delete(event);
    } else {
      set.delete(handler);
    }
  }

  _dispatch(event, data) {
    const set = this.listeners.get(event);
    if (!set) return;
    set.forEach((fn) => {
      try {
        fn(data);
      } catch (e) {
        console.error(`Realtime handler error (${event}):`, e);
      }
    });
  }

  _flushQueue() {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return;
    while (this.pendingQueue.length > 0) {
      const next = this.pendingQueue.shift();
      this.ws.send(next);
    }
  }

  _clearTimers() {
    if (this.reconnectTimer) {
      clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    if (this.pingTimer) {
      clearInterval(this.pingTimer);
      this.pingTimer = null;
    }
  }
}

export const realtimeClient = new RealtimeClient();
export default realtimeClient;
