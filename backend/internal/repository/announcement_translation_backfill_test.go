//go:build unit

package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/service/announcement"
	"github.com/stretchr/testify/require"
)

type delayedAnnouncementTranslator struct {
	started chan struct{}
	resume  chan struct{}
	once    sync.Once
	prefix  string
}

func (t *delayedAnnouncementTranslator) TranslateChineseToEnglish(ctx context.Context, source string) (string, error) {
	t.once.Do(func() { close(t.started) })
	select {
	case <-t.resume:
		return t.prefix + source, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func newAnnouncementBackfillRepository(t *testing.T) service.AnnouncementRepository {
	t.Helper()
	client, _ := newEntSlice1SQLiteClient(t, `
        CREATE TABLE announcements (
            id INTEGER PRIMARY KEY AUTOINCREMENT,
            title TEXT NOT NULL, content TEXT NOT NULL,
            status TEXT NOT NULL, notify_mode TEXT NOT NULL, targeting TEXT NOT NULL,
            starts_at DATETIME NULL, ends_at DATETIME NULL,
            created_by INTEGER NULL, updated_by INTEGER NULL, subsite_id INTEGER NULL,
            show_on_subsites BOOLEAN NOT NULL DEFAULT FALSE,
            created_at DATETIME NOT NULL, updated_at DATETIME NOT NULL,
            title_en TEXT NOT NULL DEFAULT '', content_en TEXT NOT NULL DEFAULT ''
        );
    `)
	return NewAnnouncementRepository(client)
}

func backfillAnnouncementForTest(ctx context.Context, svc *announcement.AnnouncementService, item *service.Announcement, admin bool) error {
	if admin {
		items := []service.Announcement{*item}
		err := svc.EnsureTranslations(ctx, items)
		*item = items[0]
		return err
	}
	items := []announcement.UserAnnouncement{{Announcement: *item}}
	err := svc.EnsureEnglishTranslations(ctx, items)
	*item = items[0].Announcement
	return err
}

func waitForAnnouncementTranslation(t *testing.T, started <-chan struct{}) {
	t.Helper()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("translation did not start")
	}
}

func TestAnnouncementTranslationBackfillPreservesConcurrentChanges(t *testing.T) {
	subsiteID := int64(10)
	for _, admin := range []bool{false, true} {
		entrypoint := "user"
		if admin {
			entrypoint = "admin"
		}
		for _, site := range []struct {
			name string
			id   *int64
		}{{"main", nil}, {"subsite", &subsiteID}} {
			for _, mutation := range []string{"edit", "archive", "translation", "move", "delete"} {
				t.Run(entrypoint+"/"+site.name+"/"+mutation, func(t *testing.T) {
					ctx := context.Background()
					repo := newAnnouncementBackfillRepository(t)
					original := &service.Announcement{Title: "旧公告", Content: "旧正文", Status: service.AnnouncementStatusActive, NotifyMode: service.AnnouncementNotifyModeSilent, SubsiteID: site.id}
					require.NoError(t, repo.Create(ctx, original))
					translator := &delayedAnnouncementTranslator{started: make(chan struct{}), resume: make(chan struct{}), prefix: "stale: "}
					var release sync.Once
					defer release.Do(func() { close(translator.resume) })
					svc := announcement.NewAnnouncementService(repo, nil, nil, nil)
					svc.SetTranslator(translator)
					stale := *original
					result := make(chan error, 1)
					go func() { result <- backfillAnnouncementForTest(ctx, svc, &stale, admin) }()
					waitForAnnouncementTranslation(t, translator.started)
					current := *original
					switch mutation {
					case "edit":
						current.Title, current.Content = "新公告", "新正文"
						current.TitleEN, current.ContentEN = "new title", "new body"
					case "archive":
						current.Status = service.AnnouncementStatusArchived
					case "translation":
						current.TitleEN = "manually translated title"
					case "move":
						otherSite := int64(20)
						current.SubsiteID = &otherSite
					}
					if mutation == "delete" {
						require.NoError(t, repo.Delete(ctx, current.ID))
					} else {
						require.NoError(t, repo.Update(ctx, &current))
					}
					release.Do(func() { close(translator.resume) })
					var translationErr error
					select {
					case translationErr = <-result:
					case <-time.After(5 * time.Second):
						t.Fatal("backfill did not finish")
					}
					saved, err := repo.GetByID(ctx, current.ID)
					if mutation == "delete" {
						require.ErrorIs(t, err, service.ErrAnnouncementNotFound)
					} else {
						require.NoError(t, err)
						require.Equal(t, current.Title, saved.Title)
						require.Equal(t, current.Content, saved.Content)
						require.Equal(t, current.Status, saved.Status)
						require.Equal(t, current.SubsiteID, saved.SubsiteID)
						require.Equal(t, current.TitleEN, saved.TitleEN)
						require.Equal(t, current.ContentEN, saved.ContentEN)
						require.True(t, current.UpdatedAt.Equal(saved.UpdatedAt))
					}
					if mutation == "move" || mutation == "delete" {
						require.ErrorIs(t, translationErr, service.ErrAnnouncementNotFound)
					} else {
						require.ErrorIs(t, translationErr, announcement.ErrAnnouncementTranslationConflict)
					}
					require.Empty(t, stale.TitleEN)
					require.Empty(t, stale.ContentEN)
				})
			}
		}
	}
}

func TestAnnouncementTranslationBackfillOnlyFillsMissingEnglish(t *testing.T) {
	for _, missing := range []string{"title", "content"} {
		t.Run(missing, func(t *testing.T) {
			ctx := context.Background()
			repo := newAnnouncementBackfillRepository(t)
			original := &service.Announcement{Title: "公告", Content: "正文", TitleEN: "manual title", ContentEN: "manual body", Status: service.AnnouncementStatusActive, NotifyMode: service.AnnouncementNotifyModeSilent}
			if missing == "title" {
				original.TitleEN = ""
			} else {
				original.ContentEN = ""
			}
			require.NoError(t, repo.Create(ctx, original))
			translator := &delayedAnnouncementTranslator{started: make(chan struct{}), resume: make(chan struct{}), prefix: "translated: "}
			close(translator.resume)
			svc := announcement.NewAnnouncementService(repo, nil, nil, nil)
			svc.SetTranslator(translator)
			item := *original
			require.NoError(t, backfillAnnouncementForTest(ctx, svc, &item, true))
			saved, err := repo.GetByID(ctx, item.ID)
			require.NoError(t, err)
			if missing == "title" {
				require.Equal(t, "translated: 公告", saved.TitleEN)
				require.Equal(t, "manual body", saved.ContentEN)
			} else {
				require.Equal(t, "manual title", saved.TitleEN)
				require.Equal(t, "translated: 正文", saved.ContentEN)
			}
			require.Equal(t, saved.TitleEN, item.TitleEN)
			require.Equal(t, saved.ContentEN, item.ContentEN)
			require.True(t, original.UpdatedAt.Equal(saved.UpdatedAt), "read-time backfill keeps the business version")
		})
	}
}

func TestAnnouncementConcurrentTranslationBackfillsKeepFirstResult(t *testing.T) {
	ctx := context.Background()
	repo := newAnnouncementBackfillRepository(t)
	original := &service.Announcement{Title: "公告", Content: "正文", Status: service.AnnouncementStatusActive, NotifyMode: service.AnnouncementNotifyModeSilent}
	require.NoError(t, repo.Create(ctx, original))
	var items [2]service.Announcement
	var translators [2]*delayedAnnouncementTranslator
	var results [2]chan error
	for i, prefix := range []string{"first: ", "second: "} {
		translator := &delayedAnnouncementTranslator{started: make(chan struct{}), resume: make(chan struct{}), prefix: prefix}
		translators[i] = translator
		results[i] = make(chan error, 1)
		svc := announcement.NewAnnouncementService(repo, nil, nil, nil)
		svc.SetTranslator(translator)
		items[i] = *original
		go func(index int) { results[index] <- backfillAnnouncementForTest(ctx, svc, &items[index], index == 1) }(i)
		waitForAnnouncementTranslation(t, translator.started)
	}
	for i := range translators {
		close(translators[i].resume)
		select {
		case err := <-results[i]:
			require.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent backfill did not finish")
		}
	}
	saved, err := repo.GetByID(ctx, original.ID)
	require.NoError(t, err)
	require.Equal(t, "first: 公告", saved.TitleEN)
	require.Equal(t, "first: 正文", saved.ContentEN)
	require.Equal(t, items[0].TitleEN, items[1].TitleEN)
	require.Equal(t, items[0].ContentEN, items[1].ContentEN)
	require.True(t, original.UpdatedAt.Equal(saved.UpdatedAt))
}

func TestAnnouncementTranslationBackfillScopeAndVersion(t *testing.T) {
	subsiteID, otherSiteID := int64(10), int64(20)
	for _, tc := range []struct {
		name                     string
		storedSite, snapshotSite *int64
		staleVersion             bool
		applied                  bool
	}{
		{"main matches", nil, nil, false, true},
		{"subsite matches", &subsiteID, &subsiteID, false, true},
		{"main cannot write subsite", &subsiteID, nil, false, false},
		{"subsite cannot write main", nil, &subsiteID, false, false},
		{"other subsite", &subsiteID, &otherSiteID, false, false},
		{"stale main version", nil, nil, true, false},
		{"stale subsite version", &subsiteID, &subsiteID, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			repo := newAnnouncementBackfillRepository(t)
			item := &service.Announcement{Title: "公告", Content: "正文", Status: service.AnnouncementStatusActive, NotifyMode: service.AnnouncementNotifyModeSilent, SubsiteID: tc.storedSite}
			require.NoError(t, repo.Create(ctx, item))
			snapshot := *item
			snapshot.SubsiteID = tc.snapshotSite
			snapshot.TitleEN, snapshot.ContentEN = "translated title", "translated body"
			if tc.staleVersion {
				snapshot.UpdatedAt = snapshot.UpdatedAt.Add(-time.Second)
			}
			applied, err := repo.BackfillEnglishTranslations(ctx, &snapshot)
			require.NoError(t, err)
			require.Equal(t, tc.applied, applied)
			stored, err := repo.GetByID(ctx, item.ID)
			require.NoError(t, err)
			if tc.applied {
				require.Equal(t, "translated title", stored.TitleEN)
				require.Equal(t, "translated body", stored.ContentEN)
			} else {
				require.Empty(t, stored.TitleEN)
				require.Empty(t, stored.ContentEN)
			}
			require.True(t, item.UpdatedAt.Equal(stored.UpdatedAt))
		})
	}
}
