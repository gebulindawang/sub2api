package repository

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func buildExactSizePromptJSON(size int) []byte {
	prefix := []byte(`{"model":"deepseek-chat","messages":[{"role":"user","content":"`)
	suffix := []byte(`" }]}`)
	if size < len(prefix)+len(suffix) {
		panic("requested JSON body size is too small")
	}
	body := make([]byte, 0, size)
	body = append(body, prefix...)
	body = append(body, bytes.Repeat([]byte("x"), size-len(prefix)-len(suffix))...)
	body = append(body, suffix...)
	return body
}

type gzipTestRoundTripper func(*http.Request) (*http.Response, error)

func (roundTrip gzipTestRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	return roundTrip(req)
}

func newLocalGzipTestClient(server *httptest.Server) *http.Client {
	destination, err := url.Parse(server.URL)
	if err != nil {
		panic(err)
	}
	transport := server.Client().Transport
	return &http.Client{Transport: gzipTestRoundTripper(func(req *http.Request) (*http.Response, error) {
		rewritten := req.Clone(req.Context())
		urlCopy := *req.URL
		urlCopy.Scheme = destination.Scheme
		urlCopy.Host = destination.Host
		rewritten.URL = &urlCopy
		return transport.RoundTrip(rewritten)
	})}
}

func doLocalGzipRequest(t *testing.T, svc *httpUpstreamService, client *http.Client, target string, body []byte) (int, string, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	finalReq, resp, release, err := svc.executeRequestWithOptionalGzip(client, req)
	require.NoError(t, err)
	require.NotNil(t, resp)
	responseBody, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	if release != nil {
		release()
	}
	return resp.StatusCode, string(responseBody), finalReq.Header.Get("Content-Encoding")
}

func newAutoGzipTestService() *httpUpstreamService {
	return &httpUpstreamService{cfg: &config.Config{
		Gateway: config.GatewayConfig{
			UpstreamRequestGzipAuto:     true,
			UpstreamRequestGzipMinBytes: 4096,
		},
	}}
}

func TestHTTPUpstreamRequestGzipAuto_KnownUnsupportedOriginsStayPlaintext(t *testing.T) {
	rawPayload := buildLargePromptJSON(300)
	for _, targetHost := range defaultUpstreamRequestGzipExcludedHosts {
		t.Run(targetHost, func(t *testing.T) {
			var gzipHits, plainHits atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Content-Encoding") == "gzip" {
					gzipHits.Add(1)
					w.WriteHeader(http.StatusBadRequest)
					if targetHost == "apis.opengateway.ai" {
						_, _ = w.Write([]byte("The request was malformed or contained invalid parameters."))
					} else {
						_, _ = w.Write([]byte("Bad request (invalid_request)"))
					}
					return
				}
				plainHits.Add(1)
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"ok":true}`))
			}))
			defer server.Close()

			svc := newAutoGzipTestService()
			svc.cfg.Gateway.UpstreamRequestGzipHosts = []string{targetHost}
			client := newLocalGzipTestClient(server)
			target := "https://" + targetHost + "/v1/chat/completions"
			for _, requestIndex := range []int{1, 2} {
				status, body, encoding := doLocalGzipRequest(t, svc, client, target, rawPayload)
				require.Equal(t, http.StatusOK, status)
				require.Equal(t, `{"ok":true}`, body)
				require.Empty(t, encoding, "request %d must be plaintext", requestIndex)
			}
			require.Equal(t, int32(0), gzipHits.Load())
			require.Equal(t, int32(2), plainHits.Load())

			state := svc.getRequestGzipState()
			parsedTarget, err := url.Parse(target)
			require.NoError(t, err)
			origin, _, ok := normalizeUpstreamGzipOrigin(parsedTarget)
			require.True(t, ok)
			now := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
			state.nowFn = func() time.Time { return now }
			state.markSupported(origin)
			status, _, encoding := doLocalGzipRequest(t, svc, client, target, rawPayload)
			require.Equal(t, http.StatusOK, status)
			require.Empty(t, encoding, "a stale positive cache must not override the host exclusion")
			now = now.Add(25 * time.Hour)
			status, _, encoding = doLocalGzipRequest(t, svc, client, target, rawPayload)
			require.Equal(t, http.StatusOK, status)
			require.Empty(t, encoding, "expiry must not trigger a gzip re-probe")
			require.Equal(t, int32(0), gzipHits.Load())
			require.Equal(t, int32(4), plainHits.Load())

			restartedSvc := newAutoGzipTestService()
			status, _, encoding = doLocalGzipRequest(t, restartedSvc, client, target, rawPayload)
			require.Equal(t, http.StatusOK, status)
			require.Empty(t, encoding, "a fresh process state must retain the default exclusion")
			require.Equal(t, int32(0), gzipHits.Load())
			require.Equal(t, int32(5), plainHits.Load())
		})
	}
}

func TestHTTPUpstreamRequestGzipAuto_4096ByteThreshold(t *testing.T) {
	var gzipHits, plainHits atomic.Int32
	var gzipContentLength, gzipBodyLength atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedBody, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		if r.Header.Get("Content-Encoding") == "gzip" {
			gzipHits.Add(1)
			gzipContentLength.Store(r.ContentLength)
			gzipBodyLength.Store(int64(len(receivedBody)))
		} else {
			plainHits.Add(1)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	svc := newAutoGzipTestService()
	client := newLocalGzipTestClient(server)

	status, _, encoding := doLocalGzipRequest(t, svc, client, server.URL+"/v1/chat/completions", buildExactSizePromptJSON(4095))
	require.Equal(t, http.StatusOK, status)
	require.Empty(t, encoding)
	status, _, encoding = doLocalGzipRequest(t, svc, client, server.URL+"/v1/chat/completions", buildExactSizePromptJSON(4096))
	require.Equal(t, http.StatusOK, status)
	require.Equal(t, "gzip", encoding)
	require.Equal(t, int32(1), gzipHits.Load())
	require.Equal(t, int32(1), plainHits.Load())
	require.Greater(t, gzipContentLength.Load(), int64(0))
	require.Equal(t, gzipContentLength.Load(), gzipBodyLength.Load(), "Content-Length must match the compressed payload")
}

func TestUpstreamRequestGzipState_ConfiguredExclusionIsExactAndOverridesAllowlist(t *testing.T) {
	svc := newAutoGzipTestService()
	svc.cfg.Gateway.UpstreamRequestGzipHosts = []string{"blocked.example.com"}
	svc.cfg.Gateway.UpstreamRequestGzipExcludedHosts = []string{"BLOCKED.EXAMPLE.COM"}
	state := svc.getRequestGzipState()
	require.NotNil(t, state)

	blockedURL, err := url.Parse("https://blocked.example.com/v1/chat/completions")
	require.NoError(t, err)
	_, _, mode, _ := state.acquireAttempt(blockedURL)
	require.Equal(t, upstreamGzipAttemptSkip, mode, "configured exclusions override the static allowlist")

	otherHostURL, err := url.Parse("https://normal.example.com/v1/chat/completions")
	require.NoError(t, err)
	_, _, mode, probeID := state.acquireAttempt(otherHostURL)
	require.Equal(t, upstreamGzipAttemptProbe, mode, "exclusions match only the configured hostname")
	state.releaseProbe("https://normal.example.com:443", probeID)
}

func TestHTTPUpstreamRequestGzipAuto_ReplayDoesNotDuplicateSuccessfulRequests(test *testing.T) {
	var requests, settlements atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requests.Add(1)
		if request.Header.Get("Content-Encoding") == "gzip" {
			response.WriteHeader(http.StatusUnsupportedMediaType)
			return
		}
		settlements.Add(1)
		response.WriteHeader(http.StatusOK)
		_, _ = response.Write([]byte("one success"))
	}))
	defer server.Close()
	upstream := newAutoGzipTestService()
	for requestIndex := 1; requestIndex <= 2; requestIndex++ {
		status, body, _ := doLocalGzipRequest(test, upstream, server.Client(), server.URL+"/v1/chat/completions", buildLargePromptJSON(300))
		require.Equal(test, http.StatusOK, status)
		require.Equal(test, "one success", body)
		require.Equal(test, int32(requestIndex), settlements.Load())
	}
	require.Equal(test, int32(3), requests.Load())
}
