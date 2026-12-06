import React, { useState, useEffect, useCallback } from 'react';
import { FiPlus, FiEye, FiEyeOff } from 'react-icons/fi';
import { IoFilterOutline } from 'react-icons/io5';
import CreateAnonymousGroupModal from './CreateAnonymousGroupModal';
import '../styles/AnonymousGroups.css';
import { FaUsers } from 'react-icons/fa';
import { api, resolveMediaUrl } from '../services/apiClient';
import realtimeClient from '../services/realtimeClient';

const CATEGORIES = [
    "Confessions & Secrets",
    "Emotional Support",
    "Random Chats",
    "Deep Conversations",
    "Taboo Topics",
    "Unpopular Opinions",
    "Dark Humor & Memes",
    "Story Sharing",
    "Voice Without Face",
    "Adulting Struggles",
    "Other"
];

const AnonymousGroups = ({ onChatSelect, onToggle, isVisible, socket, activeGroupId }) => {
    const rt = socket || realtimeClient;
    const [selectedCategory, setSelectedCategory] = useState('');
    const [showCategoryDropdown, setShowCategoryDropdown] = useState(false);
    const [selectedGroupId, setSelectedGroupId] = useState(activeGroupId || null);
    const [isCreateModalOpen, setIsCreateModalOpen] = useState(false);
    const [groups, setGroups] = useState([]);

    useEffect(() => {
        if (activeGroupId !== undefined) {
            setSelectedGroupId(activeGroupId);
        }
    }, [activeGroupId]);

    useEffect(() => {
        const handleClickOutside = (event) => {
            if (!event.target.closest('.anon-category-container')) {
                setShowCategoryDropdown(false);
            }
        };
        document.addEventListener('mousedown', handleClickOutside);
        return () => document.removeEventListener('mousedown', handleClickOutside);
    }, []);

    const fetchGroups = useCallback(async () => {
        try {
            const response = await api.get('/api/anonymous-groups');
            setGroups(Array.isArray(response.data) ? response.data : []);
        } catch (err) {
            console.error('Error fetching anonymous groups:', err);
        }
    }, []);

    useEffect(() => {
        fetchGroups();
    }, [fetchGroups]);

    // Live updates for anonymous rooms created, updated counts, or auto-deleted.
    useEffect(() => {
        const offCreated = rt.on('anonymousGroupCreated', (group) => {
            if (!group?._id) return;
            setGroups((prev) => [group, ...prev.filter((g) => g._id !== group._id)]);
        });
        const offUpdated = rt.on('anonymousGroupUpdated', ({ groupId, activeMembersCount }) => {
            setGroups((prev) => prev.map((g) => (g._id === groupId ? { ...g, activeMembersCount } : g)));
        });
        const offDeleted = rt.on('groupDeleted', ({ groupId }) => {
            setGroups((prev) => prev.filter((g) => g._id !== groupId));
            setSelectedGroupId((curr) => (curr === groupId ? null : curr));
        });
        return () => {
            offCreated();
            offUpdated();
            offDeleted();
        };
    }, [rt]);

    const toggleContainer = () => {
        if (onToggle) {
            onToggle(!isVisible);
        }
    };

    const handleCategorySelect = (category) => {
        setSelectedCategory(category);
        setShowCategoryDropdown(false);
    };

    const handleAnonymousGroupClick = (groupId) => {
        if (!groupId || selectedGroupId === groupId) return;
        setSelectedGroupId(groupId);
        rt.emit('joinAnonymousGroup', groupId);
        if (onChatSelect) {
            onChatSelect(groupId);
        }
    };

    const handleCreateGroup = async (groupData) => {
        try {
            const response = await api.post('/api/anonymous-groups', {
                name: groupData.title,
                description: groupData.description,
                photo: groupData.photo,
                category: groupData.category
            });

            if (response.data) {
                const newGroup = response.data;
                setGroups((prevGroups) => [newGroup, ...prevGroups.filter((g) => g._id !== newGroup._id)]);
                setIsCreateModalOpen(false);
                handleAnonymousGroupClick(newGroup._id);
            }
        } catch (err) {
            console.error('Error creating anonymous group:', err);
        }
    };

    const filteredGroups = selectedCategory
        ? groups.filter((group) => group.category === selectedCategory)
        : groups;

    return (
        <div className="anon-groups-wrapper">
            <div className="anon-groups-toggle-button" onClick={toggleContainer}>
                <div className="anon-groups-button-content">
                    <span className="anon-groups-text">Anonymous Groups</span>
                    {isVisible ? <FiEyeOff className="anon-groups-icon" /> : <FiEye className="anon-groups-icon" />}
                </div>
            </div>

            {isVisible && (
                <div className="anon-groups-container visible">
                    <div className="anon-groups-header">
                        <h2>Anonymous Groups</h2>
                        <div className="anon-groups-actions">
                            <div className="anon-category-container">
                                <button
                                    className="anon-action-btn category-btn"
                                    onClick={() => setShowCategoryDropdown(!showCategoryDropdown)}
                                    title="Filter by Category"
                                >
                                    <IoFilterOutline className="action-icon" />
                                </button>
                                {showCategoryDropdown && (
                                    <div className="anon-category-dropdown">
                                        <div
                                            className="category-option"
                                            onClick={() => handleCategorySelect('')}
                                        >
                                            All Categories
                                        </div>
                                        {CATEGORIES.map((category) => (
                                            <div
                                                key={category}
                                                className="category-option"
                                                onClick={() => handleCategorySelect(category)}
                                            >
                                                {category}
                                            </div>
                                        ))}
                                    </div>
                                )}
                            </div>
                            <button
                                className="anon-action-btn create-btn"
                                title="Create New Group"
                                onClick={() => setIsCreateModalOpen(true)}
                            >
                                <FiPlus className="action-icon" />
                            </button>
                        </div>
                    </div>

                    <div className={`anon-groups-list ${showCategoryDropdown ? 'dropdown-visible' : ''}`}>
                        {filteredGroups.map((group) => (
                            <div
                                key={group._id}
                                className={`anon-group-item ${selectedGroupId === group._id ? 'active' : ''}`}
                                onClick={() => handleAnonymousGroupClick(group._id)}
                            >
                                <div className="group-pic">
                                    {group.photo ? (
                                        <img src={resolveMediaUrl(group.photo)} alt={group.name} className="group-pic-img" />
                                    ) : (
                                        <FaUsers className="group-pic-icon" />
                                    )}
                                </div>
                                <div className="anon-group-info">
                                    <span className="anon-group-name">{group.name}</span>
                                    <span className="anon-group-members">{group.activeMembersCount ?? 0} active</span>
                                </div>
                            </div>
                        ))}
                    </div>
                </div>
            )}

            <CreateAnonymousGroupModal
                isOpen={isCreateModalOpen}
                onClose={() => setIsCreateModalOpen(false)}
                onCreateGroup={handleCreateGroup}
            />
        </div>
    );
};

export default AnonymousGroups;
