import React, { useState, useEffect, useRef } from "react";
import { Link, useNavigate } from "react-router";
import { FiAlertCircle, FiEye, FiEyeOff } from "react-icons/fi";
import { api, API_BASE_URL } from "../services/apiClient";
import AuthMascotScene from "./AuthMascotScene";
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
  const [focusedField, setFocusedField] = useState(null);
  const [authConfig, setAuthConfig] = useState({ googleEnabled: false });
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const passwordInputRef = useRef(null);
  const confirmInputRef = useRef(null);
  const navigate = useNavigate();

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

  const togglePassword = () => {
    setShowPassword((prev) => !prev);
    setFocusedField("password");
    passwordInputRef.current?.focus();
  };

  const toggleConfirmPassword = () => {
    setShowConfirmPassword((prev) => !prev);
    setFocusedField("confirmPassword");
    confirmInputRef.current?.focus();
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

  let mascotMode = "idle";
  if (focusedField === "password") {
    mascotMode = showPassword ? "peek" : "password";
  } else if (focusedField === "confirmPassword") {
    mascotMode = showConfirmPassword ? "peek" : "password";
  } else if (error) {
    mascotMode = "error";
  } else if (focusedField) {
    mascotMode = "typing";
  }

  const activeText =
    focusedField && formData[focusedField] ? String(formData[focusedField]) : formData.email;
  const typingProgress = Math.min(1, activeText.length / 24);

  return (
    <div className="sw-public">
      <div className="sw-studio-shell">
        <aside className="sw-stage" aria-label="Interactive SyncWave mascots">
          <div className="sw-stage-top">
            <Link to="/login" className="sw-brand" aria-label="SyncWave">
              <SyncWaveMark showText={true} size={30} />
            </Link>
          </div>

          <AuthMascotScene
            mode={mascotMode}
            typingProgress={typingProgress}
            variant="signup"
          />
        </aside>

        <main className="sw-form-pane">
          <section className="sw-form-box sw-form-box--wide" aria-labelledby="signup-heading">
            <nav className="sw-mode-switch" aria-label="Account mode">
              <Link to="/login" className="sw-mode-tab">
                Sign in
              </Link>
              <Link to="/signup" className="sw-mode-tab is-active" aria-current="page">
                Create account
              </Link>
            </nav>

            <header className="sw-auth-header">
              <h1 id="signup-heading" className="sw-auth-title">
                Create your account
              </h1>
              <p className="sw-auth-subtitle">Join in seconds — email or Google.</p>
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
                    onFocus={() => setFocusedField("email")}
                    onBlur={() => setFocusedField(null)}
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
                      onFocus={() => setFocusedField("username")}
                      onBlur={() => setFocusedField(null)}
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
                      onFocus={() => setFocusedField("phoneNo")}
                      onBlur={() => setFocusedField(null)}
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
                      ref={passwordInputRef}
                      id="signup-password"
                      className="sw-input sw-input--with-toggle"
                      type={showPassword ? "text" : "password"}
                      name="password"
                      autoComplete="new-password"
                      placeholder="Min. 6 characters"
                      minLength={6}
                      value={formData.password}
                      onChange={handleChange}
                      onFocus={() => setFocusedField("password")}
                      onBlur={() => setFocusedField(null)}
                      required
                    />
                    <button
                      type="button"
                      className="sw-password-toggle"
                      onMouseDown={(e) => e.preventDefault()}
                      onClick={togglePassword}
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
                      ref={confirmInputRef}
                      id="signup-confirm-password"
                      className="sw-input sw-input--with-toggle"
                      type={showConfirmPassword ? "text" : "password"}
                      name="confirmPassword"
                      autoComplete="new-password"
                      placeholder="Re-enter password"
                      minLength={6}
                      value={formData.confirmPassword}
                      onChange={handleChange}
                      onFocus={() => setFocusedField("confirmPassword")}
                      onBlur={() => setFocusedField(null)}
                      required
                    />
                    <button
                      type="button"
                      className="sw-password-toggle"
                      onMouseDown={(e) => e.preventDefault()}
                      onClick={toggleConfirmPassword}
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
