package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

var ErrPythonServiceTimeout = errors.New("Python service request timed out")

const maxPowerPointBytes = 100 << 20

// PhotoMetadataImportRequest is the raw text submitted by the administrator.
type PhotoMetadataImportRequest struct {
	Content string `json:"content" binding:"required,max=30000"`
}

// PhotoMetadataImportItem is one parsed photo draft returned by the Python service.
type PhotoMetadataImportItem struct {
	Index            int      `json:"index"`
	Status           string   `json:"status"`
	URL              string   `json:"url"`
	Thumbnail        string   `json:"thumbnail"`
	Title            string   `json:"title"`
	Description      string   `json:"description"`
	Date             string   `json:"date"`
	Location         string   `json:"location"`
	City             string   `json:"city"`
	Country          string   `json:"country"`
	Tags             []string `json:"tags"`
	AspectRatio      string   `json:"aspectRatio"`
	Warnings         []string `json:"warnings"`
	MissingFields    []string `json:"missingFields"`
	Existing         bool     `json:"existing"`
	DuplicateInBatch bool     `json:"duplicateInBatch"`
}

// PhotoMetadataImportResponse is the stable contract exposed by the Go API.
type PhotoMetadataImportResponse struct {
	Items []PhotoMetadataImportItem `json:"items"`
}

// PythonServiceClient calls the internal Python service.
type PythonServiceClient struct {
	baseURL string
	client  *http.Client
}

func NewPythonServiceClient(baseURL string, timeoutSeconds int) *PythonServiceClient {
	if timeoutSeconds < 1 {
		timeoutSeconds = 120
	}
	return &PythonServiceClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		client:  &http.Client{Timeout: time.Duration(timeoutSeconds) * time.Second},
	}
}

func (c *PythonServiceClient) ParsePhotoMetadata(ctx context.Context, request PhotoMetadataImportRequest) (*PhotoMetadataImportResponse, error) {
	body, err := json.Marshal(request)
	if err != nil {
		return nil, fmt.Errorf("marshal AI request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/photo-metadata/parse", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create AI request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.client.Do(req)
	if err != nil {
		var networkError net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkError) && networkError.Timeout()) {
			return nil, fmt.Errorf("%w: %v", ErrPythonServiceTimeout, err)
		}
		return nil, fmt.Errorf("call Python service: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		if resp.StatusCode == http.StatusGatewayTimeout {
			return nil, fmt.Errorf("%w: %s", ErrPythonServiceTimeout, strings.TrimSpace(string(body)))
		}
		return nil, fmt.Errorf("Python service returned status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}

	var result PhotoMetadataImportResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode Python service response: %w", err)
	}
	return &result, nil
}

// ConvertPPTToPDF uploads a presentation and reads the generated PDF and page count.
func (c *PythonServiceClient) ConvertPPTToPDF(ctx context.Context, filename, filePath string) ([]byte, int, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, 0, fmt.Errorf("open PowerPoint file: %w", err)
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil {
		return nil, 0, fmt.Errorf("stat PowerPoint file: %w", err)
	}
	if stat.Size() > maxPowerPointBytes {
		return nil, 0, errors.New("PowerPoint file exceeds 100 MiB")
	}

	// Buffer the form framing and stream the presentation directly from disk.
	var framing bytes.Buffer
	form := multipart.NewWriter(&framing)
	if _, err := form.CreateFormFile("file", filename); err != nil {
		return nil, 0, fmt.Errorf("create slide upload part: %w", err)
	}
	headerLength := framing.Len()
	if err := form.Close(); err != nil {
		return nil, 0, fmt.Errorf("close slide upload form: %w", err)
	}
	data := framing.Bytes()
	body := io.MultiReader(bytes.NewReader(data[:headerLength]), file, bytes.NewReader(data[headerLength:]))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/slides/convert", body)
	if err != nil {
		return nil, 0, fmt.Errorf("create slide conversion request: %w", err)
	}
	req.ContentLength = int64(len(data)) + stat.Size()
	req.Header.Set("Content-Type", form.FormDataContentType())

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("call slide conversion service: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		message, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		if resp.StatusCode == http.StatusGatewayTimeout {
			return nil, 0, fmt.Errorf("%w: %s", ErrPythonServiceTimeout, strings.TrimSpace(string(message)))
		}
		return nil, 0, fmt.Errorf("slide conversion service returned %d: %s", resp.StatusCode, strings.TrimSpace(string(message)))
	}

	mediaType, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/pdf" {
		return nil, 0, errors.New("slide conversion service did not return a PDF content type")
	}
	pageCount, err := strconv.ParseInt(resp.Header.Get("X-Slide-Page-Count"), 10, 32)
	if err != nil || pageCount < 1 {
		return nil, 0, errors.New("slide conversion service did not return a valid page count")
	}
	data, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, 0, fmt.Errorf("read converted PDF: %w", err)
	}
	if !bytes.HasPrefix(data, []byte("%PDF-")) {
		return nil, 0, errors.New("slide conversion service returned an invalid PDF")
	}
	return data, int(pageCount), nil
}
