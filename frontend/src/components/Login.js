import React, { useState, useRef, useEffect } from "react";
import { Link, useNavigate, useLocation } from "react-router";
import ReCAPTCHA from "react-google-recaptcha";
import { toast, ToastContainer } from "react-toastify";
import {
  FiAlertCircle,
  FiArrowLeft,
  FiCpu,
  FiEye,
  FiEyeOff,
  FiShield,
  FiZap,
} from "react-icons/fi";
import "react-toastify/dist/ReactToastify.css";
import { api, API_BASE_URL } from "../services/apiClient";
import AmbientBackdrop from "./AmbientBackdrop";
import { SyncWaveMark, GoogleIcon } from "./SyncWaveMark";
import "../styles/publicSurface.css";
import "../styles/login.css";

function Login() {
  const [formData, setFormData] = useState({ email: "", password: "" });
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const [captchaVerified, setCaptchaVerified] = useState(false);
  const [showCaptcha, setShowCaptcha] = useState(false);
  const [hasShownCaptcha, setHasShownCaptcha] = useState(false);
  const [focusedField, setFocusedField] = useState(null);
  const [authConfig, setAuthConfig] = useState({ recaptchaEnabled: false, googleEnabled: false });
  const captchaRef = useRef(null);
  const cardRef = useRef(null);
  const navigate = useNavigate();

  const handleCardPointerMove = (e) => {
    const el = cardRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    el.style.setProperty("--mx", `${e.clientX - rect.left}px`);
    el.style.setProperty("--my", `${e.clientY - rect.top}px`);
  };
  const location = useLocation();

  const recaptchaSiteKey =
    import.meta.env.VITE_RECAPTCHA_KEY || import.meta.env.REACT_APP_RECAPTCHA_KEY || "";
  const recaptchaRequired = Boolean(authConfig.recaptchaEnabled && recaptchaSiteKey);

  useEffect(() => {
    api
      .get("/api/auth/config")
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
    if (query.get("error")) {
      setError(query.get("error"));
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
        setError("Please complete the reCAPTCHA.");
        setLoading(false);
        return;
      }
    }

    try {
      const response = await api.post("/api/auth/login", {
        email: formData.email.trim(),
        password: formData.password,
        recaptchaToken,
      });

      const user = {
        _id: response.data.user._id,
        username: response.data.user.username,
        email: response.data.user.email,
        profilePic: response.data.user.profilePic || "/PFP2.png",
        bio: response.data.user.bio || "",
        phoneNo: response.data.user.phoneNo || "",
        status: response.data.user.status || "online",
        isLoggedIn: true,
      };

      localStorage.setItem("token", response.data.token);
      localStorage.setItem("user", JSON.stringify(user));

      navigate("/home", { replace: true });
    } catch (err) {
      console.error("Login error:", err);
      if (err.response) {
        setError(
          err.response.data?.error ||
            err.response.data?.message ||
            "Login failed. Check your credentials and try again."
        );
      } else if (err.request) {
        setError("Unable to reach the server right now. Please try again shortly.");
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
    <div className="sw-public">
      <AmbientBackdrop variant="auth" />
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

      <div className="sw-auth-shell">
        <aside className="sw-auth-brand" aria-label="Workspace overview">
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
              Pick up right where <span className="sw-gradient-text">you left off.</span>
            </h1>
            <p className="sw-auth-brand-copy">
              Your cached conversations, group permissions, and AI threads sync the moment you sign in.
            </p>

            <ul className="sw-auth-highlights">
              <li>
                <span className="sw-auth-highlight-icon">
                  <FiZap size={15} aria-hidden="true" />
                </span>
                <div>
                  <span className="sw-auth-highlight-title">Instant local cache recovery</span>
                  <span className="sw-auth-highlight-desc">
                    Two-tier IndexedDB cache opens recent threads before the network settles.
                  </span>
                </div>
              </li>
              <li>
                <span className="sw-auth-highlight-icon">
                  <FiShield size={15} aria-hidden="true" />
                </span>
                <div>
                  <span className="sw-auth-highlight-title">Isolated anonymous rooms</span>
                  <span className="sw-auth-highlight-desc">
                    Room-scoped HMAC aliases keep topic rooms separate from your profile.
                  </span>
                </div>
              </li>
              <li>
                <span className="sw-auth-highlight-icon">
                  <FiCpu size={15} aria-hidden="true" />
                </span>
                <div>
                  <span className="sw-auth-highlight-title">Persisted AI workspace</span>
                  <span className="sw-auth-highlight-desc">
                    Streaming SSE completions ready whenever you need a quick answer.
                  </span>
                </div>
              </li>
            </ul>
          </div>

          <div className="sw-auth-brand-footer">
            New to SyncWave?
            <Link to="/signup">Create an account</Link>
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
            className="sw-auth-card"
            aria-labelledby="login-heading"
          >
            <header className="sw-auth-header">
              <h2 id="login-heading" className="sw-auth-title">
                Sign in
              </h2>
              <p className="sw-auth-subtitle">Enter your email and password to continue.</p>
            </header>

            {error && (
              <div className="sw-alert" role="alert">
                <FiAlertCircle size={17} aria-hidden="true" />
                <span>{error}</span>
              </div>
            )}

            <form className="sw-auth-form" onSubmit={handleSubmit}>
              <div className="sw-field">
                <label className="sw-field-label" htmlFor="login-email">
                  Email
                </label>
                <div className="sw-input-wrap">
                  <input
                    id="login-email"
                    className="sw-input"
                    type="email"
                    name="email"
                    autoComplete="email"
                    placeholder="you@example.com"
                    value={formData.email}
                    onChange={handleChange}
                    onFocus={() => handleFocus("email")}
                    onBlur={handleBlur}
                    required
                  />
                </div>
              </div>

              <div className="sw-field">
                <label className="sw-field-label" htmlFor="login-password">
                  Password
                </label>
                <div className="sw-input-wrap">
                  <input
                    id="login-password"
                    className="sw-input sw-input--with-toggle"
                    type={showPassword ? "text" : "password"}
                    name="password"
                    autoComplete="current-password"
                    placeholder="Enter your password"
                    value={formData.password}
                    onChange={handleChange}
                    onFocus={() => handleFocus("password")}
                    onBlur={handleBlur}
                    minLength={6}
                    required
                  />
                  <button
                    type="button"
                    className="sw-password-toggle"
                    onClick={() => setShowPassword((prev) => !prev)}
                    aria-label={showPassword ? "Hide password" : "Show password"}
                    aria-pressed={showPassword}
                  >
                    {showPassword ? <FiEyeOff size={17} aria-hidden="true" /> : <FiEye size={17} aria-hidden="true" />}
                  </button>
                </div>
              </div>

              {recaptchaRequired && (
                <div className={`sw-captcha-wrap ${showCaptcha ? "is-open" : ""}`}>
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
                type="submit"
                className="sw-btn sw-btn-primary sw-btn-full sw-login-submit"
                disabled={loading || (recaptchaRequired && !captchaVerified)}
              >
                {loading ? "Signing in..." : "Sign in"}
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
              Don&apos;t have an account?
              <Link to="/signup">Create one</Link>
            </p>
          </section>
        </main>
      </div>
    </div>
  );
}

export default Login;
