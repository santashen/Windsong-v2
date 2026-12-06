package models

import (
	"time"

	"github.com/lib/pq"
)

// Slide is a presentation synced from the content repository.
type Slide struct {
	SlideListItem `gorm:"embedded"`
	SourceFile    string `gorm:"not null" json:"-"`
	MetaHash      string `gorm:"size:64;not null" json:"-"`
	FileHash      string `gorm:"size:64;not null" json:"-"`
	PDFPath       string `gorm:"not null" json:"-"`
	PDFURL        string `gorm:"-" json:"pdfUrl"`
}

// SlideListItem contains the published metadata shown on a card.
type SlideListItem struct {
	ID          uint           `gorm:"primaryKey" json:"id"`
	Slug        string         `gorm:"uniqueIndex;not null" json:"slug"`
	Title       string         `gorm:"not null" json:"title"`
	Summary     string         `json:"summary"`
	Date        *time.Time     `gorm:"index" json:"date"`
	Tags        pq.StringArray `gorm:"type:text[]" json:"tags" swaggertype:"array,string"`
	PageCount   int            `gorm:"not null" json:"pageCount"`
	IsPublished bool           `gorm:"not null;index" json:"isPublished"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
}

// SlideListResponse contains a page of slides matching the requested filter.
type SlideListResponse struct {
	Slides     []SlideListItem `json:"slides"`
	Pagination Pagination      `json:"pagination"`
}
