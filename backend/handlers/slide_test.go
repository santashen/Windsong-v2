package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"windsong/middleware"
	"windsong/models"
	"windsong/services"
)

type mockSlideService struct {
	list    func(services.SlideQuery) (*models.SlideListResponse, error)
	tags    func() ([]string, error)
	detail  func(string) (*models.Slide, error)
	trigger func()
}

func (m mockSlideService) GetSlides(query services.SlideQuery) (*models.SlideListResponse, error) {
	return m.list(query)
}

func (m mockSlideService) GetAllTags() ([]string, error) {
	return m.tags()
}

func (m mockSlideService) GetSlideBySlug(slug string) (*models.Slide, error) {
	return m.detail(slug)
}

func (m mockSlideService) TriggerSync() { m.trigger() }

func slideTestRouter(service mockSlideService, cache string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	h := NewSlideHandler(service, cache)
	router.GET("/api/v1/slides", h.GetSlides)
	router.GET("/api/v1/slides/tags", h.GetTags)
	router.GET("/api/v1/slides/:slug", h.GetSlide)
	router.GET("/api/v1/slides/:slug/pdf", h.GetPDF)
	router.POST("/api/v1/webhooks/slides/sync", middleware.AdminAuth("test-api-key"), h.TriggerSync)
	return router
}

func TestGetSlidesQueriesAndValidation(t *testing.T) {
	var calls []services.SlideQuery
	router := slideTestRouter(mockSlideService{
		list: func(query services.SlideQuery) (*models.SlideListResponse, error) {
			calls = append(calls, query)
			return &models.SlideListResponse{Slides: []models.SlideListItem{{Title: "Concurrency", PageCount: 24}}}, nil
		},
	}, "")

	for _, path := range []string{"/api/v1/slides", "/api/v1/slides?page=2&pageSize=5&tag=Go"} {
		response := performRequest(router, http.MethodGet, path, nil)
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"pageCount":24`) {
			t.Fatalf("status = %d, response = %s", response.Code, response.Body)
		}
	}
	if calls[0] != (services.SlideQuery{Page: 1, PageSize: 20}) || calls[1] != (services.SlideQuery{Page: 2, PageSize: 5, Tag: "Go"}) {
		t.Fatalf("queries = %+v", calls)
	}
	response := performRequest(router, http.MethodGet, "/api/v1/slides?pageSize=101", nil)
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"code":40001`) || len(calls) != 2 {
		t.Fatalf("status = %d, response = %s, service calls = %d", response.Code, response.Body, len(calls))
	}
}

func TestGetSlideTagsAndDetail(t *testing.T) {
	router := slideTestRouter(mockSlideService{
		tags: func() ([]string, error) { return []string{"Backend", "Go"}, nil },
		detail: func(slug string) (*models.Slide, error) {
			if slug != "concurrency" {
				return nil, gorm.ErrRecordNotFound
			}
			return &models.Slide{
				SlideListItem: models.SlideListItem{Slug: slug, Summary: "Concurrency basics", PageCount: 24, IsPublished: true},
				FileHash:      "internal-file-hash",
				MetaHash:      "internal-meta-hash",
				PDFPath:       "internal-cache-path",
				PDFURL:        "/api/v1/slides/concurrency/pdf?v=01234567",
			}, nil
		},
	}, "")
	tags := performRequest(router, http.MethodGet, "/api/v1/slides/tags", nil)
	if tags.Code != http.StatusOK || !strings.Contains(tags.Body.String(), `"data":["Backend","Go"]`) {
		t.Fatalf("tags status = %d, response = %s", tags.Code, tags.Body)
	}
	detail := performRequest(router, http.MethodGet, "/api/v1/slides/concurrency", nil)
	if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), `"pdfUrl":"/api/v1/slides/concurrency/pdf?v=01234567"`) || strings.Contains(detail.Body.String(), "internal-") {
		t.Fatalf("detail status = %d, response = %s", detail.Code, detail.Body)
	}
	missing := performRequest(router, http.MethodGet, "/api/v1/slides/missing", nil)
	if missing.Code != http.StatusNotFound || !strings.Contains(missing.Body.String(), `"code":40400`) {
		t.Fatalf("missing status = %d, response = %s", missing.Code, missing.Body)
	}
}

func TestGetSlidePDFRangeAndAccess(t *testing.T) {
	cache := t.TempDir()
	const pdf = "%PDF-1.7 mock slide"
	if err := os.WriteFile(filepath.Join(cache, "deck.pdf"), []byte(pdf), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("deck.pdf", filepath.Join(cache, "link.pdf")); err != nil {
		t.Fatal(err)
	}
	router := slideTestRouter(mockSlideService{
		detail: func(slug string) (*models.Slide, error) {
			slide := &models.Slide{
				SlideListItem: models.SlideListItem{Slug: slug, IsPublished: slug != "draft"},
				PDFPath:       slug + ".pdf",
			}
			if slug == "bad-path" {
				slide.PDFPath = "../deck.pdf"
			}
			return slide, nil
		},
	}, cache)
	full := performRequest(router, http.MethodGet, "/api/v1/slides/deck/pdf?v=12345678", nil)
	if full.Code != http.StatusOK || full.Body.String() != pdf {
		t.Fatalf("full status = %d, body = %q", full.Code, full.Body.String())
	}
	response := performRequest(router, http.MethodGet, "/api/v1/slides/deck/pdf", http.Header{"Range": {"bytes=0-4"}})
	if response.Code != http.StatusPartialContent || response.Body.String() != "%PDF-" {
		t.Fatalf("range status = %d, body = %q", response.Code, response.Body.String())
	}
	for header, want := range map[string]string{
		"Content-Type":        "application/pdf",
		"Content-Disposition": "inline",
		"Cache-Control":       "public, max-age=3600",
		"Accept-Ranges":       "bytes",
	} {
		if got := response.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	for _, slug := range []string{"bad-path", "missing-file", "draft", "link"} {
		response := performRequest(router, http.MethodGet, "/api/v1/slides/"+slug+"/pdf", nil)
		if response.Code != http.StatusNotFound || response.Header().Get("Cache-Control") != "" {
			t.Errorf("%s status = %d, cache = %q", slug, response.Code, response.Header().Get("Cache-Control"))
		}
	}
	invalid := performRequest(router, http.MethodGet, "/api/v1/slides/%5C..%5Cdeck/pdf", nil)
	if invalid.Code != http.StatusBadRequest {
		t.Errorf("invalid slug status = %d", invalid.Code)
	}
}

func TestSlideWebhookRequiresAuthAndQueuesSync(t *testing.T) {
	count := 0
	router := slideTestRouter(mockSlideService{trigger: func() { count++ }}, "")
	path := "/api/v1/webhooks/slides/sync"
	denied := performRequest(router, http.MethodPost, path, nil)
	if denied.Code != http.StatusUnauthorized || count != 0 {
		t.Fatalf("unauthenticated status = %d, sync calls = %d", denied.Code, count)
	}
	accepted := performRequest(router, http.MethodPost, path, http.Header{"X-Api-Key": {"test-api-key"}})
	var body struct {
		Code    int
		Message string
		Data    slideSyncAccepted
	}
	if err := json.Unmarshal(accepted.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if accepted.Code != http.StatusAccepted || body.Code != 0 || body.Message != "sync accepted" || body.Data.Status != "queued" || count != 1 {
		t.Fatalf("accepted status = %d, response = %s, sync calls = %d", accepted.Code, accepted.Body, count)
	}
}

func TestSlideDetailDatabaseError(t *testing.T) {
	router := slideTestRouter(mockSlideService{
		detail: func(string) (*models.Slide, error) { return nil, errors.New("database unavailable") },
	}, "")
	response := performRequest(router, http.MethodGet, "/api/v1/slides/deck", nil)
	if response.Code != http.StatusInternalServerError || !strings.Contains(response.Body.String(), `"code":50000`) {
		t.Fatalf("status = %d, response = %s", response.Code, response.Body)
	}
}
