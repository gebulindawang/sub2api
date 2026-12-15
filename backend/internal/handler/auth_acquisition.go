package handler

import (
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/acquisition"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"

	"github.com/gin-gonic/gin"
)

const (
	acquisitionTouchBodyLimit = 2048
	acquisitionClaimBodyLimit = 512
	acquisitionCookiePath     = "/api/v1"
)

type acquisitionTouchRequest struct {
	Source        string `json:"source"`
	Medium        string `json:"medium"`
	Campaign      string `json:"campaign"`
	Content       string `json:"content"`
	PreviousToken string `json:"previous_token"`
}

type acquisitionClaimRequest struct {
	Token   string `json:"token"`
	Consent bool   `json:"consent"`
}

type acquisitionTokenResponse struct {
	Enabled    bool   `json:"enabled"`
	WindowDays int    `json:"window_days,omitempty"`
	State      string `json:"state,omitempty"`
	Token      string `json:"token,omitempty"`
}

func (h *AuthHandler) acquisitionManager() *acquisition.Manager {
	if h == nil || h.cfg == nil {
		return acquisition.NewManager(acquisition.Options{})
	}
	return acquisition.NewManager(acquisition.Options{
		Enabled:      h.cfg.Acquisition.Enabled,
		WindowDays:   h.cfg.Acquisition.WindowDays,
		AllowedHosts: h.cfg.Acquisition.AllowedHosts,
		Secret:       h.cfg.JWT.Secret,
	})
}

// AcquisitionContextMiddleware attaches only explicitly approved first-touch
// evidence to auth requests. Pending tokens and legacy unconsented cookies are
// never accepted here. New-user inserts consume it only when a brand-new row
// is created.
func (h *AuthHandler) AcquisitionContextMiddleware() gin.HandlerFunc {
	manager := h.acquisitionManager()
	return func(c *gin.Context) {
		if !acquisitionRequestAllowed(c, manager) {
			c.Next()
			return
		}
		if optOut, err := c.Cookie(acquisition.OptOutCookieName); err == nil && manager.ValidOptOut(optOut) {
			c.Next()
			return
		}
		rawToken, err := c.Cookie(acquisition.CookieName)
		if err == nil {
			if touch, ok := manager.DecodeConsent(rawToken); ok {
				ctx := acquisition.WithTouch(c.Request.Context(), touch)
				c.Request = c.Request.WithContext(ctx)
			}
		}
		c.Next()
	}
}

// AcquisitionTouch validates an allowlisted campaign and returns a pending,
// identifier-free first-touch token to current page memory. No cookie is set
// before an explicit source-statistics choice.
func (h *AuthHandler) AcquisitionTouch(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	manager := h.acquisitionManager()
	if !acquisitionBaseAllowed(c, manager) || !isJSONRequest(c) {
		response.Success(c, acquisitionTokenResponse{})
		return
	}
	result := acquisitionTokenResponse{Enabled: true, WindowDays: acquisitionWindowDays(h)}
	if acquisitionPrivacyBlocked(c) {
		result.State = "blocked"
		response.Success(c, result)
		return
	}
	if optOut, err := c.Cookie(acquisition.OptOutCookieName); err == nil && manager.ValidOptOut(optOut) {
		result.State = "denied"
		response.Success(c, result)
		return
	}
	if existing, err := c.Cookie(acquisition.CookieName); err == nil {
		if _, ok := manager.DecodeConsent(existing); ok {
			result.State = "granted"
			response.Success(c, result)
			return
		}
	}
	var req acquisitionTouchRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, acquisitionTouchBodyLimit)
	if err := c.ShouldBindJSON(&req); err != nil {
		response.Success(c, result)
		return
	}
	token, _, ok := manager.ReuseOrMint(req.PreviousToken, acquisition.Input{
		Source:   req.Source,
		Medium:   req.Medium,
		Campaign: req.Campaign,
		Content:  req.Content,
	})
	if !ok {
		response.Success(c, result)
		return
	}
	result.State = "pending"
	result.Token = token
	response.Success(c, result)
}

// AcquisitionStatus lets the privacy page offer withdrawal without exposing
// the cookie or any personal data.
func (h *AuthHandler) AcquisitionStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	manager := h.acquisitionManager()
	if !acquisitionBaseAllowed(c, manager) {
		response.Success(c, acquisitionTokenResponse{})
		return
	}
	result := acquisitionTokenResponse{
		Enabled:    true,
		WindowDays: acquisitionWindowDays(h),
		State:      "pending",
	}
	if optOut, err := c.Cookie(acquisition.OptOutCookieName); err == nil && manager.ValidOptOut(optOut) {
		result.State = "denied"
	} else if existing, err := c.Cookie(acquisition.CookieName); err == nil {
		if _, ok := manager.DecodeConsent(existing); ok {
			result.State = "granted"
		}
	}
	response.Success(c, result)
}

// AcquisitionClaim exchanges a pending first-touch token for an HttpOnly
// first-party cookie only after explicit source-statistics consent. An existing
// active consent always wins, so later claims can never move first touch forward.
func (h *AuthHandler) AcquisitionClaim(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	manager := h.acquisitionManager()
	if !acquisitionRequestAllowed(c, manager) || !isJSONRequest(c) {
		response.Success(c, acquisitionTokenResponse{})
		return
	}
	var req acquisitionClaimRequest
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, acquisitionClaimBodyLimit)
	if err := c.ShouldBindJSON(&req); err != nil || !req.Consent {
		response.Success(c, acquisitionTokenResponse{})
		return
	}
	if optOut, err := c.Cookie(acquisition.OptOutCookieName); err == nil && manager.ValidOptOut(optOut) {
		response.Success(c, acquisitionTokenResponse{Enabled: true, State: "denied"})
		return
	}
	token, expiresAt, ok := manager.Approve(req.Token)
	if !ok {
		response.Success(c, acquisitionTokenResponse{})
		return
	}
	if existing, err := c.Cookie(acquisition.CookieName); err == nil {
		if _, ok := manager.DecodeConsent(existing); ok {
			response.Success(c, acquisitionTokenResponse{Enabled: true, State: "granted"})
			return
		}
	}

	touch, ok := manager.DecodeConsent(token)
	if !ok {
		response.Success(c, acquisitionTokenResponse{})
		return
	}
	remaining := manager.Remaining(touch)
	if remaining <= 0 {
		response.Success(c, acquisitionTokenResponse{})
		return
	}
	maxAge := int(math.Ceil(remaining.Seconds()))
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     acquisition.CookieName,
		Value:    token,
		Path:     acquisitionCookiePath,
		MaxAge:   maxAge,
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   acquisitionCookieSecure(c, h),
		SameSite: http.SameSiteLaxMode,
	})
	response.Success(c, acquisitionTokenResponse{Enabled: true, State: "granted"})
}

// AcquisitionReject records a first-party refusal and also serves withdrawal.
// It clears any attribution cookie, keeps historical user rows unchanged, and
// suppresses prompts and new attribution for one year.
func (h *AuthHandler) AcquisitionReject(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	manager := h.acquisitionManager()
	if !acquisitionBaseAllowed(c, manager) || !isJSONRequest(c) {
		response.Success(c, acquisitionTokenResponse{})
		return
	}
	token, expiresAt, ok := manager.MintOptOut()
	if !ok {
		response.Success(c, acquisitionTokenResponse{})
		return
	}
	clearAcquisitionCookie(c, h, acquisition.CookieName)
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     acquisition.OptOutCookieName,
		Value:    token,
		Path:     acquisitionCookiePath,
		MaxAge:   int(acquisition.OptOutDuration.Seconds()),
		Expires:  expiresAt,
		HttpOnly: true,
		Secure:   acquisitionCookieSecure(c, h),
		SameSite: http.SameSiteLaxMode,
	})
	response.Success(c, acquisitionTokenResponse{Enabled: true, State: "denied"})
}

func acquisitionRequestAllowed(c *gin.Context, manager *acquisition.Manager) bool {
	return acquisitionBaseAllowed(c, manager) && !acquisitionPrivacyBlocked(c)
}

func acquisitionBaseAllowed(c *gin.Context, manager *acquisition.Manager) bool {
	if c == nil || c.Request == nil || manager == nil || !manager.Enabled() || !manager.AllowsHost(c.Request.Host) {
		return false
	}
	if origin := strings.TrimSpace(c.GetHeader("Origin")); origin != "" {
		parsed, err := url.Parse(origin)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !manager.AllowsHost(parsed.Host) {
			return false
		}
	}
	return true
}

func acquisitionPrivacyBlocked(c *gin.Context) bool {
	return privacyPreferenceSet(c.Request.Header.Values("Sec-GPC")) ||
		privacyPreferenceSet(c.Request.Header.Values("DNT"))
}

func acquisitionWindowDays(h *AuthHandler) int {
	if h == nil || h.cfg == nil || h.cfg.Acquisition.WindowDays <= 0 {
		return acquisition.DefaultWindowDays
	}
	if h.cfg.Acquisition.WindowDays > acquisition.MaxWindowDays {
		return acquisition.MaxWindowDays
	}
	return h.cfg.Acquisition.WindowDays
}

func acquisitionCookieSecure(c *gin.Context, h *AuthHandler) bool {
	if h != nil && h.cfg != nil && strings.EqualFold(h.cfg.Server.Mode, "debug") && c.Request.TLS == nil {
		return false
	}
	return true
}

func clearAcquisitionCookie(c *gin.Context, h *AuthHandler, name string) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     acquisitionCookiePath,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0).UTC(),
		HttpOnly: true,
		Secure:   acquisitionCookieSecure(c, h),
		SameSite: http.SameSiteLaxMode,
	})
}

func privacyPreferenceSet(values []string) bool {
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			if strings.TrimSpace(part) == "1" {
				return true
			}
		}
	}
	return false
}

func isJSONRequest(c *gin.Context) bool {
	contentType := strings.ToLower(strings.TrimSpace(c.GetHeader("Content-Type")))
	return contentType == "application/json" || strings.HasPrefix(contentType, "application/json;")
}
