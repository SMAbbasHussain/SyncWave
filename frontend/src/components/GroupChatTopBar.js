import React, { useState, useEffect } from 'react';
import { FaUsers } from 'react-icons/fa';
import ChatDropdownMenu from './ChatDropdownMenu';
import ConfirmationModal from './ConfirmationModal';
import GroupInfoModal from './GroupInfoModal';
import '../styles/ChatScreen.css';
import { api, resolveMediaUrl } from '../services/apiClient';

function GroupChatTopBar({ groupId, onLeaveSuccess, onClearSuccess }) {
    const [group, setGroup] = useState(null);
    const [isDropdownOpen, setIsDropdownOpen] = useState(false);
    const [showClearChatConfirm, setShowClearChatConfirm] = useState(false);
    const [showLeaveGroupConfirm, setShowLeaveGroupConfirm] = useState(false);
    const [isMuted, setIsMuted] = useState(false);
    const [showGroupInfoModal, setShowGroupInfoModal] = useState(false);
    const [reload, setReload] = useState(false);

    const currentUserId = (() => {
        try {
            return JSON.parse(localStorage.getItem('user'))?._id || null;
        } catch {
            return null;
        }
    })();

    useEffect(() => {
        const fetchGroupData = async () => {
            try {
                const response = await api.get(`/api/groups/${groupId}`);
                const data = response.data;
                setGroup(data);
                const myMember = data?.members?.find((m) => m.userId?._id === currentUserId);
                setIsMuted(Boolean(myMember?.muted));
            } catch (error) {
                console.error('Error fetching group data:', error);
            }
        };

        if (groupId) {
            fetchGroupData();
        }
    }, [groupId, reload, currentUserId]);

    const handleViewGroupInfo = () => {
        setShowGroupInfoModal(true);
        setIsDropdownOpen(false);
    };

    const handleMuteNotifications = async () => {
        const prev = isMuted;
        setIsMuted(!prev);
        setIsDropdownOpen(false);
        try {
            const { data } = await api.put(`/api/groups/${groupId}/mute`, { scope: 'self' });
            if (typeof data?.isMuted === 'boolean') {
                setIsMuted(data.isMuted);
            }
        } catch (error) {
            console.error('Error toggling group mute:', error);
            setIsMuted(prev);
        }
    };

    const handleClearChat = () => {
        setShowClearChatConfirm(true);
        setIsDropdownOpen(false);
    };

    const handleLeaveGroup = () => {
        setShowLeaveGroupConfirm(true);
        setIsDropdownOpen(false);
    };

    const handleConfirmClearChat = async () => {
        try {
            await api.delete(`/api/groups/${groupId}/messages`);
            if (onClearSuccess) onClearSuccess();
        } catch (error) {
            console.error('Error clearing group chat:', error);
        } finally {
            setShowClearChatConfirm(false);
        }
    };

    const handleConfirmLeaveGroup = async () => {
        try {
            await api.post(`/api/groups/${groupId}/leave`, {});
            if (onLeaveSuccess) {
                onLeaveSuccess(groupId);
            }
        } catch (error) {
            console.error('Error leaving group:', error);
            alert(error.response?.data?.error || 'An unexpected error occurred. Please try again.');
        } finally {
            setShowLeaveGroupConfirm(false);
        }
    };

    if (!group) return null;

    return (
        <div className="chat-screen-top-bar-content">
            <div className="chat-info">
                {group.photo ? (
                    <img src={resolveMediaUrl(group.photo)} alt={`${group.name}'s avatar`} className="chat-avatar" />
                ) : (
                    <div className="chat-avatar-icon-container">
                        <FaUsers className="chat-avatar-icon" />
                    </div>
                )}
                <div className="user-status-info">
                    <span className="chat-partner-name">{group.name}</span>
                </div>
            </div>

            <div style={{ position: 'relative' }}>
                <div className="hamburger-icon" onClick={() => setIsDropdownOpen(!isDropdownOpen)} title="Group options">
                    <div className="hamburger-line"></div>
                    <div className="hamburger-line middle"></div>
                    <div className="hamburger-line"></div>
                </div>

                <ChatDropdownMenu
                    isOpen={isDropdownOpen}
                    onClose={() => setIsDropdownOpen(false)}
                    type="group"
                    onViewGroupInfo={handleViewGroupInfo}
                    onMuteNotifications={handleMuteNotifications}
                    onClearChat={handleClearChat}
                    onLeaveGroup={handleLeaveGroup}
                    isMuted={isMuted}
                />
            </div>

            <ConfirmationModal
                isOpen={showClearChatConfirm}
                message="Are you sure you want to clear all messages in this group chat for yourself?"
                onConfirm={handleConfirmClearChat}
                onClose={() => setShowClearChatConfirm(false)}
                onCancel={() => setShowClearChatConfirm(false)}
                confirmText="Clear Chat"
                cancelText="Cancel"
            />

            <ConfirmationModal
                isOpen={showLeaveGroupConfirm}
                message={`Are you sure you want to leave "${group.name}"? You will no longer receive messages.`}
                onConfirm={handleConfirmLeaveGroup}
                onClose={() => setShowLeaveGroupConfirm(false)}
                onCancel={() => setShowLeaveGroupConfirm(false)}
                confirmText="Leave Group"
                cancelText="Cancel"
            />

            {group && showGroupInfoModal && (
                <GroupInfoModal
                    group={group}
                    onClose={() => setShowGroupInfoModal(false)}
                    onLeaveSuccess={onLeaveSuccess}
                    isMuted={isMuted}
                    onMuteToggle={handleMuteNotifications}
                    currentUserId={currentUserId}
                    setReload={setReload}
                />
            )}
        </div>
    );
}

export default GroupChatTopBar;
