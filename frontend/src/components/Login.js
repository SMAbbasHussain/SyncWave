import React, { useState, useRef, useEffect } from "react";
import { Link, useNavigate, useLocation } from "react-router-dom";
import ReCAPTCHA from "react-google-recaptcha";
import { toast, ToastContainer } from 'react-toastify';
import 'react-toastify/dist/ReactToastify.css';
import "../styles/login.css";
import Background from "./Background";
import { api, API_BASE_URL } from "../services/apiClient";

function Login() {
  const [formData, setFormData] = useState({ email: "", password: "" });
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [captchaVerified, setCaptchaVerified] = useState(false);
  const [showCaptcha, setShowCaptcha] = useState(false);
  const [hasShownCaptcha, setHasShownCaptcha] = useState(false);
  const [focusedField, setFocusedField] = useState(null);
  const [authConfig, setAuthConfig] = useState({ recaptchaEnabled: false, googleEnabled: false });
  const captchaRef = useRef(null);
  const navigate = useNavigate();
  const location = useLocation();

  const recaptchaSiteKey = import.meta.env.VITE_RECAPTCHA_KEY || import.meta.env.REACT_APP_RECAPTCHA_KEY || "";
  const recaptchaRequired = Boolean(authConfig.recaptchaEnabled && recaptchaSiteKey);

  useEffect(() => {
    api.get("/api/auth/config")
      .then((res) => {
        if (res.data) {
          setAuthConfig({
            recaptchaEnabled: Boolean(res.data.recaptchaEnabled),
            googleEnabled: Boolean(res.data.googleEnabled),
          });
        }
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    const query = new URLSearchParams(location.search);
    if (query.get('error')) {
      setError(query.get('error'));
    }
  }, [location.search]);

  useEffect(() => {
    if (location.state?.message) {
      toast.error(location.state.message);
      navigate(location.pathname, { replace: true, state: {} });
    }
  }, [location, navigate]);

  const handleChange = (e) => {
    setFormData({ ...formData, [e.target.name]: e.target.value });
  };

  const handleFocus = (fieldName) => {
    setFocusedField(fieldName);
  };

  const handleBlur = () => {
    setFocusedField(null);
    if (recaptchaRequired && formData.email && formData.password && !focusedField) {
      setShowCaptcha(true);
      setHasShownCaptcha(true);
    }
  };

  useEffect(() => {
    if (!recaptchaRequired) {
      setShowCaptcha(false);
      return;
    }
    if (hasShownCaptcha) {
      setShowCaptcha(true);
    } else if (formData.email && formData.password && !focusedField) {
      setShowCaptcha(true);
      setHasShownCaptcha(true);
    } else if (!formData.email || !formData.password) {
      setShowCaptcha(false);
    }
  }, [formData.email, formData.password, focusedField, hasShownCaptcha, recaptchaRequired]);

  const handleSubmit = async (e) => {
    e.preventDefault();
    setError("");
    setLoading(true);

    let recaptchaToken = "";
    if (recaptchaRequired) {
      if (!captchaVerified) {
        setError("Please verify that you are not a robot.");
        setLoading(false);
        return;
      }
      recaptchaToken = captchaRef.current?.getValue() || "";
      if (!recaptchaToken) {
        setError("Please complete the reCAPTCHA");
        setLoading(false);
        return;
      }
    }

    try {
      const response = await api.post('/api/auth/login', {
        email: formData.email.trim(),
        password: formData.password,
        recaptchaToken,
      });

      const user = {
        _id: response.data.user._id,
        username: response.data.user.username,
        email: response.data.user.email,
        profilePic: response.data.user.profilePic || '/PFP2.png',
        bio: response.data.user.bio || '',
        phoneNo: response.data.user.phoneNo || '',
        status: response.data.user.status || 'online',
        isLoggedIn: true,
      };

      localStorage.setItem("token", response.data.token);
      localStorage.setItem("user", JSON.stringify(user));

      navigate('/home', { replace: true });
    } catch (err) {
      console.error("Login error:", err);
      if (err.response) {
        setError(err.response.data?.error || err.response.data?.message || "Login failed. Please try again.");
      } else if (err.request) {
        setError("No response from server. Make sure the local Go backend is running.");
      } else {
        setError("Unexpected error occurred. Please try again.");
      }
      if (captchaRef.current) captchaRef.current.reset();
      setCaptchaVerified(false);
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <Background />
      <ToastContainer
        position="top-center"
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
      <div className="login-page-container">
        <div className="login-decorative-oval">
          <div className="oval-content">
            <h1 className="oval-logo">SYNCWAVE</h1>
            <p className="oval-welcome-text">Welcome to the future of communication</p>
            <button
              className="oval-signup-button"
              onClick={() => navigate('/signup')}
            >
              Sign Up Now!
            </button>
          </div>
        </div>
        <div className="container login-container">
          <h2 className={`login-head-text ${!showCaptcha ? 'captcha-hidden' : ''}`}>Login Account</h2>
          {error && <div className="error-message">{error}</div>}

          <form onSubmit={handleSubmit}>
            <div className="login-input-container">
              <input
                type="email"
                name="email"
                value={formData.email}
                onChange={handleChange}
                onFocus={() => handleFocus('email')}
                onBlur={handleBlur}
                required
                placeholder=" "
              />
              <label>Email</label>
            </div>

            <div className="login-input-container">
              <input
                type="password"
                name="password"
                value={formData.password}
                onChange={handleChange}
                onFocus={() => handleFocus('password')}
                onBlur={handleBlur}
                required
                placeholder=" "
                minLength="6"
              />
              <label>Password</label>
            </div>

            {recaptchaRequired && (
              <div className={`login-captcha-container ${showCaptcha ? 'show' : 'hide'}`}>
                <ReCAPTCHA
                  ref={captchaRef}
                  sitekey={recaptchaSiteKey}
                  onChange={(value) => setCaptchaVerified(!!value)}
                  theme="dark"
                  size="normal"
                />
              </div>
            )}

            <button
              className="login-btn-login"
              type="submit"
              disabled={loading || !formData.email || !formData.password || (recaptchaRequired && !captchaVerified)}
            >
              {loading ? "Logging in..." : "Login"}
            </button>
          </form>

          {authConfig.googleEnabled && (
            <button
              className="login-btn-google"
              onClick={() => {
                window.location.href = `${API_BASE_URL}/api/auth/google`;
              }}
            >
              <img src="https://www.gstatic.com/images/branding/product/1x/gsa_64dp.png" alt="Google Logo" />
              Login with Google
            </button>
          )}

          <p className="login-else-text">
            Don't have an account? <Link to="/signup">Create New</Link>
          </p>
        </div>
      </div>
    </>
  );
}

export default Login;
