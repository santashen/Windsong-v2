package services

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestPythonSlideConverterUsesMultipartAndPageHeader(t *testing.T) {
	const filename = "an example.pptx"
	const deck = "power point content"
	path := putSlideFile(t, t.TempDir(), "", filename, deck)
	const pdf = "%PDF-1.7 mock slides"
	client := NewPythonServiceClient("http://python.example.test/", 180)
	client.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		defer req.Body.Close()
		if req.Method != http.MethodPost || req.URL.Path != "/api/slides/convert" || req.ContentLength <= int64(len(deck)) {
			t.Fatalf("conversion request = %s %s (%d bytes)", req.Method, req.URL, req.ContentLength)
		}
		reader, err := req.MultipartReader()
		if err != nil {
			t.Fatal(err)
		}
		part, err := reader.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		defer part.Close()
		data, err := io.ReadAll(part)
		if err != nil || part.FormName() != "file" || part.FileName() != filename || string(data) != deck {
			t.Fatalf("form part = %q %q %q, err = %v", part.FormName(), part.FileName(), data, err)
		}
		if _, err := reader.NextPart(); !errors.Is(err, io.EOF) {
			t.Fatalf("read form boundary: %v", err)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/pdf"}, "X-Slide-Page-Count": {"24"}},
			Body:       io.NopCloser(strings.NewReader(pdf)),
		}, nil
	})
	data, count, err := client.ConvertPPTToPDF(context.Background(), filename, path)
	if err != nil || count != 24 || string(data) != pdf {
		t.Fatalf("conversion output = %q, pages = %d, err = %v", data, count, err)
	}
}

func TestPythonSlideConverterRejectsTimeoutAndInvalidHeaders(t *testing.T) {
	path := putSlideFile(t, t.TempDir(), "", "source.ppt", "contents")
	for _, status := range []int{http.StatusOK, http.StatusGatewayTimeout} {
		client := NewPythonServiceClient("http://python.example.test", 180)
		client.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
			_ = req.Body.Close()
			return &http.Response{
				StatusCode: status,
				Header:     http.Header{"Content-Type": {"application/pdf"}},
				Body:       io.NopCloser(strings.NewReader("%PDF-1.7")),
			}, nil
		})
		_, count, err := client.ConvertPPTToPDF(context.Background(), "source.ppt", path)
		if err == nil || count != 0 || errors.Is(err, ErrPythonServiceTimeout) != (status == http.StatusGatewayTimeout) {
			t.Fatalf("response status = %d, count = %d, err = %v", status, count, err)
		}
	}
}
