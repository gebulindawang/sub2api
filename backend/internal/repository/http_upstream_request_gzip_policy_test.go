package repository

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHTTPUpstreamRequestGzipAuto_BusinessErrorsCooldownSixHours(test *testing.T) {
	for _, statusCode := range []int{http.StatusBadRequest, http.StatusUnprocessableEntity} {
		for _, supported := range []bool{false, true} {
			test.Run(fmt.Sprintf("status_%d_supported_%t", statusCode, supported), func(test *testing.T) {
				var requests atomic.Int32
				server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
					requests.Add(1)
					response.WriteHeader(statusCode)
					_, _ = response.Write([]byte("business validation rejected"))
				}))
				defer server.Close()
				upstream := newAutoGzipTestService()
				state := upstream.getRequestGzipState()
				require.Equal(test, 6*time.Hour, state.autoUnsupportedTTL)
				now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
				state.nowFn = func() time.Time { return now }
				if supported {
					state.markSupported(server.URL)
				}
				target := server.URL + "/v1/chat/completions"
				payload := buildLargePromptJSON(300)
				status, body, encoding := doLocalGzipRequest(test, upstream, server.Client(), target, payload)
				require.Equal(test, statusCode, status)
				require.Equal(test, "business validation rejected", body)
				require.Equal(test, "gzip", encoding)
				require.Equal(test, int32(1), requests.Load())
				now = now.Add(6*time.Hour - time.Nanosecond)
				status, body, encoding = doLocalGzipRequest(test, upstream, server.Client(), target, payload)
				require.Equal(test, statusCode, status)
				require.Equal(test, "business validation rejected", body)
				require.Empty(test, encoding)
				require.Equal(test, int32(2), requests.Load())
				now = now.Add(2 * time.Nanosecond)
				_, _, encoding = doLocalGzipRequest(test, upstream, server.Client(), target, payload)
				require.Equal(test, "gzip", encoding)
				require.Equal(test, int32(3), requests.Load())
			})
		}
	}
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
