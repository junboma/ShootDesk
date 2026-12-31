package main

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCardPickerAndMapDiagnosticModulesAreServed(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"shoot-card.js", "control-pickers.js", "map-errors.js"} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", prefix+"/"+name, nil)
		f.app.private().ServeHTTP(w, r)
		eq(t, w.Code, 200)
		if !strings.Contains(w.Header().Get("Content-Type"), "javascript") {
			t.Fatal("module MIME is invalid", name)
		}
	}
}
