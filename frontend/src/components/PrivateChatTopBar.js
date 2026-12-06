import React, { useState, useEffect } from 'react';
import { FaUserCircle } from 'react-icons/fa';
import ChatDropdownMenu from './ChatDropdownMenu';
import ConfirmationModal from './ConfirmationModal';
import PrivateProfileModal from './PrivateProfileModal';
import '../styles/ChatScreen.css';
import { api, resolveMediaUrl } from '../services/apiClient';
import realtimeClient from '../services/realtimeClient';

function PrivateChatTopBar({ activeChat, socket, onBlockSuccess, onClearSuccess }) {
    const rt = socket || realtimeClient;
    const [user, setUser] = useState(null);
    const [isDropdownOpen, setIsDropdownOpen] = useState(false);
    const [showClearChatConfirm, setShowClearChatConfirm] = useState(false);
    const [showBlockConfirm, setShowBlockConfirm] = useState(false);
    const [isMuted, setIsMuted] = useState(false);
    const [showProfileModal, setShowProfileModal] = useState(false);

    useEffect(() => {
        const fetchUserData = async () => {
            if (activeChat.otherParticipant) {
                setUser(activeChat.otherParticipant);
                return;
            }
            try {
                const response = await api.get(`/api/chat/${activeChat.chatId}/other-participant`);
                setUser(response.data);
                setIsMuted(Boolean(response.data?.isMuted));
            } catch (error) {
                console.error('Error fetching user data:', error);
            }
        };

        if (activeChat?.chatId) {
            fetchUserData();
        }
    }, [activeChat]);

    useEffect(() => {
        if (!user?._id) return undefined;
        return rt.on('presenceUpdate', ({ userId, status }) => {
            if (userId === user._id) {
                setUser((prev) => (prev ? { ...prev, status: status || 'offline' } : prev));
            }
        });
    }, [rt, user?._id]);

    const handleVisitProfile = () => {
        setShowProfileModal(true);
        setIsDropdownOpen(false);
    };

    const handleMuteNotifications = async () => {
        const nextMuted = !isMuted;
        setIsMuted(nextMuted);
        setIsDropdownOpen(false);
        try {
            await api.put(`/api/chat/${activeChat.chatId}/settings`, { muteNotifications: nextMuted });
        } catch (error) {
            console.error('Error updating mute setting:', error);
            setIsMuted(!nextMuted);
        }
    };

    const handleClearChat = () => {
        setShowClearChatConfirm(true);
        setIsDropdownOpen(false);
    };

    const handleBlockUser = () => {
        setShowBlockConfirm(true);
        setIsDropdownOpen(false);
    };

    const handleConfirmClearChat = async () => {
        try {
            await api.delete(`/api/chat/${activeChat.chatId}/messages`);
            if (onClearSuccess) {
                onClearSuccess();
            }
        } catch (error) {
            console.error('Error clearing chat:', error);
        } finally {
            setShowClearChatConfirm(false);
        }
    };

    const handleConfirmBlockUser = async () => {
        if (!user?._id) {
            alert('Cannot block user: User information is missing.');
            setShowBlockConfirm(false);
            return;
        }
        try {
            await api.post(`/api/users/block/${user._id}`, {});
            if (onBlockSuccess) {
                onBlockSuccess(user._id, activeChat.chatId);
            }
        } catch (error) {
            console.error('Error blocking user:', error);
            alert(error.response?.data?.error || 'An unexpected error occurred. Please try again.');
        } finally {
            setShowBlockConfirm(false);
        }
    };

    if (!user) return null;

    return (
        <div className="chat-screen-top-bar-content">
            <div className="chat-info">
                {user.profilePic ? (
                    <img
                        src={resolveMediaUrl(user.profilePic)}
                        alt={`${user.username}'s avatar`}
                        className="chat-avatar"
                    />
                ) : (
                    <div className="chat-avatar-icon-container">
                        <FaUserCircle className="chat-avatar-icon" />
                    </div>
                )}
                <div className="user-status-info">
                    <span className="chat-partner-name">{user.username}</span>
                    <div className="user-status-row">
                        <span className="user-status-text">{user.status || 'offline'}</span>
                    </div>
                </div>
            </div>
            <div style={{ position: 'relative' }}>
                <div className="hamburger-icon" onClick={() => setIsDropdownOpen(!isDropdownOpen)} title="More options">
                    <div className="hamburger-line"></div>
                    <div className="hamburger-line middle"></div>
                    <div className="hamburger-line"></div>
                </div>

                <ChatDropdownMenu
                    isOpen={isDropdownOpen}
                    onClose={() => setIsDropdownOpen(false)}
                    type="private"
                    onVisitProfile={handleVisitProfile}
                    onMuteNotifications={handleMuteNotifications}
                    onClearChat={handleClearChat}
                    onBlockUser={handleBlockUser}
                    isMuted={isMuted}
                />
            </div>

            <ConfirmationModal
                isOpen={showClearChatConfirm}
                message="Are you sure you want to clear all messages in this chat for yourself?"
                onConfirm={handleConfirmClearChat}
                onClose={() => setShowClearChatConfirm(false)}
                onCancel={() => setShowClearChatConfirm(false)}
                confirmText="Clear Chat"
                cancelText="Cancel"
            />

            <ConfirmationModal
                isOpen={showBlockConfirm}
                message={`Are you sure to block ${user.username}? You'll not be able to communicate with them.`}
                onConfirm={handleConfirmBlockUser}
                onClose={() => setShowBlockConfirm(false)}
                onCancel={() => setShowBlockConfirm(false)}
                confirmText="Block User"
                cancelText="Cancel"
            />

            {showProfileModal && user && (
                <PrivateProfileModal
                    user={user}
                    chatId={activeChat.chatId}
                    isMuted={isMuted}
                    onMuteToggle={handleMuteNotifications}
                    onClose={() => setShowProfileModal(false)}
                />
            )}
        </div>
    );
}

export default PrivateChatTopBar;
