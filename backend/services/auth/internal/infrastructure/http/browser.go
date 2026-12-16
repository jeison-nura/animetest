package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mnglib/auth/internal/domain"
)

type BrowserSessions interface {
	Login(ctx context.Context, email, password string) (domain.TokenPair, error)
	Refresh(ctx context.Context, refreshToken string) (domain.TokenPair, error)
	Logout(ctx context.Context, refreshToken string) error
}

type BrowserConfig struct {
	WebOrigin         string
	RefreshTTL        time.Duration
	InsecureLocalhost bool
}

type BrowserHandler struct {
	sessions BrowserSessions
	cfg      BrowserConfig
}

func NewBrowserHandler(sessions BrowserSessions, cfg BrowserConfig) (*BrowserHandler, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &BrowserHandler{sessions: sessions, cfg: cfg}, nil
}

func (cfg BrowserConfig) Validate() error {
	origin, err := url.Parse(cfg.WebOrigin)
	if err != nil || cfg.RefreshTTL <= 0 || origin.Hostname() == "" ||
		origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
		return errors.New("invalid browser session configuration")
	}
	if cfg.InsecureLocalhost {
		if origin.Scheme != "http" || !localHost(origin.Hostname()) {
			return errors.New("insecure browser cookies require a localhost HTTP origin")
		}
	} else if origin.Scheme != "https" {
		return errors.New("browser session origin must use HTTPS")
	}
	return nil
}

func localHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func (h *BrowserHandler) allowed(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Origin") != h.cfg.WebOrigin {
		http.Error(w, "origin not allowed", http.StatusForbidden)
		return false
	}
	if h.cfg.InsecureLocalhost {
		host := r.Host
		if strings.Contains(host, ":") {
			parsed, err := url.Parse("http://" + host)
			if err != nil || !localHost(parsed.Hostname()) {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return false
			}
		} else if !localHost(host) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return false
		}
	}
	return true
}

func (h *BrowserHandler) cookieName() string {
	if h.cfg.InsecureLocalhost {
		return "mnglib_refresh_dev"
	}
	return "__Host-mnglib_refresh"
}

func (h *BrowserHandler) setCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     h.cookieName(),
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   !h.cfg.InsecureLocalhost,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *BrowserHandler) writePair(w http.ResponseWriter, pair domain.TokenPair) {
	h.setCookie(w, pair.RefreshToken, int(h.cfg.RefreshTTL.Seconds()))
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		AccessToken string            `json:"accessToken"`
		TokenType   string            `json:"tokenType"`
		ExpiresAt   time.Time         `json:"expiresAt"`
		User        domain.PublicUser `json:"user"`
	}{pair.AccessToken, pair.TokenType, pair.ExpiresAt, pair.User})
}

func (h *BrowserHandler) Login(w http.ResponseWriter, r *http.Request) {
	if !h.allowed(w, r) {
		return
	}
	var request struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil || decoder.Decode(new(any)) != io.EOF ||
		request.Email == "" || request.Password == "" {
		http.Error(w, "invalid login", http.StatusBadRequest)
		return
	}
	pair, err := h.sessions.Login(r.Context(), request.Email, request.Password)
	if errors.Is(err, domain.ErrTooManyAttempts) {
		http.Error(w, "too many attempts, try again later", http.StatusTooManyRequests)
		return
	}
	if errors.Is(err, domain.ErrInvalidCredentials) {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}
	if err != nil {
		unavailable(w, err)
		return
	}
	h.writePair(w, pair)
}

func (h *BrowserHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	if !h.allowed(w, r) {
		return
	}
	cookie, err := r.Cookie(h.cookieName())
	if err != nil || cookie.Value == "" {
		http.Error(w, "missing session", http.StatusUnauthorized)
		return
	}
	pair, err := h.sessions.Refresh(r.Context(), cookie.Value)
	if errors.Is(err, domain.ErrInvalidRefresh) || errors.Is(err, domain.ErrRefreshReuse) {
		h.setCookie(w, "", -1)
		http.Error(w, "invalid session", http.StatusUnauthorized)
		return
	}
	if err != nil {
		unavailable(w, err) // keep the cookie: the session may still be good
		return
	}
	h.writePair(w, pair)
}

func (h *BrowserHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if !h.allowed(w, r) {
		return
	}
	cookie, err := r.Cookie(h.cookieName())
	if err == nil && cookie.Value != "" {
		if err := h.sessions.Logout(r.Context(), cookie.Value); err != nil {
			unavailable(w, err)
			return
		}
	}
	h.setCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func unavailable(w http.ResponseWriter, err error) {
	slog.Error("browser session request failed", "error", err)
	http.Error(w, "temporarily unavailable, try again", http.StatusServiceUnavailable)
}
