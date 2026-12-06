import React, { useState, useEffect, useRef, useCallback } from 'react';
import { FaSearch, FaTimes, FaUserCircle } from 'react-icons/fa';
import { FiPlus } from 'react-icons/fi';
import NewChatModal from './NewChatModal';
import '../styles/PrivateChats.css';
import { getFriends } from '../services/friendService';
import { api, cachedGet, resolveMediaUrl } from '../services/apiClient';
import { invalidateCacheKey } from '../services/localCache';
import realtimeClient from '../services/realtimeClient';

function PrivateChats({ onChatSelect, socket, activeChatId }) {
  const rt = socket || realtimeClient;
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedChatId, setSelectedChatId] = useState(activeChatId || null);
  const [isSearchActive, setIsSearchActive] = useState(false);
  const [isModalOpen, setIsModalOpen] = useState(false);
  const searchInputRef = useRef(null);
  const [chats, setChats] = useState([]);
  const [friends, setFriends] = useState([]);

  useEffect(() => {
    if (activeChatId !== undefined) {
      setSelectedChatId(activeChatId);
    }
  }, [activeChatId]);

  const formatConversations = useCallback((conversations = []) => {
    return conversations.map((conv) => ({
      id: conv.chatId,
      participantId: conv.user?._id || null,
      name: conv.user?.username || 'Unknown User',
      profilePicUrl: resolveMediaUrl(conv.user?.profilePic || ''),
      status: conv.user?.status || 'offline',
      unreadCount: conv.unreadCount || 0,
      lastMessagePreview: conv.lastMessage?.content || '',
    }));
  }, []);

  const loadChats = useCallback(async (forceRefresh = false) => {
    try {
      await cachedGet('conversations:list', '/api/chat/messages/allconversations', {
        ttlMs: 5 * 60 * 1000,
        forceRefresh,
        onData: (data) => {
          setChats(formatConversations(data?.conversations || []));
        },
      });
    } catch (error) {
      console.error('Error fetching chats:', error.response?.data || error.message);
    }
  }, [formatConversations]);

  useEffect(() => {
    getFriends({
      onData: (data) => setFriends(Array.isArray(data) ? data : []),
    }).catch(() => {});
  }, []);

  useEffect(() => {
    loadChats();
  }, [loadChats]);

  // Live WebSocket updates for presence, new messages, and newly initialized chats.
  useEffect(() => {
    const offPresence = rt.on('presenceUpdate', ({ userId, status }) => {
      if (!userId) return;
      setChats((prev) => prev.map((c) => (c.participantId === userId ? { ...c, status: status || 'offline' } : c)));
      setFriends((prev) => prev.map((f) => (f._id === userId ? { ...f, status: status || 'offline' } : f)));
    });
    const offNewMsg = rt.on('newMessage', () => {
      loadChats(true);
    });
    const offChatInit = rt.on('chatInitialized', () => {
      loadChats(true);
    });
    const offFriends = rt.on('friendsUpdated', () => {
      getFriends({ forceRefresh: true, onData: (data) => setFriends(Array.isArray(data) ? data : []) }).catch(() => {});
    });
    return () => {
      offPresence();
      offNewMsg();
      offChatInit();
      offFriends();
    };
  }, [rt, loadChats]);

  const filteredChats = chats.filter((chat) =>
    chat.name.toLowerCase().includes(searchQuery.toLowerCase())
  );

  const handleChatClick = async (chat) => {
    const chatId = typeof chat === 'string' ? chat : chat.id;
    let participantId = typeof chat === 'object' ? chat.participantId : null;
    setSelectedChatId(chatId);

    if (!participantId) {
      try {
        const response = await api.get(`/api/chat/${chatId}/other-participant`);
        participantId = response.data._id;
      } catch (error) {
        console.error('Error fetching participant:', error);
      }
    }

    setChats((prev) => prev.map((c) => (c.id === chatId ? { ...c, unreadCount: 0 } : c)));
    if (onChatSelect) {
      onChatSelect(chatId, participantId);
    }
  };

  const toggleSearch = () => {
    setIsSearchActive(!isSearchActive);
    if (!isSearchActive) {
      setTimeout(() => searchInputRef.current?.focus(), 100);
    } else {
      setSearchQuery('');
    }
  };

  const handleCloseSearch = (e) => {
    e.stopPropagation();
    setIsSearchActive(false);
    setSearchQuery('');
  };

  const handleStartNewChat = async (participantId) => {
    try {
      const response = await api.post('/api/chat/initialize', { participantId });
      const { chat } = response.data;
      const token = localStorage.getItem('token');
      const userId = JSON.parse(atob(token.split('.')[1])).userId;
      const friend = chat.participants.find((p) => p._id !== userId);

      if (friend) {
        const newChat = {
          id: chat._id,
          participantId: friend._id,
          name: friend.username,
          status: friend.status || 'offline',
          profilePicUrl: resolveMediaUrl(friend.profilePic || ''),
          unreadCount: 0,
        };
        setChats((prevChats) => [newChat, ...prevChats.filter((c) => c.id !== chat._id)]);
        await invalidateCacheKey('conversations:list');
        handleChatClick(newChat);
      }
    } catch (error) {
      console.error('Error starting new chat:', error.response?.data || error.message);
      alert(error.response?.data?.error || 'Failed to start chat.');
    }
  };

  const displayedChats = searchQuery.trim() === '' ? chats : filteredChats;

  return (
    <>
      <div className="private-chats-header">
        <div className={`header-content ${isSearchActive ? 'search-active' : ''}`}>
          <h2 className="header-title">Private Chats</h2>
          <div className="header-actions">
            <button
              className="action-btn create-btn"
              title="Start New Chat"
              onClick={() => setIsModalOpen(true)}
            >
              <FiPlus className="action-icon" />
            </button>
            <button
              className={`search-toggle ${isSearchActive ? 'active' : ''}`}
              onClick={toggleSearch}
              aria-label="Toggle search"
            >
              <FaSearch />
              <span className="search-label">Search</span>
            </button>
          </div>
        </div>
        <div className={`search-container ${isSearchActive ? 'active' : ''}`}>
          <div className="search-bar">
            <FaSearch className="search-icon search-icon-left" />
            <input
              ref={searchInputRef}
              type="text"
              placeholder="Search chats..."
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
            />
            <button
              className="search-close-button"
              onClick={handleCloseSearch}
              aria-label="Close search"
            >
              <FaTimes className="search-icon" />
            </button>
          </div>
        </div>
      </div>
      <div className="chat-list">
        {displayedChats.length > 0 ? (
          displayedChats.map((chat) => (
            <div
              key={chat.id}
              className={`chat-item ${selectedChatId === chat.id ? 'active' : ''}`}
              onClick={() => handleChatClick(chat)}
            >
              <div className="avatar">
                {chat.profilePicUrl ? (
                  <img src={chat.profilePicUrl} alt={`${chat.name}'s avatar`} className="avatar-img" />
                ) : (
                  <FaUserCircle className="avatar-icon" />
                )}
                <div className={`status-indicator ${chat.status}`} />
              </div>
              <div className="chat-info">
                <h3 className="chat-name">
                  {chat.name}
                  {chat.unreadCount > 0 && (
                    <span
                      style={{
                        marginLeft: '8px',
                        fontSize: '0.7rem',
                        padding: '1px 6px',
                        borderRadius: '999px',
                        background: '#38bdf8',
                        color: '#0f172a',
                        fontWeight: 700,
                      }}
                    >
                      {chat.unreadCount}
                    </span>
                  )}
                </h3>
              </div>
            </div>
          ))
        ) : searchQuery.trim() !== '' ? (
          <div className="no-results">
            No chats found matching "{searchQuery}"
          </div>
        ) : (
          <div className="no-results">
            No conversations yet. Click + to start chatting with a friend!
          </div>
        )}
      </div>

      <NewChatModal
        isOpen={isModalOpen}
        onClose={() => setIsModalOpen(false)}
        onStartChat={handleStartNewChat}
        friends={friends}
      />
    </>
  );
}

export default PrivateChats;
