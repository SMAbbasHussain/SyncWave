// Two-tier local browser cache: synchronous L1 in-memory Map + persistent L2 IndexedDB
// (with automatic localStorage fallback for environments without IndexedDB).

const DB_NAME = 'syncwave_local_cache_v1';
const STORE_NAME = 'entries';
const FALLBACK_PREFIX = 'sw_cache_v1:';

const memoryCache = new Map();
let dbPromise = null;

export function getActiveUserScope() {
  try {
    const raw = localStorage.getItem('user');
    if (!raw) return 'anon';
    const parsed = JSON.parse(raw);
    return parsed?._id || parsed?.email || 'anon';
  } catch {
    return 'anon';
  }
}

function scopedKey(key, scope = getActiveUserScope()) {
  return `${scope}:${key}`;
}

function openDB() {
  if (typeof indexedDB === 'undefined') {
    return Promise.resolve(null);
  }
  if (!dbPromise) {
    dbPromise = new Promise((resolve) => {
      try {
        const req = indexedDB.open(DB_NAME, 1);
        req.onupgradeneeded = () => {
          const db = req.result;
          if (!db.objectStoreNames.contains(STORE_NAME)) {
            db.createObjectStore(STORE_NAME, { keyPath: 'key' });
          }
        };
        req.onsuccess = () => resolve(req.result);
        req.onerror = () => resolve(null);
      } catch {
        resolve(null);
      }
    });
  }
  return dbPromise;
}

async function idbGet(fullKey) {
  const db = await openDB();
  if (!db) {
    try {
      const raw = localStorage.getItem(FALLBACK_PREFIX + fullKey);
      return raw ? JSON.parse(raw) : null;
    } catch {
      return null;
    }
  }
  return new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE_NAME, 'readonly');
      const req = tx.objectStore(STORE_NAME).get(fullKey);
      req.onsuccess = () => resolve(req.result || null);
      req.onerror = () => resolve(null);
    } catch {
      resolve(null);
    }
  });
}

async function idbSet(record) {
  const db = await openDB();
  if (!db) {
    try {
      localStorage.setItem(FALLBACK_PREFIX + record.key, JSON.stringify(record));
    } catch {
      // Ignore quota exceeded in fallback storage.
    }
    return;
  }
  return new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE_NAME, 'readwrite');
      tx.objectStore(STORE_NAME).put(record);
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
    } catch {
      resolve();
    }
  });
}

async function idbDelete(fullKey) {
  const db = await openDB();
  if (!db) {
    try {
      localStorage.removeItem(FALLBACK_PREFIX + fullKey);
    } catch {
      // Ignore
    }
    return;
  }
  return new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE_NAME, 'readwrite');
      tx.objectStore(STORE_NAME).delete(fullKey);
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
    } catch {
      resolve();
    }
  });
}

async function idbDeletePrefix(prefix) {
  const db = await openDB();
  if (!db) {
    try {
      const fullPrefix = FALLBACK_PREFIX + prefix;
      for (let i = localStorage.length - 1; i >= 0; i--) {
        const k = localStorage.key(i);
        if (k && k.startsWith(fullPrefix)) {
          localStorage.removeItem(k);
        }
      }
    } catch {
      // Ignore
    }
    return;
  }
  return new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE_NAME, 'readwrite');
      const store = tx.objectStore(STORE_NAME);
      const req = store.openCursor();
      req.onsuccess = (e) => {
        const cursor = e.target.result;
        if (!cursor) return;
        if (typeof cursor.key === 'string' && cursor.key.startsWith(prefix)) {
          cursor.delete();
        }
        cursor.continue();
      };
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
    } catch {
      resolve();
    }
  });
}

/**
 * Synchronous L1 lookup (returns { data, etag, stale } or null).
 */
export function getCachedSync(key, scope) {
  const fullKey = scopedKey(key, scope);
  const rec = memoryCache.get(fullKey);
  if (!rec) return null;
  return {
    data: rec.data,
    etag: rec.etag || null,
    stale: Date.now() > rec.expiresAt,
    updatedAt: rec.updatedAt,
  };
}

/**
 * Async L1 -> L2 (IndexedDB) lookup.
 */
export async function getCachedEntry(key, scope) {
  const fullKey = scopedKey(key, scope);
  const mem = memoryCache.get(fullKey);
  if (mem) {
    return {
      data: mem.data,
      etag: mem.etag || null,
      stale: Date.now() > mem.expiresAt,
      updatedAt: mem.updatedAt,
    };
  }
  const disk = await idbGet(fullKey);
  if (!disk) return null;
  memoryCache.set(fullKey, disk);
  return {
    data: disk.data,
    etag: disk.etag || null,
    stale: Date.now() > disk.expiresAt,
    updatedAt: disk.updatedAt,
  };
}

/**
 * Stores data in L1 memory + L2 IndexedDB with TTL (default 10 minutes) and optional ETag.
 */
export async function setCachedEntry(key, data, { ttlMs = 10 * 60 * 1000, etag = null, scope } = {}) {
  const fullKey = scopedKey(key, scope);
  const now = Date.now();
  const record = {
    key: fullKey,
    data,
    etag,
    updatedAt: now,
    expiresAt: now + ttlMs,
  };
  memoryCache.set(fullKey, record);
  await idbSet(record);
  return record;
}

export async function invalidateCacheKey(key, scope) {
  const fullKey = scopedKey(key, scope);
  memoryCache.delete(fullKey);
  await idbDelete(fullKey);
}

export async function invalidateCachePrefix(prefix, scope) {
  const fullPrefix = scopedKey(prefix, scope);
  for (const k of memoryCache.keys()) {
    if (k.startsWith(fullPrefix)) {
      memoryCache.delete(k);
    }
  }
  await idbDeletePrefix(fullPrefix);
}

export async function clearUserCache(scope = getActiveUserScope()) {
  const prefix = `${scope}:`;
  for (const k of memoryCache.keys()) {
    if (k.startsWith(prefix)) {
      memoryCache.delete(k);
    }
  }
  await idbDeletePrefix(prefix);
}

export async function clearAllCaches() {
  memoryCache.clear();
  const db = await openDB();
  if (!db) {
    try {
      for (let i = localStorage.length - 1; i >= 0; i--) {
        const k = localStorage.key(i);
        if (k && k.startsWith(FALLBACK_PREFIX)) {
          localStorage.removeItem(k);
        }
      }
    } catch {
      // Ignore
    }
    return;
  }
  return new Promise((resolve) => {
    try {
      const tx = db.transaction(STORE_NAME, 'readwrite');
      tx.objectStore(STORE_NAME).clear();
      tx.oncomplete = () => resolve();
      tx.onerror = () => resolve();
    } catch {
      resolve();
    }
  });
}

// --- Local Message Draft Helpers ---

export function saveDraft(chatKey, text) {
  if (!chatKey) return;
  const fullKey = scopedKey(`draft:${chatKey}`);
  const trimmed = typeof text === 'string' ? text : '';
  if (!trimmed) {
    memoryCache.delete(fullKey);
    try {
      localStorage.removeItem(FALLBACK_PREFIX + fullKey);
    } catch {
      // Ignore
    }
    return;
  }
  const rec = { key: fullKey, data: trimmed, updatedAt: Date.now(), expiresAt: Date.now() + 7 * 24 * 60 * 60 * 1000 };
  memoryCache.set(fullKey, rec);
  try {
    localStorage.setItem(FALLBACK_PREFIX + fullKey, JSON.stringify(rec));
  } catch {
    // Ignore
  }
}

export function getDraft(chatKey) {
  if (!chatKey) return '';
  const fullKey = scopedKey(`draft:${chatKey}`);
  const mem = memoryCache.get(fullKey);
  if (mem && typeof mem.data === 'string') return mem.data;
  try {
    const raw = localStorage.getItem(FALLBACK_PREFIX + fullKey);
    if (!raw) return '';
    const parsed = JSON.parse(raw);
    if (parsed && typeof parsed.data === 'string') {
      memoryCache.set(fullKey, parsed);
      return parsed.data;
    }
  } catch {
    // Ignore
  }
  return '';
}

export function clearDraft(chatKey) {
  saveDraft(chatKey, '');
}
