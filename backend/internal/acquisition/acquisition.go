package acquisition

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	CookieName       = "mh_acquisition"
	OptOutCookieName = "mh_acquisition_optout"

	SourceX      = "x"
	MediumSocial = "social"
	Campaign     = "menghuan_202612"

	ContentProfile  = "profile"
	ContentPinned   = "pinned"
	ContentUnmarked = "unmarked"

	DefaultWindowDays = 30
	MaxWindowDays     = 90
	MaxTokenLength    = 192
	OptOutDuration    = 365 * 24 * time.Hour

	pendingVersion = "p1"
	consentVersion = "v2"
	optOutVersion  = "o1"
	timeSkew       = time.Minute
)

type Input struct {
	Source   string
	Medium   string
	Campaign string
	Content  string
}

type Touch struct {
	Source      string
	Medium      string
	Campaign    string
	Content     string
	FirstSeenAt time.Time
}

type Options struct {
	Enabled      bool
	WindowDays   int
	AllowedHosts []string
	Secret       string
	Now          func() time.Time
}

type Manager struct {
	enabled bool
	window  time.Duration
	hosts   map[string]struct{}
	key     []byte
	now     func() time.Time
}

func NewManager(opts Options) *Manager {
	windowDays := opts.WindowDays
	if windowDays <= 0 {
		windowDays = DefaultWindowDays
	}
	if windowDays > MaxWindowDays {
		windowDays = MaxWindowDays
	}

	hosts := opts.AllowedHosts
	if len(hosts) == 0 {
		hosts = []string{"menghuan.si"}
	}
	allowedHosts := make(map[string]struct{}, len(hosts))
	for _, host := range hosts {
		if normalized := normalizeHost(host); normalized != "" {
			allowedHosts[normalized] = struct{}{}
		}
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	keyMaterial := sha256.Sum256([]byte("sub2api/acquisition/v2\x00" + opts.Secret))

	return &Manager{
		enabled: opts.Enabled && opts.Secret != "",
		window:  time.Duration(windowDays) * 24 * time.Hour,
		hosts:   allowedHosts,
		key:     keyMaterial[:],
		now:     now,
	}
}

func (m *Manager) Enabled() bool {
	return m != nil && m.enabled
}

func (m *Manager) AllowsHost(rawHost string) bool {
	if !m.Enabled() {
		return false
	}
	_, ok := m.hosts[normalizeHost(rawHost)]
	return ok
}

func (m *Manager) ReuseOrMint(previous string, input Input) (string, time.Time, bool) {
	if !m.Enabled() {
		return "", time.Time{}, false
	}
	if previous != "" {
		if touch, ok := m.DecodePending(previous); ok {
			return previous, m.ExpiresAt(touch), true
		}
	}
	return m.Mint(input)
}

// Mint issues a pending token. It is retained only in page memory until the
// visitor explicitly allows source statistics; middleware never accepts it as
// attribution evidence.
func (m *Manager) Mint(input Input) (string, time.Time, bool) {
	if !m.Enabled() {
		return "", time.Time{}, false
	}
	content, ok := normalizeInput(input)
	if !ok {
		return "", time.Time{}, false
	}
	touch := Touch{
		Source:      SourceX,
		Medium:      MediumSocial,
		Campaign:    Campaign,
		Content:     content,
		FirstSeenAt: m.now().UTC().Truncate(time.Second),
	}
	return m.encode(pendingVersion, touch), m.ExpiresAt(touch), true
}

// Approve turns a pending token into the first-party consent token. The
// approval time is deliberately not part of the touch: eligibility remains
// anchored to the first qualifying visit shown to the visitor.
func (m *Manager) Approve(pending string) (string, time.Time, bool) {
	if !m.Enabled() {
		return "", time.Time{}, false
	}
	touch, ok := m.DecodePending(pending)
	if !ok {
		return "", time.Time{}, false
	}
	return m.encode(consentVersion, touch), m.ExpiresAt(touch), true
}

func (m *Manager) MintOptOut() (string, time.Time, bool) {
	if !m.Enabled() {
		return "", time.Time{}, false
	}
	expiresAt := m.now().UTC().Truncate(time.Second).Add(OptOutDuration)
	payload := optOutVersion + "|" + strconv.FormatInt(expiresAt.Unix(), 10)
	rawPayload := []byte(payload)
	token := base64.RawURLEncoding.EncodeToString(rawPayload) + "." +
		base64.RawURLEncoding.EncodeToString(m.sign(rawPayload))
	return token, expiresAt, true
}

func (m *Manager) ValidOptOut(token string) bool {
	if !m.Enabled() || len(token) == 0 || len(token) > MaxTokenLength {
		return false
	}
	payload, ok := m.verify(token)
	if !ok {
		return false
	}
	fields := strings.Split(string(payload), "|")
	if len(fields) != 2 || fields[0] != optOutVersion {
		return false
	}
	expiresUnix, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil || expiresUnix <= 0 {
		return false
	}
	return m.now().UTC().Before(time.Unix(expiresUnix, 0).UTC())
}

func (m *Manager) ExpiresAt(touch Touch) time.Time {
	if m == nil {
		return time.Time{}
	}
	return touch.FirstSeenAt.Add(m.window)
}

func (m *Manager) Remaining(touch Touch) time.Duration {
	if m == nil {
		return 0
	}
	return m.ExpiresAt(touch).Sub(m.now())
}

func (m *Manager) DecodePending(token string) (Touch, bool) {
	return m.decode(token, pendingVersion)
}

func (m *Manager) DecodeConsent(token string) (Touch, bool) {
	return m.decode(token, consentVersion)
}

func (m *Manager) decode(token, version string) (Touch, bool) {
	if !m.Enabled() || len(token) == 0 || len(token) > MaxTokenLength {
		return Touch{}, false
	}
	payload, ok := m.verify(token)
	if !ok {
		return Touch{}, false
	}

	fields := strings.Split(string(payload), "|")
	if len(fields) != 6 || fields[0] != version {
		return Touch{}, false
	}
	content, ok := normalizeContent(fields[4])
	if !ok || fields[1] != SourceX || fields[2] != MediumSocial || fields[3] != Campaign {
		return Touch{}, false
	}
	seconds, err := strconv.ParseInt(fields[5], 10, 64)
	if err != nil || seconds <= 0 {
		return Touch{}, false
	}
	firstSeenAt := time.Unix(seconds, 0).UTC()
	now := m.now().UTC()
	if firstSeenAt.After(now.Add(timeSkew)) || !now.Before(firstSeenAt.Add(m.window)) {
		return Touch{}, false
	}

	return Touch{
		Source:      SourceX,
		Medium:      MediumSocial,
		Campaign:    Campaign,
		Content:     content,
		FirstSeenAt: firstSeenAt,
	}, true
}

func (m *Manager) verify(token string) ([]byte, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, false
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(signature) != sha256.Size {
		return nil, false
	}
	expected := m.sign(payload)
	return payload, hmac.Equal(signature, expected)
}

func (m *Manager) encode(version string, touch Touch) string {
	payload := strings.Join([]string{
		version,
		touch.Source,
		touch.Medium,
		touch.Campaign,
		touch.Content,
		strconv.FormatInt(touch.FirstSeenAt.Unix(), 10),
	}, "|")
	rawPayload := []byte(payload)
	return base64.RawURLEncoding.EncodeToString(rawPayload) + "." +
		base64.RawURLEncoding.EncodeToString(m.sign(rawPayload))
}

func (m *Manager) sign(payload []byte) []byte {
	mac := hmac.New(sha256.New, m.key)
	_, _ = mac.Write(payload)
	return mac.Sum(nil)
}

func normalizeInput(input Input) (string, bool) {
	if len(input.Source) > 16 || len(input.Medium) > 16 || len(input.Campaign) > 32 || len(input.Content) > 16 {
		return "", false
	}
	content, ok := normalizeContent(input.Content)
	if !ok {
		return "", false
	}
	if strings.ToLower(strings.TrimSpace(input.Source)) != SourceX ||
		strings.ToLower(strings.TrimSpace(input.Medium)) != MediumSocial ||
		strings.ToLower(strings.TrimSpace(input.Campaign)) != Campaign {
		return "", false
	}
	return content, true
}

func normalizeContent(raw string) (string, bool) {
	if len(raw) > 16 {
		return "", false
	}
	content := strings.ToLower(strings.TrimSpace(raw))
	if content == "" {
		return ContentUnmarked, true
	}
	switch content {
	case ContentProfile, ContentPinned, ContentUnmarked:
		return content, true
	default:
		return "", false
	}
}

func normalizeHost(raw string) string {
	host := strings.TrimSpace(strings.ToLower(raw))
	if host == "" {
		return ""
	}
	if parsedHost, _, err := net.SplitHostPort(host); err == nil {
		host = parsedHost
	}
	host = strings.TrimPrefix(host, "[")
	host = strings.TrimSuffix(host, "]")
	return strings.TrimSuffix(host, ".")
}

type touchContextKey struct{}

func WithTouch(ctx context.Context, touch Touch) context.Context {
	return context.WithValue(ctx, touchContextKey{}, touch)
}

func TouchFromContext(ctx context.Context) (Touch, bool) {
	if ctx == nil {
		return Touch{}, false
	}
	touch, ok := ctx.Value(touchContextKey{}).(Touch)
	if !ok || touch.FirstSeenAt.IsZero() ||
		touch.Source != SourceX || touch.Medium != MediumSocial || touch.Campaign != Campaign {
		return Touch{}, false
	}
	content, valid := normalizeContent(touch.Content)
	if !valid || content != touch.Content {
		return Touch{}, false
	}
	return touch, true
}
