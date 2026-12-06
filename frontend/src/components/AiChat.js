import React, { useRef } from 'react';
import { FaRobot } from 'react-icons/fa';
import '../styles/AiChat.css';

function AiChat({ onChatSelect }) {
    const chatButtonRef = useRef(null);

    const handleButtonMouseMove = (e) => {
        if (chatButtonRef.current) {
            const rect = chatButtonRef.current.getBoundingClientRect();
            const x = ((e.clientX - rect.left) / rect.width) * 100;
            const y = ((e.clientY - rect.top) / rect.height) * 100;
            chatButtonRef.current.style.setProperty('--mouse-x', `${x}%`);
            chatButtonRef.current.style.setProperty('--mouse-y', `${y}%`);
        }
    };

    return (
        <div className="ai-chat-wrapper">
            <div
                className="ai-chat-button"
                onClick={onChatSelect}
                onMouseMove={handleButtonMouseMove}
                ref={chatButtonRef}
            >
                <div className="ai-chat-content">
                    <span className="ai-text">Chat with AI Assistant</span>
                    <FaRobot className="ai-icon" />
                </div>
            </div>
        </div>
    );
}

export default AiChat;
