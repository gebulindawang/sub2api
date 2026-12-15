package acquisition

import (
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"
)

func testManager(enabled bool, windowDays int, secret string, now *time.Time) *Manager {
	clock := func() time.Time {
		if now == nil {
			return time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
		}
		return *now
	}
	return NewManager(Options{
		Enabled:      enabled,
		WindowDays:   windowDays,
		AllowedHosts: []string{"menghuan.si"},
		Secret:       secret,
		Now:          clock,
	})
}

func TestManagerFirstTouchStaysStableAndExpires(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	manager := testManager(true, 30, "test-secret", &now)

	token, expiresAt, ok := manager.Mint(Input{
		Source:   " X ",
		Medium:   "social",
		Campaign: "menghuan_202612",
		Content:  "profile",
	})
	if !ok {
		t.Fatal("Mint() returned false for a valid touch")
	}
	if len(token) > MaxTokenLength {
		t.Fatalf("token length = %d, want <= %d", len(token), MaxTokenLength)
	}
	if !expiresAt.Equal(now.Add(30 * 24 * time.Hour)) {
		t.Fatalf("expiresAt = %v, want %v", expiresAt, now.Add(30*24*time.Hour))
	}

	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		t.Fatalf("token fields = %d, want 2", len(parts))
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatalf("decode token payload: %v", err)
	}
	if got, want := string(payload), "p1|x|social|menghuan_202612|profile|"+strconv.FormatInt(now.Unix(), 10); got != want {
		t.Fatalf("payload = %q, want %q", got, want)
	}

	now = now.Add(10 * 24 * time.Hour)
	reused, reusedExpiry, ok := manager.ReuseOrMint(token, Input{
		Source:   SourceX,
		Medium:   MediumSocial,
		Campaign: Campaign,
		Content:  ContentPinned,
	})
	if !ok || reused != token || !reusedExpiry.Equal(expiresAt) {
		t.Fatalf("ReuseOrMint() = (%q, %v, %v), want original token and expiry", reused, reusedExpiry, ok)
	}
	touch, ok := manager.DecodePending(reused)
	if !ok || touch.Content != ContentProfile || !touch.FirstSeenAt.Equal(time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)) {
		t.Fatalf("Decode(reused) = (%+v, %v), want original profile touch", touch, ok)
	}

	now = now.Add(20 * 24 * time.Hour)
	if _, ok := manager.DecodePending(token); ok {
		t.Fatal("Decode() accepted a token at its exclusive expiry")
	}
	fresh, freshExpiry, ok := manager.ReuseOrMint(token, Input{
		Source:   SourceX,
		Medium:   MediumSocial,
		Campaign: Campaign,
		Content:  ContentPinned,
	})
	if !ok || fresh == token {
		t.Fatalf("ReuseOrMint(expired) = (%q, %v), want a new satisfying touch", fresh, ok)
	}
	freshTouch, ok := manager.DecodePending(fresh)
	if !ok || freshTouch.Content != ContentPinned || !freshTouch.FirstSeenAt.Equal(now) {
		t.Fatalf("Decode(fresh) = (%+v, %v), want new pinned touch", freshTouch, ok)
	}
	if !freshExpiry.Equal(now.Add(30 * 24 * time.Hour)) {
		t.Fatalf("fresh expiry = %v", freshExpiry)
	}
}

func TestManagerWhitelistLengthAndContent(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	manager := testManager(true, 30, "test-secret", &now)

	token, _, ok := manager.Mint(Input{
		Source:   SourceX,
		Medium:   MediumSocial,
		Campaign: Campaign,
	})
	if !ok {
		t.Fatal("Mint() rejected missing content")
	}
	touch, ok := manager.DecodePending(token)
	if !ok || touch.Content != ContentUnmarked {
		t.Fatalf("Decode() content = %q, %v; want unmarked", touch.Content, ok)
	}

	invalid := []Input{
		{Source: "x.com", Medium: MediumSocial, Campaign: Campaign, Content: ContentProfile},
		{Source: SourceX, Medium: "paid", Campaign: Campaign, Content: ContentProfile},
		{Source: SourceX, Medium: MediumSocial, Campaign: "menghuan_202601", Content: ContentProfile},
		{Source: SourceX, Medium: MediumSocial, Campaign: Campaign, Content: "reply"},
		{Source: strings.Repeat("x", 17), Medium: MediumSocial, Campaign: Campaign, Content: ContentProfile},
	}
	for _, input := range invalid {
		if token, _, ok := manager.Mint(input); ok || token != "" {
			t.Fatalf("Mint(%+v) = (%q, %v), want rejection", input, token, ok)
		}
	}
}

func TestManagerRejectsTamperingDisabledAndWeakConfiguration(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	manager := testManager(true, 30, "test-secret", &now)
	token, _, ok := manager.Mint(Input{
		Source:   SourceX,
		Medium:   MediumSocial,
		Campaign: Campaign,
		Content:  ContentProfile,
	})
	if !ok {
		t.Fatal("Mint() rejected valid input")
	}
	parts := strings.Split(token, ".")
	tampered := []string{
		"x" + token[1:],
		parts[0] + "." + strings.Repeat("A", len(parts[1])),
		token + ".extra",
		strings.Repeat("a", MaxTokenLength+1),
	}
	for _, candidate := range tampered {
		if _, ok := manager.DecodePending(candidate); ok {
			t.Fatalf("Decode(%q) accepted tampered token", candidate)
		}
	}

	if testManager(false, 30, "test-secret", &now).Enabled() {
		t.Fatal("disabled manager reports Enabled")
	}
	if testManager(true, 30, "", &now).Enabled() {
		t.Fatal("manager without signing secret reports Enabled")
	}
}

func TestManagerWindowAndHostNormalization(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	manager := testManager(true, 7, "test-secret", &now)
	token, expiresAt, ok := manager.Mint(Input{
		Source:   SourceX,
		Medium:   MediumSocial,
		Campaign: Campaign,
		Content:  ContentProfile,
	})
	if !ok || !expiresAt.Equal(now.Add(7*24*time.Hour)) {
		t.Fatalf("7-day mint = %v, %v", expiresAt, ok)
	}
	now = now.Add(7*24*time.Hour - time.Second)
	if _, ok := manager.DecodePending(token); !ok {
		t.Fatal("token expired before the configured 7-day window")
	}
	now = now.Add(time.Second)
	if _, ok := manager.DecodePending(token); ok {
		t.Fatal("token remained valid at the configured 7-day boundary")
	}

	for _, host := range []string{"menghuan.si", "MENGHUAN.SI", "menghuan.si:443", "menghuan.si."} {
		if !manager.AllowsHost(host) {
			t.Fatalf("AllowsHost(%q) = false", host)
		}
	}
	for _, host := range []string{"", "www.menghuan.si", "menghuan.si.evil.example", "evil.example"} {
		if manager.AllowsHost(host) {
			t.Fatalf("AllowsHost(%q) = true", host)
		}
	}
}

func TestTouchContextOnlyAcceptsCompleteValidatedValues(t *testing.T) {
	seenAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	ctx := WithTouch(t.Context(), Touch{
		Source:      SourceX,
		Medium:      MediumSocial,
		Campaign:    Campaign,
		Content:     ContentPinned,
		FirstSeenAt: seenAt,
	})
	got, ok := TouchFromContext(ctx)
	if !ok || got.Content != ContentPinned || !got.FirstSeenAt.Equal(seenAt) {
		t.Fatalf("TouchFromContext() = (%+v, %v)", got, ok)
	}

	for _, invalid := range []Touch{
		{Source: SourceX, Medium: MediumSocial, Campaign: Campaign, Content: "unknown", FirstSeenAt: seenAt},
		{Source: "other", Medium: MediumSocial, Campaign: Campaign, Content: ContentPinned, FirstSeenAt: seenAt},
		{Source: SourceX, Medium: MediumSocial, Campaign: Campaign, Content: ContentPinned},
	} {
		if _, ok := TouchFromContext(WithTouch(t.Context(), invalid)); ok {
			t.Fatalf("TouchFromContext(%+v) accepted invalid touch", invalid)
		}
	}
}

func TestPendingTouchRequiresExplicitApprovalBeforeItBecomesAttributionEvidence(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	manager := testManager(true, 30, "test-secret", &now)
	pending, _, ok := manager.Mint(Input{
		Source: SourceX, Medium: MediumSocial, Campaign: Campaign, Content: ContentProfile,
	})
	if !ok {
		t.Fatal("Mint() rejected valid input")
	}
	if _, ok := manager.DecodeConsent(pending); ok {
		t.Fatal("DecodeConsent accepted an unapproved pending token")
	}
	consent, _, ok := manager.Approve(pending)
	if !ok || consent == pending {
		t.Fatalf("Approve() = %q, %v", consent, ok)
	}
	if _, ok := manager.DecodePending(consent); ok {
		t.Fatal("DecodePending accepted a consent token")
	}
	touch, ok := manager.DecodeConsent(consent)
	if !ok || touch.Content != ContentProfile || !touch.FirstSeenAt.Equal(now) {
		t.Fatalf("DecodeConsent() = (%+v, %v)", touch, ok)
	}
}

func TestOptOutIsBoundedSignedAndExpires(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	manager := testManager(true, 30, "test-secret", &now)
	token, expiresAt, ok := manager.MintOptOut()
	if !ok || len(token) > MaxTokenLength || !manager.ValidOptOut(token) {
		t.Fatalf("MintOptOut() = (%q, %v, %v)", token, expiresAt, ok)
	}
	if testManager(false, 30, "test-secret", &now).ValidOptOut(token) {
		t.Fatal("disabled manager accepted an opt-out cookie")
	}
	if manager.ValidOptOut(token + "x") {
		t.Fatal("tampered opt-out cookie was accepted")
	}
	now = expiresAt
	if manager.ValidOptOut(token) {
		t.Fatal("opt-out cookie remained valid at its exclusive expiry")
	}
}
