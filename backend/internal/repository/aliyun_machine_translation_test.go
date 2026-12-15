package repository

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service/announcement"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	openapiutil "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	"github.com/alibabacloud-go/tea/dara"
	"github.com/stretchr/testify/require"
)

func TestAliyunTranslateGeneralSDKResponse(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  int
		body    string
		want    string
		wantErr error
	}{
		{"success", http.StatusOK, `{"Code":200,"Data":{"Translated":"Hello"}}`, "Hello", nil},
		{"service inactive", http.StatusOK, `{"Code":10010}`, "", announcement.ErrAnnouncementTranslationUnavailable},
		{"access denied", http.StatusForbidden, `{"Code":"Forbidden","Message":"Access denied"}`, "", announcement.ErrAnnouncementTranslationAccessDenied},
		{"empty result", http.StatusOK, `{"Code":200,"Data":{}}`, "", announcement.ErrAnnouncementTranslationFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.Header.Get("x-acs-action") != "TranslateGeneral" || r.PostFormValue("SourceText") != "你好" {
					t.Error("unexpected translation request")
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = fmt.Fprint(w, tc.body)
			}))
			t.Cleanup(server.Close)

			client := &openapi.Client{DisableSDKError: dara.Bool(true)}
			require.NoError(t, client.Init(&openapiutil.Config{
				AccessKeyId: dara.String("test-id"), AccessKeySecret: dara.String("test-secret"),
				Endpoint: dara.String(strings.TrimPrefix(server.URL, "http://")), Protocol: dara.String("HTTP"),
			}))
			translated, err := callAliyunTranslateGeneral(t.Context(), client, "你好")
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tc.want, translated)
		})
	}
}
