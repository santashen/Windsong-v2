package handlers

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"windsong/middleware"
	"windsong/models"
	"windsong/services"
)

type SlideHandler struct {
	slideService SlideServiceInterface
	cacheDir     string
}

func NewSlideHandler(slideService SlideServiceInterface, cacheDir string) *SlideHandler {
	return &SlideHandler{slideService: slideService, cacheDir: cacheDir}
}

type slideListQuery struct {
	Page     int    `form:"page" binding:"omitempty,min=1"`
	PageSize int    `form:"pageSize" binding:"omitempty,min=1,max=100"`
	Tag      string `form:"tag"`
}

// GetSlides godoc
// @Summary      List published slides
// @Tags         slides
// @Produce      json
// @Param        page      query  int     false  "Page number"    default(1) minimum(1)
// @Param        pageSize  query  int     false  "Items per page"  default(20) minimum(1) maximum(100)
// @Param        tag       query  string  false  "Filter by tag"
// @Success      200  {object}  Response{data=models.SlideListResponse}
// @Failure      400  {object}  Response
// @Failure      500  {object}  Response
// @Router       /slides [get]
func (h *SlideHandler) GetSlides(c *gin.Context) {
	var query slideListQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		middleware.GetLogger(c).Warn().Err(err).Msg("invalid slide list query")
		ValidationError(c, err)
		return
	}
	if query.Page == 0 {
		query.Page = 1
	}
	if query.PageSize == 0 {
		query.PageSize = 20
	}
	response, err := h.slideService.GetSlides(services.SlideQuery(query))
	if err != nil {
		middleware.GetLogger(c).Error().Err(err).Msg("failed to fetch slides")
		Error(c, http.StatusInternalServerError, CodeInternalError, "Failed to fetch slides")
		return
	}
	Success(c, response)
}

// GetTags godoc
// @Summary      List tags used by published slides
// @Tags         slides
// @Produce      json
// @Success      200  {object}  Response{data=[]string}
// @Failure      500  {object}  Response
// @Router       /slides/tags [get]
func (h *SlideHandler) GetTags(c *gin.Context) {
	tags, err := h.slideService.GetAllTags()
	if err != nil {
		middleware.GetLogger(c).Error().Err(err).Msg("failed to fetch slide tags")
		Error(c, http.StatusInternalServerError, CodeInternalError, "Failed to fetch slide tags")
		return
	}
	Success(c, tags)
}

// GetSlide godoc
// @Summary      Get a published slide
// @Tags         slides
// @Produce      json
// @Param        slug  path  string  true  "Slide slug"
// @Success      200  {object}  Response{data=models.Slide}
// @Failure      400  {object}  Response
// @Failure      404  {object}  Response
// @Failure      500  {object}  Response
// @Router       /slides/{slug} [get]
func (h *SlideHandler) GetSlide(c *gin.Context) {
	if slide := h.publishedSlide(c); slide != nil {
		Success(c, slide)
	}
}

// GetPDF godoc
// @Summary      Serve a published slide PDF
// @Description  Returns an inline PDF with byte-range support
// @Tags         slides
// @Produce      application/pdf,json
// @Param        slug   path    string  true   "Slide slug"
// @Param        v      query   string  false  "Source file hash prefix for cache versioning"
// @Param        Range  header  string  false  "Requested byte range"
// @Success      200  {file}    file
// @Success      206  {file}    file
// @Failure      400  {object}  Response
// @Failure      404  {object}  Response
// @Failure      416  {string}  string
// @Failure      500  {object}  Response
// @Router       /slides/{slug}/pdf [get]
func (h *SlideHandler) GetPDF(c *gin.Context) {
	slide := h.publishedSlide(c)
	if slide == nil {
		return
	}
	slug := c.Param("slug")
	log := middleware.GetLogger(c)
	filename := slug + ".pdf"
	if slide.PDFPath != filename || filepath.Base(slide.PDFPath) != slide.PDFPath {
		log.Warn().Str("slug", slug).Msg("invalid slide pdf cache path")
		Error(c, http.StatusNotFound, CodeNotFound, "Slide PDF not found")
		return
	}
	path := filepath.Join(h.cacheDir, filename)
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		log.Warn().Str("slug", slug).Msg("slide pdf not found")
		Error(c, http.StatusNotFound, CodeNotFound, "Slide PDF not found")
		return
	}
	if err != nil {
		log.Error().Err(err).Str("slug", slug).Msg("failed to inspect slide pdf")
		Error(c, http.StatusInternalServerError, CodeInternalError, "Failed to read slide PDF")
		return
	}
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", "inline")
	c.Header("Cache-Control", "public, max-age=3600")
	c.File(path)
}

func (h *SlideHandler) publishedSlide(c *gin.Context) *models.Slide {
	slug := c.Param("slug")
	log := middleware.GetLogger(c)
	if !services.ValidSlideSlug(slug) {
		log.Warn().Str("slug", slug).Msg("invalid slide slug")
		Error(c, http.StatusBadRequest, CodeBadRequest, "Invalid slide slug")
		return nil
	}
	slide, err := h.slideService.GetSlideBySlug(slug)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && (slide == nil || !slide.IsPublished)) {
		log.Warn().Str("slug", slug).Msg("slide not found")
		Error(c, http.StatusNotFound, CodeNotFound, "Slide not found")
		return nil
	}
	if err != nil {
		log.Error().Err(err).Str("slug", slug).Msg("failed to fetch slide")
		Error(c, http.StatusInternalServerError, CodeInternalError, "Failed to fetch slide")
		return nil
	}
	return slide
}

type slideSyncAccepted struct {
	Status string `json:"status" example:"queued"`
}

// TriggerSync godoc
// @Summary      Queue a slide repository sync
// @Tags         webhooks
// @Produce      json
// @Security     ApiKeyAuth
// @Success      202  {object}  Response{data=slideSyncAccepted}
// @Failure      401  {object}  Response
// @Router       /webhooks/slides/sync [post]
func (h *SlideHandler) TriggerSync(c *gin.Context) {
	h.slideService.TriggerSync()
	c.JSON(http.StatusAccepted, Response{
		Code:    CodeSuccess,
		Message: "sync accepted",
		Data:    slideSyncAccepted{Status: "queued"},
	})
}
