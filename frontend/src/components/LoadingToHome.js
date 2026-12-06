import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import LoadingPage from './LoadingPage';

const LoadingToHome = () => {
    const navigate = useNavigate();
    const [isLoading, setIsLoading] = useState(true);

    useEffect(() => {
        const token = localStorage.getItem('token');
        if (!token) {
            navigate('/login', {
                replace: true,
                state: { message: "You must be logged in to access this page." }
            });
            setIsLoading(false);
            return undefined;
        }

        const navigateTimer = setTimeout(() => {
            navigate('/homepage', { replace: true });
        }, 600);

        return () => clearTimeout(navigateTimer);
    }, [navigate]);

    if (!isLoading) {
        return null;
    }

    return <LoadingPage />;
};

export default LoadingToHome;
