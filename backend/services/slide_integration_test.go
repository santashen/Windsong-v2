//go:build integration

package services

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"gorm.io/gorm"

	"windsong/testutil"
)

func TestSlideRepositoryWithFlywayOnPostgres(t *testing.T) {
	db := testutil.StartPostgres(t, "../../db/migrations")
	cfg, _, deps := newSlideSyncTest(t)
	deps.Repository = nil
	decks := map[string]string{
		"older":   "title: Older\ntags: [Go, Backend]\ndate: 2026-12-01\n",
		"newer":   "title: Newer\ntags: [Backend, Web]\ndate: 2026-12-06 17:00:00\n",
		"undated": "title: Undated\n",
		"draft":   "title: Private\ntags: [Private, Go]\npublished: false\n",
	}
	for directory, yaml := range decks {
		putSlideFile(t, cfg.SlidesDir, directory, "slide.yaml", yaml)
		putSlideFile(t, cfg.SlidesDir, directory, "deck.pdf", onePageSlidePDF())
	}
	s := NewSlideService(db, cfg, deps)
	if result := requireSlideSync(t, s); result.Created != 4 || len(result.Errors) != 0 {
		t.Fatalf("first sync = %+v", result)
	}
	page, err := s.GetSlides(SlideQuery{Page: 1, PageSize: 2, Tag: "Backend"})
	if err != nil || len(page.Slides) != 2 || page.Slides[0].Slug != "newer" || page.Slides[1].Slug != "older" || page.Pagination.Total != 2 {
		t.Fatalf("filtered page = %+v, err = %v", page, err)
	}
	page, err = s.GetSlides(SlideQuery{Page: 2, PageSize: 2})
	if err != nil || len(page.Slides) != 1 || page.Slides[0].Slug != "undated" || page.Slides[0].Date != nil || page.Pagination.TotalPages != 2 {
		t.Fatalf("second page = %+v, err = %v", page, err)
	}
	if tags, err := s.GetAllTags(); err != nil || !reflect.DeepEqual(tags, []string{"Backend", "Go", "Web"}) {
		t.Fatalf("public tags = %v, err = %v", tags, err)
	}
	if _, err := s.GetSlideBySlug("draft"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("draft lookup err = %v", err)
	}
	older, err := s.GetSlideBySlug("older")
	if err != nil || older.PageCount != 1 || !strings.HasPrefix(older.PDFURL, "/api/v1/slides/older/pdf?v=") || !strings.HasSuffix(older.PDFURL, older.FileHash[:8]) {
		t.Fatalf("older slide = %+v, err = %v", older, err)
	}
	putSlideFile(t, cfg.SlidesDir, "older", "slide.yaml", decks["older"]+"published: false\n")
	if result := requireSlideSync(t, s); result.Updated != 1 || result.Skipped != 3 || len(result.Errors) != 0 {
		t.Fatalf("metadata sync = %+v", result)
	}
	if _, err := s.GetSlideBySlug("older"); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("unpublished slide lookup err = %v", err)
	}
}
