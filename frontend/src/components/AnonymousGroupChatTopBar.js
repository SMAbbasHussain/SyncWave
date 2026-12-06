import React, { useState, useEffect } from 'react';
import { FaUsers } from 'react-icons/fa';
import ChatDropdownMenu from './ChatDropdownMenu';
import ConfirmationModal from './ConfirmationModal';
import AnonymousGroupInfoModal from './AnonymousGroupInfoModal';
import '../styles/ChatScreen.css';
import { api, resolveMediaUrl } from '../services/apiClient';

function AnonymousGroupChatTopBar({ groupId, onLeaveSuccess, onClearSuccess }) {
    const [group, setGroup] = useState(null);
    const [isDropdownOpen, setIsDropdownOpen] = useState(false);
    const [showClearChatConfirm, setShowClearChatConfirm] = useState(false);
    const [showLeaveGroupConfirm, setShowLeaveGroupConfirm] = useState(false);
    const [isMuted, setIsMuted] = useState(false);
    const [showGroupInfoModal, setShowGroupInfoModal] = useState(false);

    useEffect(() => {
        const fetchGroupData = async () => {
            try {
                const response = await api.get(`/api/anonymous-groups/${groupId}`);
                setGroup(response.data);
            } catch (error) {
                console.error('Error fetching anonymous group data:', error);
            }
        };

        if (groupId) {
            fetchGroupData();
        }
    }, [groupId]);

    const handleViewGroupInfo = () => {
        setShowGroupInfoModal(true);
        setIsDropdownOpen(false);
    };

    const handleMuteNotifications = () => {
        setIsMuted(!isMuted);
        setIsDropdownOpen(false);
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
            await api.delete(`/api/anonymous-groups/${groupId}/messages`);
            if (onClearSuccess) onClearSuccess();
        } catch (error) {
            console.error('Error clearing chat:', error);
        } finally {
            setShowClearChatConfirm(false);
        }
    };

    const handleConfirmLeaveGroup = async () => {
        try {
            await api.post(`/api/anonymous-groups/${groupId}/leave`, {});
            setShowLeaveGroupConfirm(false);
            if (onLeaveSuccess) {
                onLeaveSuccess();
            }
        } catch (error) {
            console.error('Error leaving group:', error);
        }
    };

    if (!group) return null;

    return (
        <div className="chat-screen-top-bar-content">
            <div className="chat-info">
                <div className="chat-avatar-icon-container anonymous">
                    {group.photo ? (
                        <img src={resolveMediaUrl(group.photo)} alt={`${group.name}'s avatar`} className="chat-avatar" />
                    ) : (
                        <div className="chat-avatar-icon-container">
                            <FaUsers className="chat-avatar-icon" />
                        </div>
                    )}
                </div>
                <div className="user-status-info">
                    <span className="chat-partner-name">{group.name}</span>
                    <div className="user-status-row">
                        <span className="group-category">{group.category || 'Anonymous Chat'}</span>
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
                    type="anonymous"
                    onViewGroupInfo={handleViewGroupInfo}
                    onMuteNotifications={handleMuteNotifications}
                    onClearChat={handleClearChat}
                    onLeaveGroup={handleLeaveGroup}
                    isMuted={isMuted}
                />
            </div>

            {group && showGroupInfoModal && (
                <AnonymousGroupInfoModal
                    group={group}
                    onClose={() => setShowGroupInfoModal(false)}
                    onLeaveSuccess={onLeaveSuccess}
                    isMuted={isMuted}
                    onMuteToggle={handleMuteNotifications}
                />
            )}

            <ConfirmationModal
                isOpen={showClearChatConfirm}
                message="Are you sure you want to clear all messages in this chat?"
                onConfirm={handleConfirmClearChat}
                onClose={() => setShowClearChatConfirm(false)}
                onCancel={() => setShowClearChatConfirm(false)}
                confirmText="Clear"
                cancelText="Cancel"
            />

            <ConfirmationModal
                isOpen={showLeaveGroupConfirm}
                message={`If you leave you may not find "${group.name}" again. You'll also lose all chats of it.`}
                onConfirm={handleConfirmLeaveGroup}
                onClose={() => setShowLeaveGroupConfirm(false)}
                onCancel={() => setShowLeaveGroupConfirm(false)}
                confirmText="Leave Chat"
                cancelText="Cancel"
            />
        </div>
    );
}

export default AnonymousGroupChatTopBar;
