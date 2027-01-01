package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"

	_ "modernc.org/sqlite"
)

type Store struct {
	db                 *sql.DB
	dir                string
	writes             sync.Mutex
	fileRevision       int64
	fileTx             *sql.Tx
	galleryRecoveryErr error // protected by writes; blocks gallery mutations only
}

// Check the small, fixed SQLite header before opening an existing file through
// a writable driver connection. Keep normal SQLite crash recovery available for
// current databases: a query-only connection cannot roll back a hot journal.
func checkStoredDatabaseHeader(file string) error {
	info, err := os.Lstat(file)
	if os.IsNotExist(err) {
		return nil // A fresh install creates its database below.
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("业务数据库必须为普通文件，不能为链接或目录")
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !os.SameFile(info, current) {
		return errors.New("业务数据库文件已变化，请检查私有数据目录")
	}
	var header [100]byte
	if _, err := io.ReadFull(f, header[:]); err != nil || string(header[:16]) != "SQLite format 3\x00" {
		return errors.New("数据库格式不正确或初始化不完整，拒绝自动重置")
	}
	if binary.BigEndian.Uint32(header[60:64]) != currentSchema || binary.BigEndian.Uint32(header[68:72]) != databaseApplicationID {
		return errors.New("数据库标识或版本不受支持。请检查应用私有 data 中的 studio.db 是否为当前版本；原有数据未修改，请勿直接删除仍需保留的资料")
	}
	return nil
}

func openStore(dir string) (store *Store, err error) {
	defer func() {
		if v := recover(); v != nil {
			if e, ok := v.(appError); ok {
				err = e
			} else {
				panic(v)
			}
		}
	}()
	if err = os.MkdirAll(dir, 0700); err != nil {
		return
	}
	file := filepath.Join(dir, "studio.db")
	// Initialize only an empty directory. Refuse foreign or incomplete databases.
	absolute, e := filepath.Abs(file)
	if e != nil {
		return nil, e
	}
	if e = checkStoredDatabaseHeader(absolute); e != nil {
		return nil, e
	}
	uriPath := filepath.ToSlash(absolute)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	uri := url.URL{Scheme: "file", Path: uriPath}
	query := url.Values{}
	query.Add("_pragma", "foreign_keys(1)")
	query.Add("_pragma", "busy_timeout(5000)")
	query.Add("_pragma", "synchronous(FULL)")
	uri.RawQuery = query.Encode()
	db, e := sql.Open("sqlite", uri.String())
	if e != nil {
		return nil, e
	}
	ok := false
	defer func() {
		if !ok {
			db.Close()
		}
	}()
	db.SetMaxOpenConns(1)
	var integrity string
	if err = db.QueryRow("PRAGMA quick_check").Scan(&integrity); err != nil {
		return nil, err
	}
	if integrity != "ok" {
		return nil, fmt.Errorf("数据库完整性校验失败: %s", integrity)
	}
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return nil, err
	}
	if version != 0 && version != currentSchema {
		return nil, errors.New("数据库版本不受支持，请使用 拍摄档期 当前格式")
	}
	var applicationID int
	if err = db.QueryRow("PRAGMA application_id").Scan(&applicationID); err != nil {
		return nil, err
	}
	if version != 0 && applicationID != databaseApplicationID {
		return nil, errors.New("数据库不属于 拍摄档期，请使用独立数据目录")
	}

	var existingTables int
	if err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'").Scan(&existingTables); err != nil {
		return nil, err
	}
	if version == 0 && existingTables != 0 {
		return nil, errors.New("发现未识别的数据库结构，拒绝覆盖")
	}
	if version != 0 {
		for _, key := range []string{"members", "customers", "bookings", "media", "packages", "payments", "studio_meta", "booking_staff"} {
			var count int
			if err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", key).Scan(&count); err != nil {
				return nil, err
			}
			if count != 1 {
				return nil, errors.New("数据库缺少业务表，拒绝自动重建: " + key)
			}
		}
	}
	var contractTables int
	if err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('contracts','contractTemplates','contractExports')").Scan(&contractTables); err != nil {
		return nil, err
	}
	if version != 0 && contractTables != 3 {
		return nil, errors.New("数据库缺少合同业务表，拒绝自动重建；请检查数据库或恢复完整备份")
	}
	if version != 0 {
		var count int
		if err = db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='dailyIncome'").Scan(&count); err != nil {
			return nil, err
		}
		if count != 1 {
			return nil, errors.New("数据库缺少打野收入表，拒绝自动重建")
		}
	}
	// Persistent journal and filesystem permissions change only after identity,
	// integrity and required business tables have passed the read checks above.
	for _, q := range []string{"PRAGMA busy_timeout=5000", "PRAGMA foreign_keys=ON", "PRAGMA journal_mode=DELETE", "PRAGMA synchronous=FULL"} {
		if _, err = db.Exec(q); err != nil {
			return nil, err
		}
	}
	if err = os.Chmod(file, 0600); err != nil {
		return nil, err
	}
	tx, e := db.Begin()
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	schema := []string{
		dailyIncomeSchema,
		`CREATE TABLE IF NOT EXISTS app_file_commits(id TEXT PRIMARY KEY)`,
		`CREATE TABLE IF NOT EXISTS app_notification_overflow(id INTEGER PRIMARY KEY CHECK(id=1), skipped INTEGER NOT NULL DEFAULT 0, last_at INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE IF NOT EXISTS app_notification_jobs(id TEXT PRIMARY KEY,provider TEXT NOT NULL,body TEXT NOT NULL,config_hash TEXT NOT NULL,status TEXT NOT NULL,attempts INTEGER NOT NULL DEFAULT 0,next_at INTEGER NOT NULL,last_error TEXT NOT NULL DEFAULT '',created_at INTEGER NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS app_deadline_reminders(id TEXT PRIMARY KEY,booking_id TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS app_notification_due ON app_notification_jobs(status,next_at)`,
		`CREATE INDEX IF NOT EXISTS app_notification_history ON app_notification_jobs(status,created_at DESC,id DESC)`,
		`CREATE INDEX IF NOT EXISTS app_notification_order ON app_notification_jobs(created_at DESC,id DESC)`,
		`CREATE TABLE IF NOT EXISTS app_integration_secrets(name TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS app_accounts(member_id TEXT PRIMARY KEY, username TEXT NOT NULL UNIQUE COLLATE NOCASE, password_hash TEXT NOT NULL, enabled INTEGER NOT NULL DEFAULT 1, version INTEGER NOT NULL DEFAULT 1)`,
		`CREATE TABLE IF NOT EXISTS app_sessions(token_hash TEXT PRIMARY KEY, member_id TEXT NOT NULL, version INTEGER NOT NULL, expires_at INTEGER NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS app_sessions_expiry ON app_sessions(expires_at)`,
		`CREATE TABLE IF NOT EXISTS studio_meta(id INTEGER PRIMARY KEY CHECK(id=1), revision INTEGER NOT NULL CHECK(revision>=0), settings TEXT NOT NULL CHECK(json_valid(settings)))`,
		`CREATE TABLE IF NOT EXISTS members(id TEXT PRIMARY KEY, position INTEGER NOT NULL, payload TEXT NOT NULL CHECK(json_valid(payload)), username TEXT GENERATED ALWAYS AS (json_extract(payload,'$.username')) STORED NOT NULL UNIQUE, role TEXT GENERATED ALWAYS AS (json_extract(payload,'$.role')) STORED NOT NULL, CHECK(id=json_extract(payload,'$.id')))`,
		`CREATE TABLE IF NOT EXISTS customers(id TEXT PRIMARY KEY, position INTEGER NOT NULL, payload TEXT NOT NULL CHECK(json_valid(payload)), CHECK(id=json_extract(payload,'$.id')))`,
		`CREATE TABLE IF NOT EXISTS bookings(id TEXT PRIMARY KEY, position INTEGER NOT NULL, payload TEXT NOT NULL CHECK(json_valid(payload)), photographer_id TEXT GENERATED ALWAYS AS (json_extract(payload,'$.photographerId')) STORED NOT NULL REFERENCES members(id) DEFERRABLE INITIALLY DEFERRED, customer_id TEXT GENERATED ALWAYS AS (nullif(json_extract(payload,'$.customerId'),'')) STORED REFERENCES customers(id) DEFERRABLE INITIALLY DEFERRED, start_time TEXT GENERATED ALWAYS AS (json_extract(payload,'$.start')) STORED NOT NULL, end_time TEXT GENERATED ALWAYS AS (json_extract(payload,'$.end')) STORED NOT NULL, status TEXT GENERATED ALWAYS AS (json_extract(payload,'$.status')) STORED NOT NULL, CHECK(start_time<end_time), CHECK(id=json_extract(payload,'$.id')))`,
		`CREATE INDEX IF NOT EXISTS bookings_schedule ON bookings(photographer_id,start_time,end_time)`,
		`CREATE INDEX IF NOT EXISTS bookings_customer_owner ON bookings(customer_id,photographer_id)`,
		`CREATE TABLE IF NOT EXISTS media(id TEXT PRIMARY KEY, position INTEGER NOT NULL, payload TEXT NOT NULL CHECK(json_valid(payload)), booking_id TEXT GENERATED ALWAYS AS (nullif(json_extract(payload,'$.bookingId'),'')) STORED REFERENCES bookings(id) DEFERRABLE INITIALLY DEFERRED, CHECK(id=json_extract(payload,'$.id')))`,
		`CREATE TABLE IF NOT EXISTS packages(id TEXT PRIMARY KEY, position INTEGER NOT NULL, payload TEXT NOT NULL CHECK(json_valid(payload)), CHECK(id=json_extract(payload,'$.id')))`,
		`CREATE TABLE IF NOT EXISTS payments(id TEXT PRIMARY KEY, position INTEGER NOT NULL, payload TEXT NOT NULL CHECK(json_valid(payload)), booking_id TEXT GENERATED ALWAYS AS (json_extract(payload,'$.bookingId')) STORED NOT NULL REFERENCES bookings(id) DEFERRABLE INITIALLY DEFERRED, photographer_id TEXT GENERATED ALWAYS AS (json_extract(payload,'$.photographerId')) STORED NOT NULL REFERENCES members(id) DEFERRABLE INITIALLY DEFERRED, occurred_on TEXT GENERATED ALWAYS AS (json_extract(payload,'$.date')) STORED NOT NULL, amount_cents INTEGER GENERATED ALWAYS AS (json_extract(payload,'$.amountCents')) STORED NOT NULL CHECK(amount_cents>0), CHECK(id=json_extract(payload,'$.id')))`,
		`CREATE INDEX IF NOT EXISTS payments_reporting ON payments(photographer_id,occurred_on)`,
		`CREATE INDEX IF NOT EXISTS payments_booking ON payments(booking_id)`,
		`CREATE TABLE IF NOT EXISTS booking_staff(booking_id TEXT NOT NULL REFERENCES bookings(id) DEFERRABLE INITIALLY DEFERRED,member_id TEXT NOT NULL REFERENCES members(id) DEFERRABLE INITIALLY DEFERRED,PRIMARY KEY(booking_id,member_id))`,
	}
	for _, table := range []string{"contracts", "contractTemplates", "contractExports"} {
		schema = append(schema, `CREATE TABLE IF NOT EXISTS `+table+`(id TEXT PRIMARY KEY, position INTEGER NOT NULL, payload TEXT NOT NULL CHECK(json_valid(payload)),CHECK(id=json_extract(payload,'$.id')))`)
	}

	for _, q := range schema {
		if _, err = tx.Exec(q); err != nil {
			return nil, err
		}
	}
	for _, q := range staffSchema {
		if _, err = tx.Exec(q); err != nil {
			return nil, err
		}
	}
	var exists int
	if err = tx.QueryRow("SELECT count(*) FROM studio_meta").Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		if version != 0 {
			return nil, errors.New("数据库缺少修订记录，拒绝重置业务数据")
		}
		var tables int
		for _, key := range collections {
			var count int
			if err = tx.QueryRow("SELECT count(*) FROM " + key).Scan(&count); err != nil {
				return nil, err
			}
			tables += count
		}
		if tables != 0 {
			return nil, errors.New("数据库缺少修订记录，拒绝重置业务数据")
		}
		initial := emptyState()
		if _, err = tx.Exec("INSERT INTO studio_meta(id,revision,settings) VALUES(1,?,?)", initial.Revision, jsonText(initial.Settings)); err != nil {
			return nil, err
		}
		if err = persist(tx, emptyState(), initial); err != nil {
			return nil, err
		}
	}
	if _, err = tx.Exec(fmt.Sprintf("PRAGMA application_id=%d", databaseApplicationID)); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(fmt.Sprintf("PRAGMA user_version=%d", currentSchema)); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	store = &Store{db: db, dir: dir}
	store.checkGalleryRecovery()
	var loaded State
	if loaded, err = store.snapshot(); err != nil {
		return nil, err
	}
	validateBackup(clone[any](loaded))
	ok = true
	return store, nil
}
func jsonText(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		panic(e)
	}
	return string(b)
}
func writeExclusive(file string, data []byte) error {
	if _, err := os.Stat(file); err == nil {
		return os.ErrExist
	} else if !os.IsNotExist(err) {
		return err
	}
	return writeAtomic(file, data)
}
func writeAtomic(file string, data []byte) error {
	f, e := os.CreateTemp(filepath.Dir(file), ".save-*")
	if e != nil {
		return e
	}
	temp := f.Name()
	defer os.Remove(temp)
	_, err := f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err == nil {
		err = os.Rename(temp, file)
	}
	if err == nil {
		err = syncDirectory(filepath.Dir(file))
	}
	return err
}

func readState(tx *sql.Tx) (State, error) {
	st := emptyState()
	var settings string
	if e := tx.QueryRow("SELECT revision,settings FROM studio_meta WHERE id=1").Scan(&st.Revision, &settings); e != nil {
		return st, e
	}
	if e := json.Unmarshal([]byte(settings), &st.Settings); e != nil {
		return st, e
	}
	if err := readCollections(tx, &st, collections); err != nil {
		return st, err
	}
	return st, nil
}
func (store *Store) snapshot() (State, error) {
	tx, e := store.db.Begin()
	if e != nil {
		return State{}, e
	}
	defer tx.Rollback()
	return readState(tx)
}

// readState has already decoded every payload into JSON values. Copy those
// values directly instead of encoding and parsing the entire database again.
func copyStoredValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(M, len(v))
		for key, item := range v {
			out[key] = copyStoredValue(item)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = copyStoredValue(item)
		}
		return out
	default:
		return value
	}
}

func copyStoredState(st State) State {
	out := st
	out.Settings = copyStoredValue(st.Settings).(M)
	for _, key := range collections {
		source := *st.collection(key)
		if source == nil {
			continue
		}
		target := make([]M, len(source))
		for i, row := range source {
			target[i] = copyStoredValue(row).(M)
		}
		*out.collection(key) = target
	}
	return out
}

// Called with writes held, or before the store is published during startup.
func (store *Store) checkGalleryRecovery() {
	previous := store.galleryRecoveryErr
	store.galleryRecoveryErr = store.recoverGalleryOperation()
	if store.galleryRecoveryErr != nil && (previous == nil || previous.Error() != store.galleryRecoveryErr.Error()) {
		log.Printf("gallery recovery pending: %v", store.galleryRecoveryErr)
	}
}

func (store *Store) requireGalleryReady() {
	if store != nil && store.galleryRecoveryErr != nil {
		fail(409, "客片文件操作尚待恢复，已暂停客片修改；请管理员在设置中检查。档期和客户管理可继续使用")
	}
}

func (store *Store) galleryRecoveryStatus(retry bool) M {
	store.writes.Lock()
	defer store.writes.Unlock()
	if retry {
		store.checkGalleryRecovery()
	}
	return M{"blocked": store.galleryRecoveryErr != nil}
}

// Incremental entity updates, relationships, settings and revision commit as a
// unit. Acquiring the write reservation before reading serializes validation
// across processes as well as goroutines; stale forms receive 409.
func (store *Store) change(revision string, fn func(*State)) (State, error) {
	return store.changeTx(revision, func(st *State, tx *sql.Tx) { fn(st) })
}
func (store *Store) changeTx(revision string, fn func(*State, *sql.Tx)) (result State, err error) {
	return store.changeTxMode(revision, false, fn)
}

type storeChangePolicy struct {
	current       bool // Read and mutate the current serialized state instead of requiring a form revision.
	skipUnchanged bool // Trusted read-only staff events need not invalidate business forms.
}

func (store *Store) changeTxMode(revision string, current bool, fn func(*State, *sql.Tx)) (State, error) {
	return store.changeTxPolicy(revision, storeChangePolicy{current: current, skipUnchanged: current}, fn)
}
func (store *Store) changeTxPolicy(revision string, policy storeChangePolicy, fn func(*State, *sql.Tx)) (result State, err error) {
	store.writes.Lock()
	defer store.writes.Unlock()
	defer func() {
		if v := recover(); v != nil {
			if e, ok := v.(appError); ok {
				err = e
			} else {
				panic(v)
			}
		}
	}()
	// Once a mount/recovery failure is known, only an explicit administrator
	// retry touches that filesystem again. Ordinary saves must not repeatedly
	// wait for an offline network mount.
	if store.galleryRecoveryErr == nil {
		store.checkGalleryRecovery()
	}
	tx, e := store.db.BeginTx(context.Background(), nil)
	if e != nil {
		return result, e
	}
	defer func() {
		tx.Rollback()
		store.fileRevision = 0
		store.fileTx = nil
		if store.galleryRecoveryErr == nil {
			store.checkGalleryRecovery()
		}
	}()
	if _, err = tx.Exec("UPDATE studio_meta SET revision=revision WHERE id=1"); err != nil {
		return
	}
	old, e := readState(tx)
	if e != nil {
		return result, e
	}
	if !policy.current && revision != fmt.Sprint(old.Revision) {
		fail(409, "团队数据已更新，请刷新后重试；当前表单内容仍保留")
	}
	draft := copyStoredState(old)
	store.fileRevision = int64(old.Revision) + 1
	store.fileTx = tx
	fn(&draft, tx)
	// Trusted staff queue work may only enqueue a read-only result. Commit its
	// runtime records without invalidating every open business form.
	if policy.skipUnchanged && (reflect.DeepEqual(old, draft) || jsonText(old) == jsonText(draft)) {
		if err = tx.Commit(); err != nil {
			return
		}
		return old, nil
	}
	validateMemberNames(old.Members, draft.Members)
	draft.Revision = old.Revision + 1
	if err = persist(tx, old, draft); err != nil {
		return
	}
	if _, err = tx.Exec("UPDATE studio_meta SET revision=?,settings=? WHERE id=1", draft.Revision, jsonText(draft.Settings)); err != nil {
		return
	}
	if err = tx.Commit(); err != nil {
		return
	}
	return draft, nil
}
func persist(tx *sql.Tx, old, next State) error {
	type storedPosition struct {
		row      M
		position int
	}
	for _, key := range collections {
		previous := make(map[string]storedPosition, len(*old.collection(key)))
		for pos, r := range *old.collection(key) {
			previous[s(r, "id")] = storedPosition{r, pos}
		}
		for pos, r := range *next.collection(key) {
			id := s(r, "id")
			before := previous[id]
			delete(previous, id)
			if before.row != nil && before.position == pos && (reflect.DeepEqual(before.row, r) || jsonText(before.row) == jsonText(r)) {
				continue
			}
			if _, e := tx.Exec("INSERT INTO "+key+"(id,position,payload) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET position=excluded.position,payload=excluded.payload", id, pos, jsonText(r)); e != nil {
				return e
			}
		}
		for id := range previous {
			if _, e := tx.Exec("DELETE FROM "+key+" WHERE id=?", id); e != nil {
				return e
			}
		}
	}
	// A compact link table enforces member references independently of JSON.
	previousStaff := make(map[string][]string, len(old.Bookings))
	for _, b := range old.Bookings {
		previousStaff[s(b, "id")] = staffIDs(b)
	}
	for _, b := range next.Bookings {
		id, ids := s(b, "id"), staffIDs(b)
		before, existed := previousStaff[id]
		delete(previousStaff, id)
		same := existed && len(before) == len(ids)
		for _, member := range ids {
			if !containsStrings(before, member) {
				same = false
				break
			}
		}
		if same {
			continue
		}
		if _, e := tx.Exec("DELETE FROM booking_staff WHERE booking_id=?", id); e != nil {
			return e
		}
		for _, member := range ids {
			if _, e := tx.Exec("INSERT INTO booking_staff VALUES(?,?)", id, member); e != nil {
				return e
			}
		}
	}
	for id := range previousStaff {
		if _, e := tx.Exec("DELETE FROM booking_staff WHERE booking_id=?", id); e != nil {
			return e
		}
	}
	return nil
}

type Images struct{ dir string }

func (images Images) filename(id string) string {
	if !match(`^[a-f0-9]{64}$`, id) {
		fail(404, "图片不存在")
	}
	return filepath.Join(images.dir, id)
}
func (images Images) put(v any) M {
	raw, ok := v.(string)
	if !ok || len(raw) > 2900000 {
		fail(400, "图片不能超过 2 MB")
	}
	parts := strings.SplitN(raw, ";base64,", 2)
	if len(parts) != 2 || !strings.HasPrefix(parts[0], "data:") {
		fail(400, "仅支持 JPEG、PNG、WebP 图片")
	}
	mime := one(strings.TrimPrefix(parts[0], "data:"), "image/jpeg", "image/png", "image/webp")
	data, e := base64.StdEncoding.Strict().DecodeString(parts[1])
	if e != nil || len(data) == 0 || len(data) > 2*1024*1024 || base64.StdEncoding.EncodeToString(data) != parts[1] {
		fail(400, "图片编码不正确或超过 2 MB")
	}
	valid := mime == "image/png" && bytes.HasPrefix(data, []byte{137, 80, 78, 71, 13, 10, 26, 10}) || mime == "image/jpeg" && bytes.HasPrefix(data, []byte{255, 216, 255}) || mime == "image/webp" && len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP"
	if !valid {
		fail(400, "图片实际格式与声明不一致")
	}
	hash := sha256.Sum256(data)
	id := hex.EncodeToString(hash[:])
	if e = os.MkdirAll(images.dir, 0700); e != nil {
		panic(e)
	}
	file := images.filename(id)
	// Complete and sync the content before exposing its content-addressed name.
	if existing, e := os.ReadFile(file); e == nil {
		if !bytes.Equal(existing, data) {
			panic(errors.New("图片文件校验失败"))
		}
	} else if !os.IsNotExist(e) {
		panic(e)
	} else {
		temp, e := os.CreateTemp(images.dir, ".upload-*")
		if e != nil {
			panic(e)
		}
		name := temp.Name()
		defer os.Remove(name)
		if _, e = temp.Write(data); e == nil {
			e = temp.Sync()
		}
		ce := temp.Close()
		if e == nil {
			e = ce
		}
		if e == nil {
			e = os.Rename(name, file)
		}
		if e == nil {
			e = syncDirectory(images.dir)
		}
		if e != nil {
			panic(e)
		}
	}
	return M{"id": id, "mime": mime, "size": int64(len(data))}
}
func (images Images) materialize(v any, allowed []M) any {
	if v == nil {
		return nil
	}
	if _, ok := v.(string); ok {
		return images.put(v)
	}
	m := obj(v)
	if m["dataUrl"] != nil {
		return images.put(m["dataUrl"])
	}
	ref := obj(imageRef(v))
	for _, r := range allowed {
		if r != nil && s(r, "id") == s(ref, "id") && s(r, "mime") == s(ref, "mime") && n(r, "size") == n(ref, "size") {
			return ref
		}
	}
	fail(403, "不能引用其他记录的私有图片")
	return nil
}
func customerRefs(c M) []M {
	out := []M{}
	if c["avatar"] != nil {
		out = append(out, obj(c["avatar"]))
	}
	for _, v := range arr(c["referenceImages"]) {
		out = append(out, obj(v))
	}
	return out
}
func allImageRefs(st State) []M {
	out := []M{}
	for _, c := range st.Customers {
		out = append(out, customerRefs(c)...)
	}
	for _, p := range st.Packages {
		if p["cover"] != nil {
			out = append(out, obj(p["cover"]))
		}
	}
	for _, b := range st.Bookings {
		out = append(out, bookingRefs(b)...)
		// The last confirmed version may still refer to removed reference images.
		out = append(out, bookingRefs(obj(obj(b["clientConfirmation"])["snapshot"]))...)
	}
	return out
}
func (images Images) customer(b, previous M) M {
	allowed := customerRefs(previous)
	v, exists := b["avatar"]
	if !exists {
		v = previous["avatar"]
	}
	refs, present := b["referenceImages"]
	if !present {
		refs = previous["referenceImages"]
	}
	a := arr(refs)
	if len(a) > 6 {
		fail(400, "最多添加 6 张备注图片")
	}
	out := []any{}
	for _, v := range a {
		if v == nil {
			fail(400, "备注图片格式不正确")
		}
		m := obj(v)
		ref := images.materialize(m, allowed)
		if ref == nil {
			fail(400, "备注图片格式不正确")
		}
		out = append(out, merge(obj(ref), M{"caption": def(m, "caption", "")}))
	}
	return merge(b, M{"avatar": images.materialize(v, allowed), "referenceImages": out})
}
func (images Images) read(ref M) []byte {
	b, e := os.ReadFile(images.filename(s(ref, "id")))
	if os.IsNotExist(e) {
		fail(404, "图片文件不存在，请从完整备份恢复")
	}
	if e != nil {
		panic(e)
	}
	return b
}
func (images Images) backup(st State) M {
	refs := allImageRefs(st)
	unique := map[string]M{}
	var minimumBytes int64
	for _, ref := range refs {
		id, size := s(ref, "id"), n(ref, "size")
		if size <= 0 || size > 2*1024*1024 {
			fail(409, "当前附件元数据无效，未生成完整备份")
		}
		if prior := unique[id]; prior != nil {
			if n(prior, "size") != size || s(prior, "mime") != s(ref, "mime") {
				fail(409, "当前附件元数据不一致，未生成完整备份")
			}
			continue
		}
		unique[id] = ref
		minimumBytes += ((size + 2) / 3) * 4
		if minimumBytes > maxRestoreBytes {
			fail(413, "完整备份附件超过 100 MiB 恢复请求限制，未生成下载文件；请联系维护人员安全备份数据库和附件")
		}
	}
	out := obj(clone[any](st))
	files := M{}
	for _, ref := range refs {
		id := s(ref, "id")
		if files[id] == nil {
			data := images.read(ref)
			if !validStoredImage(ref, data) {
				fail(409, "当前附件校验失败，未生成完整备份；请使用有效备份恢复缺失或损坏附件")
			}
			files[id] = base64.StdEncoding.EncodeToString(data)
		}
	}
	out["imageFiles"] = files
	return out
}
func (images Images) restore(st State, v any) {
	images.restoreChecked(checkedBackupImages(st, v))
}

func (images Images) restoreChecked(files map[string][]byte) {
	for id, data := range files {
		// The target was validated in full before writing. An intact backup may
		// repair a damaged content-addressed file after preserving the old state.
		must(os.MkdirAll(images.dir, 0700))
		must(writeAtomic(images.filename(id), data))
	}
}

func checkedBackupImages(st State, v any) map[string][]byte {
	files, checked := obj(v), map[string][]byte{}
	metadata := map[string]M{}
	for _, ref := range allImageRefs(st) {
		id := s(ref, "id")
		if prior := metadata[id]; prior != nil {
			if n(prior, "size") != n(ref, "size") || s(prior, "mime") != s(ref, "mime") {
				fail(400, "备份图片引用元数据不一致")
			}
			continue
		}
		encoded, ok := files[id].(string)
		if !ok {
			fail(400, "备份缺少客户、套餐或预约参考图文件")
		}
		data, err := base64.StdEncoding.Strict().DecodeString(encoded)
		if err != nil || base64.StdEncoding.EncodeToString(data) != encoded || !validStoredImage(ref, data) {
			fail(400, "备份图片校验失败")
		}
		checked[id] = data
		metadata[id] = ref
	}
	return checked
}

func validStoredImage(ref M, data []byte) bool {
	hash := sha256.Sum256(data)
	typ := s(ref, "mime")
	format := typ == "image/png" && bytes.HasPrefix(data, []byte{137, 80, 78, 71, 13, 10, 26, 10}) || typ == "image/jpeg" && bytes.HasPrefix(data, []byte{255, 216, 255}) || typ == "image/webp" && len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP"
	return len(data) > 0 && len(data) <= 2*1024*1024 && int64(len(data)) == n(ref, "size") && hex.EncodeToString(hash[:]) == s(ref, "id") && format
}

// Measure the same JSON encoding used on the wire, including its newline and
// the restore request envelope, before writing a successful export response.
func recoverableBackupJSON(backup M) []byte {
	var data bytes.Buffer
	must(json.NewEncoder(&data).Encode(backup))
	// Replace the two-byte empty object with the encoded backup. Its trailing
	// newline takes the place of the request encoder's own trailing newline.
	if restoreRequestBytes(data.Len()) > maxRestoreBytes {
		fail(413, "完整备份超过 100 MiB 恢复请求限制，未生成下载文件；请联系维护人员安全备份数据库和附件")
	}
	return data.Bytes()
}

// backupBytes includes Encoder's newline, which also accounts for the newline
// on the restored request after the empty object is replaced with this backup.
func restoreRequestBytes(backupBytes int) int64 {
	return int64(backupBytes + len(jsonText(M{"backup": M{}, "confirm": "恢复备份"})) - 2)
}

func (a *App) restoreBusiness(st *State, u User, b M) string {
	requireAdmin(u)
	a.Store.requireGalleryReady()
	if s(b, "confirm") != "恢复备份" {
		fail(400, "请确认恢复备份")
	}
	restored := validateBackup(b["backup"])
	targetFiles := checkedBackupImages(restored, obj(b["backup"])["imageFiles"])
	before := obj(clone[any](*st))
	files, missing := M{}, []string{}
	for _, ref := range allImageRefs(*st) {
		id := s(ref, "id")
		if files[id] != nil || containsStrings(missing, id) {
			continue
		}
		data, err := os.ReadFile(a.Images.filename(id))
		if err != nil && !os.IsNotExist(err) {
			must(err)
		}
		if os.IsNotExist(err) || !validStoredImage(ref, data) {
			missing = append(missing, id)
		} else {
			files[id] = base64.StdEncoding.EncodeToString(data)
		}
	}
	before["imageFiles"] = files
	name, warning := "studio.pre-restore.json", ""
	if len(missing) > 0 {
		// This deliberately fails validateBackup and never replaces a previous
		// complete snapshot. Keep business records and all recoverable attachments.
		before["application"] = "lumotionflow-incomplete-recovery-snapshot"
		before["incomplete"] = true
		before["missingOrDamagedImageIds"] = missing
		name = "studio.pre-restore.incomplete-" + randomID(16) + ".json"
		warning = "恢复已完成；恢复前存在缺失或损坏附件，已另存不完整恢复快照 " + name + "（不可作为完整备份导入），原完整恢复前备份保持不变"
	}
	raw := []byte(jsonText(before))
	if len(missing) == 0 && restoreRequestBytes(len(raw)+1) > maxRestoreBytes {
		before["application"] = "lumotionflow-oversized-recovery-diagnostic"
		before["diagnosticReason"] = "exceeds-restore-request-limit"
		name = "studio.pre-restore.oversized-" + randomID(16) + ".json"
		warning = "恢复已完成；恢复前数据超过 100 MiB 恢复请求限制，已另存超限诊断快照 " + name + "（不可作为完整备份导入），原完整恢复前备份保持不变"
		raw = []byte(jsonText(before))
	}
	must(writeAtomic(filepath.Join(a.Store.dir, name), raw))
	a.Images.restoreChecked(targetFiles)
	*st = restored
	return warning
}

func syncDirectory(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	f, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}

// Collection names are selected internally, never from request input.
func readCollections(tx *sql.Tx, st *State, keys []string) error {
	for _, key := range keys {
		rows, e := tx.Query("SELECT payload FROM " + key + " ORDER BY position,id")
		if e != nil {
			return e
		}
		for rows.Next() {
			var payload string
			var m M
			if e = rows.Scan(&payload); e == nil {
				e = json.Unmarshal([]byte(payload), &m)
			}
			if e != nil {
				rows.Close()
				return e
			}
			*st.collection(key) = append(*st.collection(key), m)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
	}
	return nil
}
