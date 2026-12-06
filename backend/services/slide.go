package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/lib/pq"
	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
	"rsc.io/pdf"

	"windsong/config"
	"windsong/logger"
	"windsong/models"
)

// SlideSyncDependencies allows tests to replace the I/O used by the synchronizer.
type SlideSyncDependencies struct {
	GitSyncer  BranchGitSyncer
	Converter  SlideConverter
	Repository SlideSyncRepository
}

// SlideService reads published slides and syncs their metadata and PDF cache.
type SlideService struct {
	db         *gorm.DB
	repoURL    string
	branch     string
	repoDir    string
	cacheDir   string
	gitSyncer  BranchGitSyncer
	converter  SlideConverter
	repository SlideSyncRepository

	syncMutex    sync.Mutex
	triggerMutex sync.Mutex
	syncRunning  bool
	pendingSync  bool
}

func NewSlideService(db *gorm.DB, cfg *config.Config, dependencies ...SlideSyncDependencies) *SlideService {
	var deps SlideSyncDependencies
	if len(dependencies) > 0 {
		deps = dependencies[0]
	}
	if deps.GitSyncer == nil {
		deps.GitSyncer = &defaultGitSyncer{}
	}
	if deps.Converter == nil {
		timeout := cfg.SlidesConvertTimeout
		if timeout < 1 {
			timeout = 180
		}
		deps.Converter = NewPythonServiceClient(cfg.PythonServiceURL, timeout)
	}
	if deps.Repository == nil {
		deps.Repository = gormSlideSyncRepository{db: db}
	}
	branch := cfg.SlidesRepoBranch
	if branch == "" {
		branch = defaultGitBranch
	}
	return &SlideService{
		db:         db,
		repoURL:    cfg.SlidesRepoURL,
		branch:     branch,
		repoDir:    cfg.SlidesDir,
		cacheDir:   cfg.SlidesCacheDir,
		gitSyncer:  deps.GitSyncer,
		converter:  deps.Converter,
		repository: deps.Repository,
	}
}

// SlideQuery filters and paginates published slides.
type SlideQuery struct {
	Page     int
	PageSize int
	Tag      string
}

func (s *SlideService) GetSlides(query SlideQuery) (*models.SlideListResponse, error) {
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize < 1 || query.PageSize > 100 {
		query.PageSize = 20
	}
	db := s.db.Model(&models.Slide{}).Where("is_published = ?", true)
	if query.Tag != "" {
		db = db.Where("? = ANY(tags)", query.Tag)
	}
	response := &models.SlideListResponse{
		Slides: []models.SlideListItem{},
		Pagination: models.Pagination{
			Page:     query.Page,
			PageSize: query.PageSize,
		},
	}
	if err := db.Count(&response.Pagination.Total).Error; err != nil {
		return nil, err
	}
	if total := response.Pagination.Total; total > 0 {
		response.Pagination.TotalPages = 1 + int((total-1)/int64(query.PageSize))
	}
	if query.Page > response.Pagination.TotalPages {
		return response, nil
	}
	err := db.Select("id", "slug", "title", "summary", "date", "tags", "page_count", "is_published", "created_at", "updated_at").
		Order("date DESC NULLS LAST, id DESC").Offset((query.Page - 1) * query.PageSize).
		Limit(query.PageSize).Find(&response.Slides).Error
	return response, err
}

func (s *SlideService) GetAllTags() ([]string, error) {
	tags := []string{}
	err := s.db.Raw(`SELECT DISTINCT tag FROM slides
		CROSS JOIN LATERAL unnest(tags) AS slide_tags(tag)
		WHERE is_published AND tag <> '' ORDER BY tag`).Scan(&tags).Error
	return tags, err
}

func (s *SlideService) GetSlideBySlug(slug string) (*models.Slide, error) {
	var slide models.Slide
	if err := s.db.Where("slug = ? AND is_published = ?", slug, true).First(&slide).Error; err != nil {
		return nil, err
	}
	slide.PDFURL = "/api/v1/slides/" + url.PathEscape(slide.Slug) + "/pdf?v=" + slide.FileHash[:min(8, len(slide.FileHash))]
	return &slide, nil
}

// TriggerSync queues a sync and coalesces pushes received during that run.
func (s *SlideService) TriggerSync() {
	s.triggerMutex.Lock()
	defer s.triggerMutex.Unlock()
	s.pendingSync = true
	if s.syncRunning {
		return
	}
	s.syncRunning = true
	go s.runQueuedSyncs()
}

func (s *SlideService) runQueuedSyncs() {
	for s.runQueuedSync() {
	}
}

func (s *SlideService) runQueuedSync() bool {
	s.syncMutex.Lock()
	defer s.syncMutex.Unlock()
	s.triggerMutex.Lock()
	queued := s.pendingSync
	s.pendingSync = false
	s.syncRunning = queued
	s.triggerMutex.Unlock()
	if queued {
		_, _ = s.syncSlidesWithLogging()
	}
	return queued
}

// SyncSlides updates the local checkout, presentation cache and slide records.
func (s *SlideService) SyncSlides() (*SyncResult, error) {
	s.syncMutex.Lock()
	defer s.syncMutex.Unlock()
	return s.syncSlidesWithLogging()
}

func (s *SlideService) syncSlidesWithLogging() (*SyncResult, error) {
	logger.Log.Info().Str("branch", s.branch).Msg("slide sync started")
	result, err := s.syncSlides()
	if err != nil {
		logger.Log.Error().Err(err).Msg("slide sync failed")
		return nil, err
	}
	logger.Log.Info().Int("created", result.Created).Int("updated", result.Updated).
		Int("deleted", result.Deleted).Int("skipped", result.Skipped).
		Int("errors", len(result.Errors)).Msg("slide sync completed")
	return result, nil
}

func (s *SlideService) syncSlides() (*SyncResult, error) {
	repoDir, cacheDir, err := slideDirectories(s.repoDir, s.cacheDir)
	if err != nil {
		return nil, err
	}
	if err := s.gitSyncer.SyncBranch(context.Background(), s.repoURL, s.branch, repoDir); err != nil {
		return nil, fmt.Errorf("sync slide repository: %w", err)
	}
	entries, err := os.ReadDir(repoDir)
	if err != nil {
		return nil, fmt.Errorf("list slide repository: %w", err)
	}
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return nil, fmt.Errorf("create slide cache: %w", err)
	}
	existing, err := s.repository.ListForSync()
	if err != nil {
		return nil, fmt.Errorf("load existing slides: %w", err)
	}
	bySlug := make(map[string]models.Slide, len(existing))
	for _, slide := range existing {
		bySlug[slide.Slug] = slide
	}

	result := &SyncResult{}
	var candidates []models.Slide
	directories := make(map[string]bool)
	parsedDirectories := make(map[string]bool)
	slugCounts := make(map[string]int)
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		directory := entry.Name()
		directories[directory] = true
		slide, err := readSlideSource(repoDir, directory)
		if err != nil {
			recordSlideSyncError(result, directory, err)
			continue
		}
		candidates = append(candidates, slide)
		parsedDirectories[directory] = true
		slugCounts[slide.Slug]++
	}

	syncedSlugs := make(map[string]bool)
	syncedDirectories := make(map[string]bool)
	for _, slide := range candidates {
		directory := slideSourceDirectory(slide.SourceFile)
		if slugCounts[slide.Slug] > 1 {
			recordSlideSyncError(result, directory, fmt.Errorf("duplicate slide slug %q", slide.Slug))
			continue
		}
		previous := bySlug[slide.Slug]
		previousDir := slideSourceDirectory(previous.SourceFile)
		if previousDir != directory && directories[previousDir] && !parsedDirectories[previousDir] {
			recordSlideSyncError(result, directory, fmt.Errorf("slide slug %q is still owned by %q", slide.Slug, previousDir))
			continue
		}
		if err := s.syncSlide(repoDir, cacheDir, &slide, previous, result); err != nil {
			recordSlideSyncError(result, directory, err)
			continue
		}
		syncedSlugs[slide.Slug] = true
		syncedDirectories[directory] = true
	}

	for _, slide := range existing {
		directory := slideSourceDirectory(slide.SourceFile)
		// Keep the last good version of a directory while its replacement fails.
		if syncedSlugs[slide.Slug] || (directories[directory] && !syncedDirectories[directory]) {
			continue
		}
		if err := s.deleteSlide(cacheDir, slide); err != nil {
			recordSlideSyncError(result, directory, fmt.Errorf("delete slide: %w", err))
			continue
		}
		result.Deleted++
	}
	return result, nil
}

func (s *SlideService) syncSlide(repoDir, cacheDir string, slide *models.Slide, previous models.Slide, result *SyncResult) error {
	sourcePath := filepath.Join(repoDir, filepath.FromSlash(slide.SourceFile))
	fileHash, err := hashSlideFile(sourcePath)
	if err != nil {
		return fmt.Errorf("hash source file: %w", err)
	}
	slide.FileHash = fileHash
	slide.ID, slide.CreatedAt = previous.ID, previous.CreatedAt
	cachePath := filepath.Join(cacheDir, slide.PDFPath)
	unchangedPDF := previous.FileHash == slide.FileHash && previous.PDFPath == slide.PDFPath && requireRegularFile(cachePath) == nil
	if unchangedPDF && previous.MetaHash == slide.MetaHash && previous.SourceFile == slide.SourceFile {
		result.Skipped++
		return nil
	}

	if err := s.saveSlide(sourcePath, cachePath, slide, previous, unchangedPDF); err != nil {
		return err
	}
	if previous.ID == 0 {
		result.Created++
	} else {
		result.Updated++
	}
	return nil
}

func (s *SlideService) saveSlide(sourcePath, cachePath string, slide *models.Slide, previous models.Slide, unchangedPDF bool) error {
	save := func() error { return s.repository.SaveSlide(slide) }
	if slideSourceExtension(sourcePath) == ".pdf" {
		file, err := os.Open(sourcePath)
		if err != nil {
			return err
		}
		defer file.Close()
		slide.PageCount, err = sourcePDFPageCount(file, slide.PageCount)
		if err != nil {
			return err
		}
		if unchangedPDF {
			return save()
		}
		return writeSlidePDF(cachePath, file, save)
	}
	if unchangedPDF {
		slide.PageCount = previous.PageCount
		return save()
	}
	pdf, count, err := s.converter.ConvertPPTToPDF(context.Background(), filepath.Base(sourcePath), sourcePath)
	if err != nil {
		return fmt.Errorf("convert slide: %w", err)
	}
	if count < 1 || count > 1<<31-1 || !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return errors.New("slide converter returned an invalid PDF or page count")
	}
	slide.PageCount = count
	return writeSlidePDF(cachePath, bytes.NewReader(pdf), save)
}

func (s *SlideService) deleteSlide(cacheDir string, slide models.Slide) error {
	deleteRecord := func() error { return s.repository.DeleteSlide(slide.ID) }
	if !ValidSlideSlug(slide.Slug) || slide.PDFPath != slide.Slug+".pdf" {
		return deleteRecord()
	}
	return removeSlidePDF(filepath.Join(cacheDir, slide.PDFPath), deleteRecord)
}

func slideSourceDirectory(sourceFile string) string {
	directory, _, _ := strings.Cut(sourceFile, "/")
	return directory
}

func recordSlideSyncError(result *SyncResult, directory string, err error) {
	result.Errors = append(result.Errors, fmt.Sprintf("%s: %v", directory, err))
	logger.Log.Error().Err(err).Str("directory", directory).Msg("failed to sync slide directory")
}

type slideYAML struct {
	Title     string   `yaml:"title"`
	Summary   string   `yaml:"summary"`
	Date      string   `yaml:"date"`
	Tags      []string `yaml:"tags"`
	Published *bool    `yaml:"published"`
	Slug      string   `yaml:"slug"`
	File      string   `yaml:"file"`
	PageCount int      `yaml:"pageCount"`
}

// ValidSlideSlug reports whether the slug is an unambiguous route and cache name.
func ValidSlideSlug(slug string) bool {
	return validSlideBasename(slug) && !strings.HasPrefix(slug, ".") && slug != "tags"
}

func validSlideBasename(name string) bool {
	return name != "" && name != "." && name != ".." && filepath.Base(name) == name &&
		!strings.ContainsAny(name, `/\`) && strings.IndexFunc(name, unicode.IsControl) < 0
}

func slideSourceExtension(name string) string {
	return strings.ToLower(filepath.Ext(name))
}

func supportedSlideFile(name string) bool {
	switch slideSourceExtension(name) {
	case ".pptx", ".ppt", ".pdf":
		return true
	default:
		return false
	}
}

func readSlideSource(repoDir, directory string) (models.Slide, error) {
	dir := filepath.Join(repoDir, directory)
	metaPath := filepath.Join(dir, "slide.yaml")
	if err := requireRegularFile(metaPath); err != nil {
		return models.Slide{}, fmt.Errorf("inspect slide.yaml: %w", err)
	}
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return models.Slide{}, fmt.Errorf("read slide.yaml: %w", err)
	}
	var meta slideYAML
	if err := yaml.Unmarshal(data, &meta); err != nil {
		return models.Slide{}, fmt.Errorf("parse slide.yaml: %w", err)
	}
	slug := meta.Slug
	if slug == "" {
		slug = directory
	}
	if !ValidSlideSlug(slug) {
		return models.Slide{}, fmt.Errorf("invalid slide slug %q", slug)
	}
	title := strings.TrimSpace(meta.Title)
	if title == "" {
		return models.Slide{}, errors.New("slide.yaml requires a title")
	}
	date, err := parseSlideDate(strings.TrimSpace(meta.Date))
	if err != nil {
		return models.Slide{}, err
	}
	file, err := resolveSlideFile(dir, meta.File)
	if err != nil {
		return models.Slide{}, err
	}
	if meta.PageCount < 0 || meta.PageCount > 1<<31-1 {
		return models.Slide{}, errors.New("slide.yaml has an invalid pageCount")
	}
	return models.Slide{
		SlideListItem: models.SlideListItem{
			Slug:        slug,
			Title:       title,
			Summary:     strings.TrimSpace(meta.Summary),
			Date:        date,
			Tags:        slideTags(meta.Tags),
			PageCount:   meta.PageCount,
			IsPublished: meta.Published == nil || *meta.Published,
		},
		SourceFile: filepath.ToSlash(filepath.Join(directory, file)),
		MetaHash:   fmt.Sprintf("%x", sha256.Sum256(data)),
		PDFPath:    slug + ".pdf",
	}, nil
}

func parseSlideDate(date string) (*time.Time, error) {
	if date == "" {
		return nil, nil
	}
	for _, format := range []string{time.DateOnly, time.RFC3339, time.DateTime} {
		if value, err := time.Parse(format, date); err == nil {
			return &value, nil
		}
	}
	return nil, fmt.Errorf("invalid slide date %q", date)
}

func slideTags(values []string) pq.StringArray {
	tags := make(pq.StringArray, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, tag := range values {
		tag = strings.TrimSpace(tag)
		if tag != "" && !seen[tag] {
			tags = append(tags, tag)
			seen[tag] = true
		}
	}
	return tags
}

func resolveSlideFile(dir, requested string) (string, error) {
	if requested != "" {
		if !validSlideBasename(requested) || !supportedSlideFile(requested) {
			return "", fmt.Errorf("invalid slide file %q", requested)
		}
		if err := requireRegularFile(filepath.Join(dir, requested)); err != nil {
			return "", fmt.Errorf("inspect slide file: %w", err)
		}
		return requested, nil
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("list slide files: %w", err)
	}
	var name string
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !supportedSlideFile(entry.Name()) {
			continue
		}
		if name != "" {
			return "", errors.New("multiple slide files, specify file in slide.yaml")
		}
		name = entry.Name()
	}
	if name == "" || !validSlideBasename(name) {
		return "", errors.New("no supported slide file")
	}
	return name, nil
}

func requireRegularFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", filepath.Base(path))
	}
	return nil
}

func hashSlideFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func slideDirectories(repoDir, cacheDir string) (string, string, error) {
	repo, err := canonicalSlidePath(repoDir)
	if err != nil {
		return "", "", fmt.Errorf("resolve slide repository directory: %w", err)
	}
	cache, err := canonicalSlidePath(cacheDir)
	if err != nil {
		return "", "", fmt.Errorf("resolve slide cache directory: %w", err)
	}
	if dirContains(repo, cache) || dirContains(cache, repo) {
		return "", "", errors.New("slide repository and cache directories must be separate")
	}
	return repo, cache, nil
}

// Resolve any existing symlinks even before the two directories are created.
func canonicalSlidePath(path string) (string, error) {
	if path == "" {
		return "", errors.New("directory is empty")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	for prefix := absolute; ; prefix = filepath.Dir(prefix) {
		resolved, err := filepath.EvalSymlinks(prefix)
		if err == nil {
			suffix, relErr := filepath.Rel(prefix, absolute)
			return filepath.Join(resolved, suffix), relErr
		}
		if !errors.Is(err, os.ErrNotExist) || prefix == filepath.Dir(prefix) {
			return "", err
		}
	}
}

func dirContains(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func sourcePDFPageCount(file *os.File, declared int) (count int, err error) {
	if declared > 0 {
		var signature [5]byte
		if _, err := file.ReadAt(signature[:], 0); err != nil || string(signature[:]) != "%PDF-" {
			return 0, errors.New("invalid source PDF")
		}
		return declared, nil
	}
	info, err := file.Stat()
	if err != nil {
		return 0, err
	}
	// The parser can panic on damaged cross-reference tables.
	defer func() {
		if failure := recover(); failure != nil {
			count, err = 0, fmt.Errorf("read source PDF: %v", failure)
		}
	}()
	reader, err := pdf.NewReader(file, info.Size())
	if err != nil {
		return 0, fmt.Errorf("read source PDF: %w", err)
	}
	if count := reader.NumPage(); count > 0 && count <= 1<<31-1 {
		return count, nil
	}
	return 0, errors.New("source PDF does not report a valid page count")
}

func writeSlidePDF(path string, pdf io.Reader, save func() error) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".slide-*.pdf")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	_, copyErr := io.Copy(temporary, pdf)
	if err := errors.Join(copyErr, temporary.Close()); err != nil {
		return err
	}

	// Keep the previous inode available for rollback if the metadata update fails.
	var backup string
	info, err := os.Lstat(path)
	if err == nil && info.Mode().IsRegular() {
		backup = temporary.Name() + ".previous"
		if err := os.Link(path, backup); err != nil {
			return fmt.Errorf("keep previous slide PDF: %w", err)
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(temporary.Name(), path); err != nil {
		if backup != "" {
			_ = os.Remove(backup)
		}
		return err
	}
	if err := save(); err != nil {
		if backup != "" {
			return errors.Join(err, os.Rename(backup, path))
		}
		return errors.Join(err, os.Remove(path))
	}
	if backup != "" {
		_ = os.Remove(backup)
	}
	return nil
}

func removeSlidePDF(path string, deleteRecord func() error) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return deleteRecord()
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		return errors.New("slide PDF cache path is a directory")
	}
	staged, err := os.CreateTemp(filepath.Dir(path), ".slide-deleted-*")
	if err != nil {
		return err
	}
	if err := staged.Close(); err != nil {
		_ = os.Remove(staged.Name())
		return err
	}
	if err := os.Rename(path, staged.Name()); err != nil {
		_ = os.Remove(staged.Name())
		return err
	}
	if err := deleteRecord(); err != nil {
		return errors.Join(err, os.Rename(staged.Name(), path))
	}
	return os.Remove(staged.Name())
}

type gormSlideSyncRepository struct{ db *gorm.DB }

func (r gormSlideSyncRepository) ListForSync() ([]models.Slide, error) {
	var slides []models.Slide
	err := r.db.Find(&slides).Error
	return slides, err
}

func (r gormSlideSyncRepository) SaveSlide(slide *models.Slide) error {
	return r.db.Save(slide).Error
}

func (r gormSlideSyncRepository) DeleteSlide(id uint) error {
	return r.db.Delete(&models.Slide{}, id).Error
}
