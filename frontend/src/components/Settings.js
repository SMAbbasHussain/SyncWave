import React, { useState, useEffect } from 'react';
import { FaUser, FaComments, FaSignOutAlt, FaUnlock } from 'react-icons/fa';
import '../styles/Settings.css';
import ProfileSettingsModal from './ProfileSettingsModal';
import ConfirmationModal from './ConfirmationModal';
import { useNavigate } from 'react-router-dom';
import { api, cachedGet, clearSessionAndCaches, resolveMediaUrl } from '../services/apiClient';
import realtimeClient from '../services/realtimeClient';

const Settings = () => {
    const [activeSection, setActiveSection] = useState('profile');
    const [showProfileModal, setShowProfileModal] = useState(false);
    const [userData, setUserData] = useState({
        profilePic: '/PFP2.png',
        name: 'User Name',
        bio: 'No bio available',
        email: '',
        phoneNo: '',
    });

    const [blockedUsers, setBlockedUsers] = useState([]);
    const [unblockConfirmUser, setUnblockConfirmUser] = useState(null);
    const [showLogoutConfirm, setShowLogoutConfirm] = useState(false);

    const navigate = useNavigate();

    const menuItems = [
        { id: 'profile', label: 'Profile', icon: FaUser },
        { id: 'blocked', label: 'Blocked Accounts', icon: FaComments },
    ];

    useEffect(() => {
        const fetchBlockedUsers = async () => {
            try {
                const response = await api.get('/api/users/blocked');
                const formattedData = (response.data || []).map((user) => ({
                    id: user._id,
                    name: user.username,
                    profilePic: resolveMediaUrl(user.profilePic || '/PFP2.png'),
                }));
                setBlockedUsers(formattedData);
            } catch (error) {
                console.error('Error fetching blocked users:', error);
            }
        };
        fetchBlockedUsers();
    }, []);

    useEffect(() => {
        cachedGet('user:me', '/api/users/me', {
            ttlMs: 5 * 60 * 1000,
            onData: (data) => {
                const u = data?.user;
                if (!u) return;
                setUserData({
                    profilePic: resolveMediaUrl(u.profilePic || '/PFP2.png'),
                    name: u.username || 'User Name',
                    bio: u.bio || 'No bio available',
                    email: u.email || 'No email available',
                    phoneNo: u.phoneNo || 'No phone number available',
                });
            },
        }).catch(() => {
            try {
                const stored = JSON.parse(localStorage.getItem('user') || '{}');
                setUserData({
                    profilePic: resolveMediaUrl(stored.profilePic || '/PFP2.png'),
                    name: stored.username || 'User Name',
                    bio: stored.bio || 'No bio available',
                    email: stored.email || 'No email available',
                    phoneNo: stored.phoneNo || stored.phone || 'No phone number available',
                });
            } catch {
                // Ignore
            }
        });
    }, []);

    const confirmLogout = async () => {
        try {
            await api.get('/api/auth/logout');
        } catch {
            // Continue local logout
        }
        realtimeClient.disconnect();
        await clearSessionAndCaches();
        setShowLogoutConfirm(false);
        navigate('/login', { replace: true });
    };

    const handleProfileSave = (updatedData) => {
        setUserData((prev) => ({
            ...prev,
            name: updatedData.username || prev.name,
            bio: updatedData.bio || prev.bio,
            profilePic: updatedData.photo ? URL.createObjectURL(updatedData.photo) : prev.profilePic,
        }));
        setShowProfileModal(false);
    };

    const handleUnblock = async (userId) => {
        try {
            await api.post(`/api/users/unblock/${userId}`, {});
            setBlockedUsers((prev) => prev.filter((user) => user.id !== userId));
            setUnblockConfirmUser(null);
        } catch (error) {
            alert(error.response?.data?.error || error.message);
        }
    };

    const renderProfileContent = () => (
        <div className="settings-profile-content">
            <div className="settings-profile-header">
                <div className="settings-profile-image-section">
                    <div className="settings-profile-image-container">
                        <img src={userData.profilePic} alt="Profile" className="settings-profile-image" />
                    </div>
                    <h3 className="settings-profile-name">{userData.name}</h3>
                </div>
            </div>

            <div className="settings-profile-display-section">
                <div className="settings-profile-display">
                    <div className="settings-display-group">
                        <label>Bio</label>
                        <div className="settings-display-value">
                            {userData.bio || 'No bio available'}
                        </div>
                    </div>

                    <div className="settings-display-group">
                        <label>Email</label>
                        <div className="settings-display-value">
                            {userData.email || 'No email available'}
                        </div>
                    </div>

                    <div className="settings-display-group">
                        <label>Phone Number</label>
                        <div className="settings-display-value">
                            {userData.phoneNo || 'No phone number available'}
                        </div>
                    </div>
                </div>
            </div>

            <div className="settings-profile-separator"></div>

            <div className="settings-logout-section">
                <div className="settings-logout-info">
                    <h4>Sign Out</h4>
                    <p>Sign out of your account to end your current session and clear local browser caches</p>
                </div>
                <button className="settings-logout-button" onClick={() => setShowLogoutConfirm(true)}>
                    <FaSignOutAlt className="settings-logout-icon" />
                    <span>Sign Out</span>
                </button>
            </div>
        </div>
    );

    const renderBlockedAccountsContent = () => (
        <div className="settings-blocked-accounts-content">
            <h3 className="settings-blocked-heading">Blocked Accounts</h3>
            <div className="settings-blocked-description">
                You can manage the accounts you have blocked here. Blocked users cannot send you messages or add you to groups.
            </div>
            <div className="settings-blocked-count">
                Blocked Users ({blockedUsers.length}):
            </div>
            {blockedUsers.length === 0 ? (
                <div className="settings-blocked-empty">You have not blocked any accounts.</div>
            ) : (
                <ul className="settings-blocked-list">
                    {blockedUsers.map((user) => (
                        <li key={user.id} className="settings-blocked-user">
                            <img src={user.profilePic} alt={user.name} className="settings-blocked-user-pic" />
                            <span className="settings-blocked-user-name">{user.name}</span>
                            <button className="settings-unblock-label-btn" title="Unblock" onClick={() => setUnblockConfirmUser(user)}>
                                <FaUnlock className="unblock-icon" />
                                <span>Unblock</span>
                            </button>
                        </li>
                    ))}
                </ul>
            )}
            {unblockConfirmUser && (
                <ConfirmationModal
                    isOpen={!!unblockConfirmUser}
                    message={`Are you sure you want to unblock ${unblockConfirmUser.name}?`}
                    onConfirm={() => handleUnblock(unblockConfirmUser.id)}
                    onCancel={() => setUnblockConfirmUser(null)}
                />
            )}
        </div>
    );

    return (
        <div className="settings-container">
            <div className="settings-left-section">
                <div className="settings-menu">
                    <h2 className="settings-title">Settings</h2>
                    <nav className="settings-nav">
                        {menuItems.map((item) => {
                            const IconComponent = item.icon;
                            return (
                                <button
                                    key={item.id}
                                    className={`settings-menu-item ${activeSection === item.id ? 'active' : ''}`}
                                    onClick={() => setActiveSection(item.id)}
                                >
                                    <IconComponent className="menu-icon" />
                                    <span className="menu-label">{item.label}</span>
                                </button>
                            );
                        })}
                    </nav>
                </div>
            </div>

            <div className="settings-separator"></div>

            <div className="settings-right-section">
                <div className="settings-content">
                    {activeSection === 'blocked' ? renderBlockedAccountsContent() : renderProfileContent()}
                </div>
            </div>

            {showProfileModal && (
                <ProfileSettingsModal
                    isOpen={showProfileModal}
                    onClose={() => setShowProfileModal(false)}
                    user={{
                        username: userData.name,
                        bio: userData.bio,
                        profilePic: userData.profilePic,
                        email: userData.email,
                        status: 'online',
                    }}
                    onSave={handleProfileSave}
                />
            )}

            {showLogoutConfirm && (
                <ConfirmationModal
                    isOpen={showLogoutConfirm}
                    message="Are you sure you want to log out? Local cached data on this browser will be cleared."
                    onConfirm={confirmLogout}
                    onCancel={() => setShowLogoutConfirm(false)}
                />
            )}
        </div>
    );
};

export default Settings;
