package main

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"sync"
	"time"
)

const sessionCookie = "lumotionflow_session"
const passwordRounds = 600000

type authLimiter struct {
	mu      sync.Mutex
	since   time.Time
	count   int
	workers chan struct{}
}

func (a *App) authWork() func() {
	a.Auth.mu.Lock()
	if time.Since(a.Auth.since) > time.Minute {
		a.Auth.since = time.Now()
		a.Auth.count = 0
	}
	a.Auth.count++
	if a.Auth.workers == nil {
		a.Auth.workers = make(chan struct{}, 2)
	}
	workers := a.Auth.workers
	allowed := a.Auth.count <= 40
	a.Auth.mu.Unlock()
	if !allowed {
		fail(429, "尝试过于频繁，请稍后重试")
	}
	select {
	case workers <- struct{}{}:
		return func() { <-workers }
	default:
		fail(429, "登录服务繁忙，请稍后重试")
	}
	return nil
}
func accountName(v any) string {
	name := strings.ToLower(txt(v, 64, true))
	if !match(`^[a-z0-9][a-z0-9_.@-]{2,63}$`, name) {
		fail(400, "账号使用 3–64 位字母、数字、点、下划线、@ 或短横线")
	}
	return name
}
func newPassword(v any) string {
	password, ok := v.(string)
	if !ok || len([]rune(password)) < 8 || len(password) > 256 {
		fail(400, "密码至少 8 个字符，最多 256 字节")
	}
	return password
}
func hashPassword(password string) string {
	salt := randomID(16)
	key, e := pbkdf2.Key(sha256.New, password, []byte(salt), passwordRounds, 32)
	must(e)
	return salt + ":" + hex.EncodeToString(key)
}
func validPassword(password, encoded string) bool {
	parts := strings.Split(encoded, ":")
	if len(parts) != 2 || len(parts[0]) != 32 || len(parts[1]) != 64 {
		return false
	}
	expected, e := hex.DecodeString(parts[1])
	if e != nil {
		return false
	}
	key, e := pbkdf2.Key(sha256.New, password, []byte(parts[0]), passwordRounds, 32)
	return e == nil && subtle.ConstantTimeCompare(key, expected) == 1
}
func tokenHash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}
func accountIdentity(st State, id, username, uid string, version int) User {
	m := find(st.Members, id)
	if m == nil || !yes(m, "active") {
		fail(401, "账号已停用或人员不存在，请联系管理员")
	}
	return User{UID: uid, Username: username, Name: s(m, "name"), MemberID: id, Role: s(m, "role"), WorkRoles: memberWorkRoles(m), BusinessAccess: memberBusinessPermission(m), AuthVersion: version}
}
func (a *App) accountUser(st State, r *http.Request) User {
	cookie, e := r.Cookie(sessionCookie)
	if e != nil || !match(`^[a-f0-9]{64}$`, cookie.Value) {
		fail(401, "请登录拍摄档期")
	}
	var id, username string
	var version int
	e = a.Store.db.QueryRow(`SELECT a.member_id,a.username,a.version FROM app_sessions s JOIN app_accounts a ON a.member_id=s.member_id AND a.version=s.version WHERE s.token_hash=? AND s.expires_at>? AND a.enabled=1`, tokenHash(cookie.Value), time.Now().Unix()).Scan(&id, &username, &version)
	if e == sql.ErrNoRows {
		fail(401, "登录已过期，请重新登录")
	}
	must(e)
	u := accountIdentity(st, id, username, r.Header.Get("X-Trim-Userid"), version)
	u.SessionHash = tokenHash(cookie.Value)
	return u
}
func (a *App) authorizedInTx(st State, u User, tx *sql.Tx) User {
	if a.testIdentity {
		return identity(st, u.UID, u.Username, u.Role == "admin")
	}
	var username string
	var version int
	e := tx.QueryRow(`SELECT a.username,a.version FROM app_accounts a
		JOIN app_sessions s ON s.member_id=a.member_id AND s.version=a.version
		WHERE a.member_id=? AND a.enabled=1 AND s.token_hash=? AND s.expires_at>?`, memberID(u), u.SessionHash, time.Now().Unix()).Scan(&username, &version)
	if e == sql.ErrNoRows || version != u.AuthVersion {
		fail(401, "账号状态已变更，请重新登录")
	}
	must(e)
	return accountIdentity(st, memberID(u), username, u.UID, version)
}
func authBody(w http.ResponseWriter, r *http.Request) M {
	if r.Method != "POST" {
		fail(405, "请求方法不支持")
	}
	if r.Header.Get("X-LumotionFlow-Request") != "1" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		fail(403, "请求来源不受信任")
	}
	typ, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if e != nil || typ != "application/json" {
		fail(415, "请使用 JSON 请求")
	}
	raw, e := io.ReadAll(http.MaxBytesReader(w, r.Body, 8192))
	if e != nil {
		fail(413, "请求过大")
	}
	var b M
	if json.Unmarshal(raw, &b) != nil || b == nil {
		fail(400, "JSON 格式不正确")
	}
	return b
}
func (a *App) setSession(w http.ResponseWriter, r *http.Request, id string, version int) {
	token := randomID(32)
	expires := time.Now().Add(12 * time.Hour)
	_, e := a.Store.db.Exec("DELETE FROM app_sessions WHERE expires_at<=?", time.Now().Unix())
	must(e)
	// Retain at most ten sessions per account, including the new session.
	_, e = a.Store.db.Exec("DELETE FROM app_sessions WHERE token_hash IN (SELECT token_hash FROM app_sessions WHERE member_id=? ORDER BY expires_at DESC LIMIT -1 OFFSET 9)", id)
	must(e)
	_, e = a.Store.db.Exec("INSERT INTO app_sessions(token_hash,member_id,version,expires_at) VALUES(?,?,?,?)", tokenHash(token), id, version, expires.Unix())
	must(e)
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: prefix, Expires: expires, MaxAge: 43200, HttpOnly: true, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteLaxMode})
}
func (a *App) authEndpoint(w http.ResponseWriter, r *http.Request, route string, st State) {
	if route == "/api/auth/status" && r.Method == "GET" {
		var count int
		must(a.Store.db.QueryRow("SELECT count(*) FROM app_accounts").Scan(&count))
		// Status exposes only bootstrap state, never personnel or business records.
		send(w, 200, M{"setupRequired": count == 0, "existingData": len(st.Members) > 0, "canSetup": a.DevUser != "" || r.Header.Get("X-Trim-Isadmin") == "true", "revision": st.Revision})
		return
	}
	b := authBody(w, r)
	if route == "/api/auth/logout" {
		if c, e := r.Cookie(sessionCookie); e == nil {
			_, e = a.Store.db.Exec("DELETE FROM app_sessions WHERE token_hash=?", tokenHash(c.Value))
			must(e)
		}
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: prefix, MaxAge: -1, HttpOnly: true, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteLaxMode})
		send(w, 200, M{"ok": true})
		return
	}
	if route != "/api/auth/setup" && route != "/api/auth/login" {
		fail(404, "接口不存在")
	}
	release := a.authWork()
	defer release()
	username := accountName(b["username"])
	if route == "/api/auth/setup" {
		if a.DevUser == "" && r.Header.Get("X-Trim-Isadmin") != "true" {
			fail(403, "首次初始化请由 NAS 管理员从飞牛桌面或客户端打开应用完成")
		}
		password := newPassword(b["password"])
		name := txt(b["name"], 40, true)
		encoded := hashPassword(password)
		id := randomID(16)
		_, e := a.Store.changeTx(fmt.Sprint(st.Revision), func(draft *State, tx *sql.Tx) {
			var count int
			must(tx.QueryRow("SELECT count(*) FROM app_accounts").Scan(&count))
			if count != 0 {
				fail(409, "管理员已创建，请登录")
			}
			now := time.Now().UTC().Format(time.RFC3339Nano)
			m := merge(memberInput(M{"username": "person_" + id, "name": name, "role": "admin", "active": true, "businessAccess": true, "workRoles": def(b, "workRoles", []any{}), "availability": M{"mode": "dates"}}), M{"id": id, "createdAt": now, "updatedAt": now})
			draft.Members = append(draft.Members, m)
			_, err := tx.Exec("INSERT INTO app_accounts(member_id,username,password_hash) VALUES(?,?,?)", id, username, encoded)
			must(err)
		})
		must(e)
		a.setSession(w, r, id, 1)
		send(w, 200, M{"ok": true})
		return
	}
	password, ok := b["password"].(string)
	if !ok || len(password) > 256 {
		fail(401, "账号或密码不正确")
	}
	var id, encoded string
	var enabled, version int
	e := a.Store.db.QueryRow("SELECT member_id,password_hash,enabled,version FROM app_accounts WHERE username=?", username).Scan(&id, &encoded, &enabled, &version)
	if e != nil && e != sql.ErrNoRows {
		must(e)
	}
	if e == sql.ErrNoRows {
		encoded = strings.Repeat("0", 32) + ":" + strings.Repeat("0", 64)
	}
	correct := validPassword(password, encoded)
	if !correct || enabled != 1 || find(st.Members, id) == nil || !yes(find(st.Members, id), "active") {
		fail(401, "账号或密码不正确")
	}
	a.setSession(w, r, id, version)
	send(w, 200, M{"ok": true})
}
func (a *App) annotateAccounts(out M, u User) {
	if a.testIdentity {
		return
	}
	rows, e := a.Store.db.Query("SELECT member_id,username,enabled FROM app_accounts")
	must(e)
	defer rows.Close()
	accounts := map[string]M{}
	for rows.Next() {
		var id, name string
		var enabled int
		must(rows.Scan(&id, &name, &enabled))
		accounts[id] = M{"username": name, "enabled": enabled == 1}
	}
	must(rows.Err())
	for _, m := range out["members"].([]M) {
		id := s(m, "id")
		m["hasAccount"] = accounts[id] != nil
		if u.Role == "admin" || memberID(u) == id {
			m["account"] = accounts[id]
		}
	}
}
func (a *App) ensureAccountAdmin(st State, tx *sql.Tx) {
	rows, e := tx.Query("SELECT member_id FROM app_accounts WHERE enabled=1")
	must(e)
	found := false
	for rows.Next() {
		var id string
		must(rows.Scan(&id))
		m := find(st.Members, id)
		if m != nil && yes(m, "active") && s(m, "role") == "admin" {
			found = true
		}
	}
	e = rows.Err()
	rows.Close()
	must(e)
	if !found {
		fail(409, "至少保留一个启用账号的管理员")
	}
}
func (a *App) accountWrite(st *State, u User, tx *sql.Tx, id, method string, b M) {
	if method != "POST" {
		fail(405, "请求方法不支持")
	}
	m := item(st.Members, id)
	if s(m, "mergedInto") != "" {
		fail(409, "已合并历史档案不可开通账号，请使用合并后的人员")
	}
	own := memberID(u) == id
	if u.Role != "admin" && !own {
		fail(403, "只能管理自己的密码")
	}
	var name, encoded string
	var enabled, version int
	e := tx.QueryRow("SELECT username,password_hash,enabled,version FROM app_accounts WHERE member_id=?", id).Scan(&name, &encoded, &enabled, &version)
	exists := e != sql.ErrNoRows
	if e != nil && e != sql.ErrNoRows {
		must(e)
	}
	if u.Role != "admin" {
		if !exists || s(b, "username") != "" || b["enabled"] != nil {
			fail(403, "只能修改自己的密码")
		}
	}
	if own {
		if !exists || !validPassword(s(b, "currentPassword"), encoded) {
			fail(403, "当前密码不正确")
		}
	}
	if !exists || s(b, "username") != "" {
		name = accountName(b["username"])
	}
	if exists {
		version++
	} else {
		version = 1
		enabled = 1
	}
	if v, ok := b["enabled"]; ok {
		active, ok := v.(bool)
		if !ok {
			fail(400, "账号状态不正确")
		}
		enabled = 0
		if active {
			enabled = 1
		}
	}
	if !exists || s(b, "password") != "" {
		encoded = hashPassword(newPassword(b["password"]))
	}
	var other string
	e = tx.QueryRow("SELECT member_id FROM app_accounts WHERE username=? AND member_id<>?", name, id).Scan(&other)
	if e == nil {
		fail(409, "账号已被使用")
	}
	if e != sql.ErrNoRows {
		must(e)
	}
	_, e = tx.Exec("INSERT INTO app_accounts(member_id,username,password_hash,enabled,version) VALUES(?,?,?,?,?) ON CONFLICT(member_id) DO UPDATE SET username=excluded.username,password_hash=excluded.password_hash,enabled=excluded.enabled,version=excluded.version", id, name, encoded, enabled, version)
	must(e)
	_, e = tx.Exec("DELETE FROM app_sessions WHERE member_id=?", id)
	must(e)
	m["updatedAt"] = time.Now().UTC().Format(time.RFC3339Nano)
	a.ensureAccountAdmin(*st, tx)
}
