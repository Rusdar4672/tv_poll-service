package http

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"tv-poll-service/internal/domain"
	"tv-poll-service/internal/service"
	"tv-poll-service/web"
)

const voterCookie = "tv_voter"

type Handler struct {
	svc        *service.PollService
	adminToken string
	publicBase string
	log        *slog.Logger
}

func NewHandler(svc *service.PollService, adminToken, publicBase string, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	h := &Handler{
		svc:        svc,
		adminToken: adminToken,
		publicBase: strings.TrimRight(publicBase, "/"),
		log:        log,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /api/polls/{id}", h.getPoll)
	mux.HandleFunc("GET /api/polls/{id}/qr", h.qr)
	mux.HandleFunc("GET /api/polls/{id}/results", h.getResults)
	mux.HandleFunc("GET /api/polls/{id}/stream", h.streamResults)
	mux.HandleFunc("POST /api/polls/{id}/vote", h.vote)

	admin := http.NewServeMux()
	admin.HandleFunc("GET /api/admin/polls", h.listPolls)
	admin.HandleFunc("POST /api/admin/polls", h.createPoll)
	admin.HandleFunc("PATCH /api/admin/polls/{id}", h.patchPoll)
	mux.Handle("/api/admin/", adminAuth(adminToken, admin))

	static, err := fs.Sub(web.Static, "static")
	if err != nil {
		panic(err)
	}
	fileServer := http.FileServer(http.FS(static))
	mux.Handle("GET /static/", http.StripPrefix("/static/", fileServer))
	mux.HandleFunc("GET /{$}", h.pages)
	mux.HandleFunc("GET /admin", h.pages)
	mux.HandleFunc("GET /p/{id}", h.pages)

	return recoverer(log, requestLogger(log, mux))
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) pages(w http.ResponseWriter, r *http.Request) {
	name := "index.html"
	if r.URL.Path == "/admin" {
		name = "admin.html"
	}
	data, err := web.Static.ReadFile("static/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

func (h *Handler) getPoll(w http.ResponseWriter, r *http.Request) {
	poll, err := h.svc.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	voterID := voterFingerprint(w, r)
	voted, _ := h.svc.HasVoted(r.Context(), poll.ID, voterID)
	writeJSON(w, http.StatusOK, map[string]any{
		"poll":  h.publicPoll(poll),
		"voted": voted,
	})
}

func (h *Handler) qr(w http.ResponseWriter, r *http.Request) {
	poll, err := h.svc.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	png, err := qrcode.Encode(h.voteURL(poll), qrcode.Medium, 320)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "qr generate failed")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=60")
	_, _ = w.Write(png)
}

func (h *Handler) getResults(w http.ResponseWriter, r *http.Request) {
	results, err := h.svc.ResultsByID(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, results)
}

func (h *Handler) streamResults(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	poll, err := h.svc.Get(r.Context(), id)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	tick := time.NewTicker(1500 * time.Millisecond)
	defer tick.Stop()

	send := func() bool {
		results, err := h.svc.Results(r.Context(), poll)
		if err != nil {
			return false
		}
		payload, _ := json.Marshal(results)
		_, _ = w.Write([]byte("data: "))
		_, _ = w.Write(payload)
		_, _ = w.Write([]byte("\n\n"))
		flusher.Flush()
		return true
	}

	if !send() {
		return
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
			if !send() {
				return
			}
		}
	}
}

func (h *Handler) vote(w http.ResponseWriter, r *http.Request) {
	var body struct {
		OptionID string `json:"option_id"`
	}
	if err := decodeJSON(r, &body); err != nil || strings.TrimSpace(body.OptionID) == "" {
		writeError(w, http.StatusBadRequest, "option_id is required")
		return
	}

	fingerprint := voterFingerprint(w, r)
	results, err := h.svc.Vote(r.Context(), r.PathValue("id"), body.OptionID, fingerprint)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, results)
}

func (h *Handler) listPolls(w http.ResponseWriter, r *http.Request) {
	polls, err := h.svc.List(r.Context())
	if err != nil {
		writeDomainError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(polls))
	for _, p := range polls {
		out = append(out, h.publicPoll(p))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) createPoll(w http.ResponseWriter, r *http.Request) {
	var in domain.CreatePollInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	poll, err := h.svc.Create(r.Context(), in)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, h.publicPoll(poll))
}

func (h *Handler) patchPoll(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Status domain.Status `json:"status"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	poll, err := h.svc.SetStatus(r.Context(), r.PathValue("id"), body.Status)
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.publicPoll(poll))
}

func (h *Handler) publicPoll(p domain.Poll) map[string]any {
	return map[string]any{
		"id":         p.ID,
		"code":       p.Code,
		"kind":       p.Kind,
		"title":      p.Title,
		"question":   p.Question,
		"options":    p.Options,
		"status":     p.Status,
		"created_at": p.CreatedAt,
		"updated_at": p.UpdatedAt,
		"vote_url":   h.voteURL(p),
		"qr_url":     "/api/polls/" + p.Code + "/qr",
	}
}

func (h *Handler) voteURL(p domain.Poll) string {
	return h.publicBase + "/p/" + p.Code
}

func voterFingerprint(w http.ResponseWriter, r *http.Request) string {
	cookieVal := ""
	if c, err := r.Cookie(voterCookie); err == nil && c.Value != "" {
		cookieVal = c.Value
	} else {
		cookieVal = newID()
		http.SetCookie(w, &http.Cookie{
			Name:     voterCookie,
			Value:    cookieVal,
			Path:     "/",
			MaxAge:   86400 * 30,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})
	}

	ip := r.Header.Get("CF-Connecting-IP")
	if ip == "" {
		ip = r.Header.Get("X-Forwarded-For")
	}
	if ip == "" {
		ip = r.Header.Get("X-Real-IP")
	}
	if ip == "" {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err == nil {
			ip = host
		} else {
			ip = r.RemoteAddr
		}
	}
	if parts := strings.Split(ip, ","); len(parts) > 0 {
		ip = strings.TrimSpace(parts[0])
	}

	sum := sha256.Sum256([]byte(ip + "|" + r.UserAgent() + "|" + cookieVal))
	return hex.EncodeToString(sum[:])
}

func newID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().UTC().String()))
	}
	return hex.EncodeToString(b[:])
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeDomainError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, "poll not found")
	case errors.Is(err, domain.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid input")
	case errors.Is(err, domain.ErrPollNotActive):
		writeError(w, http.StatusConflict, "poll is not active")
	case errors.Is(err, domain.ErrAlreadyVoted):
		writeError(w, http.StatusConflict, "already voted")
	case errors.Is(err, domain.ErrUnknownOption):
		writeError(w, http.StatusBadRequest, "unknown option")
	case errors.Is(err, context.Canceled):
		return
	default:
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}