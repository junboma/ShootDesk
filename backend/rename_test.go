package main

import (
	"net/http/httptest"
	"testing"
)

func TestOnlyLumotionFlowGateway(t *testing.T) {
	f := newFixture(t)
	for _, method := range []string{"GET", "POST"} {
		for _, path := range []string{"/app/shiguang", "/app/shootdesk", "/app/shootdesk/api/state"} {
			w := httptest.NewRecorder()
			f.app.private().ServeHTTP(w, httptest.NewRequest(method, path, nil))
			eq(t, w.Code, 404)
		}
	}
}
func TestCurrentGalleryInternals(t *testing.T) {
	if !isGalleryInternal(".lumotionflow-trash") || !isGalleryInternal(".shootdesk-trash") || isGalleryInternal("lumotionflow-photo.jpg") {
		t.Fatal("invalid internal path classification")
	}
}
