import React, { useState, useEffect, useRef } from "react";
import { Link, useNavigate } from "react-router";
import {
  FiAlertCircle,
  FiArrowLeft,
  FiCpu,
  FiEye,
  FiEyeOff,
  FiMessageSquare,
  FiShield,
} from "react-icons/fi";
import { api, API_BASE_URL } from "../services/apiClient";
import AmbientBackdrop from "./AmbientBackdrop";
import { SyncWaveMark, GoogleIcon } from "./SyncWaveMark";
import "../styles/publicSurface.css";
import "../styles/signup.css";

function Signup() {
  const [formData, setFormData] = useState({
    email: "",
    username: "",
    phoneNo: "",
    password: "",
    confirmPassword: "",
  });
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [authConfig, setAuthConfig] = useState({ googleEnabled: false });
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const cardRef = useRef(null);
  const navigate = useNavigate();

  const handleCardPointerMove = (e) => {
    const el = cardRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    el.style.setProperty("--mx", `${e.clientX - rect.left}px`);
    el.style.setProperty("--my", `${e.clientY - rect.top}px`);
  };

  useEffect(() => {
    api
      .get("/api/auth/config")
      .then((res) => {
        if (res.data) {
          setAuthConfig({
            googleEnabled: Boolean(res.data.googleEnabled),
          });
        }
      })
      .catch(() => {});
  }, []);

  const handleChange = (e) => {
    setFormData({ ...formData, [e.target.name]: e.target.value });
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    setError("");

    if (formData.password !== formData.confirmPassword) {
      setError("Passwords do not match");
      return;
    }

    if (!formData.email || !formData.password || !formData.username || !formData.phoneNo) {
      setError("Please fill in all required fields.");
      return;
    }

    if (formData.password.length < 6) {
      setError("Password must be at least 6 characters.");
      return;
    }

    const phoneRegex = /^\d{7,15}$/;
    const strippedPhone = formData.phoneNo.replace(/[\s()-+]/g, "");

    if (!phoneRegex.test(strippedPhone)) {
      setError("Please enter a valid phone number (7-15 digits).");
      return;
    }

    setLoading(true);
    try {
      const { data } = await api.post("/api/auth/signup", {
        email: formData.email.trim(),
        username: formData.username.trim(),
        password: formData.password,
        phoneNo: formData.phoneNo.trim(),
      });

      localStorage.setItem("token", data.token);
      localStorage.setItem(
        "user",
        JSON.stringify({
          _id: data.user._id,
          username: data.user.username,
          email: data.user.email,
          phoneNo: data.user.phoneNo,
          profilePic: data.user.profilePic || "/PFP2.png",
          bio: data.user.bio || "",
          status: data.user.status || "online",
          isLoggedIn: true,
        })
      );
      navigate("/profile-setup");
    } catch (err) {
      console.error("Signup error:", err);
      setError(
        err.response?.data?.error ||
          err.response?.data?.message ||
          "An error occurred. Please try again."
      );
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="sw-public">
      <AmbientBackdrop variant="auth" />
      <div className="sw-auth-shell">
        <aside className="sw-auth-brand" aria-label="Workspace highlights">
          <div className="sw-auth-brand-top">
            <Link to="/" aria-label="SyncWave home">
              <SyncWaveMark showText={true} size={30} />
            </Link>
            <Link to="/" className="sw-auth-back-link">
              <FiArrowLeft size={15} aria-hidden="true" />
              <span>Home</span>
            </Link>
          </div>

          <div className="sw-auth-brand-body">
            <h1 className="sw-auth-brand-heading">
              One workspace for <span className="sw-gradient-text">every conversation.</span>
            </h1>
            <p className="sw-auth-brand-copy">
              Set up your account once to access direct messaging, role-based group channels,
              anonymous rooms, and a streaming AI partner.
            </p>

            <ul className="sw-auth-highlights">
              <li>
                <span className="sw-auth-highlight-icon">
                  <FiMessageSquare size={15} aria-hidden="true" />
                </span>
                <div>
                  <span className="sw-auth-highlight-title">Private 1:1 & role-based groups</span>
                  <span className="sw-auth-highlight-desc">
                    Reactions, read receipts, pinned messages, and disappearing timers out of the box.
                  </span>
                </div>
              </li>
              <li>
                <span className="sw-auth-highlight-icon">
                  <FiShield size={15} aria-hidden="true" />
                </span>
                <div>
                  <span className="sw-auth-highlight-title">Ephemeral anonymous rooms</span>
                  <span className="sw-auth-highlight-desc">
                    Participate by topic with generated room aliases and zero profile exposure.
                  </span>
                </div>
              </li>
              <li>
                <span className="sw-auth-highlight-icon">
                  <FiCpu size={15} aria-hidden="true" />
                </span>
                <div>
                  <span className="sw-auth-highlight-title">Built-in streaming AI</span>
                  <span className="sw-auth-highlight-desc">
                    Fast SSE completions with persistent conversation history.
                  </span>
                </div>
              </li>
            </ul>
          </div>

          <div className="sw-auth-brand-footer">
            Already have an account?
            <Link to="/login">Sign in</Link>
          </div>
        </aside>

        <main className="sw-auth-panel">
          <div className="sw-auth-mobile-bar">
            <Link to="/" aria-label="SyncWave home">
              <SyncWaveMark showText={true} size={28} />
            </Link>
            <Link to="/" className="sw-auth-back-link">
              <FiArrowLeft size={15} aria-hidden="true" />
              <span>Home</span>
            </Link>
          </div>

          <section
            ref={cardRef}
            onPointerMove={handleCardPointerMove}
            className="sw-auth-card sw-auth-card--wide"
            aria-labelledby="signup-heading"
          >
            <header className="sw-auth-header">
              <h2 id="signup-heading" className="sw-auth-title">
                Create your account
              </h2>
              <p className="sw-auth-subtitle">
                Set up your profile and start messaging in seconds.
              </p>
            </header>

            {error && (
              <div className="sw-alert" role="alert">
                <FiAlertCircle size={17} aria-hidden="true" />
                <span>{error}</span>
              </div>
            )}

            <form className="sw-auth-form" onSubmit={handleSubmit} noValidate>
              <div className="sw-field">
                <label className="sw-field-label" htmlFor="signup-email">
                  Email
                </label>
                <div className="sw-input-wrap">
                  <input
                    id="signup-email"
                    className="sw-input"
                    type="email"
                    name="email"
                    autoComplete="email"
                    placeholder="you@example.com"
                    value={formData.email}
                    onChange={handleChange}
                    required
                  />
                </div>
              </div>

              <div className="sw-signup-row">
                <div className="sw-field">
                  <label className="sw-field-label" htmlFor="signup-username">
                    Username
                  </label>
                  <div className="sw-input-wrap">
                    <input
                      id="signup-username"
                      className="sw-input"
                      type="text"
                      name="username"
                      autoComplete="username"
                      placeholder="alex_lin"
                      minLength={3}
                      maxLength={30}
                      value={formData.username}
                      onChange={handleChange}
                      required
                    />
                  </div>
                </div>

                <div className="sw-field">
                  <label className="sw-field-label" htmlFor="signup-phone">
                    Phone number
                  </label>
                  <div className="sw-input-wrap">
                    <input
                      id="signup-phone"
                      className="sw-input"
                      type="tel"
                      name="phoneNo"
                      autoComplete="tel"
                      placeholder="+1 555 234 5678"
                      value={formData.phoneNo}
                      onChange={handleChange}
                      pattern="[\d\s()-+]{7,15}"
                      title="Phone number should be 7-15 digits and can include +, -, (), and spaces."
                      required
                    />
                  </div>
                </div>
              </div>

              <div className="sw-signup-row">
                <div className="sw-field">
                  <label className="sw-field-label" htmlFor="signup-password">
                    Password
                  </label>
                  <div className="sw-input-wrap">
                    <input
                      id="signup-password"
                      className="sw-input sw-input--with-toggle"
                      type={showPassword ? "text" : "password"}
                      name="password"
                      autoComplete="new-password"
                      placeholder="Min. 6 characters"
                      minLength={6}
                      value={formData.password}
                      onChange={handleChange}
                      required
                    />
                    <button
                      type="button"
                      className="sw-password-toggle"
                      onClick={() => setShowPassword((prev) => !prev)}
                      aria-label={showPassword ? "Hide password" : "Show password"}
                      aria-pressed={showPassword}
                    >
                      {showPassword ? (
                        <FiEyeOff size={17} aria-hidden="true" />
                      ) : (
                        <FiEye size={17} aria-hidden="true" />
                      )}
                    </button>
                  </div>
                </div>

                <div className="sw-field">
                  <label className="sw-field-label" htmlFor="signup-confirm-password">
                    Confirm password
                  </label>
                  <div className="sw-input-wrap">
                    <input
                      id="signup-confirm-password"
                      className="sw-input sw-input--with-toggle"
                      type={showConfirmPassword ? "text" : "password"}
                      name="confirmPassword"
                      autoComplete="new-password"
                      placeholder="Re-enter password"
                      minLength={6}
                      value={formData.confirmPassword}
                      onChange={handleChange}
                      required
                    />
                    <button
                      type="button"
                      className="sw-password-toggle"
                      onClick={() => setShowConfirmPassword((prev) => !prev)}
                      aria-label={
                        showConfirmPassword ? "Hide confirm password" : "Show confirm password"
                      }
                      aria-pressed={showConfirmPassword}
                    >
                      {showConfirmPassword ? (
                        <FiEyeOff size={17} aria-hidden="true" />
                      ) : (
                        <FiEye size={17} aria-hidden="true" />
                      )}
                    </button>
                  </div>
                </div>
              </div>

              <button
                type="submit"
                className="sw-btn sw-btn-primary sw-btn-full sw-signup-submit"
                disabled={loading}
              >
                {loading ? "Creating account..." : "Create account"}
              </button>
            </form>

            {authConfig.googleEnabled && (
              <>
                <div className="sw-divider" aria-hidden="true">
                  <span>or</span>
                </div>
                <button
                  type="button"
                  className="sw-btn sw-btn-google sw-btn-full"
                  onClick={() => {
                    window.location.href = `${API_BASE_URL}/api/auth/google`;
                  }}
                >
                  <GoogleIcon size={18} />
                  <span>Continue with Google</span>
                </button>
              </>
            )}

            <p className="sw-auth-footer">
              Already have an account?
              <Link to="/login">Sign in</Link>
            </p>
          </section>
        </main>
      </div>
    </div>
  );
}

export default Signup;
