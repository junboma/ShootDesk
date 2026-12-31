package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

// Exercise the real transaction interface, including state reads, validation,
// persistence and queues. Network delivery is outside the measured path.
func businessChangeBenchmarkStore(b *testing.B) (*Store, State) {
	b.Helper()
	store, err := openStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { store.db.Close() })
	st, err := store.snapshot()
	if err != nil {
		b.Fatal(err)
	}
	st, err = store.change(fmt.Sprint(st.Revision), func(draft *State) {
		for i := 0; i < 3000; i++ {
			draft.Customers = append(draft.Customers, M{"id": fmt.Sprint("c", i), "name": "Synthetic client", "notes": strings.Repeat("history ", 32)})
			draft.StaffWorkflows = append(draft.StaffWorkflows, M{"id": fmt.Sprint("w", i), "kind": "audit", "reason": "Synthetic history"})
		}
	})
	if err != nil {
		b.Fatal(err)
	}
	return store, st
}

func BenchmarkBusinessChangeSettings(b *testing.B) {
	store, st := businessChangeBenchmarkStore(b)
	a := &App{Store: store, testIdentity: true}
	user := User{UID: "admin", Role: "admin", Username: "admin"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		result, err := a.applyWebChange(webChange{revision: fmt.Sprint(st.Revision), actor: user, route: "/api/settings", method: "PATCH", payload: M{"studioName": fmt.Sprint("Synthetic ", i)}})
		if err != nil {
			b.Fatal(err)
		}
		st.Revision = result.revision
	}
}

func BenchmarkBusinessChangeHTTPSettings(b *testing.B) {
	store, st := businessChangeBenchmarkStore(b)
	a := &App{Store: store, testIdentity: true}
	handler := a.private()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := httptest.NewRequest("PATCH", prefix+"/api/settings", strings.NewReader(fmt.Sprintf(`{"studioName":"Synthetic %d"}`, i)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-LumotionFlow-Request", "1")
		r.Header.Set("X-Trim-Userid", "admin")
		r.Header.Set("X-Trim-Username", "admin")
		r.Header.Set("X-Trim-Isadmin", "true")
		r.Header.Set("If-Match", fmt.Sprint(st.Revision))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != 200 {
			b.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
		}
		var result M
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			b.Fatal(err)
		}
		st.Revision = n(result, "revision")
	}
}
