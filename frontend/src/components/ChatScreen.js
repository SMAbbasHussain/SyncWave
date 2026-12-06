import React, { useState, useEffect, useRef, useCallback, useMemo } from 'react';
import { FaPaperPlane, FaRobot, FaExchangeAlt, FaCopy, FaTrash, FaExclamationTriangle, FaArrowLeft } from 'react-icons/fa';
import '../styles/ChatScreen.css';
import PrivateChatTopBar from './PrivateChatTopBar';
import AiChatTopBar from './AiChatTopBar';
import GroupChatTopBar from './GroupChatTopBar';
import AnonymousGroupChatTopBar from './AnonymousGroupChatTopBar';
import { API_BASE_URL, api, cachedGet, resolveMediaUrl } from '../services/apiClient';
import { setCachedEntry, saveDraft, getDraft, clearDraft, invalidateCachePrefix } from '../services/localCache';
import realtimeClient from '../services/realtimeClient';

const QUICK_REACTIONS = ['👍', '❤️', '😂', '🔥'];

const escapeHTML = (text) => {
    const div = document.createElement('div');
    div.textContent = text || '';
    return div.innerHTML;
};

const formatMessageHTML = (content) => {
    const escaped = escapeHTML(content);
    // Preserve fenced code blocks safely on already-escaped content.
    const withCode = escaped.replace(/```([\s\S]*?)```/g, '<pre><code>$1</code></pre>');
    return withCode.replace(/\n/g, '<br />');
};

const extractSenderId = (msg) => {
    if (!msg) return null;
    if (typeof msg.senderId === 'object' && msg.senderId !== null) {
        return msg.senderId._id || null;
    }
    return msg.senderId || null;
};

const normalizeMessage = (msg, chatType, currentUserId, anonSelfToken) => {
    const rawText = msg.rawContent !== undefined ? msg.rawContent : (msg.content || '');
    const baseMessage = {
        id: msg._id || msg.id || `temp-${Date.now()}-${Math.random()}`,
        rawContent: rawText,
        content: formatMessageHTML(rawText),
        timestamp: msg.createdAt || msg.timestamp || new Date().toISOString(),
        isError: Boolean(msg.isError),
        isStreaming: Boolean(msg.isStreaming),
        isTemp: Boolean(msg.isTemp),
        reactions: Array.isArray(msg.reactions) ? msg.reactions : [],
    };

    if (chatType === 'ai') {
        return {
            ...baseMessage,
            sender: msg.role === 'user' || msg.sender === 'user' ? 'user' : 'ai',
        };
    }

    if (chatType === 'anonymousGroup') {
        const isMine = msg.sender === 'user' || (anonSelfToken && msg.senderToken === anonSelfToken);
        return {
            ...baseMessage,
            senderToken: msg.senderToken || null,
            senderAlias: msg.senderAlias || (isMine ? 'You' : 'Anonymous'),
            profilePic: null,
            sender: isMine ? 'user' : 'other',
        };
    }

    const senderId = extractSenderId(msg);
    const pic = msg.senderId && typeof msg.senderId === 'object' ? resolveMediaUrl(msg.senderId.profilePic) : null;
    return {
        ...baseMessage,
        senderId,
        senderName: msg.senderId && typeof msg.senderId === 'object' ? msg.senderId.username : null,
        profilePic: pic || null,
        sender: senderId === currentUserId ? 'user' : 'other',
    };
};

const MessageItem = React.memo(({ msg, currentUserId, chatType, onUnsendMessage, onToggleReaction }) => {
    const [showActions, setShowActions] = useState(false);
    const [isSelected, setIsSelected] = useState(false);
    const messageRef = useRef(null);
    const popupRef = useRef(null);
    const displaySender = msg.sender || (msg.senderId === currentUserId ? 'user' : 'other');

    const handleMessageClick = (e) => {
        e.stopPropagation();
        setIsSelected(true);
        setShowActions(true);
    };

    const handleCopyMessage = (e) => {
        e.stopPropagation();
        if (navigator.clipboard) {
            navigator.clipboard.writeText(msg.rawContent || '');
        }
        setShowActions(false);
        setIsSelected(false);
    };

    const handleUnsendMessage = (e) => {
        e.stopPropagation();
        if (onUnsendMessage) {
            onUnsendMessage(msg.id);
        }
        setShowActions(false);
        setIsSelected(false);
    };

    const handleReactionClick = (e, emoji) => {
        e.stopPropagation();
        if (onToggleReaction) {
            onToggleReaction(msg, emoji);
        }
        setShowActions(false);
        setIsSelected(false);
    };

    useEffect(() => {
        if (!showActions) return undefined;
        const handleClickOutside = (e) => {
            if (popupRef.current && !popupRef.current.contains(e.target) &&
                messageRef.current && !messageRef.current.contains(e.target)) {
                setShowActions(false);
                setIsSelected(false);
            }
        };
        document.addEventListener('mousedown', handleClickOutside);
        return () => document.removeEventListener('mousedown', handleClickOutside);
    }, [showActions]);

    const getPopupPosition = () => {
        if (!messageRef.current) return { top: true, left: true };
        const rect = messageRef.current.getBoundingClientRect();
        const spaceBelow = window.innerHeight - rect.bottom;
        const spaceAbove = rect.top;
        const spaceRight = window.innerWidth - rect.right;
        const spaceLeft = rect.left;
        return {
            top: spaceBelow >= 120 || spaceBelow > spaceAbove,
            left: spaceRight >= 140 || spaceRight > spaceLeft,
        };
    };

    const position = showActions ? getPopupPosition() : { top: true, left: true };
    const canReact = (chatType === 'private' || chatType === 'group') && !msg.isTemp;
    const canUnsend = displaySender === 'user' && !msg.isTemp && (chatType === 'private' || chatType === 'group');

    // Group reaction counts by emoji for compact display
    const groupedReactions = useMemo(() => {
        const counts = new Map();
        (msg.reactions || []).forEach((r) => {
            const uid = typeof r.userId === 'object' ? r.userId?._id : r.userId;
            const prev = counts.get(r.emoji) || { emoji: r.emoji, count: 0, mine: false };
            prev.count += 1;
            if (uid === currentUserId) prev.mine = true;
            counts.set(r.emoji, prev);
        });
        return Array.from(counts.values());
    }, [msg.reactions, currentUserId]);

    return (
        <div
            ref={messageRef}
            className={`message ${displaySender} ${msg.isError ? 'error' : ''} ${msg.isTemp ? 'pending' : ''} ${isSelected ? 'selected' : ''}`}
            role="log"
            aria-label={`Message from ${displaySender}`}
            onClick={handleMessageClick}
        >
            {msg.profilePic && (
                <img src={msg.profilePic} alt="Profile" className="message-avatar" />
            )}
            <div className="message-content">
                {chatType === 'anonymousGroup' && displaySender === 'other' && msg.senderAlias && (
                    <div style={{ fontSize: '0.72rem', opacity: 0.7, marginBottom: '2px', fontWeight: 600 }}>
                        {msg.senderAlias}
                    </div>
                )}
                {chatType === 'group' && displaySender === 'other' && msg.senderName && (
                    <div style={{ fontSize: '0.72rem', opacity: 0.75, marginBottom: '2px', fontWeight: 600 }}>
                        {msg.senderName}
                    </div>
                )}
                <span dangerouslySetInnerHTML={{ __html: msg.content }} />
                {msg.isStreaming && (
                    <div className="typing-indicator" aria-label="AI is typing">
                        <span></span>
                        <span></span>
                        <span></span>
                    </div>
                )}
                {groupedReactions.length > 0 && (
                    <div style={{ display: 'flex', gap: '4px', marginTop: '4px', flexWrap: 'wrap' }}>
                        {groupedReactions.map((r) => (
                            <button
                                key={r.emoji}
                                type="button"
                                onClick={(e) => handleReactionClick(e, r.emoji)}
                                style={{
                                    fontSize: '0.75rem',
                                    padding: '1px 6px',
                                    borderRadius: '10px',
                                    border: r.mine ? '1px solid #38bdf8' : '1px solid rgba(255,255,255,0.2)',
                                    background: r.mine ? 'rgba(56,189,248,0.2)' : 'rgba(0,0,0,0.25)',
                                    color: '#fff',
                                    cursor: 'pointer',
                                }}
                            >
                                {r.emoji} {r.count > 1 ? r.count : ''}
                            </button>
                        ))}
                    </div>
                )}
            </div>

            <span className="message-timestamp">
                {new Date(msg.timestamp).toLocaleTimeString([], {
                    hour: '2-digit',
                    minute: '2-digit',
                })}
            </span>

            {showActions && (
                <div
                    ref={popupRef}
                    className={`message-action-popup ${position.top ? 'bottom' : 'top'} ${position.left ? 'right' : 'left'}`}
                >
                    {canReact && (
                        <div style={{ display: 'flex', gap: '4px', padding: '4px 8px', borderBottom: '1px solid rgba(255,255,255,0.1)' }}>
                            {QUICK_REACTIONS.map((emoji) => (
                                <button
                                    key={emoji}
                                    type="button"
                                    onClick={(e) => handleReactionClick(e, emoji)}
                                    style={{ background: 'transparent', border: 'none', cursor: 'pointer', fontSize: '1rem', padding: '2px' }}
                                    title={`React with ${emoji}`}
                                >
                                    {emoji}
                                </button>
                            ))}
                        </div>
                    )}
                    <div className="message-action-item" onClick={handleCopyMessage}>
                        <FaCopy />
                        <span>Copy</span>
                    </div>
                    {canUnsend && (
                        <div className="message-action-item delete" onClick={handleUnsendMessage}>
                            <FaTrash />
                            <span>Unsend</span>
                        </div>
                    )}
                </div>
            )}
        </div>
    );
});
MessageItem.displayName = 'MessageItem';

class ChatErrorBoundary extends React.Component {
    constructor(props) {
        super(props);
        this.state = { hasError: false, error: null };
    }
    static getDerivedStateFromError(error) { return { hasError: true, error }; }
    componentDidCatch(error, errorInfo) { console.error('ChatScreen Error:', error, errorInfo); }
    render() {
        if (this.state.hasError) {
            return (
                <div className="chat-error-boundary">
                    <FaRobot className="error-icon" />
                    <p>Something went wrong with the chat. Please refresh the page.</p>
                    <button onClick={() => window.location.reload()}>Refresh</button>
                </div>
            );
        }
        return this.props.children;
    }
}

function getChatCacheKey(chatInfo) {
    if (!chatInfo || chatInfo.type === 'none') return null;
    if (chatInfo.type === 'ai') return 'messages:ai';
    if (chatInfo.type === 'private') return `messages:private:${chatInfo.pid || chatInfo.chatId}`;
    if (chatInfo.type === 'group') return `messages:group:${chatInfo.chatId}`;
    return null;
}

function ChatScreen({ socket, activeChat, setActiveChat }) {
    const rt = socket || realtimeClient;
    const [message, setMessage] = useState('');
    const [messages, setMessages] = useState([]);
    const [isLoading, setIsLoading] = useState(false);
    const [isFetching, setIsFetching] = useState(false);
    const [error, setError] = useState(null);
    const [conversationMode, setConversationMode] = useState('normal');
    const [showExitError, setShowExitError] = useState(false);
    const [typingLabel, setTypingLabel] = useState('');

    const messagesEndRef = useRef(null);
    const activeChatRef = useRef(activeChat);
    const anonSelfTokenRef = useRef(null);
    const typingTimerRef = useRef(null);
    const lastTypingEmitRef = useRef(0);

    useEffect(() => {
        activeChatRef.current = activeChat;
    }, [activeChat]);

    const currentUserId = useMemo(() => {
        try {
            const parsed = JSON.parse(localStorage.getItem('user'));
            if (parsed?._id) return parsed._id;
            const tok = localStorage.getItem('token');
            if (tok && tok.includes('.')) {
                return JSON.parse(atob(tok.split('.')[1])).userId || null;
            }
            return null;
        } catch {
            return null;
        }
    }, []);

    const draftKey = useMemo(() => {
        if (!activeChat || activeChat.type === 'none') return null;
        return `${activeChat.type}:${activeChat.chatId || activeChat.pid || 'ai'}`;
    }, [activeChat]);

    // Restore unsent draft when switching chats.
    useEffect(() => {
        setMessage(draftKey ? getDraft(draftKey) : '');
        setTypingLabel('');
        setError(null);
    }, [draftKey]);

    const handleInputChange = (e) => {
        const next = e.target.value;
        setMessage(next);
        if (draftKey) saveDraft(draftKey, next);

        // Throttled live typing indicator emit.
        const now = Date.now();
        if (next.trim() && now - lastTypingEmitRef.current > 2000) {
            lastTypingEmitRef.current = now;
            if (activeChat.type === 'private' && activeChat.pid) {
                rt.emit('typing', { chatType: 'private', chatId: activeChat.chatId, targetId: activeChat.pid, isTyping: true });
            } else if (activeChat.type === 'group' && activeChat.chatId) {
                rt.emit('typing', { chatType: 'group', groupId: activeChat.chatId, isTyping: true });
            } else if (activeChat.type === 'anonymousGroup' && activeChat.chatId) {
                rt.emit('typing', { chatType: 'anonymousGroup', groupId: activeChat.chatId, isTyping: true });
            }
        }
    };

    const showExitErrorMessage = useCallback(() => {
        setShowExitError(true);
        setTimeout(() => setShowExitError(false), 3000);
    }, []);

    // Restricted overlay for Anonymous Groups
    useEffect(() => {
        if (activeChat.type === 'anonymousGroup') {
            document.body.style.overflow = 'hidden';
            const handleOutsideClick = (e) => {
                const chatScreen = document.querySelector('.chat-screen-container');
                if (chatScreen && !chatScreen.contains(e.target)) {
                    e.preventDefault();
                    e.stopPropagation();
                    showExitErrorMessage();
                }
            };
            document.addEventListener('click', handleOutsideClick, true);
            return () => {
                document.body.style.overflow = 'auto';
                document.removeEventListener('click', handleOutsideClick, true);
            };
        }
        document.body.style.overflow = 'auto';
        return undefined;
    }, [activeChat.type, showExitErrorMessage]);

    const syncCacheForCurrentChat = useCallback((nextNormalizedList) => {
        const key = getChatCacheKey(activeChatRef.current);
        if (!key) return;
        const persistable = nextNormalizedList
            .filter((m) => !m.isTemp && !m.isError)
            .map((m) => ({
                _id: m.id,
                content: m.rawContent,
                createdAt: m.timestamp,
                role: m.sender === 'user' ? 'user' : 'assistant',
                senderId: m.senderId ? { _id: m.senderId, username: m.senderName, profilePic: m.profilePic } : m.senderId,
                reactions: m.reactions || [],
            }));
        setCachedEntry(key, persistable, { ttlMs: 10 * 60 * 1000 });
    }, []);

    const addMessage = useCallback((newMessage) => {
        setMessages((prev) => {
            const normalized = normalizeMessage(newMessage, activeChatRef.current.type, currentUserId, anonSelfTokenRef.current);
            if (prev.some((m) => m.id === normalized.id)) return prev;
            const next = [...prev, normalized];
            syncCacheForCurrentChat(next);
            return next;
        });
    }, [currentUserId, syncCacheForCurrentChat]);

    const updateMessage = useCallback((id, updates) => {
        setMessages((prev) =>
            prev.map((msg) => {
                if (msg.id !== id) return msg;
                const nextRaw = updates.rawContent !== undefined
                    ? updates.rawContent
                    : (typeof updates.content === 'function' ? updates.content(msg.rawContent) : (updates.content !== undefined ? updates.content : msg.rawContent));
                return {
                    ...msg,
                    ...updates,
                    rawContent: nextRaw,
                    content: formatMessageHTML(nextRaw),
                };
            })
        );
    }, []);

    const removeMessage = useCallback((id) => {
        setMessages((prev) => {
            const next = prev.filter((m) => m.id !== id);
            syncCacheForCurrentChat(next);
            return next;
        });
    }, [syncCacheForCurrentChat]);

    const fetchConversation = useCallback(async (chatInfo) => {
        if (!chatInfo || chatInfo.type === 'none') {
            setMessages([]);
            anonSelfTokenRef.current = null;
            return;
        }

        if (chatInfo.type === 'anonymousGroup') {
            setIsFetching(true);
            setError(null);
            try {
                const { data } = await api.get(`/api/anonymous-groups/${chatInfo.chatId}`);
                anonSelfTokenRef.current = data.senderToken || null;
                const history = Array.isArray(data.messages) ? data.messages : [];
                setMessages(history.map((m) => normalizeMessage(m, 'anonymousGroup', currentUserId, data.senderToken)));
            } catch (err) {
                console.error('Failed to fetch anonymous group:', err);
                setMessages([]);
            } finally {
                setIsFetching(false);
            }
            return;
        }

        const cacheKey = getChatCacheKey(chatInfo);
        let endpoint = '';
        if (chatInfo.type === 'private') endpoint = `/api/chat/messages/conversations/${chatInfo.pid}`;
        else if (chatInfo.type === 'group') endpoint = `/api/group-messages/${chatInfo.chatId}`;
        else if (chatInfo.type === 'ai') endpoint = '/api/ai/conversation';

        if (!endpoint || !cacheKey) return;

        setIsFetching(true);
        setError(null);
        let hydratedFromCache = false;
        try {
            await cachedGet(cacheKey, endpoint, {
                ttlMs: 10 * 60 * 1000,
                onData: (data, meta) => {
                    if (activeChatRef.current.chatId !== chatInfo.chatId || activeChatRef.current.type !== chatInfo.type) {
                        return;
                    }
                    const list = Array.isArray(data) ? data : (data?.messages || []);
                    setMessages(list.map((m) => normalizeMessage(m, chatInfo.type, currentUserId, null)));
                    if (meta.fromCache) {
                        hydratedFromCache = true;
                        setIsFetching(false);
                    }
                },
            });

            // Mark unread messages as read automatically upon opening chat.
            if (chatInfo.type === 'private' && chatInfo.pid) {
                api.put(`/api/chat/messages/${chatInfo.pid}/read`).catch(() => {});
            } else if (chatInfo.type === 'group' && chatInfo.chatId) {
                api.post(`/api/group-messages/${chatInfo.chatId}/read`, {}).catch(() => {});
            }
        } catch (err) {
            console.error('Failed to fetch conversation:', err);
            if (!hydratedFromCache) {
                setError('Failed to load conversation.');
            }
        } finally {
            setIsFetching(false);
        }
    }, [currentUserId]);

    // Subscribe to shared native WebSocket events (zero duplicate connections!)
    useEffect(() => {
        const offNewMsg = rt.on('newMessage', (newMsg) => {
            const currentChat = activeChatRef.current;
            const senderId = extractSenderId(newMsg);
            if (currentChat.type === 'private' && newMsg.chatId === currentChat.chatId) {
                addMessage(newMsg);
                if (senderId && senderId !== currentUserId) {
                    api.put(`/api/chat/messages/${senderId}/read`).catch(() => {});
                }
            }
        });

        const offNewGroupMsg = rt.on('newGroupMessage', (newMsg) => {
            const currentChat = activeChatRef.current;
            if (currentChat.type === 'group' && newMsg.groupId === currentChat.chatId) {
                addMessage(newMsg);
                const senderId = extractSenderId(newMsg);
                if (senderId && senderId !== currentUserId) {
                    api.post(`/api/group-messages/${currentChat.chatId}/read`, { messageIds: [newMsg._id] }).catch(() => {});
                }
            }
        });

        const offAnonIdentity = rt.on('anonymousIdentity', (payload) => {
            const currentChat = activeChatRef.current;
            if (currentChat.type === 'anonymousGroup' && payload?.groupId === currentChat.chatId) {
                anonSelfTokenRef.current = payload.senderToken;
                if (Array.isArray(payload.history) && payload.history.length > 0) {
                    setMessages(payload.history.map((m) => normalizeMessage(m, 'anonymousGroup', currentUserId, payload.senderToken)));
                }
            }
        });

        const offAnonMsg = rt.on('newAnonymousGroupMessage', (newMsg) => {
            const currentChat = activeChatRef.current;
            if (currentChat.type === 'anonymousGroup' && newMsg?.groupId === currentChat.chatId) {
                addMessage(newMsg);
            }
        });

        const offDeleted = rt.on('messageDeleted', ({ messageId, chatId, groupId }) => {
            const currentChat = activeChatRef.current;
            if (!currentChat || currentChat.type === 'none') return;
            const matchesPrivate = currentChat.type === 'private' && chatId && currentChat.chatId === chatId;
            const matchesGroup = currentChat.type === 'group' && groupId && currentChat.chatId === groupId;
            if (matchesPrivate || matchesGroup) {
                removeMessage(messageId);
            }
        });

        const offReactions = rt.on('messageReactionUpdated', ({ messageId, chatId, groupId, reactions }) => {
            const currentChat = activeChatRef.current;
            const matchesPrivate = currentChat.type === 'private' && chatId === currentChat.chatId;
            const matchesGroup = currentChat.type === 'group' && groupId === currentChat.chatId;
            if (matchesPrivate || matchesGroup) {
                setMessages((prev) => prev.map((m) => (m.id === messageId ? { ...m, reactions: reactions || [] } : m)));
            }
        });

        const offTyping = rt.on('typing', (data) => {
            const currentChat = activeChatRef.current;
            if (!data?.isTyping) return;
            const matchesPrivate = currentChat.type === 'private' && data.chatType === 'private' && data.chatId === currentChat.chatId && data.userId !== currentUserId;
            const matchesGroup = currentChat.type === 'group' && data.chatType === 'group' && data.groupId === currentChat.chatId && data.userId !== currentUserId;
            const matchesAnon = currentChat.type === 'anonymousGroup' && data.chatType === 'anonymousGroup' && data.groupId === currentChat.chatId;
            if (matchesPrivate || matchesGroup || matchesAnon) {
                const who = data.username || data.senderAlias || 'Someone';
                setTypingLabel(`${who} is typing...`);
                if (typingTimerRef.current) clearTimeout(typingTimerRef.current);
                typingTimerRef.current = setTimeout(() => setTypingLabel(''), 2500);
            }
        });

        return () => {
            offNewMsg();
            offNewGroupMsg();
            offAnonIdentity();
            offAnonMsg();
            offDeleted();
            offReactions();
            offTyping();
            if (typingTimerRef.current) clearTimeout(typingTimerRef.current);
        };
    }, [rt, addMessage, removeMessage, currentUserId]);

    useEffect(() => {
        fetchConversation(activeChat);
    }, [activeChat, fetchConversation]);

    useEffect(() => {
        messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' });
    }, [messages]);

    const handleSendMessage = async (e) => {
        e.preventDefault();
        const content = message.trim();
        if (!content || isLoading) return;

        setMessage('');
        if (draftKey) clearDraft(draftKey);
        setError(null);

        if (activeChat.type === 'ai') {
            setIsLoading(true);
            const apiMessages = [
                ...messages
                    .filter((m) => !m.isTemp && !m.isError)
                    .map((m) => ({
                        role: m.sender === 'user' ? 'user' : 'assistant',
                        content: m.rawContent,
                    })),
                { role: 'user', content },
            ];

            addMessage({
                id: `user-${Date.now()}`,
                rawContent: content,
                content,
                sender: 'user',
                timestamp: new Date().toISOString(),
            });

            try {
                if (conversationMode === 'normal') {
                    const response = await api.post('/api/ai/complete', { messages: apiMessages });
                    const replyText = response.data?.choices?.[0]?.message?.content || 'No response received.';
                    addMessage({
                        id: `ai-${Date.now()}`,
                        rawContent: replyText,
                        content: replyText,
                        sender: 'ai',
                        timestamp: new Date().toISOString(),
                    });
                } else {
                    const token = localStorage.getItem('token');
                    const response = await fetch(`${API_BASE_URL}/api/ai/complete/stream`, {
                        method: 'POST',
                        headers: {
                            'Content-Type': 'application/json',
                            Authorization: `Bearer ${token}`,
                        },
                        body: JSON.stringify({ messages: apiMessages }),
                    });
                    if (!response.ok || !response.body) {
                        throw new Error(`Stream request failed (${response.status})`);
                    }

                    const aiResponseId = `ai-${Date.now()}`;
                    addMessage({
                        id: aiResponseId,
                        rawContent: '',
                        content: '',
                        sender: 'ai',
                        timestamp: new Date().toISOString(),
                        isStreaming: true,
                    });

                    const reader = response.body.getReader();
                    const decoder = new TextDecoder();
                    let buffer = '';
                    let fullContent = '';

                    try {
                        while (true) {
                            const { value, done } = await reader.read();
                            if (done) break;
                            buffer += decoder.decode(value, { stream: true });

                            let boundary;
                            while ((boundary = buffer.indexOf('\n')) !== -1) {
                                const line = buffer.substring(0, boundary).trim();
                                buffer = buffer.substring(boundary + 1);
                                if (!line.startsWith('data:')) continue;
                                if (line.includes('[DONE]')) break;

                                try {
                                    const data = JSON.parse(line.substring(5).trim());
                                    if (data.content) {
                                        fullContent += data.content;
                                        updateMessage(aiResponseId, { rawContent: fullContent });
                                    }
                                } catch {
                                    // Ignore partial JSON frames
                                }
                            }
                        }
                    } finally {
                        updateMessage(aiResponseId, {
                            isStreaming: false,
                            rawContent: fullContent,
                        });
                        invalidateCachePrefix('messages:ai');
                    }
                }
            } catch (err) {
                console.error('AI error:', err);
                setError(err.response?.data?.error || err.message || 'AI request failed.');
            } finally {
                setIsLoading(false);
            }
            return;
        }

        setIsLoading(true);
        const tempId = `temp-${Date.now()}-${Math.random()}`;
        addMessage({
            id: tempId,
            rawContent: content,
            content,
            senderId: currentUserId,
            sender: 'user',
            timestamp: new Date().toISOString(),
            isTemp: true,
        });

        try {
            if (activeChat.type === 'anonymousGroup') {
                const { data } = await api.post('/api/anonymous-groups/message', {
                    groupId: activeChat.chatId,
                    content,
                });
                const saved = data?.data;
                if (saved?.senderToken) {
                    anonSelfTokenRef.current = saved.senderToken;
                }
                setMessages((prev) => {
                    const withoutTemp = prev.filter((m) => m.id !== tempId);
                    if (!saved || withoutTemp.some((m) => m.id === saved._id)) return withoutTemp;
                    return [...withoutTemp, normalizeMessage(saved, 'anonymousGroup', currentUserId, anonSelfTokenRef.current)];
                });
            } else {
                const endpoint = activeChat.type === 'private' ? '/api/chat/messages' : '/api/group-messages';
                const payload = activeChat.type === 'private'
                    ? { receiverId: activeChat.pid, content }
                    : { groupId: activeChat.chatId, content };

                const { data: savedMsg } = await api.post(endpoint, payload);
                setMessages((prev) => {
                    const withoutTemp = prev.filter((m) => m.id !== tempId);
                    if (!savedMsg || withoutTemp.some((m) => m.id === savedMsg._id)) return withoutTemp;
                    const next = [...withoutTemp, normalizeMessage(savedMsg, activeChat.type, currentUserId, null)];
                    syncCacheForCurrentChat(next);
                    return next;
                });
            }
        } catch (err) {
            console.error('Error sending message:', err);
            setError(err.response?.data?.error || 'Failed to send message.');
            removeMessage(tempId);
            setMessage(content);
        } finally {
            setIsLoading(false);
        }
    };

    const handleLeaveGroupSuccess = useCallback(() => {
        if (activeChatRef.current?.type === 'anonymousGroup') {
            rt.emit('leaveAnonymousGroup', {});
        }
        if (setActiveChat) {
            setActiveChat({ type: 'none' });
        }
    }, [rt, setActiveChat]);

    const handleBlockSuccess = useCallback(() => {
        invalidateCachePrefix('conversations:');
        invalidateCachePrefix('friends:');
        if (setActiveChat) {
            setActiveChat({ type: 'none' });
        }
    }, [setActiveChat]);

    const handleChatCleared = useCallback(() => {
        setMessages([]);
        const key = getChatCacheKey(activeChatRef.current);
        if (key) setCachedEntry(key, [], { ttlMs: 10 * 60 * 1000 });
    }, []);

    const toggleConversationMode = useCallback(() => {
        setConversationMode((prev) => (prev === 'normal' ? 'stream' : 'normal'));
    }, []);

    const handleClearAIConversation = useCallback(async () => {
        try {
            await api.delete('/api/ai/conversation');
            setMessages([]);
            setCachedEntry('messages:ai', [], { ttlMs: 10 * 60 * 1000 });
        } catch (err) {
            setError('Failed to clear AI conversation.');
        }
    }, []);

    const renderTopBar = useCallback(() => {
        switch (activeChat.type) {
            case 'private':
                return (
                    <PrivateChatTopBar
                        activeChat={activeChat}
                        socket={rt}
                        onBlockSuccess={handleBlockSuccess}
                        onClearSuccess={handleChatCleared}
                    />
                );
            case 'ai':
                return (
                    <div className="chat-screen-top-bar-content">
                        <AiChatTopBar />
                        <div style={{ display: 'flex', gap: '8px', alignItems: 'center' }}>
                            <button
                                className="mode-toggle"
                                onClick={handleClearAIConversation}
                                title="Clear AI history"
                            >
                                <FaTrash />
                                <span>Clear</span>
                            </button>
                            <button
                                className="mode-toggle"
                                onClick={toggleConversationMode}
                                title={`Switch to ${conversationMode === 'normal' ? 'streaming' : 'normal'} mode`}
                            >
                                <FaExchangeAlt />
                                <span>{conversationMode === 'normal' ? 'Stream' : 'Normal'}</span>
                            </button>
                        </div>
                    </div>
                );
            case 'group':
                return (
                    <GroupChatTopBar
                        groupId={activeChat.chatId}
                        onLeaveSuccess={handleLeaveGroupSuccess}
                        onClearSuccess={handleChatCleared}
                    />
                );
            case 'anonymousGroup':
                return (
                    <AnonymousGroupChatTopBar
                        groupId={activeChat.chatId}
                        onLeaveSuccess={handleLeaveGroupSuccess}
                        onClearSuccess={handleChatCleared}
                    />
                );
            default:
                return null;
        }
    }, [activeChat, conversationMode, toggleConversationMode, handleLeaveGroupSuccess, handleBlockSuccess, handleChatCleared, handleClearAIConversation, rt]);

    const clearError = useCallback(() => setError(null), []);

    const handleUnsendMessage = useCallback(async (messageId) => {
        if (!messageId || !activeChat) return;
        try {
            const endpoint = activeChat.type === 'private'
                ? `/api/chat/messages/${messageId}`
                : `/api/group-messages/${messageId}`;
            await api.delete(endpoint, { data: { deleteForEveryone: true } });
            removeMessage(messageId);
        } catch (err) {
            console.error('Error unsending message:', err);
            setError(err.response?.data?.error || 'Failed to unsend message. Please try again.');
        }
    }, [activeChat, removeMessage]);

    const handleToggleReaction = useCallback(async (msg, emoji) => {
        if (!msg?.id || !activeChat) return;
        const alreadyMine = (msg.reactions || []).some((r) => {
            const uid = typeof r.userId === 'object' ? r.userId?._id : r.userId;
            return uid === currentUserId && r.emoji === emoji;
        });
        const base = activeChat.type === 'private'
            ? `/api/chat/messages/${msg.id}/reactions`
            : `/api/group-messages/${msg.id}/reactions`;
        try {
            const resp = alreadyMine
                ? await api.delete(`${base}?emoji=${encodeURIComponent(emoji)}`, { data: { emoji } })
                : await api.post(base, { emoji });
            if (resp.data?.reactions) {
                setMessages((prev) => prev.map((m) => (m.id === msg.id ? { ...m, reactions: resp.data.reactions } : m)));
            }
        } catch (err) {
            console.error('Reaction error:', err);
        }
    }, [activeChat, currentUserId]);

    if (activeChat.type === 'none') {
        return (
            <div className="chat-screen-placeholder">
                <img src="/network.png" alt="No chat selected" className="network-illustration" />
            </div>
        );
    }

    return (
        <ChatErrorBoundary>
            {activeChat.type === 'anonymousGroup' && (
                <div className="anonymous-group-restricted-overlay">
                    <div className="restricted-background-blur"></div>
                </div>
            )}

            <div className={`chat-screen-container ${activeChat.type}-chat-background`}>
                <div className="chat-screen-content">
                    <div className="chat-screen-top-bar">
                        {activeChat.type !== 'anonymousGroup' && (
                            <button
                                type="button"
                                className="mobile-chat-back-btn"
                                onClick={() => setActiveChat && setActiveChat({ type: 'none' })}
                                aria-label="Back to chats"
                                title="Back to chats"
                            >
                                <FaArrowLeft />
                            </button>
                        )}
                        {renderTopBar()}
                    </div>
                    <div className="chat-screen-messages" role="log" aria-live="polite">
                        <div className="messages-wrapper">
                            {isFetching && messages.length === 0 ? (
                                <div className="loading-message"><div className="loading-spinner"></div><p>Loading conversation...</p></div>
                            ) : messages.length === 0 ? (
                                <div className="welcome-message"><div><FaRobot className="empty-chat-icon" /><p>Start a conversation!</p></div></div>
                            ) : (
                                messages.map((msg) => (
                                    <MessageItem
                                        key={msg.id}
                                        msg={msg}
                                        currentUserId={currentUserId}
                                        chatType={activeChat.type}
                                        onUnsendMessage={handleUnsendMessage}
                                        onToggleReaction={handleToggleReaction}
                                    />
                                ))
                            )}
                            {typingLabel && (
                                <div style={{ fontSize: '0.8rem', opacity: 0.75, padding: '4px 12px', fontStyle: 'italic' }}>
                                    {typingLabel}
                                </div>
                            )}
                            <div ref={messagesEndRef} />
                        </div>
                        {showExitError && (
                            <div className="anonymous-group-exit-error">
                                <FaExclamationTriangle className="error-icon" />
                                <span>You can't exit Anonymous Groups like this. Leave the group to exit.</span>
                            </div>
                        )}
                    </div>
                    <div className="chat-screen-input">
                        {error && (
                            <div className="chat-error" role="alert">
                                <span>{error}</span>
                                <button onClick={clearError} aria-label="Close error message" className="error-close">×</button>
                            </div>
                        )}
                        <form onSubmit={handleSendMessage} style={{ display: 'flex', alignItems: 'center', gap: '12px', width: '100%' }}>
                            <input
                                type="text"
                                value={message}
                                onChange={handleInputChange}
                                placeholder={isLoading ? "Sending..." : activeChat.type === 'ai' ? "Ask AI anything..." : "Type a message..."}
                                className="message-input-field"
                                disabled={isLoading || isFetching}
                                maxLength={2000}
                                aria-label="Type your message"
                            />
                            <button type="submit" className="send-message-button" disabled={!message.trim() || isLoading}>
                                {isLoading ? <div className="loading-spinner small"></div> : <FaPaperPlane className="send-icon" />}
                            </button>
                        </form>
                    </div>
                </div>
            </div>
        </ChatErrorBoundary>
    );
}

export default ChatScreen;
