package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"syncwave/backend/internal/middleware"
	"syncwave/backend/internal/models"
	"syncwave/backend/internal/store"
)

var (
	emailRegex    = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)
	phoneRegex    = regexp.MustCompile(`^[+\d()\s.\-]{7,20}$`)
	dummyBcrypt, _ = bcrypt.GenerateFromPassword([]byte("syncwave-constant-time-dummy-password"), bcrypt.DefaultCost)
)

func (s *Server) handleAuthConfig(w http.ResponseWriter, r *http.Request) {
	aiProvider := "local"
	aiModel := "local-offline"
	if s.cfg.OllamaURL != "" {
		aiProvider = "ollama"
		aiModel = s.cfg.OllamaModel
	} else if s.cfg.GroqAPIKey != "" {
		aiProvider = "groq"
		aiModel = s.cfg.AIModel
	}
	middleware.WriteJSONWithETag(w, r, http.StatusOK, map[string]any{
		"recaptchaEnabled": s.cfg.Env == "production" && s.cfg.RecaptchaSecretKey != "",
		"googleEnabled":    s.cfg.GoogleClientID != "" && s.cfg.GoogleClientSecret != "",
		"pushEnabled":      s.cfg.VAPIDPublicKey != "" && s.cfg.VAPIDPrivateKey != "",
		"aiProvider":       aiProvider,
		"aiModel":          aiModel,
	})
}

func (s *Server) handleSignup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
		PhoneNo  string `json:"phoneNo"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	username := strings.TrimSpace(body.Username)
	email := strings.ToLower(strings.TrimSpace(body.Email))
	phoneNo := strings.TrimSpace(body.PhoneNo)

	if len(username) < 3 || len(username) > 30 {
		middleware.WriteError(w, http.StatusBadRequest, "Username must be between 3 and 30 characters")
		return
	}
	if !emailRegex.MatchString(email) {
		middleware.WriteError(w, http.StatusBadRequest, "Please enter a valid email address")
		return
	}
	if len(body.Password) < 6 || len(body.Password) > 128 {
		middleware.WriteError(w, http.StatusBadRequest, "Password must be at least 6 characters")
		return
	}
	if phoneNo != "" && !phoneRegex.MatchString(phoneNo) {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid phone number")
		return
	}

	ctx := r.Context()
	if _, err := s.store.GetUserByEmail(ctx, email); err == nil {
		middleware.WriteError(w, http.StatusBadRequest, "Email is already registered")
		return
	}
	if _, err := s.store.GetUserByUsername(ctx, username); err == nil {
		middleware.WriteError(w, http.StatusBadRequest, "Username is already taken")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(body.Password), bcrypt.DefaultCost)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to secure password")
		return
	}

	user := &models.User{
		Username:     username,
		Email:        email,
		PasswordHash: string(hash),
		PhoneNo:      phoneNo,
		ProfilePic:   models.DefaultProfilePic,
		Status:       "online",
	}
	if err := s.store.CreateUser(ctx, user); err != nil {
		if errors.Is(err, store.ErrConflict) {
			middleware.WriteError(w, http.StatusBadRequest, "Email or username is already in use")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to create account")
		return
	}

	token, err := s.auth.GenerateToken(user.ID)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}

	middleware.WriteJSON(w, http.StatusCreated, map[string]any{
		"token": token,
		"user": map[string]any{
			"_id":        user.ID,
			"username":   user.Username,
			"email":      user.Email,
			"phoneNo":    user.PhoneNo,
			"profilePic": user.ProfilePic,
			"bio":        user.Bio,
			"status":     user.Status,
			"isLoggedIn": true,
		},
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email          string `json:"email"`
		Password       string `json:"password"`
		RecaptchaToken string `json:"recaptchaToken"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	email := strings.ToLower(strings.TrimSpace(body.Email))
	if email == "" || body.Password == "" {
		middleware.WriteError(w, http.StatusBadRequest, "Email and password are required")
		return
	}

	// Enforce reCAPTCHA only when explicitly configured for production.
	if s.cfg.Env == "production" && s.cfg.RecaptchaSecretKey != "" {
		if strings.TrimSpace(body.RecaptchaToken) == "" {
			middleware.WriteError(w, http.StatusBadRequest, "reCAPTCHA token is required")
			return
		}
		ok, codes, err := s.verifyRecaptchaRemote(body.RecaptchaToken)
		if err != nil {
			middleware.WriteError(w, http.StatusBadGateway, "Error verifying reCAPTCHA")
			return
		}
		if !ok {
			middleware.WriteJSON(w, http.StatusBadRequest, map[string]any{
				"error":   "reCAPTCHA verification failed",
				"details": codes,
			})
			return
		}
	}

	ctx := r.Context()
	// Check lockout before password verification.
	if attempt, err := s.store.GetLoginAttempt(ctx, email); err == nil && attempt.LockUntil != nil && attempt.LockUntil.After(time.Now().UTC()) {
		remaining := int(math.Ceil(time.Until(*attempt.LockUntil).Minutes()))
		if remaining < 1 {
			remaining = 1
		}
		middleware.WriteError(w, http.StatusForbidden, fmt.Sprintf("Account locked. Try again in %d minutes.", remaining))
		return
	}

	user, err := s.store.GetUserByEmail(ctx, email)
	if err != nil {
		// Equalize timing against unknown accounts to prevent email enumeration side-channels.
		_ = bcrypt.CompareHashAndPassword(dummyBcrypt, []byte(body.Password))
		_, _ = s.store.RecordFailedLogin(ctx, email, middleware.ClientIP(r), r.UserAgent())
		middleware.WriteError(w, http.StatusUnauthorized, "Invalid email or password")
		return
	}

	if user.PasswordHash == "" {
		middleware.WriteError(w, http.StatusBadRequest, "This account uses Google login and has no local password")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(body.Password)); err != nil {
		attempt, _ := s.store.RecordFailedLogin(ctx, email, middleware.ClientIP(r), r.UserAgent())
		if attempt != nil && attempt.LockUntil != nil {
			middleware.WriteError(w, http.StatusForbidden, "Too many failed login attempts. Account locked for 30 minutes.")
			return
		}
		middleware.WriteError(w, http.StatusUnauthorized, "Invalid email or password")
		return
	}

	_ = s.store.ResetLoginAttempts(ctx, email)
	_ = s.store.UpdateUserStatus(ctx, user.ID, "online")
	s.invalidateUserCache(user.ID)

	token, err := s.auth.GenerateToken(user.ID)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to generate token")
		return
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"token": token,
		"user": map[string]any{
			"_id":        user.ID,
			"username":   user.Username,
			"email":      user.Email,
			"phoneNo":    user.PhoneNo,
			"bio":        user.Bio,
			"profilePic": user.ProfilePic,
			"status":     "online",
			"isLoggedIn": true,
		},
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	rawTok, exp := middleware.TokenFromContext(ctx)

	_ = s.auth.Revoke(ctx, rawTok, exp)
	_ = s.store.UpdateUserStatus(ctx, userID, "offline")
	s.invalidateUserCache(userID)

	if friendIDs, err := s.store.GetFriendIDs(ctx, userID); err == nil {
		s.hub.EmitToUsers(friendIDs, "presenceUpdate", map[string]any{
			"userId":   userID,
			"status":   "offline",
			"lastSeen": time.Now().UTC(),
		})
	}

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "Logged out successfully",
	})
}

func (s *Server) handleVerifyRecaptcha(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token          string `json:"token"`
		RecaptchaToken string `json:"recaptchaToken"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}
	tok := strings.TrimSpace(body.Token)
	if tok == "" {
		tok = strings.TrimSpace(body.RecaptchaToken)
	}
	if s.cfg.RecaptchaSecretKey == "" {
		middleware.WriteJSON(w, http.StatusOK, map[string]any{
			"success": true,
			"local":   true,
		})
		return
	}
	if tok == "" {
		middleware.WriteError(w, http.StatusBadRequest, "reCAPTCHA token is required")
		return
	}
	ok, codes, err := s.verifyRecaptchaRemote(tok)
	if err != nil {
		middleware.WriteError(w, http.StatusBadGateway, "Failed to verify reCAPTCHA")
		return
	}
	status := http.StatusOK
	if !ok {
		status = http.StatusBadRequest
	}
	middleware.WriteJSON(w, status, map[string]any{
		"success":     ok,
		"error-codes": codes,
	})
}

func (s *Server) verifyRecaptchaRemote(token string) (bool, []string, error) {
	form := url.Values{}
	form.Set("secret", s.cfg.RecaptchaSecretKey)
	form.Set("response", token)

	resp, err := s.client.PostForm("https://www.google.com/recaptcha/api/siteverify", form)
	if err != nil {
		return false, nil, err
	}
	defer resp.Body.Close()

	var result struct {
		Success    bool     `json:"success"`
		ErrorCodes []string `json:"error-codes"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, nil, err
	}
	return result.Success, result.ErrorCodes, nil
}

func (s *Server) handleGoogleStart(w http.ResponseWriter, r *http.Request) {
	if s.cfg.GoogleClientID == "" || s.cfg.GoogleClientSecret == "" {
		http.Redirect(w, r, s.cfg.PrimaryClientURL()+"/login?error="+url.QueryEscape("Google OAuth is not configured on this local server. Use email and password login."), http.StatusFound)
		return
	}
	q := url.Values{}
	q.Set("client_id", s.cfg.GoogleClientID)
	q.Set("redirect_uri", s.cfg.GoogleCallbackURL)
	q.Set("response_type", "code")
	q.Set("scope", "openid email profile")
	q.Set("prompt", "select_account")
	http.Redirect(w, r, "https://accounts.google.com/o/oauth2/v2/auth?"+q.Encode(), http.StatusFound)
}

func (s *Server) handleGoogleCallback(w http.ResponseWriter, r *http.Request) {
	if s.cfg.GoogleClientID == "" || s.cfg.GoogleClientSecret == "" {
		http.Redirect(w, r, s.cfg.PrimaryClientURL()+"/login?error=google_oauth_unconfigured", http.StatusFound)
		return
	}
	code := r.URL.Query().Get("code")
	if code == "" {
		http.Redirect(w, r, s.cfg.PrimaryClientURL()+"/login?error=google_auth_failed", http.StatusFound)
		return
	}

	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", s.cfg.GoogleClientID)
	form.Set("client_secret", s.cfg.GoogleClientSecret)
	form.Set("redirect_uri", s.cfg.GoogleCallbackURL)
	form.Set("grant_type", "authorization_code")

	tokResp, err := s.client.PostForm("https://oauth2.googleapis.com/token", form)
	if err != nil {
		http.Redirect(w, r, s.cfg.PrimaryClientURL()+"/login?error=google_token_failed", http.StatusFound)
		return
	}
	defer tokResp.Body.Close()

	var tokData struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(tokResp.Body).Decode(&tokData); err != nil || tokData.AccessToken == "" {
		http.Redirect(w, r, s.cfg.PrimaryClientURL()+"/login?error=google_token_failed", http.StatusFound)
		return
	}

	req, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, "https://www.googleapis.com/oauth2/v2/userinfo", nil)
	req.Header.Set("Authorization", "Bearer "+tokData.AccessToken)
	infoResp, err := s.client.Do(req)
	if err != nil {
		http.Redirect(w, r, s.cfg.PrimaryClientURL()+"/login?error=google_profile_failed", http.StatusFound)
		return
	}
	defer infoResp.Body.Close()

	var profile struct {
		ID      string `json:"id"`
		Email   string `json:"email"`
		Name    string `json:"name"`
		Picture string `json:"picture"`
	}
	if err := json.NewDecoder(infoResp.Body).Decode(&profile); err != nil || profile.Email == "" {
		http.Redirect(w, r, s.cfg.PrimaryClientURL()+"/login?error=google_profile_failed", http.StatusFound)
		return
	}

	ctx := r.Context()
	isNew := false
	user, err := s.store.GetUserByGoogleID(ctx, profile.ID)
	if err != nil {
		user, err = s.store.GetUserByEmail(ctx, profile.Email)
		if err == nil {
			_ = s.store.SetUserGoogleID(ctx, user.ID, profile.ID)
		} else {
			isNew = true
			uname := strings.TrimSpace(profile.Name)
			if len(uname) < 3 {
				uname = strings.Split(profile.Email, "@")[0]
			}
			if _, uerr := s.store.GetUserByUsername(ctx, uname); uerr == nil {
				uname = uname + "_" + store.NewID()[:4]
			}
			pic := profile.Picture
			if pic == "" {
				pic = models.DefaultProfilePic
			}
			user = &models.User{
				GoogleID:   profile.ID,
				Username:   uname,
				Email:      strings.ToLower(profile.Email),
				ProfilePic: pic,
				Status:     "online",
			}
			if cerr := s.store.CreateUser(ctx, user); cerr != nil {
				http.Redirect(w, r, s.cfg.PrimaryClientURL()+"/login?error=google_create_failed", http.StatusFound)
				return
			}
		}
	}

	_ = s.store.UpdateUserStatus(ctx, user.ID, "online")
	jwtTok, err := s.auth.GenerateToken(user.ID)
	if err != nil {
		http.Redirect(w, r, s.cfg.PrimaryClientURL()+"/login?error=google_auth_failed", http.StatusFound)
		return
	}

	redirectURL := fmt.Sprintf("%s/auth-success?token=%s&isNewUser=%t", s.cfg.PrimaryClientURL(), url.QueryEscape(jwtTok), isNew)
	http.Redirect(w, r, redirectURL, http.StatusFound)
}
