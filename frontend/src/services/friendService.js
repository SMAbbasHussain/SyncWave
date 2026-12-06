import { api, cachedGet } from './apiClient';
import { invalidateCacheKey } from './localCache';

// Send friend request
export const sendFriendRequest = async (receiverId) => {
  const response = await api.post('/api/friends/requests', { receiverId });
  return response.data;
};

// Accept friend request
export const acceptFriendRequest = async (requestId) => {
  const response = await api.post(`/api/friends/requests/${requestId}/accept`, {});
  await invalidateCacheKey('friends:list');
  return response.data;
};

// Decline friend request
export const declineFriendRequest = async (requestId) => {
  const response = await api.post(`/api/friends/requests/${requestId}/decline`, {});
  return response.data;
};

// Get incoming friend requests
export const getIncomingRequests = async () => {
  const response = await api.get('/api/friends/requests/incoming');
  return response.data;
};

// Get outgoing friend requests
export const getOutgoingRequests = async () => {
  const response = await api.get('/api/friends/requests/outgoing');
  return response.data;
};

// Search users (URL-encoded safely)
export const searchUsers = async (query) => {
  const response = await api.get('/api/users/search', { params: { q: query } });
  return response.data;
};

// Get friends with local IndexedDB + ETag stale-while-revalidate caching
export const getFriends = async ({ onData, forceRefresh = false } = {}) => {
  return cachedGet('friends:list', '/api/friends', {
    ttlMs: 5 * 60 * 1000,
    onData,
    forceRefresh,
  });
};

// Cancel friend request
export const cancelFriendRequest = async (requestId) => {
  const response = await api.delete(`/api/friends/requests/${requestId}`);
  return response.data;
};

// Remove friend
export const removeFriend = async (friendId) => {
  const response = await api.delete(`/api/friends/${friendId}`);
  await invalidateCacheKey('friends:list');
  return response.data;
};
