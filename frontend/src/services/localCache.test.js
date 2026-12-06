import {
  setCachedEntry,
  getCachedEntry,
  getCachedSync,
  invalidateCacheKey,
  invalidateCachePrefix,
  clearUserCache,
  clearAllCaches,
  saveDraft,
  getDraft,
  clearDraft,
} from './localCache';

describe('localCache', () => {
  beforeEach(async () => {
    localStorage.clear();
    await clearAllCaches();
  });

  test('stores, retrieves, and scopes cache entries per user', async () => {
    localStorage.setItem('user', JSON.stringify({ _id: 'user-a' }));
    await setCachedEntry('conversations', [{ chatId: 'c1' }], { etag: 'W/"abc"' });

    const hit = await getCachedEntry('conversations');
    expect(hit).not.toBeNull();
    expect(hit.data).toEqual([{ chatId: 'c1' }]);
    expect(hit.etag).toBe('W/"abc"');
    expect(hit.stale).toBe(false);

    // Switching users isolates cache completely.
    localStorage.setItem('user', JSON.stringify({ _id: 'user-b' }));
    const otherHit = await getCachedEntry('conversations');
    expect(otherHit).toBeNull();
  });

  test('supports TTL staleness detection and prefix invalidation', async () => {
    localStorage.setItem('user', JSON.stringify({ _id: 'user-a' }));
    await setCachedEntry('messages:chat1', [{ id: 'm1' }], { ttlMs: -10 });
    await setCachedEntry('messages:chat2', [{ id: 'm2' }], { ttlMs: 60000 });
    await setCachedEntry('friends:list', [{ _id: 'f1' }], { ttlMs: 60000 });

    const staleHit = getCachedSync('messages:chat1');
    expect(staleHit.stale).toBe(true);

    await invalidateCachePrefix('messages:');
    expect(await getCachedEntry('messages:chat1')).toBeNull();
    expect(await getCachedEntry('messages:chat2')).toBeNull();
    expect(await getCachedEntry('friends:list')).not.toBeNull();

    await invalidateCacheKey('friends:list');
    expect(await getCachedEntry('friends:list')).toBeNull();
  });

  test('persists and clears message drafts locally', () => {
    localStorage.setItem('user', JSON.stringify({ _id: 'user-a' }));
    saveDraft('private:c1', 'Draft message text');
    expect(getDraft('private:c1')).toBe('Draft message text');

    clearDraft('private:c1');
    expect(getDraft('private:c1')).toBe('');
  });

  test('clearUserCache removes only the active user data', async () => {
    await setCachedEntry('profile', { name: 'Alice' }, { scope: 'u1' });
    await setCachedEntry('profile', { name: 'Bob' }, { scope: 'u2' });

    await clearUserCache('u1');
    expect(await getCachedEntry('profile', 'u1')).toBeNull();
    expect((await getCachedEntry('profile', 'u2')).data).toEqual({ name: 'Bob' });
  });
});
