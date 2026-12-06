package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"windsong/config"
	"windsong/models"
)

type branchSyncFunc func(context.Context, string, string, string) error

func (f branchSyncFunc) SyncBranch(ctx context.Context, url, branch, dir string) error {
	return f(ctx, url, branch, dir)
}

type slideConvertFunc func(context.Context, string, string) ([]byte, int, error)

func (f slideConvertFunc) ConvertPPTToPDF(ctx context.Context, name, path string) ([]byte, int, error) {
	return f(ctx, name, path)
}

type memorySlideRepository struct {
	rows      map[string]models.Slide
	nextID    uint
	saveErr   error
	deleteErr error
}

func (r *memorySlideRepository) ListForSync() ([]models.Slide, error) {
	var slides []models.Slide
	for _, slide := range r.rows {
		slides = append(slides, slide)
	}
	return slides, nil
}

func (r *memorySlideRepository) SaveSlide(slide *models.Slide) error {
	if r.saveErr != nil {
		return r.saveErr
	}
	if slide.ID == 0 {
		r.nextID++
		slide.ID = r.nextID
	}
	r.rows[slide.Slug] = *slide
	return nil
}

func (r *memorySlideRepository) DeleteSlide(id uint) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	for slug, slide := range r.rows {
		if slide.ID == id {
			delete(r.rows, slug)
			break
		}
	}
	return nil
}

func newSlideSyncTest(t *testing.T) (*config.Config, *memorySlideRepository, SlideSyncDependencies) {
	t.Helper()
	root := t.TempDir()
	cfg := &config.Config{
		SlidesRepoURL:    "https://gitee.example.org/slides.git",
		SlidesRepoBranch: "slides-release",
		SlidesDir:        filepath.Join(root, "repo"),
		SlidesCacheDir:   filepath.Join(root, "cache"),
	}
	if err := os.Mkdir(cfg.SlidesDir, 0755); err != nil {
		t.Fatal(err)
	}
	repository := &memorySlideRepository{rows: make(map[string]models.Slide)}
	deps := SlideSyncDependencies{
		Repository: repository,
		GitSyncer: branchSyncFunc(func(_ context.Context, url, branch, dir string) error {
			if url != cfg.SlidesRepoURL || branch != cfg.SlidesRepoBranch || filepath.Base(dir) != "repo" {
				return fmt.Errorf("unexpected checkout %s %s %s", url, branch, dir)
			}
			return nil
		}),
	}
	return cfg, repository, deps
}

func putSlideFile(t *testing.T, repo, directory, file, contents string) string {
	t.Helper()
	dir := filepath.Join(repo, directory)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, file)
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func requireSlideSync(t *testing.T, s *SlideService) *SyncResult {
	t.Helper()
	result, err := s.SyncSlides()
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestSyncSlidesIncremental(t *testing.T) {
	cfg, repository, deps := newSlideSyncTest(t)
	const directory = "go-practice"
	const slug = "concurrency"
	const metadata = "title: Go Concurrency\nsummary: Go routines\nslug: concurrency\ndate: 2026-12-06\ntags: [Go, Backend]\n"
	putSlideFile(t, cfg.SlidesDir, directory, "slide.yaml", metadata)
	putSlideFile(t, cfg.SlidesDir, directory, "deck.PPTX", "first")
	putSlideFile(t, cfg.SlidesDir, ".git", "ignored.txt", "git metadata")
	putSlideFile(t, cfg.SlidesDir, "", "README.md", "root file")
	conversions := 0
	deps.Converter = slideConvertFunc(func(_ context.Context, name, path string) ([]byte, int, error) {
		conversions++
		if name != "deck.PPTX" {
			return nil, 0, fmt.Errorf("filename = %q", name)
		}
		data, err := os.ReadFile(path)
		return append([]byte("%PDF-1.7 "), data...), 24, err
	})
	s := NewSlideService(nil, cfg, deps)
	pdfPath := filepath.Join(cfg.SlidesCacheDir, slug+".pdf")

	if result := requireSlideSync(t, s); result.Created != 1 || len(result.Errors) != 0 || conversions != 1 {
		t.Fatalf("first sync = %+v, conversions = %d", result, conversions)
	}
	first := repository.rows[slug]
	if first.SourceFile != directory+"/deck.PPTX" || first.Date == nil || first.Date.Format(time.DateOnly) != "2026-12-06" || first.PageCount != 24 || !first.IsPublished {
		t.Fatalf("created slide = %+v", first)
	}
	if result := requireSlideSync(t, s); result.Skipped != 1 || conversions != 1 {
		t.Fatalf("unchanged sync = %+v, conversions = %d", result, conversions)
	}

	putSlideFile(t, cfg.SlidesDir, directory, "slide.yaml", metadata+"published: false\n")
	if result := requireSlideSync(t, s); result.Updated != 1 || conversions != 1 {
		t.Fatalf("metadata sync = %+v, conversions = %d", result, conversions)
	}
	updated := repository.rows[slug]
	if updated.IsPublished || updated.MetaHash == first.MetaHash || updated.FileHash != first.FileHash || updated.PageCount != 24 {
		t.Fatalf("updated slide = %+v", updated)
	}

	putSlideFile(t, cfg.SlidesDir, directory, "deck.PPTX", "second")
	if result := requireSlideSync(t, s); result.Updated != 1 || conversions != 2 || repository.rows[slug].FileHash == updated.FileHash {
		t.Fatalf("source update = %+v, conversions = %d", result, conversions)
	}
	if data, err := os.ReadFile(pdfPath); err != nil || string(data) != "%PDF-1.7 second" {
		t.Fatalf("cached PDF = %q, error = %v", data, err)
	}
	if err := os.Remove(pdfPath); err != nil {
		t.Fatal(err)
	}
	if result := requireSlideSync(t, s); result.Updated != 1 || conversions != 3 {
		t.Fatalf("cache repair = %+v, conversions = %d", result, conversions)
	}
	if err := os.RemoveAll(filepath.Join(cfg.SlidesDir, directory)); err != nil {
		t.Fatal(err)
	}
	repository.deleteErr = errors.New("cannot delete metadata")
	if result := requireSlideSync(t, s); result.Deleted != 0 || len(result.Errors) != 1 || len(repository.rows) != 1 {
		t.Fatalf("failed delete sync = %+v", result)
	}
	if data, err := os.ReadFile(pdfPath); err != nil || string(data) != "%PDF-1.7 second" {
		t.Fatalf("delete rollback content = %q, error = %v", data, err)
	}
	repository.deleteErr = nil
	if result := requireSlideSync(t, s); result.Deleted != 1 || len(result.Errors) != 0 || len(repository.rows) != 0 {
		t.Fatalf("deleted slide sync = %+v", result)
	}
	if _, err := os.Stat(pdfPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted PDF stat error = %v", err)
	}
}

func TestSyncSlidesKeepsLastGoodVersion(t *testing.T) {
	cfg, repository, deps := newSlideSyncTest(t)
	putSlideFile(t, cfg.SlidesDir, "first", "slide.yaml", "title: First\nslug: custom\n")
	putSlideFile(t, cfg.SlidesDir, "first", "first.ppt", "original")
	deps.Converter = slideConvertFunc(func(_ context.Context, _, path string) ([]byte, int, error) {
		data, err := os.ReadFile(path)
		return append([]byte("%PDF-1.7 "), data...), 1, err
	})
	s := NewSlideService(nil, cfg, deps)
	if result := requireSlideSync(t, s); result.Created != 1 {
		t.Fatalf("first sync = %+v", result)
	}
	previous := repository.rows["custom"]
	putSlideFile(t, cfg.SlidesDir, "first", "ambiguous.pptx", "other file")
	putSlideFile(t, cfg.SlidesDir, "second", "slide.yaml", "title: Second\nfile: this.pptx\n")
	putSlideFile(t, cfg.SlidesDir, "second", "this.pptx", "selected")
	putSlideFile(t, cfg.SlidesDir, "second", "other.pptx", "ignored")
	if result := requireSlideSync(t, s); result.Created != 1 || result.Deleted != 0 || len(result.Errors) != 1 || !strings.Contains(result.Errors[0], "multiple slide files") {
		t.Fatalf("mixed sync = %+v", result)
	}
	if repository.rows["custom"].ID != previous.ID || repository.rows["second"].SourceFile != "second/this.pptx" {
		t.Fatalf("slides = %+v", repository.rows)
	}

	putSlideFile(t, cfg.SlidesDir, "first", "slide.yaml", "title: Changed\nslug: custom\nfile: first.ppt\n")
	putSlideFile(t, cfg.SlidesDir, "first", "first.ppt", "updated")
	repository.saveErr = errors.New("cannot save metadata")
	if result := requireSlideSync(t, s); result.Updated != 0 || len(result.Errors) != 1 {
		t.Fatalf("failed save = %+v", result)
	}
	data, err := os.ReadFile(filepath.Join(cfg.SlidesCacheDir, "custom.pdf"))
	if err != nil || string(data) != "%PDF-1.7 original" || repository.rows["custom"].FileHash != previous.FileHash {
		t.Fatalf("cache rollback content = %q, error = %v", data, err)
	}
	repository.saveErr = nil
	if result := requireSlideSync(t, s); result.Updated != 1 || len(result.Errors) != 0 {
		t.Fatalf("retry = %+v", result)
	}

	putSlideFile(t, cfg.SlidesDir, "first", "slide.yaml", "title: Changed slug\nslug: renamed\nfile: first.ppt\n")
	if result := requireSlideSync(t, s); result.Created != 1 || result.Deleted != 1 || len(result.Errors) != 0 {
		t.Fatalf("slug rename = %+v", result)
	}
	if _, exist := repository.rows["custom"]; exist || repository.rows["renamed"].SourceFile != "first/first.ppt" {
		t.Fatalf("renamed slides = %+v", repository.rows)
	}
}

func TestSyncSlidesCopiesDirectPDF(t *testing.T) {
	cfg, repository, deps := newSlideSyncTest(t)
	const directory = "document"
	putSlideFile(t, cfg.SlidesDir, directory, "slide.yaml", "title: Document\ndate: 2026-12-06T17:00:00+08:00\n")
	pdf := onePageSlidePDF()
	putSlideFile(t, cfg.SlidesDir, directory, "deck.pdf", pdf)
	deps.Converter = slideConvertFunc(func(context.Context, string, string) ([]byte, int, error) {
		return nil, 0, errors.New("conversion should not run for a PDF source")
	})
	s := NewSlideService(nil, cfg, deps)
	if result := requireSlideSync(t, s); result.Created != 1 || len(result.Errors) != 0 {
		t.Fatalf("direct PDF sync = %+v", result)
	}
	slide := repository.rows[directory]
	if slide.PageCount != 1 || slide.Date == nil || slide.Date.UTC().Hour() != 9 {
		t.Fatalf("direct PDF slide = %+v", slide)
	}
	if data, err := os.ReadFile(filepath.Join(cfg.SlidesCacheDir, directory+".pdf")); err != nil || string(data) != pdf {
		t.Fatalf("copied PDF differs, error = %v", err)
	}
}

func onePageSlidePDF() string {
	var pdf bytes.Buffer
	pdf.WriteString("%PDF-1.4\n")
	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 600 400] >>",
	}
	var offsets []int
	for i, object := range objects {
		offsets = append(offsets, pdf.Len())
		fmt.Fprintf(&pdf, "%d 0 obj\n%s\nendobj\n", i+1, object)
	}
	xref := pdf.Len()
	pdf.WriteString("xref\n0 4\n0000000000 65535 f \n")
	for _, offset := range offsets {
		fmt.Fprintf(&pdf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&pdf, "trailer\n<< /Size 4 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return pdf.String()
}

func TestSlideTriggerCoalescesPendingPushes(t *testing.T) {
	t.Run("webhook sync in progress", func(t *testing.T) {
		testSlideTriggerCoalescing(t, func(s *SlideService) { s.TriggerSync() })
	})
	t.Run("direct sync in progress", func(t *testing.T) {
		testSlideTriggerCoalescing(t, func(s *SlideService) { go s.SyncSlides() })
	})
}

func testSlideTriggerCoalescing(t *testing.T, startFirst func(*SlideService)) {
	t.Helper()
	cfg, _, deps := newSlideSyncTest(t)
	started := make(chan int, 10)
	releaseFirst := make(chan struct{}, 1)
	defer close(releaseFirst)
	calls := 0
	deps.GitSyncer = branchSyncFunc(func(context.Context, string, string, string) error {
		calls++
		started <- calls
		if calls == 1 {
			<-releaseFirst
			return errors.New("transient fetch failure")
		}
		return nil
	})
	s := NewSlideService(nil, cfg, deps)
	awaitRun := func(want int) {
		t.Helper()
		select {
		case got := <-started:
			if got != want {
				t.Fatalf("sync run = %d, want %d", got, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("sync %d did not start", want)
		}
	}
	startFirst(s)
	awaitRun(1)
	for range 6 {
		s.TriggerSync()
	}
	releaseFirst <- struct{}{}
	awaitRun(2)
	deadline := time.Now().Add(5 * time.Second)
	for {
		s.triggerMutex.Lock()
		idle := !s.syncRunning
		s.triggerMutex.Unlock()
		if idle {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("sync worker did not go idle")
		}
		time.Sleep(time.Millisecond)
	}
	if got := len(started); got != 0 {
		t.Fatalf("unexpected extra sync runs = %d", got)
	}
}

func TestSyncSlidesRejectsCacheInsideCheckout(t *testing.T) {
	cfg, _, deps := newSlideSyncTest(t)
	cfg.SlidesCacheDir = filepath.Join(cfg.SlidesDir, "cache")
	deps.GitSyncer = branchSyncFunc(func(context.Context, string, string, string) error {
		t.Fatal("git ran with an overlapping cache directory")
		return nil
	})
	if _, err := NewSlideService(nil, cfg, deps).SyncSlides(); err == nil || !strings.Contains(err.Error(), "must be separate") {
		t.Fatalf("sync error = %v", err)
	}
}
