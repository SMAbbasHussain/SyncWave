import React, { useState } from 'react';
import { FaUsers, FaVolumeMute, FaVolumeUp, FaHashtag } from 'react-icons/fa';
import ConfirmationModal from './ConfirmationModal';
import '../styles/GroupInfoModal.css';
import { api, resolveMediaUrl } from '../services/apiClient';

function AnonymousGroupInfoModal({ group, onClose, onLeaveSuccess, isMuted, onMuteToggle }) {
    const [showLeaveConfirm, setShowLeaveConfirm] = useState(false);
    const [leaveLoading, setLeaveLoading] = useState(false);
    const [leaveError, setLeaveError] = useState('');

    const handleLeaveGroup = async () => {
        setLeaveLoading(true);
        setLeaveError('');
        try {
            await api.post(`/api/anonymous-groups/${group._id}/leave`, {});
            setShowLeaveConfirm(false);
            onClose();
            if (onLeaveSuccess) {
                onLeaveSuccess();
            }
        } catch (err) {
            setLeaveError(err.response?.data?.error || 'Failed to leave group.');
        } finally {
            setLeaveLoading(false);
        }
    };

    return (
        <div className="group-info-modal-overlay" onClick={onClose}>
            <div className="group-info-modal" onClick={(e) => e.stopPropagation()}>
                <div className="group-modal-main">
                    <div className="group-modal-main-top">
                        <div className="group-modal-image-section">
                            {group.photo ? (
                                <img src={resolveMediaUrl(group.photo)} alt="Group" className="group-modal-image" />
                            ) : (
                                <div className="group-modal-image placeholder"><FaUsers size={48} /></div>
                            )}
                        </div>
                        <div className="group-modal-info-section">
                            <div className="group-modal-info-main">
                                <div className="group-modal-name-container">
                                    <div className="group-modal-name">{group.name}</div>
                                </div>
                                <div className="group-modal-category">
                                    <FaHashtag /> {group.category}
                                </div>
                                <div className="group-modal-members-count">
                                    <FaUsers /> Active Members: {group.activeMembersCount ?? group.memberCount ?? 0}
                                </div>
                            </div>
                        </div>
                    </div>

                    <div className="group-modal-bio-section">
                        <div className="group-modal-bio-label">Description</div>
                        <div className="group-modal-bio">{group.description || 'No group description provided.'}</div>
                    </div>

                    <div className="group-modal-mute-toggle">
                        <span className="mute-label">
                            {isMuted ? <><FaVolumeMute /> <span className="mute-text">Mute Notifications</span></> : <><FaVolumeUp /> <span className="mute-text">Unmute Notifications</span></>}
                        </span>
                        <label className="toggle-switch">
                            <input
                                type="checkbox"
                                checked={isMuted}
                                onChange={onMuteToggle}
                            />
                            <span className="slider round"></span>
                        </label>
                    </div>
                </div>

                <div className="group-modal-separator" />

                <div className="group-modal-leave-section">
                    <button
                        className="group-modal-action-btn block"
                        onClick={() => setShowLeaveConfirm(true)}
                        disabled={leaveLoading}
                    >
                        Leave Group
                    </button>
                    <div className="group-modal-leave-msg centered">
                        This action will prevent you from sending or receiving messages in this Group.
                    </div>
                    {leaveError && <div className="group-modal-leave-error">{leaveError}</div>}
                </div>

                <ConfirmationModal
                    isOpen={showLeaveConfirm}
                    message={`If you leave you may not find "${group.name}" again. You'll also lose all chats of it.`}
                    onConfirm={handleLeaveGroup}
                    onClose={() => setShowLeaveConfirm(false)}
                    onCancel={() => setShowLeaveConfirm(false)}
                    confirmText="Leave"
                    cancelText="Cancel"
                />

                <button className="group-modal-close-btn" onClick={onClose}>&times;</button>
            </div>
        </div>
    );
}

export default AnonymousGroupInfoModal;
