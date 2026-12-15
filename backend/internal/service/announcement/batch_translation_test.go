package announcement

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type batchAnnouncementTranslationRepo struct {
	AnnouncementRepository
	items    map[int64]*Announcement
	prepared map[int64]Announcement
}

func (r *batchAnnouncementTranslationRepo) GetByID(_ context.Context, id int64) (*Announcement, error) {
	if item := r.items[id]; item != nil {
		return item, nil
	}
	return nil, ErrAnnouncementNotFound
}

func (r *batchAnnouncementTranslationRepo) BatchUpdateStatusForSubsite(_ context.Context, _ int64, _ int64, _ []int64, _ string, prepared map[int64]Announcement) ([]int64, error) {
	r.prepared = prepared
	return []int64{1}, nil
}

func (*batchAnnouncementTranslationRepo) BatchDeleteForSubsite(context.Context, int64, []int64) ([]int64, error) {
	return nil, nil
}

type batchAnnouncementTestTranslator struct{}

func (batchAnnouncementTestTranslator) TranslateChineseToEnglish(_ context.Context, source string) (string, error) {
	return "translated: " + source, nil
}

func TestAnnouncementServiceBatchPublishPreparesOnlyOwnedTranslations(t *testing.T) {
	subsiteID, otherSubsiteID := int64(10), int64(20)
	updatedAt := time.Unix(1700000000, 0)
	repo := &batchAnnouncementTranslationRepo{items: map[int64]*Announcement{
		1: {ID: 1, SubsiteID: &subsiteID, Title: "公告", Content: "内容", Status: AnnouncementStatusDraft, UpdatedAt: updatedAt},
		2: {ID: 2, SubsiteID: &otherSubsiteID, Title: "其他分站", Content: "内容"},
	}}
	svc := NewAnnouncementService(repo, nil, nil, nil)
	ids := []int64{1, 2, 999}

	_, err := svc.BatchUpdateStatusForSubsite(context.Background(), subsiteID, 1, ids, AnnouncementStatusActive)
	require.ErrorIs(t, err, ErrAnnouncementTranslationNotConfigured)
	require.Nil(t, repo.prepared)

	svc.translator = batchAnnouncementTestTranslator{}
	affected, err := svc.BatchUpdateStatusForSubsite(context.Background(), subsiteID, 1, ids, AnnouncementStatusActive)
	require.NoError(t, err)
	require.Equal(t, []int64{1}, affected)
	require.Len(t, repo.prepared, 1)
	require.Equal(t, "translated: 公告", repo.prepared[1].TitleEN)
	require.Equal(t, "translated: 内容", repo.prepared[1].ContentEN)
	require.Equal(t, updatedAt, repo.prepared[1].UpdatedAt)
	require.Equal(t, AnnouncementStatusDraft, repo.items[1].Status)
	require.Empty(t, repo.items[1].TitleEN)
}
