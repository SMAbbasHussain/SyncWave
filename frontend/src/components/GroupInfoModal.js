import React, { useState } from 'react';
import { FaUsers, FaUser, FaEnvelope, FaVolumeMute, FaVolumeUp, FaUserCircle, FaEdit, FaCheck, FaTimes, FaCrown } from 'react-icons/fa';
import ConfirmationModal from './ConfirmationModal';
import '../styles/GroupInfoModal.css';
import { api, resolveMediaUrl } from '../services/apiClient';

function GroupInfoModal({ group, onClose, onLeaveSuccess, isMuted, onMuteToggle, currentUserId, setReload }) {
    const [showLeaveConfirm, setShowLeaveConfirm] = useState(false);
    const [leaveLoading, setLeaveLoading] = useState(false);
    const [leaveError, setLeaveError] = useState('');

    const [isEditingName, setIsEditingName] = useState(false);
    const [newGroupName, setNewGroupName] = useState(group.name);
    const [isEditingDescription, setIsEditingDescription] = useState(false);
    const [newGroupDescription, setNewGroupDescription] = useState(group.description || '');
    const [newGroupImage, setNewGroupImage] = useState(resolveMediaUrl(group.photo || ''));

    const [showTransferAdminConfirm, setShowTransferAdminConfirm] = useState(false);
    const [selectedMemberToAdmin, setSelectedMemberToAdmin] = useState(null);
    const [transferAdminLoading, setTransferAdminLoading] = useState(false);
    const [transferAdminError, setTransferAdminError] = useState('');

    const adminUsers = group.members?.filter((member) => member.role === 'admin') || [];
    const isAdmin = adminUsers.some((admin) => admin.userId?._id === currentUserId);
    const members = group.members || [];
    const groupBio = group.description || 'No group description provided.';

    const handleImageChange = async (e) => {
        const file = e.target.files[0];
        if (!file) return;

        try {
            const reader = new FileReader();
            const photoData = await new Promise((resolve, reject) => {
                reader.onload = () => {
                    setNewGroupImage(reader.result);
                    resolve(reader.result);
                };
                reader.onerror = reject;
                reader.readAsDataURL(file);
            });

            await api.put(`/api/groups/${group._id}`, { photo: photoData });
            setReload((prev) => !prev);
        } catch (error) {
            console.error('Error updating group photo:', error);
            alert('Error updating group photo: ' + (error.response?.data?.error || error.message));
        }
    };

    const handleNameSave = async () => {
        try {
            await api.put(`/api/groups/${group._id}`, { name: newGroupName });
            setIsEditingName(false);
            setReload((prev) => !prev);
        } catch (error) {
            alert('Error updating group name: ' + (error.response?.data?.error || error.message));
        }
    };

    const handleDescriptionSave = async () => {
        try {
            await api.put(`/api/groups/${group._id}`, { description: newGroupDescription });
            setIsEditingDescription(false);
            setReload((prev) => !prev);
        } catch (error) {
            alert('Error updating group description: ' + (error.response?.data?.error || error.message));
        }
    };

    const handleLeaveGroup = async () => {
        setLeaveLoading(true);
        setLeaveError('');
        try {
            await api.post(`/api/groups/${group._id}/leave`, {});
            setShowLeaveConfirm(false);
            onClose();
            if (onLeaveSuccess) {
                onLeaveSuccess(group._id);
            }
        } catch (err) {
            setLeaveError(err.response?.data?.error || err.message || 'Failed to leave group.');
            setShowLeaveConfirm(false);
        } finally {
            setLeaveLoading(false);
        }
    };

    const handleMakeAdminClick = (member) => {
        setSelectedMemberToAdmin(member);
        setShowTransferAdminConfirm(true);
    };

    const handleConfirmTransferAdmin = async () => {
        if (!selectedMemberToAdmin) return;
        setTransferAdminLoading(true);
        setTransferAdminError('');
        try {
            await api.put(`/api/groups/${group._id}/members/role`, {
                userId: selectedMemberToAdmin.userId._id,
                role: 'admin',
                transferAdmin: true,
            });
            setShowTransferAdminConfirm(false);
            setReload((prev) => !prev);
            onClose();
        } catch (err) {
            setTransferAdminError(err.response?.data?.error || 'Failed to transfer admin rights.');
            setShowTransferAdminConfirm(false);
        } finally {
            setTransferAdminLoading(false);
        }
    };

    return (
        <div className="group-info-modal-overlay" onClick={onClose}>
            <div className="group-info-modal" onClick={(e) => e.stopPropagation()}>
                <div className="group-modal-main">
                    <div className="group-modal-main-top">
                        <div className="group-modal-image-section">
                            {isAdmin && (
                                <>
                                    <label htmlFor="group-image-upload" className="group-image-edit-icon">
                                        <FaEdit />
                                    </label>
                                    <input
                                        type="file"
                                        id="group-image-upload"
                                        accept="image/*"
                                        onChange={handleImageChange}
                                        style={{ display: 'none' }}
                                    />
                                </>
                            )}
                            {newGroupImage ? (
                                <img src={newGroupImage} alt="Group" className="group-modal-image" />
                            ) : (
                                <div className="group-modal-image placeholder"><FaUsers size={48} /></div>
                            )}
                        </div>
                        <div className="group-modal-info-section">
                            <div className="group-modal-info-main">
                                <div className="group-modal-name-container">
                                    {isEditingName ? (
                                        <input
                                            type="text"
                                            value={newGroupName}
                                            onChange={(e) => setNewGroupName(e.target.value)}
                                            className="editable-input"
                                        />
                                    ) : (
                                        <div className="group-modal-name">{newGroupName}</div>
                                    )}
                                    {isAdmin && (
                                        <button className="edit-button" onClick={() => (isEditingName ? handleNameSave() : setIsEditingName(true))}>
                                            {isEditingName ? <FaCheck /> : <FaEdit />}
                                        </button>
                                    )}
                                    {isAdmin && isEditingName && (
                                        <button className="cancel-button" onClick={() => { setIsEditingName(false); setNewGroupName(group.name); }}>
                                            <FaTimes />
                                        </button>
                                    )}
                                </div>
                                {adminUsers.length > 0 ? (
                                    adminUsers.map((admin, index) => (
                                        <div key={admin.userId._id || index}>
                                            <div className="group-modal-admin-username">
                                                <FaUser /> Admin: {admin.userId.username} {admin.userId._id === currentUserId && "(You)"}
                                            </div>
                                            {admin.userId.email && (
                                                <div className="group-modal-admin-email">
                                                    <FaEnvelope /> {admin.userId.email}
                                                </div>
                                            )}
                                        </div>
                                    ))
                                ) : null}
                            </div>
                        </div>
                    </div>

                    <div className="group-modal-bio-section">
                        <div className="group-modal-bio-label">
                            Description
                            {isAdmin && (
                                <button className="edit-button" onClick={() => (isEditingDescription ? handleDescriptionSave() : setIsEditingDescription(true))}>
                                    {isEditingDescription ? <FaCheck /> : <FaEdit />}
                                </button>
                            )}
                            {isAdmin && isEditingDescription && (
                                <button className="cancel-button" onClick={() => { setIsEditingDescription(false); setNewGroupDescription(groupBio); }}>
                                    <FaTimes />
                                </button>
                            )}
                        </div>
                        {isEditingDescription ? (
                            <textarea
                                value={newGroupDescription}
                                onChange={(e) => setNewGroupDescription(e.target.value)}
                                className="editable-textarea"
                                rows="3"
                            />
                        ) : (
                            <div className="group-modal-bio">{newGroupDescription || groupBio}</div>
                        )}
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

                    <div className="group-modal-members-section">
                        <div className="group-modal-members-label">Members ({members.length})</div>
                        {transferAdminError && <div className="group-modal-leave-error">{transferAdminError}</div>}
                        <div className="group-modal-members-list">
                            {members.map((member) => (
                                <div key={member.userId._id} className="group-modal-member-item">
                                    {member.userId.profilePic ? (
                                        <img src={resolveMediaUrl(member.userId.profilePic)} alt={member.userId.username} className="member-avatar" />
                                    ) : (
                                        <div className="member-avatar placeholder"><FaUserCircle /></div>
                                    )}
                                    <span className="member-username">{member.userId.username}</span>
                                    {isAdmin && member.userId._id !== currentUserId && member.role !== "admin" && (
                                        <button
                                            className="make-admin-btn"
                                            onClick={() => handleMakeAdminClick(member)}
                                            disabled={transferAdminLoading}
                                        >
                                            <FaCrown /> Make Admin
                                        </button>
                                    )}
                                </div>
                            ))}
                        </div>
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
                    message={`Are you sure you want to leave "${group.name}"?`}
                    onConfirm={handleLeaveGroup}
                    onClose={() => setShowLeaveConfirm(false)}
                    onCancel={() => setShowLeaveConfirm(false)}
                    confirmText="Leave"
                    cancelText="Cancel"
                />

                {selectedMemberToAdmin && (
                    <ConfirmationModal
                        isOpen={showTransferAdminConfirm}
                        message={`Are you sure you want to make ${selectedMemberToAdmin.userId?.username} Admin? You'll transfer Admin access.`}
                        onConfirm={handleConfirmTransferAdmin}
                        onClose={() => setShowTransferAdminConfirm(false)}
                        onCancel={() => setShowTransferAdminConfirm(false)}
                        confirmText="Transfer"
                        cancelText="Cancel"
                    />
                )}

                <button className="group-modal-close-btn" onClick={onClose}>&times;</button>
            </div>
        </div>
    );
}

export default GroupInfoModal;
