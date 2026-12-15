package announcement

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var (
	ErrAnnouncementTranslationNotConfigured = infraerrors.ServiceUnavailable("ANNOUNCEMENT_TRANSLATION_NOT_CONFIGURED", "Configure the Aliyun translation credentials on the backend first")
	ErrAnnouncementTranslationAccessDenied  = infraerrors.New(http.StatusBadGateway, "ANNOUNCEMENT_TRANSLATION_ACCESS_DENIED", "Check the Aliyun AccessKey and its machine translation permissions")
	ErrAnnouncementTranslationUnavailable   = infraerrors.New(http.StatusBadGateway, "ANNOUNCEMENT_TRANSLATION_SERVICE_UNAVAILABLE", "Check whether Aliyun Machine Translation General Edition is active and available on the account")
	ErrAnnouncementTranslationTimeout       = infraerrors.New(http.StatusGatewayTimeout, "ANNOUNCEMENT_TRANSLATION_TIMEOUT", "The Aliyun translation request timed out")
	ErrAnnouncementTranslationFailed        = infraerrors.New(http.StatusBadGateway, "ANNOUNCEMENT_TRANSLATION_FAILED", "Aliyun could not translate this announcement")
)

// AnnouncementTranslator translates announcement text without exposing provider
// credentials to the browser.
type AnnouncementTranslator interface {
	TranslateChineseToEnglish(ctx context.Context, text string) (string, error)
}

func (s *AnnouncementService) SetTranslator(translator AnnouncementTranslator) {
	s.translator = translator
}

func (s *AnnouncementService) ensureAnnouncementTranslation(ctx context.Context, a *Announcement) error {
	if a.TitleEN != "" && a.ContentEN != "" {
		return nil
	}
	if s.translator == nil {
		if a.Status == AnnouncementStatusActive {
			return ErrAnnouncementTranslationNotConfigured
		}
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	for _, field := range []struct {
		source string
		target *string
	}{
		{a.Title, &a.TitleEN},
		{a.Content, &a.ContentEN},
	} {
		if *field.target != "" {
			continue
		}
		translated, err := translateAnnouncementText(ctx, s.translator, field.source)
		if err != nil {
			return err
		}
		*field.target = translated
	}
	return nil
}

// EnsureEnglishTranslations backfills published announcements created before
// automatic translation was enabled. The translated copy is saved with the
// announcement so subsequent requests do not call the translation service.
func (s *AnnouncementService) EnsureEnglishTranslations(ctx context.Context, items []UserAnnouncement) error {
	for i := range items {
		a := &items[i].Announcement
		if a.TitleEN != "" && a.ContentEN != "" {
			continue
		}
		if err := s.ensureAnnouncementTranslation(ctx, a); err != nil {
			return err
		}
		if a.TitleEN != "" || a.ContentEN != "" {
			if err := s.announcementRepo.Update(ctx, a); err != nil {
				return err
			}
		}
	}
	return nil
}

// EnsureTranslations backfills missing English copies for announcements shown
// in the admin list and preview, including drafts and archived announcements.
func (s *AnnouncementService) EnsureTranslations(ctx context.Context, items []Announcement) error {
	if s.translator == nil {
		return nil
	}
	for i := range items {
		a := &items[i]
		if a.TitleEN != "" && a.ContentEN != "" {
			continue
		}
		if err := s.ensureAnnouncementTranslation(ctx, a); err != nil {
			return err
		}
		if a.TitleEN != "" || a.ContentEN != "" {
			if err := s.announcementRepo.Update(ctx, a); err != nil {
				return err
			}
		}
	}
	return nil
}

func translateAnnouncementText(ctx context.Context, translator AnnouncementTranslator, text string) (string, error) {
	// English text, links and other fields without Chinese can keep their original wording.
	if !strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
		return text, nil
	}

	const maxRunes = 5000
	runes := []rune(text)
	var result strings.Builder
	for len(runes) > maxRunes {
		split := maxRunes
		// Prefer a nearby line boundary to keep paragraphs and Markdown together.
		for i := maxRunes - 1; i >= maxRunes/2; i-- {
			if runes[i] == '\n' {
				split = i
				break
			}
		}
		translated, err := translator.TranslateChineseToEnglish(ctx, string(runes[:split]))
		if err != nil {
			return "", err
		}
		_, _ = result.WriteString(translated)
		if runes[split] == '\n' {
			_ = result.WriteByte('\n')
			split++
		} else {
			_ = result.WriteByte(' ')
		}
		runes = runes[split:]
	}
	if tail := strings.TrimSpace(string(runes)); tail != "" {
		translated, err := translator.TranslateChineseToEnglish(ctx, tail)
		if err != nil {
			return "", err
		}
		_, _ = result.WriteString(translated)
	}
	return result.String(), nil
}
