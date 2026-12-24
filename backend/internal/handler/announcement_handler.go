package handler

import (
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/handler/dto"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"

	"github.com/Wei-Shaw/sub2api/internal/service/announcement"
	"github.com/gin-gonic/gin"
)

// AnnouncementHandler handles user announcement operations
type AnnouncementHandler struct {
	announcementService *announcement.AnnouncementService
}

// NewAnnouncementHandler creates a new user announcement handler
func NewAnnouncementHandler(announcementService *announcement.AnnouncementService) *AnnouncementHandler {
	return &AnnouncementHandler{
		announcementService: announcementService,
	}
}

// List handles listing announcements visible to current user
// GET /api/v1/announcements
func (h *AnnouncementHandler) List(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not found in context")
		return
	}

	unreadOnly := parseBoolQuery(c.Query("unread_only"))
	compact := parseBoolQuery(c.Query("compact"))

	items, err := h.announcementService.ListForUser(c.Request.Context(), subject.UserID, unreadOnly)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if requestWantsEnglish(c) {
		count := len(items)
		if count > 20 {
			count = 20
		}
		if err := h.announcementService.EnsureEnglishTranslations(c.Request.Context(), items[:count]); err != nil {
			response.ErrorFrom(c, err)
			return
		}
	}

	out := make([]dto.UserAnnouncement, 0, len(items))
	for i := range items {
		var announcement *dto.UserAnnouncement
		if compact {
			announcement = dto.UserAnnouncementListFromService(&items[i])
		} else {
			announcement = dto.UserAnnouncementFromService(&items[i])
		}
		localizeAnnouncementResponse(c, announcement)
		out = append(out, *announcement)
	}
	response.Success(c, out)
}

// Summary returns the badge counts only.
// GET /api/v1/announcements/summary
func (h *AnnouncementHandler) Summary(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not found in context")
		return
	}

	total, unread, err := h.announcementService.SummaryForUser(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"total": total, "unread": unread})
}

// Popups returns the unread popup announcements that must be acknowledged.
// GET /api/v1/announcements/popups
func (h *AnnouncementHandler) Popups(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not found in context")
		return
	}

	items, err := h.announcementService.PopupsForUser(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if requestWantsEnglish(c) {
		if err := h.announcementService.EnsureEnglishTranslations(c.Request.Context(), items); err != nil {
			response.ErrorFrom(c, err)
			return
		}
	}
	out := make([]dto.UserAnnouncement, 0, len(items))
	for i := range items {
		announcement := dto.UserAnnouncementFromService(&items[i])
		localizeAnnouncementResponse(c, announcement)
		out = append(out, *announcement)
	}
	response.Success(c, out)
}

// Get returns a single visible announcement with its body.
// GET /api/v1/announcements/item/:id
func (h *AnnouncementHandler) Get(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not found in context")
		return
	}

	announcementID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || announcementID <= 0 {
		response.BadRequest(c, "Invalid announcement ID")
		return
	}

	item, err := h.announcementService.GetForUser(c.Request.Context(), subject.UserID, announcementID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	if requestWantsEnglish(c) {
		localized := []announcement.UserAnnouncement{*item}
		if err := h.announcementService.EnsureEnglishTranslations(c.Request.Context(), localized); err != nil {
			response.ErrorFrom(c, err)
			return
		}
		*item = localized[0]
	}
	announcement := dto.UserAnnouncementFromService(item)
	localizeAnnouncementResponse(c, announcement)
	response.Success(c, announcement)
}

// MarkRead marks an announcement as read for current user
// POST /api/v1/announcements/:id/read
func (h *AnnouncementHandler) MarkRead(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not found in context")
		return
	}

	announcementID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || announcementID <= 0 {
		response.BadRequest(c, "Invalid announcement ID")
		return
	}

	if err := h.announcementService.MarkRead(c.Request.Context(), subject.UserID, announcementID); err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, gin.H{"message": "ok"})
}

// MarkAllRead marks all visible announcements as read for current user
// POST /api/v1/announcements/read-all
func (h *AnnouncementHandler) MarkAllRead(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not found in context")
		return
	}

	if err := h.announcementService.MarkAllRead(c.Request.Context(), subject.UserID); err != nil {
		response.ErrorFrom(c, err)
		return
	}

	response.Success(c, gin.H{"message": "ok"})
}

func parseBoolQuery(v string) bool {
	switch strings.TrimSpace(strings.ToLower(v)) {
	case "1", "true", "yes", "y", "on":
		return true
	default:
		return false
	}
}

func requestWantsEnglish(c *gin.Context) bool {
	language := strings.TrimSpace(strings.SplitN(c.GetHeader("Accept-Language"), ",", 2)[0])
	return strings.HasPrefix(strings.ToLower(language), "en")
}

func localizeAnnouncementResponse(c *gin.Context, announcement *dto.UserAnnouncement) {
	// The SPA keeps both languages in its announcement cache.
	if announcement == nil || parseBoolQuery(c.Query("bilingual")) || !requestWantsEnglish(c) {
		return
	}
	if announcement.TitleEN != "" {
		announcement.Title = announcement.TitleEN
	}
	if announcement.ContentEN != "" {
		announcement.Content = announcement.ContentEN
	}
	if announcement.ExcerptEN != "" {
		announcement.Excerpt = announcement.ExcerptEN
	}
}
