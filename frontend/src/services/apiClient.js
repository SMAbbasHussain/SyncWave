import axios from 'axios';
import { getCachedEntry, setCachedEntry, clearAllCaches } from './localCache';

function normalizeBaseURL(raw) {
  if (raw && raw.trim()) {
    const base = raw.trim().replace(/\/+$/, '');
    return base.endsWith('/api') ? base.slice(0, -4) : base;
  }
  if (typeof window !== 'undefined' && window.location && window.location.origin) {
    const { port, origin } = window.location;
    if (port && port !== '3000' && origin.startsWith('http')) {
      return origin.replace(/\/+$/, '');
    }
  }
  return 'http://localhost:5000';
}

export const API_BASE_URL = normalizeBaseURL(import.meta.env.VITE_API_URL || import.meta.env.REACT_APP_API_URL);

export const WS_BASE_URL = API_BASE_URL.replace(/^http/i, 'ws');

/**
 * Resolves relative server upload paths (/uploads/...) against API_BASE_URL while
 * leaving public assets (/PFP2.png), data URIs, and full URLs untouched.
 */
export function resolveMediaUrl(url) {
  if (!url) return '';
  if (url.startsWith('/uploads/')) {
    return `${API_BASE_URL}${url}`;
  }
  return url;
}

export const api = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
});

api.interceptors.request.use((config) => {
  const token = localStorage.getItem('token');
  if (token) {
    config.headers = config.headers || {};
    if (!config.headers.Authorization) {
      config.headers.Authorization = `Bearer ${token}`;
    }
  }
  return config;
});

/**
 * Stale-while-revalidate GET helper backed by IndexedDB + HTTP ETag (304 Not Modified).
 * - Immediately calls `onData(cached.data, { fromCache: true })` if cached.
 * - Revalidates against the server with If-None-Match so unchanged responses return 304.
 * - Persists fresh responses in local browser cache.
 */
export async function cachedGet(cacheKey, url, { ttlMs = 10 * 60 * 1000, onData, forceRefresh = false } = {}) {
  const cached = await getCachedEntry(cacheKey);
  if (cached && onData) {
    onData(cached.data, { fromCache: true, stale: cached.stale });
  }

  const headers = {};
  if (!forceRefresh && cached?.etag) {
    headers['If-None-Match'] = cached.etag;
  }

  try {
    const response = await api.get(url, {
      headers,
      validateStatus: (status) => (status >= 200 && status < 300) || status === 304,
    });

    if (response.status === 304 && cached) {
      // Refresh local TTL timestamp without re-rendering unchanged data.
      await setCachedEntry(cacheKey, cached.data, { ttlMs, etag: cached.etag });
      return cached.data;
    }

    const etag = response.headers?.etag || null;
    await setCachedEntry(cacheKey, response.data, { ttlMs, etag });
    if (onData) {
      onData(response.data, { fromCache: false, stale: false });
    }
    return response.data;
  } catch (err) {
    // Offline/network fallback: return cached data cleanly if we already have it.
    if (cached && !err.response) {
      return cached.data;
    }
    throw err;
  }
}

export async function clearSessionAndCaches() {
  await clearAllCaches();
  localStorage.removeItem('token');
  localStorage.removeItem('user');
}
