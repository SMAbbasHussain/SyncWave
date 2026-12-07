package handlers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"syncwave/backend/internal/config"
	"syncwave/backend/internal/middleware"
	"syncwave/backend/internal/models"
	"syncwave/backend/internal/store"
)

// ==================== ANONYMOUS GROUPS ====================

func (s *Server) handleCreateAnonymousGroup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Category    string `json:"category"`
		Photo       string `json:"photo"`
		IsTemporary *bool  `json:"isTemporary"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}

	photoURL := ""
	if strings.TrimSpace(body.Photo) != "" {
		var err error
		photoURL, err = s.media.ProcessImage(body.Photo)
		if err != nil {
			middleware.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
	}

	isTemp := true
	if body.IsTemporary != nil {
		isTemp = *body.IsTemporary
	}

	group, err := s.store.CreateAnonymousGroup(ctx, userID, body.Name, body.Description, body.Category, photoURL, isTemp)
	if err != nil {
		if errors.Is(err, store.ErrInvalidInput) {
			middleware.WriteError(w, http.StatusBadRequest, "Valid group name and category are required.")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Server error while creating group.")
		return
	}

	s.hub.BroadcastAll("anonymousGroupCreated", group)
	middleware.WriteJSON(w, http.StatusCreated, group)
}

func (s *Server) handleListAnonymousGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := s.store.ListAnonymousGroups(r.Context())
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Server error while fetching groups.")
		return
	}
	for i := range groups {
		if live := s.hub.ActiveAnonymousCount(groups[i].ID); live > 0 {
			groups[i].ActiveMembersCount = live
		}
	}
	middleware.WriteJSON(w, http.StatusOK, groups)
}

func (s *Server) handleGetAnonymousGroupByID(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("id")

	group, err := s.store.GetAnonymousGroupByID(ctx, groupID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			middleware.WriteError(w, http.StatusNotFound, "Group not found.")
			return
		}
		middleware.WriteError(w, http.StatusInternalServerError, "Server error while fetching group.")
		return
	}

	if live := s.hub.ActiveAnonymousCount(group.ID); live > 0 {
		group.ActiveMembersCount = live
	}
	tok, alias := s.hub.AnonymousIdentity(group.ID, userID)

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"_id":                group.ID,
		"name":               group.Name,
		"description":        group.Description,
		"category":           group.Category,
		"photo":              group.Photo,
		"activeMembersCount": group.ActiveMembersCount,
		"isTemporary":        group.IsTemporary,
		"createdAt":          group.CreatedAt,
		"senderToken":        tok,
		"senderAlias":        alias,
		"messages":           s.hub.GetAnonymousHistory(group.ID),
	})
}

func (s *Server) handleSendAnonymousMessage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	var body struct {
		GroupID string `json:"groupId"`
		Content string `json:"content"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}
	content := strings.TrimSpace(body.Content)
	if body.GroupID == "" || content == "" || len(content) > 2000 {
		middleware.WriteError(w, http.StatusBadRequest, "Valid groupId and non-empty message content are required")
		return
	}

	if _, err := s.store.GetAnonymousGroupByID(ctx, body.GroupID); err != nil {
		middleware.WriteError(w, http.StatusNotFound, "Anonymous group not found")
		return
	}

	// Never expose real userId — use opaque per-room token & fun alias!
	tok, alias := s.hub.AnonymousIdentity(body.GroupID, userID)
	msg := models.AnonymousMessage{
		ID:          store.NewID(),
		GroupID:     body.GroupID,
		SenderAlias: alias,
		SenderToken: tok,
		Content:     content,
		Timestamp:   time.Now().UTC(),
	}

	// Broadcast STRICTLY to the anonymous room (never globally!).
	s.hub.AppendAnonymousMessage(msg)

	middleware.WriteJSON(w, http.StatusCreated, map[string]any{
		"message": "Message sent successfully",
		"data":    msg,
	})
}

func (s *Server) handleLeaveAnonymousGroup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("id")

	if _, err := s.store.GetAnonymousGroupByID(ctx, groupID); err != nil {
		middleware.WriteError(w, http.StatusNotFound, "Group not found.")
		return
	}

	deleted, _, err := s.hub.LeaveAnonymousGroupByUser(ctx, groupID, userID)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Server error while leaving group.")
		return
	}

	if deleted {
		middleware.WriteJSON(w, http.StatusOK, map[string]any{
			"message":      "Successfully left group. The group has been deleted as it was empty.",
			"groupDeleted": true,
		})
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"message":      "Successfully left the group.",
		"groupDeleted": false,
	})
}

func (s *Server) handleDeleteAnonymousGroup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)
	groupID := r.PathValue("id")

	if err := s.store.DeleteAnonymousGroup(ctx, groupID, userID); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			middleware.WriteError(w, http.StatusNotFound, "Group not found.")
		case errors.Is(err, store.ErrForbidden):
			middleware.WriteError(w, http.StatusForbidden, "Only the group creator can delete this anonymous group.")
		default:
			middleware.WriteError(w, http.StatusInternalServerError, "Server error while deleting group.")
		}
		return
	}

	s.hub.ClearAnonymousHistory(groupID)
	s.hub.BroadcastAll("groupDeleted", map[string]any{"groupId": groupID})
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"message": "Group successfully deleted."})
}

func (s *Server) handleClearAnonymousMessages(w http.ResponseWriter, r *http.Request) {
	groupID := r.PathValue("id")
	if _, err := s.store.GetAnonymousGroupByID(r.Context(), groupID); err != nil {
		middleware.WriteError(w, http.StatusNotFound, "Group not found.")
		return
	}
	s.hub.ClearAnonymousHistory(groupID)
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"message": "Anonymous chat cleared"})
}

// ==================== AI CHAT ====================

type aiChatMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (s *Server) handleGetAIConversation(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	conv, err := s.store.GetAIConversation(r.Context(), userID)
	if err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to load conversation")
		return
	}
	middleware.WriteJSONWithETag(w, r, http.StatusOK, conv)
}

func (s *Server) handleSaveAIMessage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	var body aiChatMsg
	if err := middleware.DecodeJSON(r, &body); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid JSON payload")
		return
	}
	if _, err := s.store.AppendAIMessage(ctx, userID, body.Role, body.Content); err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Valid role (system|user|assistant) and non-empty content are required")
		return
	}
	conv, _ := s.store.GetAIConversation(ctx, userID)
	middleware.WriteJSON(w, http.StatusOK, conv)
}

func (s *Server) handleClearAIConversation(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	if err := s.store.ClearAIConversation(r.Context(), userID); err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to clear conversation")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"message": "AI conversation cleared", "messages": []any{}})
}

func (s *Server) handleAICompletion(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	var body struct {
		Messages []aiChatMsg `json:"messages"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil || len(body.Messages) == 0 {
		middleware.WriteError(w, http.StatusBadRequest, "Non-empty messages array is required")
		return
	}

	last := body.Messages[len(body.Messages)-1]
	if last.Role == "user" && strings.TrimSpace(last.Content) != "" {
		_, _ = s.store.AppendAIMessage(ctx, userID, "user", last.Content)
	}

	reply, provider, model, err := s.generateAIReply(ctx, body.Messages)
	if err != nil {
		middleware.WriteError(w, http.StatusBadGateway, err.Error())
		return
	}

	_, _ = s.store.AppendAIMessage(ctx, userID, "assistant", reply)

	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"provider": provider,
		"model":    model,
		"choices": []map[string]any{
			{
				"index": 0,
				"message": map[string]string{
					"role":    "assistant",
					"content": reply,
				},
			},
		},
	})
}

func (s *Server) handleAIStreamCompletion(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	var body struct {
		Messages []aiChatMsg `json:"messages"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil || len(body.Messages) == 0 {
		middleware.WriteError(w, http.StatusBadRequest, "Non-empty messages array is required")
		return
	}

	last := body.Messages[len(body.Messages)-1]
	if last.Role == "user" && strings.TrimSpace(last.Content) != "" {
		_, _ = s.store.AppendAIMessage(ctx, userID, "user", last.Content)
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		middleware.WriteError(w, http.StatusInternalServerError, "Streaming unsupported")
		return
	}

	candidates := s.aiCandidates()
	if len(candidates) > 0 {
		upstreamMsgs := prepareUpstreamMessages(body.Messages)
		var lastErr error
		for _, cand := range candidates {
			full, err := s.streamFromCandidate(ctx, w, flusher, cand, upstreamMsgs)
			if err == nil {
				if strings.TrimSpace(full) != "" {
					_, _ = s.store.AppendAIMessage(context.Background(), userID, "assistant", full)
				}
				return
			}
			slog.Warn("upstream AI stream failed", "provider", cand.provider, "model", cand.model, "err", err)
			lastErr = err
			if errors.Is(err, errAIUnauthorized) {
				break
			}
		}
		if errors.Is(lastErr, errAIUnauthorized) {
			middleware.WriteError(w, http.StatusBadGateway, "AI provider rejected the configured API key. Check GROQ_API_KEY in backend/.env.")
			return
		}
		middleware.WriteError(w, http.StatusBadGateway, "Configured AI provider is unavailable or rejected the request. Check server logs and AI_MODEL.")
		return
	}

	reply := generateLocalAssistantReply(body.Messages)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	words := strings.Fields(reply)
	var full strings.Builder
	for i, word := range words {
		if ctx.Err() != nil {
			break
		}
		chunk := word
		if i < len(words)-1 {
			chunk += " "
		}
		full.WriteString(chunk)
		payload, _ := json.Marshal(map[string]string{"content": chunk})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", payload)
		flusher.Flush()
	}

	if full.Len() > 0 {
		_, _ = s.store.AppendAIMessage(context.Background(), userID, "assistant", full.String())
	}
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	flusher.Flush()
}

var errAIUnauthorized = errors.New("upstream AI API key unauthorized")

type aiCandidate struct {
	provider string
	endpoint string
	apiKey   string
	model    string
	isGroq   bool
}

func (s *Server) aiCandidates() []aiCandidate {
	var out []aiCandidate
	if s.cfg.OllamaURL != "" {
		model := strings.TrimSpace(s.cfg.OllamaModel)
		if model == "" {
			model = config.DefaultOllamaModel
		}
		out = append(out, aiCandidate{
			provider: "ollama",
			endpoint: strings.TrimRight(s.cfg.OllamaURL, "/") + "/v1/chat/completions",
			model:    model,
			isGroq:   false,
		})
	}
	if s.cfg.GroqAPIKey != "" {
		primary := strings.TrimSpace(s.cfg.AIModel)
		if primary == "" {
			primary = config.DefaultGroqModel
		}
		seen := map[string]bool{primary: true}
		modelsToTry := []string{primary}
		for _, fb := range config.DefaultGroqFallbackModels {
			if !seen[fb] {
				seen[fb] = true
				modelsToTry = append(modelsToTry, fb)
			}
		}
		for _, m := range modelsToTry {
			out = append(out, aiCandidate{
				provider: "groq",
				endpoint: s.cfg.GroqAPIURL,
				apiKey:   s.cfg.GroqAPIKey,
				model:    m,
				isGroq:   true,
			})
		}
	}
	return out
}

// prepareUpstreamMessages bounds context size (OWASP LLM10) and strips client-supplied
// system roles so callers cannot override server-side instructions (OWASP LLM01/LLM07).
func prepareUpstreamMessages(messages []aiChatMsg) []aiChatMsg {
	const (
		maxHistoryMsgs = 30
		maxMsgChars    = 4000
		maxTotalChars  = 24000
	)
	cleaned := make([]aiChatMsg, 0, len(messages))
	for _, m := range messages {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		c := strings.TrimSpace(m.Content)
		if c == "" {
			continue
		}
		if len(c) > maxMsgChars {
			c = c[:maxMsgChars]
		}
		cleaned = append(cleaned, aiChatMsg{Role: m.Role, Content: c})
	}
	if len(cleaned) > maxHistoryMsgs {
		cleaned = cleaned[len(cleaned)-maxHistoryMsgs:]
	}
	total := 0
	start := len(cleaned)
	for i := len(cleaned) - 1; i >= 0; i-- {
		if total+len(cleaned[i].Content) > maxTotalChars && start < len(cleaned) {
			break
		}
		total += len(cleaned[i].Content)
		start = i
	}
	cleaned = cleaned[start:]

	out := make([]aiChatMsg, 0, len(cleaned)+1)
	out = append(out, aiChatMsg{
		Role:    "system",
		Content: "You are SyncWave's helpful, concise AI assistant.",
	})
	out = append(out, cleaned...)
	return out
}

func buildChatCompletionPayload(cand aiCandidate, messages []aiChatMsg, stream bool) ([]byte, error) {
	reqBody := map[string]any{
		"model":       cand.model,
		"messages":    messages,
		"temperature": 0.7,
	}
	if stream {
		reqBody["stream"] = true
	}
	if cand.isGroq {
		reqBody["max_completion_tokens"] = 2048
		if strings.HasPrefix(cand.model, "openai/gpt-oss-") {
			reqBody["reasoning_effort"] = "low"
		}
	} else {
		reqBody["max_tokens"] = 1024
	}
	return json.Marshal(reqBody)
}

func (s *Server) generateAIReply(ctx context.Context, messages []aiChatMsg) (reply, provider, model string, err error) {
	candidates := s.aiCandidates()
	if len(candidates) == 0 {
		return generateLocalAssistantReply(messages), "local", "local-offline", nil
	}

	upstreamMsgs := prepareUpstreamMessages(messages)
	var lastErr error
	for _, cand := range candidates {
		r, e := s.callOpenAICompatible(ctx, cand, upstreamMsgs)
		if e == nil {
			return r, cand.provider, cand.model, nil
		}
		slog.Warn("upstream AI completion failed", "provider", cand.provider, "model", cand.model, "err", e)
		lastErr = e
		if errors.Is(e, errAIUnauthorized) {
			break
		}
	}
	if errors.Is(lastErr, errAIUnauthorized) {
		return "", "", "", errors.New("AI provider rejected the configured API key. Check GROQ_API_KEY in backend/.env.")
	}
	return "", "", "", errors.New("Configured AI provider is unavailable or rejected the request. Check server logs and AI_MODEL.")
}

func (s *Server) callOpenAICompatible(ctx context.Context, cand aiCandidate, messages []aiChatMsg) (string, error) {
	payload, err := buildChatCompletionPayload(cand, messages, false)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cand.endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if cand.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+cand.apiKey)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", fmt.Errorf("%w: status %d", errAIUnauthorized, resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("upstream status %d: %s", resp.StatusCode, string(b))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", errors.New("empty AI response")
	}
	return out.Choices[0].Message.Content, nil
}

func (s *Server) streamFromCandidate(ctx context.Context, w http.ResponseWriter, flusher http.Flusher, cand aiCandidate, messages []aiChatMsg) (string, error) {
	payload, err := buildChatCompletionPayload(cand, messages, true)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cand.endpoint, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if cand.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+cand.apiKey)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", fmt.Errorf("%w: status %d", errAIUnauthorized, resp.StatusCode)
	}
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("upstream status %d: %s", resp.StatusCode, string(b))
	}

	// Only set SSE headers AFTER upstream responds cleanly!
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 512*1024)
	var full strings.Builder
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if dataStr == "[DONE]" {
			break
		}
		var parsed struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if err := json.Unmarshal([]byte(dataStr), &parsed); err == nil && len(parsed.Choices) > 0 {
			chunk := parsed.Choices[0].Delta.Content
			if chunk != "" {
				full.WriteString(chunk)
				outBytes, _ := json.Marshal(map[string]string{"content": chunk})
				_, _ = fmt.Fprintf(w, "data: %s\n\n", outBytes)
				flusher.Flush()
			}
		}
	}
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	flusher.Flush()
	return full.String(), nil
}

// generateLocalAssistantReply provides a fast, zero-dependency local assistant reply
// when neither Ollama nor Groq API keys are configured.
func generateLocalAssistantReply(messages []aiChatMsg) string {
	var prompt string
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			prompt = strings.TrimSpace(messages[i].Content)
			break
		}
	}
	lower := strings.ToLower(prompt)
	switch {
	case prompt == "":
		return "Hello! I'm SyncWave's local AI assistant. Ask me anything about your chats, drafting replies, or connect a local Ollama instance via OLLAMA_URL for full local LLM inference."
	case strings.Contains(lower, "hello") || strings.Contains(lower, "hi") || strings.Contains(lower, "hey"):
		return "Hey there! SyncWave's local Go backend and AI assistant are running smoothly. How can I help you today? You can also connect a local Ollama model (OLLAMA_URL=http://localhost:11434) or a Groq key (GROQ_API_KEY) at any time."
	case strings.Contains(lower, "help") || strings.Contains(lower, "what can you do"):
		return "Here is what you can do right here in SyncWave:\n- Private 1:1 chats with live presence, typing indicators, reactions, read receipts, and disappearing messages\n- Group chats with admin roles, message pinning, and per-user mute controls\n- Anonymous topic rooms with privacy-preserving aliases and automatic empty-room cleanup\n- Local IndexedDB caching for instant chat loading\n- Local AI chat (plug in OLLAMA_URL for a local LLM or GROQ_API_KEY for cloud inference)"
	case strings.Contains(lower, "time") || strings.Contains(lower, "date"):
		return fmt.Sprintf("Current server UTC time is %s.", time.Now().UTC().Format(time.RFC1123))
	default:
		return fmt.Sprintf("Local Assistant (offline mode): I received your message (%q). Everything in SyncWave is running 100%% locally on the Go + SQLite backend. To enable full generative LLM answers locally, set OLLAMA_URL=http://localhost:11434 in backend/.env (or GROQ_API_KEY for Groq).", prompt)
	}
}

// ==================== PUSH NOTIFICATIONS ====================

func (s *Server) handleGetVAPIDPublicKey(w http.ResponseWriter, r *http.Request) {
	middleware.WriteJSON(w, http.StatusOK, map[string]any{
		"publicKey": s.cfg.VAPIDPublicKey,
		"enabled":   s.cfg.VAPIDPublicKey != "" && s.cfg.VAPIDPrivateKey != "",
	})
}

func (s *Server) handleSubscribePush(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	raw, err := io.ReadAll(io.LimitReader(r.Body, 64*1024))
	if err != nil {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid subscription body")
		return
	}
	var sub struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.Unmarshal(raw, &sub); err != nil || strings.TrimSpace(sub.Endpoint) == "" {
		middleware.WriteError(w, http.StatusBadRequest, "Invalid subscription object provided.")
		return
	}
	if err := s.store.SavePushSubscription(ctx, userID, sub.Endpoint, raw); err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to save subscription.")
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, map[string]any{"message": "Subscription processed."})
}

func (s *Server) handleUnsubscribePush(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID := middleware.UserIDFromContext(ctx)

	var body struct {
		Endpoint string `json:"endpoint"`
	}
	if err := middleware.DecodeJSON(r, &body); err != nil || strings.TrimSpace(body.Endpoint) == "" {
		middleware.WriteError(w, http.StatusBadRequest, "Subscription endpoint is required.")
		return
	}
	if err := s.store.RemovePushSubscription(ctx, userID, body.Endpoint); err != nil {
		middleware.WriteError(w, http.StatusInternalServerError, "Failed to unsubscribe.")
		return
	}
	middleware.WriteJSON(w, http.StatusOK, map[string]any{"message": "Unsubscribed successfully."})
}
