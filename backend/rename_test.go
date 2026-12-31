package main

import (
	"net/http/httptest"
	"testing"
)

func TestOnlyShootDeskGateway(t *testing.T) {
	f := newFixture(t)
	for _, method := range []string{"GET", "POST"} {
		w := httptest.NewRecorder()
		f.app.private().ServeHTTP(w, httptest.NewRequest(method, "/app/shiguang", nil))
		eq(t, w.Code, 404)
	}
}
func TestCurrentGalleryInternals(t *testing.T) {
	if !isGalleryInternal(".shootdesk-trash") || isGalleryInternal("shootdesk-photo.jpg") {
		t.Fatal("invalid internal path classification")
	}
}
