import React, { useState, useEffect } from "react";
import { useNavigate } from "react-router-dom";
import { toast, ToastContainer } from 'react-toastify';
import 'react-toastify/dist/ReactToastify.css';
import "../styles/ProfileSetup.css";
import Background from "./Background";
import { api } from "../services/apiClient";

function ProfileSetup() {
  const [profilePic, setProfilePic] = useState(null);
  const [bio, setBio] = useState("");
  const [isFormFilled, setIsFormFilled] = useState(false);
  const navigate = useNavigate();

  useEffect(() => {
    const token = localStorage.getItem("token");
    if (!token) {
      navigate('/login', {
        replace: true,
        state: { message: "You need an account to set up a profile." }
      });
    }
  }, [navigate]);

  useEffect(() => {
    setIsFormFilled(!!(profilePic || bio.trim()));
  }, [profilePic, bio]);

  const handleImageChange = (e) => {
    const file = e.target.files[0];
    if (file) {
      if (file.size > 5 * 1024 * 1024) {
        toast.error("Image file is too large! Please choose a file smaller than 5MB.");
        return;
      }
      const reader = new FileReader();
      reader.onloadend = () => {
        setProfilePic(reader.result);
      };
      reader.readAsDataURL(file);
    }
  };

  const handleBioChange = (e) => {
    setBio(e.target.value);
  };

  const handleContinue = async () => {
    if (!isFormFilled) return;

    const token = localStorage.getItem("token");
    const storedUser = JSON.parse(localStorage.getItem('user') || '{}');

    if (!token) {
      toast.error("Authentication session expired. Please log in again.");
      navigate('/login');
      return;
    }

    try {
      const { data } = await api.put('/api/users/profile', { bio, profilePic });
      toast.success("Profile updated successfully!");
      const srvUser = data.user || data;
      const updatedUser = {
        ...storedUser,
        _id: srvUser._id || storedUser._id,
        username: srvUser.username || storedUser.username,
        profilePic: srvUser.profilePic || profilePic || storedUser.profilePic,
        bio: srvUser.bio !== undefined ? srvUser.bio : bio,
      };

      localStorage.setItem('user', JSON.stringify(updatedUser));
      window.dispatchEvent(new CustomEvent('userUpdated', { detail: updatedUser }));
      navigate("/home", { replace: true });
    } catch (error) {
      console.error("Profile update error:", error);
      toast.error(error.response?.data?.error || "An error occurred while updating your profile.");
    }
  };

  const handleSkip = () => {
    if (isFormFilled) return;
    navigate("/home", { replace: true });
  };

  return (
    <div className="profile-setup-wrapper">
      <Background />
      <ToastContainer position="top-center" theme="dark" />
      <div className="profile-setup-container container">
        <h2 className="profile-setup-head-text">Complete Your Profile</h2>

        <div className="profile-setup-content">
          <div className="setup-profile-pic-container">
            <div className="setup-profile-pic-circle">
              <img
                src={profilePic || "/PFP2.png"}
                alt="Profile"
                className="setup-profile-pic"
              />
              <label
                htmlFor="profile-pic-upload"
                className="setup-profile-pic-edit-label"
                tabIndex="0"
                role="button"
                aria-label="Upload profile picture"
              >
                Edit
              </label>
              <input
                type="file"
                id="profile-pic-upload"
                accept="image/*"
                onChange={handleImageChange}
                className="setup-profile-pic-upload"
                aria-label="Upload profile picture"
              />
            </div>
          </div>

          <div className="bio-input-container">
            <textarea
              value={bio}
              onChange={handleBioChange}
              placeholder="Add a bio (optional)"
              rows="4"
              aria-label="Profile bio"
              maxLength="200"
            />
            <div className="bio-character-count">
              {bio.length}/200
            </div>
          </div>

          <div className="profile-setup-actions">
            <button
              className={`skip-btn ${isFormFilled ? 'disabled' : ''}`}
              onClick={handleSkip}
              disabled={isFormFilled}
              aria-label="Skip profile setup"
            >
              Skip
            </button>
            <button
              className={`continue-btn ${!isFormFilled ? 'disabled' : ''}`}
              onClick={handleContinue}
              disabled={!isFormFilled}
              aria-label="Continue with profile setup"
            >
              Continue
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

export default ProfileSetup;
