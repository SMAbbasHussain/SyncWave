import React, { useState, useRef, useEffect, useCallback } from 'react';
import { FaSearch, FaTimes, FaUserPlus, FaUserFriends } from 'react-icons/fa';
import { FiUserPlus, FiUserCheck, FiUserX } from 'react-icons/fi';
import '../styles/FriendsAction.css';
import * as friendService from '../services/friendService';
import ConfirmationModal from './ConfirmationModal';
import { resolveMediaUrl } from '../services/apiClient';

function FriendsAction() {
    const [activeBox, setActiveBox] = useState(null);
    const [activeTab, setActiveTab] = useState('received');
    const [isSearchActive, setIsSearchActive] = useState(false);
    const [searchQuery, setSearchQuery] = useState('');
    const searchInputRef = useRef(null);

    const [receivedRequests, setReceivedRequests] = useState([]);
    const [sentRequests, setSentRequests] = useState([]);
    const [searchResults, setSearchResults] = useState([]);
    const [searchStatus, setSearchStatus] = useState('');
    const [isLoading, setIsLoading] = useState(false);
    const [showRejectConfirm, setShowRejectConfirm] = useState(false);
    const [showCancelConfirm, setShowCancelConfirm] = useState(false);
    const [requestToHandle, setRequestToHandle] = useState(null);
    const [fadingRequests, setFadingRequests] = useState(new Set());
    const [sendRequestError, setSendRequestError] = useState("");

    const loadFriendRequests = useCallback(async () => {
        try {
            setIsLoading(true);
            if (activeTab === 'received') {
                const requests = await friendService.getIncomingRequests();
                setReceivedRequests(Array.isArray(requests) ? requests : []);
            } else {
                const requests = await friendService.getOutgoingRequests();
                setSentRequests(Array.isArray(requests) ? requests : []);
            }
        } catch (error) {
            console.error('Failed to load friend requests:', error);
        } finally {
            setIsLoading(false);
        }
    }, [activeTab]);

    useEffect(() => {
        if (activeBox === 'requests') {
            loadFriendRequests();
        }
    }, [activeBox, activeTab, loadFriendRequests]);

    useEffect(() => {
        if (!sendRequestError) return undefined;
        const timer = setTimeout(() => setSendRequestError(""), 5000);
        return () => clearTimeout(timer);
    }, [sendRequestError]);

    const toggleBox = (box) => {
        setActiveBox(box);
        setSearchQuery("");
        setSearchResults([]);
        setSearchStatus("");
        setSendRequestError("");
    };

    const toggleSearch = (e) => {
        e.stopPropagation();
        setIsSearchActive(!isSearchActive);
        if (!isSearchActive) {
            setTimeout(() => searchInputRef.current?.focus(), 100);
        } else {
            setSearchQuery('');
            setSearchResults([]);
            setSearchStatus('');
        }
    };

    const handleCloseSearch = (e) => {
        e.stopPropagation();
        setIsSearchActive(false);
        setSearchQuery('');
        setSearchResults([]);
        setSearchStatus('');
    };

    const handleSearchChange = async (e) => {
        const query = e.target.value;
        setSearchQuery(query);

        if (query.trim()) {
            try {
                const results = await friendService.searchUsers(query.trim());
                if (!results || results.length === 0) {
                    setSearchStatus('notFound');
                    setSearchResults([]);
                } else {
                    setSearchStatus('');
                    setSearchResults(results);
                }
            } catch (error) {
                console.error('Failed to search users:', error);
                setSearchStatus('error');
                setSearchResults([]);
            }
        } else {
            setSearchResults([]);
            setSearchStatus('');
            setSendRequestError("");
        }
    };

    const startFadeOut = (requestId) => {
        setFadingRequests((prev) => new Set([...prev, requestId]));
        setTimeout(() => {
            setFadingRequests((prev) => {
                const newSet = new Set(prev);
                newSet.delete(requestId);
                return newSet;
            });
        }, 500);
    };

    const handleRequestAction = async (requestId, action) => {
        try {
            if (action === 'accept') {
                await friendService.acceptFriendRequest(requestId);
                startFadeOut(requestId);
                setTimeout(() => {
                    setReceivedRequests((prev) => prev.filter((req) => req._id !== requestId));
                }, 400);
            } else if (action === 'reject') {
                await friendService.declineFriendRequest(requestId);
                setReceivedRequests((prev) => prev.filter((req) => req._id !== requestId));
            } else if (action === 'cancel') {
                await friendService.cancelFriendRequest(requestId);
                setSentRequests((prev) => prev.filter((req) => req._id !== requestId));
            }
        } catch (error) {
            console.error('Failed to process friend request:', error);
        }
    };

    const handleSendRequest = async (userId) => {
        setSendRequestError("");
        try {
            const created = await friendService.sendFriendRequest(userId);
            const user = searchResults.find((u) => u._id === userId);
            const newRequest = created?._id
                ? { ...created, receiver: created.receiver || user }
                : { _id: Date.now().toString(), receiver: user, status: 'pending' };
            setSentRequests((prev) => [newRequest, ...prev]);
            setSearchResults((prev) => prev.filter((u) => u._id !== userId));
        } catch (error) {
            const errorMessage = error.response?.data?.message || error.response?.data?.error || "An error occurred. Please try again.";
            setSendRequestError(errorMessage);
        }
    };

    const handleRejectClick = (requestId, username) => {
        setRequestToHandle({ id: requestId, username, type: 'reject' });
        setShowRejectConfirm(true);
    };

    const handleCancelClick = (requestId, username) => {
        setRequestToHandle({ id: requestId, username, type: 'cancel' });
        setShowCancelConfirm(true);
    };

    const handleConfirmReject = async () => {
        if (requestToHandle?.id) {
            try {
                await friendService.declineFriendRequest(requestToHandle.id);
                startFadeOut(requestToHandle.id);
                setTimeout(() => {
                    setReceivedRequests((prev) => prev.filter((req) => req._id !== requestToHandle.id));
                }, 400);
            } catch (error) {
                console.error('Failed to reject friend request:', error);
            }
        }
        setShowRejectConfirm(false);
        setRequestToHandle(null);
    };

    const handleConfirmCancel = async () => {
        if (requestToHandle?.id) {
            try {
                await friendService.cancelFriendRequest(requestToHandle.id);
                startFadeOut(requestToHandle.id);
                setTimeout(() => {
                    setSentRequests((prev) => prev.filter((req) => req._id !== requestToHandle.id));
                }, 400);
            } catch (error) {
                console.error('Failed to cancel friend request:', error);
            }
        }
        setShowCancelConfirm(false);
        setRequestToHandle(null);
    };

    const renderSearchResult = (user) => (
        <div key={user._id} className="search-result-item">
            <div className="friend-avatar">
                <img src={resolveMediaUrl(user.profilePic) || '/PFP2.png'} alt={user.username} />
            </div>
            <div className="friend-info">
                <span className="friend-username">{user.username}</span>
            </div>
            <button
                className="add-friend-icon"
                onClick={() => handleSendRequest(user._id)}
                title="Send friend request"
            >
                <FiUserPlus />
            </button>
        </div>
    );

    const renderRequestItem = (request, type) => {
        const peer = type === 'received' ? request.sender : request.receiver;
        if (!peer) return null;
        return (
            <div
                key={request._id}
                className={`request-item ${fadingRequests.has(request._id) ? 'fade-out' : ''}`}
            >
                <div className="friend-avatar">
                    <img
                        src={resolveMediaUrl(peer.profilePic) || '/PFP2.png'}
                        alt={peer.username}
                    />
                </div>
                <div className="friend-info">
                    <span className="friend-username">{peer.username}</span>
                    {type === 'sent' && (
                        <span className={`request-status ${request.status}`}>
                            {request.status === 'pending' ? 'Pending' : 'Rejected'}
                        </span>
                    )}
                </div>
                {type === 'received' ? (
                    <div className="request-actions">
                        <button
                            className="accept-request"
                            onClick={() => handleRequestAction(request._id, 'accept')}
                            title="Accept request"
                        >
                            <FiUserCheck />
                        </button>
                        <button
                            className="reject-request"
                            onClick={() => handleRejectClick(request._id, peer.username)}
                            title="Reject request"
                        >
                            <FiUserX />
                        </button>
                    </div>
                ) : (
                    request.status === 'pending' && (
                        <button
                            className="reject-request"
                            onClick={() => handleCancelClick(request._id, peer.username)}
                            title="Cancel request"
                        >
                            <FiUserX />
                        </button>
                    )
                )}
            </div>
        );
    };

    return (
        <div className="friends-action-container">
            <div className="action-buttons">
                <button
                    className={`action-button ${activeBox === 'addFriend' ? 'active' : ''}`}
                    onClick={() => toggleBox('addFriend')}
                >
                    <FaUserPlus />
                    <span>Add Friend</span>
                </button>
                <button
                    className={`action-button ${activeBox === 'requests' ? 'active' : ''}`}
                    onClick={() => toggleBox('requests')}
                >
                    <FaUserFriends />
                    <span>Friend Requests</span>
                </button>
            </div>

            {activeBox === 'addFriend' && (
                <div className="action-box">
                    <div className="action-box-header">
                        <div className={`header-content ${isSearchActive ? 'search-active' : ''}`}>
                            <h3>Add Friend</h3>
                            <button
                                type="button"
                                className={`search-toggle ${isSearchActive ? 'active' : ''}`}
                                onClick={toggleSearch}
                                aria-label={isSearchActive ? 'Close search' : 'Open search'}
                            >
                                <FaSearch />
                                <span>Search</span>
                            </button>
                        </div>
                        <div className={`search-container ${isSearchActive ? 'active' : ''}`}>
                            <div className="search-bar">
                                <FaSearch className="search-icon" />
                                <input
                                    ref={searchInputRef}
                                    type="text"
                                    placeholder="Search by username or email..."
                                    value={searchQuery}
                                    onChange={handleSearchChange}
                                    autoFocus
                                />
                                <button
                                    className="search-close-button"
                                    onClick={handleCloseSearch}
                                    aria-label="Close search"
                                >
                                    <FaTimes />
                                </button>
                            </div>
                        </div>
                    </div>

                    {isSearchActive && searchQuery && (
                        <div className="search-results-container">
                            {searchStatus === 'notFound' ? (
                                <div className="no-results">User is not registered</div>
                            ) : (
                                searchResults.map(renderSearchResult)
                            )}
                            {sendRequestError && (
                                <div className="friend-request-error" style={{ animation: 'fadeOut 5s ease-out forwards' }}>
                                    {sendRequestError}
                                </div>
                            )}
                        </div>
                    )}
                </div>
            )}

            {activeBox === 'requests' && (
                <div className="action-box">
                    <div className="action-box-header">
                        <h3>Friend Requests</h3>
                    </div>

                    <div className="request-tabs">
                        <button
                            className={`tab-button ${activeTab === 'received' ? 'active' : ''}`}
                            onClick={() => setActiveTab('received')}
                        >
                            Received
                        </button>
                        <button
                            className={`tab-button ${activeTab === 'sent' ? 'active' : ''}`}
                            onClick={() => setActiveTab('sent')}
                        >
                            Sent
                        </button>
                    </div>

                    <div className="requests-list">
                        {isLoading ? (
                            <div className="no-results">Loading...</div>
                        ) : activeTab === 'received' ? (
                            receivedRequests.length > 0 ? (
                                receivedRequests.map((request) => renderRequestItem(request, 'received'))
                            ) : (
                                <div className="no-results">No received requests</div>
                            )
                        ) : (
                            sentRequests.length > 0 ? (
                                sentRequests.map((request) => renderRequestItem(request, 'sent'))
                            ) : (
                                <div className="no-results">No sent requests</div>
                            )
                        )}
                    </div>
                </div>
            )}

            <ConfirmationModal
                isOpen={showRejectConfirm}
                message="Are you sure you want to reject this friend request?"
                onConfirm={handleConfirmReject}
                onClose={() => { setShowRejectConfirm(false); setRequestToHandle(null); }}
                onCancel={() => { setShowRejectConfirm(false); setRequestToHandle(null); }}
                confirmText="Reject"
                cancelText="Cancel"
            />

            <ConfirmationModal
                isOpen={showCancelConfirm}
                message="Are you sure you want to cancel this friend request?"
                onConfirm={handleConfirmCancel}
                onClose={() => { setShowCancelConfirm(false); setRequestToHandle(null); }}
                onCancel={() => { setShowCancelConfirm(false); setRequestToHandle(null); }}
                confirmText="Cancel Request"
                cancelText="Keep Request"
            />
        </div>
    );
}

export default FriendsAction;
