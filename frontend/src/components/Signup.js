import React, { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import "../styles/signup.css";
import Background from "./Background";
import { api } from "../services/apiClient";

function Signup() {
  const [formData, setFormData] = useState({
    email: "",
    username: "",
    phoneNo: "",
    password: "",
    confirmPassword: "",
  });
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  const navigate = useNavigate();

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

    const phoneRegex = /^\d{7,15}$/;
    const strippedPhone = formData.phoneNo.replace(/[\s()-+]/g, "");

    if (!phoneRegex.test(strippedPhone)) {
      setError("Please enter a valid phone number (7-15 digits).");
      return;
    }

    if (!formData.email || !formData.password || !formData.username || !formData.phoneNo) {
      setError("Please fill in all required fields.");
      return;
    }

    setLoading(true);
    try {
      const { data } = await api.post('/api/auth/signup', {
        email: formData.email.trim(),
        username: formData.username.trim(),
        password: formData.password,
        phoneNo: formData.phoneNo.trim(),
      });

      localStorage.setItem("token", data.token);
      localStorage.setItem("user", JSON.stringify({
        _id: data.user._id,
        username: data.user.username,
        email: data.user.email,
        phoneNo: data.user.phoneNo,
        profilePic: data.user.profilePic || "/PFP2.png",
        bio: data.user.bio || "",
        status: data.user.status || "online",
        isLoggedIn: true,
      }));
      navigate("/profile-setup");
    } catch (err) {
      console.error("Signup error:", err);
      setError(err.response?.data?.error || err.response?.data?.message || "An error occurred. Please try again.");
    } finally {
      setLoading(false);
    }
  };

  return (
    <>
      <Background />
      <div className="signup-page-container">
        <div className="signup-decorative-oval">
          <div className="signup-oval-content">
            <h1 className="signup-oval-logo">SyncWave</h1>
            <p className="signup-oval-welcome-text">
              Welcome to SyncWave! Your journey to seamless communication starts here.
            </p>
            <Link to="/login" className="signup-oval-login-button">
              Go to Login
            </Link>
          </div>
        </div>

        <div className="signup-container container">
          <h2 className="signup-head-text">Create New Account</h2>
          <form onSubmit={handleSubmit} noValidate>
            <div className="signup-input-container signup-full-width">
              <input
                type="email"
                name="email"
                value={formData.email}
                onChange={handleChange}
                required
                placeholder=" "
              />
              <label>Email</label>
            </div>

            <div className="signup-row">
              <div className="signup-input-container signup-half-width">
                <input
                  type="text"
                  name="username"
                  value={formData.username}
                  onChange={handleChange}
                  required
                  placeholder=" "
                />
                <label>Username</label>
              </div>
              <div className="signup-input-container signup-half-width">
                <input
                  type="tel"
                  name="phoneNo"
                  value={formData.phoneNo}
                  onChange={handleChange}
                  required
                  placeholder=" "
                  pattern="[\d\s()-+]{7,15}"
                  title="Phone number should be 7-15 digits and can include +, -, (), and spaces."
                />
                <label>Phone Number</label>
              </div>
            </div>

            <div className="signup-row">
              <div className="signup-input-container signup-half-width">
                <input
                  type="password"
                  name="password"
                  value={formData.password}
                  onChange={handleChange}
                  required
                  placeholder=" "
                />
                <label>Password</label>
              </div>
              <div className="signup-input-container signup-half-width">
                <input
                  type="password"
                  name="confirmPassword"
                  value={formData.confirmPassword}
                  onChange={handleChange}
                  required
                  placeholder=" "
                />
                <label>Re-type Password</label>
              </div>
            </div>

            {error && <p className="error-message">{error}</p>}

            <button className="signup-btn-signup" type="submit" disabled={loading}>
              {loading ? "Creating Account..." : "Submit"}
            </button>
          </form>
        </div>
      </div>
    </>
  );
}

export default Signup;
