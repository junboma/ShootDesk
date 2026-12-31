package main

import (
	"net/http"
	"strings"
)

// This adapter owns the read purpose of independent endpoints. New tools do
// not have to know where the server's first full business snapshot occurs.
// Their own handlers retain authorization, validation and mutation policy.
func (a *App) serveIndependentEndpoint(w http.ResponseWriter, r *http.Request, route string) bool {
	auth := strings.HasPrefix(route, "/api/auth/")
	maps := strings.HasPrefix(route, "/api/maps/")
	retiredFeishu := route == "/api/feishu-app/status" || route == "/api/feishu-app/test"
	staffSettings := r.Method == "GET" && route == "/api/staff" && r.URL.Query().Get("kind") == "settings"
	if !auth && !maps && !staffSettings && !retiredFeishu && !(r.Method == "GET" && (route == "/api/revision" || route == "/api/gallery-roots" || route == "/api/notifications/jobs" || strings.HasPrefix(route, "/api/weather/"))) {
		return false
	}
	var st State
	var err error
	if maps || staffSettings {
		st, err = a.Store.configuredToolSnapshot()
	} else {
		st, err = a.Store.revisionSnapshot()
	}
	must(err)
	if auth {
		a.authEndpoint(w, r, route, st)
		return true
	}
	u := a.user(st, r)
	switch {
	case staffSettings:
		send(w, 200, a.staffSettingsView(st, u))
	case maps:
		a.mapsEndpoint(w, r, st, u, route)
	case route == "/api/revision":
		send(w, 200, M{"revision": st.Revision})
	case route == "/api/gallery-roots":
		requireAdmin(u)
		if a.DevUser != "" {
			send(w, 200, M{"paths": []string{}, "local": true})
		} else {
			paths := a.galleryRootChoices(u)
			send(w, 200, M{"paths": paths, "labels": a.semanticPathLabels(paths), "local": false})
		}
	case route == "/api/notifications/jobs":
		send(w, 200, a.notificationJobs(u, r.URL.Query()))
	case retiredFeishu:
		requireAdmin(u)
		fail(410, "测试卡片功能已移除，请刷新页面，在飞书功能与管理中启用正式协作")
	default:
		a.weatherEndpoint(w, r, route)
	}
	return true
}
