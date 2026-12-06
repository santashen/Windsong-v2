package handlers

import (
	"net/http"
	"net/http/httptest"
)

func performRequest(router http.Handler, method, path string, headers http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if headers != nil {
		req.Header = headers.Clone()
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	return response
}
