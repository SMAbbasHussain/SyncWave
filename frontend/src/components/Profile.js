import React, { useState, useEffect, useRef, useCallback } from "react";
import { useNavigate } from "react-router-dom";
import { FaChevronDown, FaCog, FaSignOutAlt, FaUser, FaPlus } from "react-icons/fa";
import "../styles/Profile.css";
import ProfileSettingsModal from './ProfileSettingsModal';
import { api, cachedGet, clearSessionAndCaches, resolveMediaUrl } from "../services/apiClient";
import { invalidateCacheKey } from "../services/localCache";
import realtimeClient from "../services/realtimeClient";

function Profile() {
    const [showDropdown, setShowDropdown] = useState(false);
    const [user, setUser] = useState(null);
    const [loading, setLoading] = useState(true);
    const [userStatus, setUserStatus] = useState('offline');
    const profileContainerRef = useRef(null);
    const profileRef = useRef(null);
    const heartbeatInterval = useRef(null);
    const navigate = useNavigate();
    const [reload, setReload] = useState(false);
    const [showProfileSettingsModal, setShowProfileSettingsModal] = useState(false);

    const handleLogout = useCallback(async () => {
        if (heartbeatInterval.current) {
            clearInterval(heartbeatInterval.current);
        }

        try {
            if ('serviceWorker' in navigator && 'PushManager' in window) {
                const registration = await navigator.serviceWorker.ready;
                const subscription = await registration.pushManager.getSubscription();
                if (subscription) {
                    await api.post('/api/notifications/unsubscribe', { endpoint: subscription.endpoint });
                    await subscription.unsubscribe();
                }
            }
        } catch {
            // Proceed with logout even if push unsubscribe fails
        } finally {
            try {
                await api.get('/api/auth/logout');
            } catch {
                // Proceed with local cleanup
            }
            realtimeClient.disconnect();
            await clearSessionAndCaches();
            setUser(null);
            setUserStatus('offline');
            window.location.href = '/login';
        }
    }, []);

    const sendHeartbeat = useCallback(async () => {
        try {
            const token = localStorage.getItem('token');
            if (token) {
                await api.patch('/api/users/heartbeat', {});
            }
        } catch (error) {
            if (error.response?.status === 401) {
                handleLogout();
            }
        }
    }, [handleLogout]);

    useEffect(() => {
        const startHeartbeat = () => {
            if (heartbeatInterval.current) clearInterval(heartbeatInterval.current);
            heartbeatInterval.current = setInterval(sendHeartbeat, 5 * 60 * 1000);
        };

        const loadUserData = async () => {
            try {
                const token = localStorage.getItem('token');
                if (!token) {
                    setLoading(false);
                    return;
                }

                await cachedGet('user:me', '/api/users/me', {
                    ttlMs: 5 * 60 * 1000,
                    forceRefresh: reload,
                    onData: (data) => {
                        const u = data?.user;
                        if (!u) return;
                        const completeUserData = {
                            _id: u._id,
                            isLoggedIn: true,
                            username: u.username,
                            email: u.email,
                            phoneNo: u.phoneNo || '',
                            profilePic: u.profilePic || '/PFP2.png',
                            bio: u.bio || '',
                            status: u.status || 'online',
                        };
                        localStorage.setItem('user', JSON.stringify(completeUserData));
                        setUser(completeUserData);
                        setUserStatus(completeUserData.status);
                        setLoading(false);
                    },
                });
                startHeartbeat();
            } catch (error) {
                if (error.response?.status === 401) {
                    handleLogout();
                }
            } finally {
                setLoading(false);
                if (reload) setReload(false);
            }
        };

        loadUserData();

        const handleUserUpdate = (e) => {
            if (!e.detail) return;
            setUser(e.detail);
            setUserStatus(e.detail.status || 'online');
        };

        window.addEventListener('userUpdated', handleUserUpdate);
        return () => {
            window.removeEventListener('userUpdated', handleUserUpdate);
            if (heartbeatInterval.current) {
                clearInterval(heartbeatInterval.current);
            }
        };
    }, [reload, sendHeartbeat, handleLogout]);

    useEffect(() => {
        const handleClickOutside = (event) => {
            if (showDropdown && profileContainerRef.current && !profileContainerRef.current.contains(event.target) && !showProfileSettingsModal) {
                setShowDropdown(false);
            }
        };
        if (showDropdown) {
            document.addEventListener('mousedown', handleClickOutside);
        }
        return () => {
            document.removeEventListener('mousedown', handleClickOutside);
        };
    }, [showDropdown, showProfileSettingsModal]);

    const convertToBase64 = (file) =>
        new Promise((resolve, reject) => {
            const reader = new FileReader();
            reader.onloadend = () => resolve(reader.result);
            reader.onerror = reject;
            reader.readAsDataURL(file);
        });

    const handleSaveProfileSettings = async (updatedData) => {
        try {
            let base64Image = null;
            if (updatedData.photo instanceof File) {
                base64Image = await convertToBase64(updatedData.photo);
            }

            const payload = {
                username: updatedData.username,
                bio: updatedData.bio,
                status: updatedData.status,
                profilePic: base64Image || user?.profilePic,
            };
            const { data } = await api.put('/api/users/profile', payload);
            const srvUser = data.user || {};
            const updatedUser = {
                ...user,
                _id: srvUser._id || user?._id,
                username: srvUser.username || updatedData.username,
                bio: srvUser.bio !== undefined ? srvUser.bio : updatedData.bio,
                status: srvUser.status || updatedData.status,
                profilePic: srvUser.profilePic || user?.profilePic,
                phoneNo: srvUser.phoneNo !== undefined ? srvUser.phoneNo : (user?.phoneNo || ''),
                isLoggedIn: true,
            };
            localStorage.setItem('user', JSON.stringify(updatedUser));
            await invalidateCacheKey('user:me');
            setUser(updatedUser);
            setUserStatus(updatedUser.status);
            window.dispatchEvent(new CustomEvent('userUpdated', { detail: updatedUser }));
            setReload(true);
        } catch (error) {
            console.error('Error updating profile:', error);
            alert('Error updating profile: ' + (error.response?.data?.error || error.message));
        }
    };

    const getStatusDisplay = () => {
        if (!user) return "Offline";
        return userStatus.charAt(0).toUpperCase() + userStatus.slice(1);
    };

    const getStatusColor = () => {
        switch (userStatus) {
            case 'online': return '#4ade80';
            case 'away': return '#facc15';
            case 'offline': return '#94a3b8';
            default: return '#94a3b8';
        }
    };

    if (loading) {
        return (
            <div className="profile-section">
                <div className="profile-skeleton">
                    <div className="avatar-skeleton"></div>
                    <div className="name-skeleton"></div>
                </div>
            </div>
        );
    }

    return (
        <div className="profile-container" ref={profileContainerRef}>
            <div
                className="profile-trigger"
                onClick={() => setShowDropdown(!showDropdown)}
            >
                <div className="profile-section" ref={profileRef}>
                    <div className="profile-content">
                        <div className="dropdown-toggle">
                            <FaChevronDown className={`dropdown-icon ${showDropdown ? "active" : ""}`} />
                        </div>
                        <div className="profile-info">
                            <span className="profile-name">
                                {user?.username || "Guest"}
                            </span>
                            <span className="profile-status" style={{ color: getStatusColor() }}>
                                <span
                                    className="status-indicator"
                                    style={{ backgroundColor: getStatusColor() }}
                                ></span>
                                {getStatusDisplay()}
                            </span>
                        </div>
                        <div className="profile-avatar-container">
                            {user?.profilePic ? (
                                <img
                                    src={resolveMediaUrl(user.profilePic)}
                                    alt="Profile"
                                    className="profile-avatar"
                                    onError={(e) => {
                                        e.target.src = "/PFP2.png";
                                        e.target.className = "profile-avatar placeholder";
                                    }}
                                />
                            ) : (
                                <div className="profile-avatar placeholder">
                                    <FaUser className="default-avatar" />
                                </div>
                            )}
                        </div>
                    </div>
                </div>
            </div>

            {showDropdown && (
                <>
                    <div className="profile-dropdown-backdrop" onClick={() => setShowDropdown(false)} />
                    <div className="profile-dropdown">
                        <div className="dropdown-header">
                            <div className="dropdown-avatar-container">
                                {user?.profilePic ? (
                                    <img
                                        src={resolveMediaUrl(user.profilePic)}
                                        alt="Profile"
                                        className="dropdown-avatar"
                                        onError={(e) => {
                                            e.target.src = "/PFP2.png";
                                            e.target.className = "dropdown-avatar placeholder";
                                        }}
                                    />
                                ) : (
                                    <div className="dropdown-avatar placeholder">
                                        <FaUser className="default-avatar" />
                                    </div>
                                )}
                            </div>
                            <div className="dropdown-user-info">
                                <span className="dropdown-username">{user?.username}</span>
                                <span className="dropdown-email">{user?.email}</span>
                                <span className="dropdown-status" style={{ color: getStatusColor() }}>
                                    {getStatusDisplay()}
                                </span>
                            </div>
                        </div>
                        <div className="dropdown-divider"></div>
                        <div className="dropdown-menu">
                            <div
                                className="dropdown-item"
                                onClick={() => {
                                    setShowDropdown(false);
                                    setShowProfileSettingsModal(true);
                                }}
                            >
                                <FaCog className="dropdown-icon" />
                                <span>Profile Settings</span>
                            </div>
                            {user ? (
                                <div
                                    className="dropdown-item logout"
                                    onClick={() => {
                                        handleLogout();
                                        setShowDropdown(false);
                                    }}
                                >
                                    <FaSignOutAlt className="dropdown-icon" />
                                    <span>Sign Out</span>
                                </div>
                            ) : (
                                <div
                                    className="dropdown-item"
                                    onClick={() => {
                                        setShowDropdown(false);
                                        navigate('/signup');
                                    }}
                                >
                                    <FaPlus className="dropdown-icon" />
                                    <span>Create Account</span>
                                </div>
                            )}
                        </div>
                    </div>
                </>
            )}

            <ProfileSettingsModal
                isOpen={showProfileSettingsModal}
                onClose={() => setShowProfileSettingsModal(false)}
                user={user}
                onSave={handleSaveProfileSettings}
            />
        </div>
    );
}

export default Profile;
