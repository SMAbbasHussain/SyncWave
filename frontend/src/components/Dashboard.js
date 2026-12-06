import React, { useState, useEffect, useCallback } from "react";
import { ToastContainer, toast } from 'react-toastify';
import 'react-toastify/dist/ReactToastify.css';

import PrivateChats from "./PrivateChats";
import AiChat from "./AiChat";
import Groups from "./Groups";
import AnonymousGroups from "./AnonymousGroups";
import Profile from "./Profile";
import ChatScreen from "./ChatScreen";
import Friends from "./Friends";
import FriendsAction from "./FriendsAction";
import Settings from "./Settings";
import "../styles/Dashboard.css";
import { api } from "../services/apiClient";
import realtimeClient from "../services/realtimeClient";

function urlBase64ToUint8Array(base64String) {
    const padding = '='.repeat((4 - base64String.length % 4) % 4);
    const base64 = (base64String + padding)
        .replace(/-/g, '+')
        .replace(/_/g, '/');
    const rawData = window.atob(base64);
    const outputArray = new Uint8Array(rawData.length);
    for (let i = 0; i < rawData.length; ++i) {
        outputArray[i] = rawData.charCodeAt(i);
    }
    return outputArray;
}

function Dashboard({ activeNavItem = 'home', onNavigate }) {
    const [activeChat, setActiveChat] = useState({ type: 'none' });
    const [showAnonymousGroups, setShowAnonymousGroups] = useState(false);

    const handleChatSelect = useCallback((chatType, chatId, pid) => {
        setActiveChat({ type: chatType, chatId, pid });
    }, []);

    const handleNotificationClick = useCallback((notification) => {
        if (notification.type === 'private') {
            if (onNavigate) onNavigate('home');
            handleChatSelect('private', notification.chatId, notification.sender?._id);
        } else if (notification.type === 'group' || notification.type === 'mention') {
            if (onNavigate) onNavigate('groups');
            setShowAnonymousGroups(false);
            handleChatSelect('group', notification.groupId);
        } else if (notification.type === 'friend_request_received' || notification.type === 'friend_request_accepted') {
            if (onNavigate) onNavigate('friends');
        }
    }, [handleChatSelect, onNavigate]);

    useEffect(() => {
        const token = localStorage.getItem('token');
        if (!token) {
            return;
        }

        realtimeClient.connect(token);

        const offNotif = realtimeClient.on('notification', (notification) => {
            if (!notification) return;
            switch (notification.type) {
                case 'private':
                    toast.info(`New message from ${notification.title}`, {
                        onClick: () => handleNotificationClick(notification)
                    });
                    break;
                case 'group':
                    toast.success(`New message in ${notification.title}`, {
                        onClick: () => handleNotificationClick(notification)
                    });
                    break;
                case 'mention':
                    toast.warn(`You were mentioned in ${notification.title}`, {
                        autoClose: 10000,
                        onClick: () => handleNotificationClick(notification)
                    });
                    break;
                default:
                    toast.info(notification.body || notification.title || 'New notification', {
                        onClick: () => handleNotificationClick(notification)
                    });
            }
        });

        return () => {
            offNotif();
        };
    }, [handleNotificationClick]);

    // Optional browser push subscription (only when backend has VAPID configured)
    useEffect(() => {
        const subscribeToPushNotifications = async () => {
            if (!('serviceWorker' in navigator) || !('PushManager' in window)) {
                return;
            }
            try {
                const { data } = await api.get('/api/notifications/vapid-public-key');
                if (!data?.enabled || !data?.publicKey) {
                    return;
                }
                const registration = await navigator.serviceWorker.ready;
                let subscription = await registration.pushManager.getSubscription();
                if (subscription === null) {
                    const convertedVapidKey = urlBase64ToUint8Array(data.publicKey);
                    subscription = await registration.pushManager.subscribe({
                        userVisibleOnly: true,
                        applicationServerKey: convertedVapidKey
                    });
                    await api.post('/api/notifications/subscribe', subscription);
                }
            } catch {
                // Push notifications are optional in local mode
            }
        };

        if (typeof Notification !== 'undefined' && Notification.permission === 'granted') {
            subscribeToPushNotifications();
        }
    }, []);

    useEffect(() => {
        if (activeNavItem === 'home' && ['group', 'anonymousGroup'].includes(activeChat.type)) {
            setActiveChat({ type: 'none' });
            setShowAnonymousGroups(false);
        } else if (activeNavItem === 'groups' && ['private', 'ai'].includes(activeChat.type)) {
            setActiveChat({ type: 'none' });
        }
    }, [activeNavItem, activeChat.type]);

    const handleAnonymousGroupsToggle = useCallback((isVisible) => {
        setShowAnonymousGroups(isVisible);
        if (isVisible) {
            setActiveChat({ type: 'none' });
        }
    }, []);

    const renderContent = () => {
        switch (activeNavItem) {
            case 'groups':
                return (
                    <div className={`dashboard-content ${activeChat.type !== 'none' ? 'has-active-chat' : ''}`}>
                        <div className="left-sidebar-content">
                            <div className="groups-view">
                                <div className="top-section">
                                    {!showAnonymousGroups ? (
                                        <Groups
                                            socket={realtimeClient}
                                            activeGroupId={activeChat.type === 'group' ? activeChat.chatId : null}
                                            onChatSelect={(groupId) => handleChatSelect('group', groupId)}
                                        />
                                    ) : (
                                        <div className="groups-container-placeholder"></div>
                                    )}
                                </div>
                                <AnonymousGroups
                                    socket={realtimeClient}
                                    activeGroupId={activeChat.type === 'anonymousGroup' ? activeChat.chatId : null}
                                    onChatSelect={(groupId) => handleChatSelect('anonymousGroup', groupId)}
                                    onToggle={handleAnonymousGroupsToggle}
                                    isVisible={showAnonymousGroups}
                                />
                            </div>
                        </div>
                        <ChatScreen
                            socket={realtimeClient}
                            activeChat={activeChat}
                            setActiveChat={setActiveChat}
                        />
                    </div>
                );
            case 'friends':
                return (
                    <div className="friends-dashboard-layout">
                        <div className="friends-left-section">
                            <Friends socket={realtimeClient} />
                        </div>
                        <div className="friends-right-section">
                            <FriendsAction />
                        </div>
                    </div>
                );
            case 'settings':
                return <Settings />;
            case 'home':
            default:
                return (
                    <div className={`dashboard-content ${activeChat.type !== 'none' ? 'has-active-chat' : ''}`}>
                        <div className="left-sidebar-content">
                            <div className="chat-section">
                                <div className="private-chats-container">
                                    <PrivateChats
                                        socket={realtimeClient}
                                        activeChatId={activeChat.type === 'private' ? activeChat.chatId : null}
                                        onChatSelect={(chatId, pid) => handleChatSelect('private', chatId, pid)}
                                    />
                                </div>
                                <AiChat
                                    onChatSelect={() => handleChatSelect('ai')}
                                />
                            </div>
                        </div>
                        <ChatScreen
                            socket={realtimeClient}
                            activeChat={activeChat}
                            setActiveChat={setActiveChat}
                        />
                    </div>
                );
        }
    };

    return (
        <div className="dashboard-container">
            <ToastContainer
                position="bottom-right"
                autoClose={5000}
                hideProgressBar={false}
                newestOnTop={false}
                closeOnClick
                rtl={false}
                pauseOnFocusLoss
                draggable
                pauseOnHover
                theme="dark"
            />
            <div className="dashboard-top-bar">
                <div className="wave-container">
                    <div className="wave-bg">
                        <div className="wave-line wave-line-1"></div>
                        <div className="wave-line wave-line-2"></div>
                        <div className="wave-line wave-line-3"></div>
                    </div>
                </div>
                <div className="dashboard-top-bar-content">
                    <div className="dashboard-logo">
                        <span>SYNCWAVE</span>
                    </div>
                    <Profile />
                </div>
            </div>
            {renderContent()}
        </div>
    );
}

export default Dashboard;
