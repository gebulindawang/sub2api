package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/acquisition"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
)

type acquisitionTestEnvelope struct {
	Data struct {
		Token string `json:"token"`
	} `json:"data"`
}

func newAcquisitionTestHandler(enabled bool) *AuthHandler {
	return &AuthHandler{
		cfg: &config.Config{
			Server: config.ServerConfig{Mode: "release"},
			JWT:    config.JWTConfig{Secret: "acquisition-test-secret"},
			Acquisition: config.AcquisitionConfig{
				Enabled:      enabled,
				WindowDays:   30,
				AllowedHosts: []string{"menghuan.si"},
			},
		},
	}
}

func acquisitionRouter(handler *AuthHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.GET("/api/v1/acquisition/status", handler.AcquisitionStatus)
	router.POST("/api/v1/acquisition/touch", handler.AcquisitionTouch)
	router.POST("/api/v1/acquisition/claim", handler.AcquisitionClaim)
	router.POST("/api/v1/acquisition/reject", handler.AcquisitionReject)
	return router
}

func acquisitionRequest(
	t *testing.T,
	router http.Handler,
	path string,
	body map[string]any,
	headers map[string]string,
) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "https://menghuan.si"+path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status = %d, body = %s", path, rec.Code, rec.Body.String())
	}
	return rec
}

func decodeAcquisitionToken(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var envelope acquisitionTestEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return envelope.Data.Token
}

func TestAcquisitionTouchValidatesCampaignHostOriginAndPrivacy(t *testing.T) {
	handler := newAcquisitionTestHandler(true)
	router := acquisitionRouter(handler)
	validBody := map[string]any{
		"source":   "x",
		"medium":   "social",
		"campaign": "menghuan_202612",
		"content":  "profile",
	}

	allowed := map[string]string{"Origin": "https://menghuan.si"}
	rec := acquisitionRequest(t, router, "/api/v1/acquisition/touch", validBody, allowed)
	token := decodeAcquisitionToken(t, rec)
	if token == "" || len(token) > acquisition.MaxTokenLength {
		t.Fatalf("token = %q, want a bounded signed token", token)
	}
	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("touch set %d cookies, want none before registration consent", len(cookies))
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("touch Cache-Control = %q, want no-store", got)
	}

	unmarkedBody := map[string]any{
		"source":   "x",
		"medium":   "social",
		"campaign": "menghuan_202612",
	}
	rec = acquisitionRequest(t, router, "/api/v1/acquisition/touch", unmarkedBody, allowed)
	touch, ok := handler.acquisitionManager().DecodePending(decodeAcquisitionToken(t, rec))
	if !ok || touch.Content != acquisition.ContentUnmarked {
		t.Fatalf("missing-content touch = (%+v, %v), want unmarked", touch, ok)
	}

	otherSite := map[string]any{
		"source":   "x",
		"medium":   "social",
		"campaign": "other_campaign",
		"content":  "profile",
	}
	rec = acquisitionRequest(t, router, "/api/v1/acquisition/touch", otherSite, allowed)
	if got := decodeAcquisitionToken(t, rec); got != "" {
		t.Fatalf("unlisted campaign returned token %q", got)
	}

	for _, headers := range []map[string]string{
		{"Origin": "https://evil.example"},
		{"DNT": "1", "Origin": "https://menghuan.si"},
		{"Sec-GPC": "1", "Origin": "https://menghuan.si"},
	} {
		rec = acquisitionRequest(t, router, "/api/v1/acquisition/touch", validBody, headers)
		if got := decodeAcquisitionToken(t, rec); got != "" {
			t.Fatalf("headers %v returned token %q", headers, got)
		}
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"https://other.example/api/v1/acquisition/touch",
		strings.NewReader(`{"source":"x","medium":"social","campaign":"menghuan_202612","content":"profile"}`),
	)
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if got := decodeAcquisitionToken(t, rec); got != "" {
		t.Fatalf("other host returned token %q", got)
	}

	disabledRouter := acquisitionRouter(newAcquisitionTestHandler(false))
	rec = acquisitionRequest(t, disabledRouter, "/api/v1/acquisition/touch", validBody, allowed)
	if got := decodeAcquisitionToken(t, rec); got != "" {
		t.Fatalf("disabled handler returned token %q", got)
	}
}

func TestAcquisitionClaimRequiresConsentAndUsesSecureFirstPartyCookie(t *testing.T) {
	handler := newAcquisitionTestHandler(true)
	router := acquisitionRouter(handler)
	token, _, ok := handler.acquisitionManager().Mint(acquisition.Input{
		Source:   acquisition.SourceX,
		Medium:   acquisition.MediumSocial,
		Campaign: acquisition.Campaign,
		Content:  acquisition.ContentPinned,
	})
	if !ok {
		t.Fatal("mint acquisition token")
	}

	rec := acquisitionRequest(t, router, "/api/v1/acquisition/claim", map[string]any{
		"token":   token,
		"consent": false,
	}, nil)
	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("claim without consent set cookies: %+v", cookies)
	}

	rec = acquisitionRequest(t, router, "/api/v1/acquisition/claim", map[string]any{
		"token":   token,
		"consent": true,
	}, map[string]string{"Origin": "https://menghuan.si"})
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("claim cookies = %d, want 1", len(cookies))
	}
	cookie := cookies[0]
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("claim Cache-Control = %q, want no-store", got)
	}
	if cookie.Name != acquisition.CookieName {
		t.Fatalf("cookie = %s, want %s", cookie.Name, acquisition.CookieName)
	}
	if cookie.Value == token {
		t.Fatal("claim stored the pending token without converting it to explicit consent")
	}
	if touch, ok := handler.acquisitionManager().DecodeConsent(cookie.Value); !ok || touch.Content != acquisition.ContentPinned {
		t.Fatalf("consent cookie = (%+v, %v), want approved pinned touch", touch, ok)
	}
	if cookie.Path != "/api/v1" || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie attributes = path:%q httpOnly:%v secure:%v sameSite:%v", cookie.Path, cookie.HttpOnly, cookie.Secure, cookie.SameSite)
	}
	if cookie.MaxAge < int((29*24*time.Hour).Seconds()) || cookie.MaxAge > int((30*24*time.Hour).Seconds()) {
		t.Fatalf("cookie MaxAge = %d, want within the 30-day window", cookie.MaxAge)
	}

	rec = acquisitionRequest(t, router, "/api/v1/acquisition/claim", map[string]any{
		"token":   token,
		"consent": true,
	}, map[string]string{"DNT": "1"})
	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("claim with DNT set cookies: %+v", cookies)
	}
}

func TestAcquisitionClaimDoesNotReplaceFirstTouchOrAcceptExpiredToken(t *testing.T) {
	handler := newAcquisitionTestHandler(true)
	router := acquisitionRouter(handler)
	manager := handler.acquisitionManager()
	first, _, ok := manager.Mint(acquisition.Input{
		Source:   acquisition.SourceX,
		Medium:   acquisition.MediumSocial,
		Campaign: acquisition.Campaign,
		Content:  acquisition.ContentProfile,
	})
	if !ok {
		t.Fatal("mint first token")
	}
	firstConsent, _, ok := manager.Approve(first)
	if !ok {
		t.Fatal("approve first token")
	}
	second, _, ok := manager.Mint(acquisition.Input{
		Source:   acquisition.SourceX,
		Medium:   acquisition.MediumSocial,
		Campaign: acquisition.Campaign,
		Content:  acquisition.ContentPinned,
	})
	if !ok {
		t.Fatal("mint second token")
	}

	raw, _ := json.Marshal(map[string]any{"token": second, "consent": true})
	req := httptest.NewRequest(http.MethodPost, "https://menghuan.si/api/v1/acquisition/claim", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: acquisition.CookieName, Value: firstConsent})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("claim status = %d", rec.Code)
	}
	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("claim replaced an active first-touch cookie: %+v", cookies)
	}

	past := time.Now().Add(-31 * 24 * time.Hour)
	expiredManager := acquisition.NewManager(acquisition.Options{
		Enabled:      true,
		WindowDays:   30,
		AllowedHosts: []string{"menghuan.si"},
		Secret:       "acquisition-test-secret",
		Now:          func() time.Time { return past },
	})
	expired, _, ok := expiredManager.Mint(acquisition.Input{
		Source:   acquisition.SourceX,
		Medium:   acquisition.MediumSocial,
		Campaign: acquisition.Campaign,
		Content:  acquisition.ContentProfile,
	})
	if !ok {
		t.Fatal("mint expired token")
	}
	rec = acquisitionRequest(t, router, "/api/v1/acquisition/claim", map[string]any{
		"token":   expired,
		"consent": true,
	}, nil)
	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("expired token set cookies: %+v", cookies)
	}
}

func TestAcquisitionContextMiddlewareAttachesOnlyValidFirstPartyCookies(t *testing.T) {
	handler := newAcquisitionTestHandler(true)
	manager := handler.acquisitionManager()
	token, _, ok := manager.Mint(acquisition.Input{
		Source:   acquisition.SourceX,
		Medium:   acquisition.MediumSocial,
		Campaign: acquisition.Campaign,
		Content:  acquisition.ContentProfile,
	})
	if !ok {
		t.Fatal("mint token")
	}
	token, _, ok = manager.Approve(token)
	if !ok {
		t.Fatal("approve token")
	}

	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(handler.AcquisitionContextMiddleware())
	router.POST("/api/v1/auth/register", func(c *gin.Context) {
		touch, ok := acquisition.TouchFromContext(c.Request.Context())
		if !ok {
			c.String(http.StatusNoContent, "")
			return
		}
		c.String(http.StatusOK, touch.Content)
	})

	run := func(cookie, dnt string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "https://menghuan.si/api/v1/auth/register", nil)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: acquisition.CookieName, Value: cookie})
		}
		if dnt != "" {
			req.Header.Set("DNT", dnt)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	if rec := run(token, ""); rec.Code != http.StatusOK || rec.Body.String() != acquisition.ContentProfile {
		t.Fatalf("valid cookie result = %d %q", rec.Code, rec.Body.String())
	}
	if rec := run("tampered.token", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("tampered cookie result = %d %q", rec.Code, rec.Body.String())
	}
	if rec := run(token, "1"); rec.Code != http.StatusNoContent {
		t.Fatalf("DNT cookie result = %d %q", rec.Code, rec.Body.String())
	}
	optOut, _, ok := manager.MintOptOut()
	if !ok {
		t.Fatal("mint opt-out")
	}
	req := httptest.NewRequest(http.MethodPost, "https://menghuan.si/api/v1/auth/register", nil)
	req.AddCookie(&http.Cookie{Name: acquisition.CookieName, Value: token})
	req.AddCookie(&http.Cookie{Name: acquisition.OptOutCookieName, Value: optOut})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("opt-out with stale consent cookie result = %d %q", rec.Code, rec.Body.String())
	}
	legacyMint, _, ok := manager.Mint(acquisition.Input{
		Source:   acquisition.SourceX,
		Medium:   acquisition.MediumSocial,
		Campaign: acquisition.Campaign,
		Content:  acquisition.ContentPinned,
	})
	if !ok {
		t.Fatal("mint unapproved token")
	}
	if rec := run(legacyMint, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("pending token cookie result = %d %q", rec.Code, rec.Body.String())
	}
}

func TestAcquisitionRejectClearsConsentAndBlocksNewClaims(t *testing.T) {
	handler := newAcquisitionTestHandler(true)
	router := acquisitionRouter(handler)
	manager := handler.acquisitionManager()
	pending, _, ok := manager.Mint(acquisition.Input{
		Source:   acquisition.SourceX,
		Medium:   acquisition.MediumSocial,
		Campaign: acquisition.Campaign,
		Content:  acquisition.ContentProfile,
	})
	if !ok {
		t.Fatal("mint token")
	}
	consent, _, ok := manager.Approve(pending)
	if !ok {
		t.Fatal("approve token")
	}

	raw, _ := json.Marshal(map[string]any{})
	req := httptest.NewRequest(http.MethodPost, "https://menghuan.si/api/v1/acquisition/reject", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: acquisition.CookieName, Value: consent})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("reject status = %d", rec.Code)
	}
	var cleared, denied bool
	var optOutValue string
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == acquisition.CookieName && cookie.MaxAge < 0 {
			cleared = true
		}
		if cookie.Name == acquisition.OptOutCookieName && cookie.MaxAge > 0 {
			denied = true
			optOutValue = cookie.Value
		}
	}
	if !cleared || !denied {
		t.Fatalf("reject cookies = %+v, want cleared attribution and opt-out cookie", rec.Result().Cookies())
	}

	rec = acquisitionRequest(t, router, "/api/v1/acquisition/claim", map[string]any{
		"token":   pending,
		"consent": true,
	}, map[string]string{"Cookie": acquisition.OptOutCookieName + "=" + optOutValue})
	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Fatalf("claim after rejection set cookies: %+v", cookies)
	}
}
