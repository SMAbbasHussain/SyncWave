import React, { useState, useEffect, useRef, useCallback } from "react";
import "../styles/Groups.css";
import { FaSearch, FaTimes, FaUsers } from "react-icons/fa";
import { FiPlus } from "react-icons/fi";
import CreateGroupModal from "./CreateGroupModal";
import { getFriends } from '../services/friendService';
import { api, cachedGet, resolveMediaUrl } from '../services/apiClient';
import { invalidateCacheKey } from '../services/localCache';
import realtimeClient from '../services/realtimeClient';

function Groups({ onChatSelect, socket, activeGroupId }) {
  const rt = socket || realtimeClient;
  const [searchQuery, setSearchQuery] = useState("");
  const [isSearchActive, setIsSearchActive] = useState(false);
  const [isCreateModalOpen, setIsCreateModalOpen] = useState(false);
  const searchInputRef = useRef(null);
  const [selectedGroupId, setSelectedGroupId] = useState(activeGroupId || null);
  const [groups, setGroups] = useState([]);
  const [friends, setFriends] = useState([]);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState(null);

  useEffect(() => {
    if (activeGroupId !== undefined) {
      setSelectedGroupId(activeGroupId);
    }
  }, [activeGroupId]);

  const loadGroups = useCallback(async (forceRefresh = false) => {
    try {
      await cachedGet('groups:list', '/api/groups', {
        ttlMs: 5 * 60 * 1000,
        forceRefresh,
        onData: (data) => {
          setGroups(Array.isArray(data) ? data : []);
          setIsLoading(false);
        },
      });
      setError(null);
    } catch (err) {
      setError(err.response?.data?.error || 'Failed to fetch groups');
      setIsLoading(false);
    }
  }, []);

  useEffect(() => {
    loadGroups();
  }, [loadGroups]);

  useEffect(() => {
    getFriends({
      onData: (data) => setFriends(Array.isArray(data) ? data : []),
    }).catch(() => {});
  }, []);

  // Real-time group sync
  useEffect(() => {
    const offCreated = rt.on('groupCreated', (group) => {
      if (!group?._id) return;
      setGroups((prev) => [group, ...prev.filter((g) => g._id !== group._id)]);
      invalidateCacheKey('groups:list');
    });
    const offUpdated = rt.on('groupInfoUpdated', (group) => {
      if (!group?._id) return;
      setGroups((prev) => prev.map((g) => (g._id === group._id ? { ...g, ...group } : g)));
      invalidateCacheKey('groups:list');
    });
    const offRemoved = rt.on('removedFromGroup', ({ groupId }) => {
      setGroups((prev) => prev.filter((g) => g._id !== groupId));
      invalidateCacheKey('groups:list');
    });
    return () => {
      offCreated();
      offUpdated();
      offRemoved();
    };
  }, [rt]);

  const filteredGroups = groups.filter((group) =>
    group.name.toLowerCase().includes(searchQuery.toLowerCase())
  );

  const toggleSearch = () => {
    setIsSearchActive(!isSearchActive);
    if (!isSearchActive) {
      setTimeout(() => searchInputRef.current?.focus(), 100);
    } else {
      setSearchQuery("");
    }
  };

  const handleCloseSearch = (e) => {
    e.stopPropagation();
    setIsSearchActive(false);
    setSearchQuery("");
  };

  const handleGroupClick = (groupId) => {
    setSelectedGroupId(groupId);
    if (onChatSelect) {
      onChatSelect(groupId);
    }
  };

  const handleCreateGroup = async (groupData) => {
    try {
      const response = await api.post('/api/groups', {
        name: groupData.title,
        description: groupData.description,
        members: groupData.members,
        photo: groupData.photo,
      });

      if (response.data) {
        const newGroup = response.data;
        setGroups((prevGroups) => [newGroup, ...prevGroups.filter((g) => g._id !== newGroup._id)]);
        await invalidateCacheKey('groups:list');
        setIsCreateModalOpen(false);
      }
    } catch (err) {
      console.error('Error creating group:', err);
      setError(err.response?.data?.error || 'Failed to create group');
    }
  };

  if (isLoading) {
    return <div className="groups-container loading">Loading groups...</div>;
  }

  if (error) {
    return <div className="groups-container error">Error: {error}</div>;
  }

  const displayedGroups = searchQuery.trim() === '' ? groups : filteredGroups;

  return (
    <div className="groups-container">
      <div className="groups-header">
        <div className={`header-content ${isSearchActive ? 'search-active' : ''}`}>
          <h2 className="header-title">Groups</h2>
          <div className="header-actions">
            <button
              className="action-btn create-btn"
              title="Create New Group"
              onClick={() => setIsCreateModalOpen(true)}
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
              placeholder="Search groups..."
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
      <div className="groups-list">
        {displayedGroups.length > 0 ? (
          displayedGroups.map((group) => (
            <div
              key={group._id}
              className={`group-item ${selectedGroupId === group._id ? 'active' : ''}`}
              onClick={() => handleGroupClick(group._id)}
            >
              <div className="group-pic">
                {group.photo ? (
                  <img src={resolveMediaUrl(group.photo)} alt={group.name} className="group-pic-img" />
                ) : (
                  <FaUsers className="group-pic-icon" />
                )}
              </div>
              <div className="group-name">{group.name}</div>
            </div>
          ))
        ) : searchQuery.trim() !== "" ? (
          <div className="no-results">
            No groups found matching "{searchQuery}"
          </div>
        ) : (
          <div className="no-groups-message">
            You don't have any groups yet. Create one to get started!
          </div>
        )}
      </div>

      <CreateGroupModal
        isOpen={isCreateModalOpen}
        onClose={() => setIsCreateModalOpen(false)}
        friends={friends}
        onCreateGroup={handleCreateGroup}
      />
    </div>
  );
}

export default Groups;
