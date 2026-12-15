package repository

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service/announcement"
	openapi "github.com/alibabacloud-go/darabonba-openapi/v2/client"
	openapiutil "github.com/alibabacloud-go/darabonba-openapi/v2/utils"
	"github.com/alibabacloud-go/tea/dara"
)

const (
	aliyunMachineTranslationEndpoint = "mt.cn-hangzhou.aliyuncs.com"
	aliyunMachineTranslationVersion  = "2018-10-12"
)

type aliyunMachineTranslator struct {
	accessKeyID     string
	accessKeySecret string
}

// NewAliyunMachineTranslator creates the backend translator. Empty credentials
// are allowed so local installations can start before translation is set up.
func NewAliyunMachineTranslator(cfg *config.Config) announcement.AnnouncementTranslator {
	translator := &aliyunMachineTranslator{}
	if cfg != nil {
		translator.accessKeyID = strings.TrimSpace(cfg.AliyunMT.AccessKeyID)
		translator.accessKeySecret = strings.TrimSpace(cfg.AliyunMT.AccessKeySecret)
	}
	if translator.accessKeyID == "" && translator.accessKeySecret == "" {
		return nil
	}
	return translator
}

func (t *aliyunMachineTranslator) TranslateChineseToEnglish(ctx context.Context, text string) (string, error) {
	if t == nil || t.accessKeyID == "" || t.accessKeySecret == "" {
		return "", announcement.ErrAnnouncementTranslationNotConfigured
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}

	client := &openapi.Client{DisableSDKError: dara.Bool(true)}
	if err := client.Init(&openapiutil.Config{
		AccessKeyId:     dara.String(t.accessKeyID),
		AccessKeySecret: dara.String(t.accessKeySecret),
		RegionId:        dara.String("cn-hangzhou"),
		Endpoint:        dara.String(aliyunMachineTranslationEndpoint),
		Protocol:        dara.String("HTTPS"),
		ConnectTimeout:  dara.Int(10_000),
		ReadTimeout:     dara.Int(20_000),
	}); err != nil {
		return "", announcement.ErrAnnouncementTranslationNotConfigured
	}

	return callAliyunTranslateGeneral(ctx, client, text)
}

func callAliyunTranslateGeneral(ctx context.Context, client *openapi.Client, text string) (string, error) {
	response, err := client.CallApiWithCtx(ctx, &openapiutil.Params{
		Action:      dara.String("TranslateGeneral"),
		Version:     dara.String(aliyunMachineTranslationVersion),
		Protocol:    dara.String("HTTPS"),
		Pathname:    dara.String("/"),
		Method:      dara.String("POST"),
		AuthType:    dara.String("AK"),
		Style:       dara.String("RPC"),
		ReqBodyType: dara.String("formData"),
		BodyType:    dara.String("json"),
	}, &openapiutil.OpenApiRequest{
		Body: map[string]any{
			"FormatType":     "text",
			"SourceLanguage": "zh",
			"TargetLanguage": "en",
			"SourceText":     text,
			"Scene":          "general",
		},
	}, &dara.RuntimeOptions{})
	if err != nil {
		var upstream dara.ResponseError
		if errors.As(err, &upstream) {
			return "", aliyunTranslationError(dara.StringValue(upstream.GetCode()), dara.IntValue(upstream.GetStatusCode()))
		}
		var networkErr net.Error
		if errors.Is(ctx.Err(), context.DeadlineExceeded) || (errors.As(err, &networkErr) && networkErr.Timeout()) {
			return "", announcement.ErrAnnouncementTranslationTimeout
		}
		return "", announcement.ErrAnnouncementTranslationFailed
	}

	// CallApiWithCtx wraps the parsed JSON alongside HTTP status and headers.
	body, ok := response["body"].(map[string]any)
	if !ok {
		return "", announcement.ErrAnnouncementTranslationFailed
	}
	if code := fmt.Sprint(body["Code"]); code != "200" {
		return "", aliyunTranslationError(code, http.StatusOK)
	}
	data, _ := body["Data"].(map[string]any)
	translated, ok := data["Translated"].(string)
	if !ok || strings.TrimSpace(translated) == "" {
		return "", announcement.ErrAnnouncementTranslationFailed
	}
	return translated, nil
}

func aliyunTranslationError(code string, status int) error {
	switch code {
	case "10001":
		return announcement.ErrAnnouncementTranslationTimeout
	case "10009", "InvalidAccessKeyId.NotFound", "SignatureDoesNotMatch":
		return announcement.ErrAnnouncementTranslationAccessDenied
	case "10010", "10013":
		return announcement.ErrAnnouncementTranslationUnavailable
	}
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return announcement.ErrAnnouncementTranslationAccessDenied
	case http.StatusGatewayTimeout:
		return announcement.ErrAnnouncementTranslationTimeout
	}
	return announcement.ErrAnnouncementTranslationFailed
}
