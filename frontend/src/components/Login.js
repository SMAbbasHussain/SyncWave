import React, { useState, useRef, useEffect } from "react";
import { Link, useNavigate, useLocation } from "react-router";
import ReCAPTCHA from "react-google-recaptcha";
import { toast, ToastContainer } from "react-toastify";
import { FiAlertCircle, FiEye, FiEyeOff } from "react-icons/fi";
import "react-toastify/dist/ReactToastify.css";
import { api, API_BASE_URL } from "../services/apiClient";
import AuthMascotScene from "./AuthMascotScene";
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
  const passwordInputRef = useRef(null);
  const navigate = useNavigate();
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

  const togglePasswordVisibility = () => {
    setShowPassword((prev) => !prev);
    setFocusedField("password");
    passwordInputRef.current?.focus();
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

  let mascotMode = "idle";
  if (focusedField === "password") {
    mascotMode = showPassword ? "peek" : "password";
  } else if (error) {
    mascotMode = "error";
  } else if (focusedField === "email") {
    mascotMode = "typing";
  }

  const typingProgress = Math.min(1, formData.email.length / 28);

  return (
    <div className="sw-public">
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

      <div className="sw-studio-shell">
        <aside className="sw-stage" aria-label="Interactive SyncWave mascots">
          <div className="sw-stage-top">
            <Link to="/login" className="sw-brand" aria-label="SyncWave">
              <SyncWaveMark showText={true} size={36} />
            </Link>
          </div>

          <AuthMascotScene
            mode={mascotMode}
            typingProgress={typingProgress}
            variant="login"
          />
        </aside>

        <main className="sw-form-pane">
          <section className="sw-form-box" aria-labelledby="login-heading">
            <nav className="sw-mode-switch" aria-label="Account mode">
              <Link to="/login" className="sw-mode-tab is-active" aria-current="page">
                Sign in
              </Link>
              <Link to="/signup" className="sw-mode-tab">
                Create account
              </Link>
            </nav>

            <header className="sw-auth-header">
              <h1 id="login-heading" className="sw-auth-title">
                Welcome back
              </h1>
              <p className="sw-auth-subtitle">Sign in to jump back into your chats.</p>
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
                    ref={passwordInputRef}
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
                    onMouseDown={(e) => e.preventDefault()}
                    onClick={togglePasswordVisibility}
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
              New here?
              <Link to="/signup">Create an account</Link>
            </p>
          </section>
        </main>
      </div>
    </div>
  );
}

export default Login;
