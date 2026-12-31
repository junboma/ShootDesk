package main

import (
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestPathLabelsDoNotBlockAuthorizedDirectorySelection(t *testing.T) {
	root := t.TempDir()
	for _, value := range []any{
		"unavailable",
		M{"result": []any{"display-name"}},
		M{"result": []any{M{"path": root, "semanticPath": ""}}},
	} {
		a := &App{FileAPI: func(method string, data M) any { return value }}
		var labels map[string]string
		if err := catch(func() { labels = a.semanticPathLabels([]string{root}) }); err != nil {
			t.Fatalf("optional display conversion blocked root selection: %T", err)
		}
		if labels[root] == "" {
			t.Fatal("missing fallback label")
		}
		if labels[root] != filepath.Base(root) && labels[root] != "已授权客片目录" {
			t.Fatal("unexpected fallback label")
		}
	}
}

func TestPathLabelsSkipEmptyRequestsAndKeepSemanticNames(t *testing.T) {
	called := false
	a := &App{FileAPI: func(method string, data M) any { called = true; return nil }}
	eq(t, a.semanticPathLabels(nil), map[string]string{})
	if called {
		t.Fatal("empty path list must not call convertPath")
	}
	root := t.TempDir()
	a.FileAPI = func(method string, data M) any {
		return M{"result": []any{M{"path": root, "semanticPath": "存储空间2 / Shootdesk"}}}
	}
	eq(t, a.semanticPathLabels([]string{root})[root], "存储空间2 / Shootdesk")
}

func TestAuthorizedRootSelectionSurvivesDisplayAPIShapeChange(t *testing.T) {
	t.Setenv("TRIM_DATA_SHARE_PATHS", "")
	t.Setenv("TRIM_DATA_ACCESSIBLE_PATHS", "")
	f := newFixture(t)
	root := t.TempDir()
	var granted atomic.Bool
	granted.Store(true)
	f.app.FileAPI = func(method string, data M) any {
		switch method {
		case "trim.file.getSharedAccessibleFolders":
			if granted.Load() {
				return M{"paths": []any{root}}
			}
			return M{"paths": []any{}}
		case "trim.file.convertPath":
			return M{"result": []any{"unexpected-display-format"}}
		case "trim.file.checkUserACL":
			rows := []any{}
			for _, path := range arr(data["path"]) {
				rows = append(rows, M{"path": path, "readable": true})
			}
			return rows
		}
		t.Error("unexpected file method", method)
		return nil
	}
	headers := map[string]string{"X-Trim-Userid": "1000"}
	response := f.req("admin", "gallery-roots", "GET", nil, headers)
	f.status(response, 200)
	if s(obj(response.body["labels"]), root) == "" {
		t.Fatal("missing usable display label")
	}
	f.status(f.req("admin", "settings", "PATCH", M{"galleryRoot": root}, headers), 200)
	eq(t, s(f.snapshot().Settings, "galleryRoot"), root)
	granted.Store(false)
	f.status(f.req("admin", "gallery", "GET", nil, headers), 403)
}
