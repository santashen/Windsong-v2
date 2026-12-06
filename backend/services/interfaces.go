package services

import (
	"context"
	"net/http"

	"windsong/models"
)

// HTTPClient abstracts HTTP calls for testing
type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// GitSyncer abstracts git operations for testing
type GitSyncer interface {
	Sync(repoURL, postsDir string) error
}

// BranchGitSyncer checks out a specific branch of a content repository.
type BranchGitSyncer interface {
	SyncBranch(ctx context.Context, repoURL, branch, dir string) error
}

// SlideConverter renders a PowerPoint file using the internal conversion service.
type SlideConverter interface {
	ConvertPPTToPDF(ctx context.Context, filename, filePath string) ([]byte, int, error)
}

// SlideSyncRepository stores the published state and source fingerprint of each slide.
type SlideSyncRepository interface {
	ListForSync() ([]models.Slide, error)
	SaveSlide(slide *models.Slide) error
	DeleteSlide(id uint) error
}

// RSSPostRepository abstracts the post query used to build the RSS feed.
type RSSPostRepository interface {
	ListPublishedPosts(limit int) ([]models.Post, error)
}
