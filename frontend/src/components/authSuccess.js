import { useEffect, useState } from 'react';
import { useNavigate, useLocation } from 'react-router-dom';
import { api } from '../services/apiClient';

function AuthSuccess() {
  const navigate = useNavigate();
  const location = useLocation();
  const [error, setError] = useState(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    const query = new URLSearchParams(location.search);
    const token = query.get('token');
    const isNewUser = query.get('isNewUser') === 'true';

    if (!token) {
      navigate('/login', {
        replace: true,
        state: { message: 'Authentication process was invalid. Please try again.' }
      });
      return;
    }

    const fetchUserData = async () => {
      try {
        setLoading(true);
        const response = await api.get('/api/users/me', {
          headers: { Authorization: `Bearer ${token}` }
        });

        if (!response.data.success) {
          throw new Error(response.data.error || 'Failed to fetch user data');
        }

        const userData = { ...response.data.user, isLoggedIn: true };
        localStorage.setItem("token", token);
        localStorage.setItem("user", JSON.stringify(userData));

        window.dispatchEvent(new CustomEvent('userUpdated', { detail: userData }));
        window.history.replaceState({}, document.title, window.location.pathname);

        navigate(isNewUser ? '/profile-setup' : '/home', { replace: true });
      } catch (err) {
        console.error("Authentication error during AuthSuccess:", err);
        localStorage.removeItem("token");
        localStorage.removeItem("user");

        const errorMessage = err.response?.data?.error || err.message || "Authentication failed. Please try again.";
        setError(errorMessage);
        navigate('/login', { replace: true, state: { message: errorMessage } });
      } finally {
        setLoading(false);
      }
    };

    fetchUserData();
  }, [location, navigate]);

  return (
    <div className="auth-processing-container">
      <div className="auth-processing-content">
        {loading && <div className="loading-spinner">Finalizing login...</div>}
        {error && <div className="error-message">Redirecting... An error occurred: {error}</div>}
      </div>
    </div>
  );
}

export default AuthSuccess;
