package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const prefix = "/app/lumotionflow"
const maxRestoreBytes int64 = 100 * 1024 * 1024

type App struct {
	Store         *Store
	Images        Images
	WWW           string
	Assets        frontendAssetCache
	DevUser       string
	FileAPI       func(string, M) any
	FileHTTP      *http.Client
	Preview       galleryPreviewCache
	testIdentity  bool
	Auth          authLimiter
	MapHTTP       *http.Client
	NotifyHTTP    *http.Client
	WeatherHTTP   *http.Client
	Weather       weatherCache
	Notifications sync.Mutex
	NotifyLimits  notificationLimits
	Staff         staffRuntime
	StaffHTTP     *http.Client
}

func randomID(bytes int) string {
	b := make([]byte, bytes)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if e := json.NewEncoder(w).Encode(v); e != nil {
		log.Print("response: ", e)
	}
}
func guarded(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if e, ok := v.(appError); ok {
					send(w, e.Status, M{"error": e.Message})
				} else {
					log.Printf("request failed: %v", v)
					send(w, 500, M{"error": "数据保存失败，请检查应用日志和剩余空间"})
				}
			}
		}()
		fn(w, r)
	}
}
func must(err error) {
	if err != nil {
		if e, ok := err.(appError); ok {
			panic(e)
		}
		panic(err)
	}
}
func (a *App) user(st State, r *http.Request) User {
	if a.testIdentity {
		return identity(st, r.Header.Get("X-Trim-Userid"), r.Header.Get("X-Trim-Username"), r.Header.Get("X-Trim-Isadmin") == "true")
	}
	return a.accountUser(st, r)
}
func (a *App) private() http.Handler {
	return guarded(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'self'; form-action 'self'")
		if r.URL.Path != prefix && !strings.HasPrefix(r.URL.Path, prefix+"/") {
			fail(404, "路径不存在")
		}
		route := strings.TrimPrefix(r.URL.Path, prefix)
		if route == "" {
			route = "/"
		}
		if !strings.HasPrefix(route, "/api/") {
			if r.Method != "GET" {
				fail(405, "请求方法不支持")
			}
			a.serveFrontendAsset(w, r, route)
			return
		}
		if a.serveIndependentEndpoint(w, r, route) {
			return
		}
		var st State
		var e error
		if purpose, media := mediaReadPurpose(r, route); media {
			st, e = a.Store.mediaSnapshot(purpose)
		} else if (r.Method == "POST" || r.Method == "PATCH" || r.Method == "DELETE") && !(route == "/api/gallery-files" && r.Method == "POST") {
			// Preflight needs current identity and configuration only. The business
			// transaction reads the complete state and rechecks identity/revision.
			// Upload preflight keeps its full destination/relationship validation.
			st, e = a.Store.configuredToolSnapshot()
		} else {
			st, e = a.Store.snapshot()
		}
		must(e)
		u := a.user(st, r)
		if route == "/api/staff" && r.Method == "GET" {
			send(w, 200, a.staffView(st, u, r.URL.Query()))
			return
		}
		if r.Method == "GET" || r.Method == "HEAD" && route == "/api/gallery" {
			switch route {
			case "/api/gallery-albums":
				a.galleryAlbums(w, r, st, u)
				return
			case "/api/gallery":
				a.gallery(w, r, st, u)
				return
			case "/api/state":
				out := visibleState(st, u)
				if u.Role == "admin" {
					out["galleryRecovery"] = a.Store.galleryRecoveryStatus(false)
				}
				a.annotateAccounts(out, u)
				out["mapConfigured"] = a.mapConfigured(st)
				if u.Role == "admin" {
					out["mapKeyConfigured"] = s(st.Settings, "amapKey") != ""
					out["mapSecretConfigured"] = a.mapSecret() != ""
					out["weatherKey"] = a.weatherKey()
				}
				if notification := a.notificationState(st, u); notification != nil {
					out["notification"] = notification
				}
				if cfg := a.feishuAppState(u); cfg != nil {
					out["feishuApp"] = cfg
				}
				send(w, 200, out)
				return
			case "/api/revenue":
				send(w, 200, revenue(st, u, r.URL.Query().Get("from"), r.URL.Query().Get("to")))
				return
			case "/api/backup":
				requireAdmin(u)
				data := recoverableBackupJSON(a.Images.backup(st))
				w.Header().Set("Content-Disposition", `attachment; filename="lumotionflow-backup.json"`)
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				_, _ = w.Write(data)
				return
			}
			parts := strings.Split(strings.TrimPrefix(route, "/api/"), "/")
			if len(parts) == 3 && parts[0] == "booking-images" {
				b := item(st.Bookings, parts[1])
				if !owns(u, b) {
					fail(403, "无权查看该预约参考图")
				}
				refs := append(bookingRefs(b), bookingRefs(obj(obj(b["clientConfirmation"])["snapshot"]))...)
				for _, ref := range refs {
					if s(ref, "id") == parts[2] {
						serveImage(w, a.Images, ref)
						return
					}
				}
				fail(404, "参考图不存在")
			}
			if len(parts) == 3 && parts[0] == "customer-images" {
				c := item(st.Customers, parts[1])
				if !customerAccess(st, u, c) {
					fail(403, "无权查看该客户图片")
				}
				for _, ref := range customerRefs(c) {
					if s(ref, "id") == parts[2] {
						serveImage(w, a.Images, ref)
						return
					}
				}
				fail(404, "图片不存在")
			}
			if len(parts) == 2 && parts[0] == "package-images" {
				p := item(st.Packages, parts[1])
				if p["cover"] == nil || (!yes(p, "published") && !manages(u)) {
					fail(404, "图片不存在")
				}
				serveImage(w, a.Images, obj(p["cover"]))
				return
			}
		}
		if r.Method != "POST" && r.Method != "PATCH" && r.Method != "DELETE" {
			fail(405, "请求方法不支持")
		}
		if r.Header.Get("X-LumotionFlow-Request") != "1" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			fail(403, "请求来源不受信任")
		}
		mediaType, _, e := mime.ParseMediaType(r.Header.Get("Content-Type"))
		streamUpload := route == "/api/gallery-files" && r.Method == "POST" && mediaType == "application/octet-stream"
		if e != nil || mediaType != "application/json" && !streamUpload {
			fail(415, "请使用 JSON 请求")
		}
		limit := int64(20 * 1024 * 1024)
		if route == "/api/restore" {
			limit = maxRestoreBytes
		}
		var payload M
		if streamUpload {
			if !canOperateBookings(u) {
				fail(403, "当前角色不能上传客片")
			}
			if r.Header.Get("If-Match") != fmt.Sprint(st.Revision) {
				fail(409, "团队数据已更新，请核对上传目录后重试")
			}
			payload = M{"action": "upload"}
			for _, key := range []string{"name", "media", "folder", "expectedRoot", "expectedPath", "expectedSelection"} {
				payload[key] = r.URL.Query().Get(key)
			}
			if s(payload, "expectedRoot") == "" || s(payload, "expectedPath") == "" || s(payload, "expectedSelection") == "" {
				fail(409, "上传目录信息已失效，请刷新页面并重新选择照片")
			}
			// Reject unauthorized destinations before reading network data. The
			// transaction repeats these checks after receiving the private staging file.
			a.validateGalleryWrite(st, u, payload)
			// Reject unsupported or mismatched content before consuming the body
			// into private storage. The final write validates again in its transaction.
			typ := photoMIME(s(payload, "name"))
			if typ == "" {
				fail(400, "仅支持内容与扩展名相符的 JPG、PNG、WebP、GIF 图片")
			}
			body := bufio.NewReaderSize(r.Body, 512)
			head, _ := body.Peek(512)
			if http.DetectContentType(head) != typ {
				fail(400, "仅支持内容与扩展名相符的 JPG、PNG、WebP、GIF 图片")
			}
			// Receive network data before opening a business write transaction.
			stagingDir := filepath.Join(a.Store.dir, "upload-staging")
			if e = os.MkdirAll(stagingDir, 0700); e != nil {
				fail(500, "无法暂存上传文件，请检查应用存储空间")
			}
			upload, e := os.CreateTemp(stagingDir, "image-*")
			if e != nil {
				fail(500, "无法暂存上传文件，请检查应用存储空间")
			}
			defer func() { upload.Close(); os.Remove(upload.Name()) }()
			if _, e = io.Copy(upload, body); e != nil {
				fail(400, "上传中断或存储空间不足，请检查后重试")
			}
			if _, e = upload.Seek(0, 0); e != nil {
				fail(500, "无法读取上传暂存文件")
			}
			payload["uploadReader"] = io.Reader(upload)
		} else {
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			raw, e := io.ReadAll(r.Body)
			if e != nil {
				fail(413, "请求超过大小限制")
			}
			if e = json.Unmarshal(raw, &payload); e != nil || payload == nil {
				fail(400, "JSON 格式不正确")
			}
		}
		if route == "/api/notifications/test" && r.Method == "POST" {
			requireAdmin(u)
			if !yes(st.Settings, "notificationEnabled") {
				fail(400, "请先启用通知")
			}
			provider := s(st.Settings, "notificationProvider")
			if err := a.sendNotification("【拍摄档期】通知测试成功\n这是一条来自设置页的测试消息。", provider); err != nil {
				if delay, ok := err.(notificationDeferred); ok {
					w.Header().Set("Retry-After", fmt.Sprint(delay.seconds()))
					fail(429, "机器人发送频率已达上限，请稍后重试")
				}
				fail(502, err.Error())
			}
			send(w, 200, M{"ok": true})
			return
		}
		if route == "/api/gallery-recovery/retry" && r.Method == "POST" {
			requireAdmin(u)
			send(w, 200, a.Store.galleryRecoveryStatus(true))
			return
		}
		result, err := a.applyWebChange(webChange{revision: r.Header.Get("If-Match"), actor: u, route: route, method: r.Method, payload: payload})
		must(err)
		response := M{"ok": true, "revision": result.revision}
		if result.staff != nil {
			response["staff"] = result.staff
		}
		if result.notificationSkipped {
			response["warning"] = "业务已保存，但通知队列已满，本次未发送通知，请联系管理员处理"
		}
		if result.warning != "" {
			response["warning"] = strings.TrimSpace(s(response, "warning") + " " + result.warning)
		}
		if result.id != "" {
			response["id"] = result.id
		}
		send(w, 200, response)
	})
}
func serveImage(w http.ResponseWriter, images Images, ref M) {
	data := images.read(ref)
	w.Header().Set("Content-Type", s(ref, "mime"))
	w.WriteHeader(200)
	_, _ = w.Write(data)
}
func (a *App) mutate(st *State, u User, route, method string, b M) string {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	create := func(fields M) M { return merge(fields, M{"id": randomID(16), "createdAt": now, "updatedAt": now}) }
	update := func(r, fields M) {
		for k, v := range fields {
			r[k] = v
		}
		r["updatedAt"] = now
	}
	owner := memberID(u)
	if owner == "" {
		owner = "administration"
	}
	parts := strings.Split(strings.TrimPrefix(route, "/api/"), "/")
	if len(parts) > 2 {
		fail(404, "接口不存在")
	}
	group := parts[0]
	rid := ""
	if len(parts) == 2 {
		rid = parts[1]
		if rid == "" {
			fail(404, "接口不存在")
		}
	}
	staff := !canOperateBookings(u)
	if staff && (group == "customers" || group == "media") {
		fail(403, "当前角色仅可查看分配的任务与公共展示内容")
	}
	if group == "media" || strings.HasPrefix(group, "gallery-") {
		a.Store.requireGalleryReady()
	}
	switch group {
	case "income-places":
		if method == "POST" && rid == "" {
			incomePlaceMutation(st, u, b)
			return ""
		}
	case "daily-income":
		return dailyIncomeMutation(st, u, method, rid, b)
	case "booking-services":
		if method == "POST" && rid == "" {
			bookingServiceMutation(st, u, b)
			return ""
		}
	case "cost-types":
		if method == "POST" && rid == "" {
			costTypeMutation(st, u, b)
			return ""
		}
	case "shoot-tags":
		if method == "POST" && rid == "" {
			shootTagMutation(st, u, b)
			return ""
		}
	case "contracts", "contractTemplates", "contractExports":
		return contractMutation(st, u, group, rid, method, b)
	case "weather-record":
		if method == "POST" && rid == "delete" {
			deleteWeatherRecord(st, u, b)
			return ""
		}
		if method == "POST" && rid == "" {
			saveWeatherRecord(st, u, b)
			return ""
		}
	case "gallery-presentation":
		if method == "POST" && rid == "" {
			a.galleryPresentation(st, u, b)
			return ""
		}
	case "customer-taxonomy":
		if method == "POST" && rid == "" {
			customerTaxonomy(st, u, b)
			return ""
		}
	case "gallery-taxonomy":
		if method == "POST" && rid == "" {
			galleryTaxonomy(st, u, b)
			return ""
		}
	case "gallery-files":
		if method == "POST" && rid == "" {
			a.galleryWrite(st, u, b)
			return ""
		}

	case "restore":
		// Restoration also returns a recovery warning through applyWebChange.
	case "settings":
		if method == "PATCH" && rid == "" {
			requireAdmin(u)
			if value, supplied := b["amapKey"]; supplied && value == "" {
				b = merge(b, M{"amapKey": st.Settings["amapKey"]})
			}
			next := settingsInput(merge(st.Settings, b))
			if _, explicitlySelected := b["galleryRoot"]; explicitlySelected || s(next, "galleryRoot") != s(st.Settings, "galleryRoot") {
				a.Store.requireGalleryReady()
				a.validateGalleryRoot(s(next, "galleryRoot"), u)
			}
			st.Settings = next
			return ""
		}
	case "payments":
		if method == "POST" && rid == "" {
			if !manages(u) {
				fail(403, "收退款登记仅管理员和统筹可用")
			}
			if len(st.Payments) >= 100000 {
				fail(400, "收退款记录已达上限")
			}
			booking := item(st.Bookings, s(b, "bookingId"))
			if s(booking, "kind") != "shoot" {
				fail(400, "休息时段不能登记收退款")
			}
			fields := paymentInput(merge(b, M{"photographerId": booking["photographerId"]}))
			if s(fields, "type") == "refund" && n(fields, "amountCents") > bookingNet(*st, s(booking, "id")) {
				fail(400, "退款不能超过该预约累计净收款")
			}
			r := create(fields)
			st.Payments = append(st.Payments, r)
			return s(r, "id")
		}
	case "packages":
		if !manages(u) {
			fail(403, "套餐设置仅管理员或统筹可用")
		}
		if method == "POST" && rid == "" {
			if len(st.Packages) >= 1000 {
				fail(400, "最多创建 1000 个套餐")
			}
			r := create(packageInput(merge(b, M{"cover": a.Images.materialize(b["cover"], nil)})))
			st.Packages = append(st.Packages, r)
			return s(r, "id")
		}
		r := item(st.Packages, rid)
		if method == "PATCH" {
			cover, exists := b["cover"]
			if !exists {
				cover = r["cover"]
			}
			allowed := []M{}
			if r["cover"] != nil {
				allowed = append(allowed, obj(r["cover"]))
			}
			update(r, packageInput(merge(b, M{"cover": a.Images.materialize(cover, allowed), "feishuUrl": def(b, "feishuUrl", r["feishuUrl"])})))
			return ""
		}
		if method == "DELETE" {
			st.Packages = without(st.Packages, rid)
			return ""
		}
	case "members":
		if method == "POST" && rid == "merge" && s(b, "action") == "merge" {
			if a.Store.fileTx == nil {
				fail(500, "合并事务不可用")
			}
			mergeMembers(st, a.Store.fileTx, u, s(b, "sourceId"), s(b, "targetId"))
			return ""
		}
		if method == "POST" && rid == "" {
			requireAdmin(u)
			if s(b, "username") == "" {
				b = merge(b, M{"username": "person_" + randomID(12)})
			}
			fields := memberInput(b)
			for _, m := range st.Members {
				if s(m, "username") == s(fields, "username") {
					fail(409, "人员标识已被使用")
				}
			}
			r := create(fields)
			st.Members = append(st.Members, r)
			return s(r, "id")
		}
		if method == "PATCH" && rid != "" {
			r := item(st.Members, rid)
			if s(r, "mergedInto") != "" {
				fail(409, "已合并历史档案不可再编辑，请使用合并后的人员")
			}
			if len(b) == 1 && b["availability"] != nil {
				if !(manages(u) || (memberID(u) == rid && (userWorks(u, "photographer") || userWorks(u, "makeup") || userWorks(u, "assistant")))) {
					fail(403, "只能修改自己的可约时段")
				}
				update(r, M{"availability": availability(b["availability"])})
				return ""
			}
			requireAdmin(u)

			fields := memberInput(merge(r, b))
			for _, m := range st.Members {
				if s(m, "id") != rid && s(m, "username") == s(fields, "username") {
					fail(409, "人员标识已被使用")
				}
			}
			validateMemberWorkChange(*st, rid, fields)
			update(r, fields)
			return ""
		}
	case "customers":
		if method == "POST" && rid == "" {
			if len(st.Customers) >= 30000 {
				fail(400, "客户记录已达上限")
			}
			r := create(merge(customerInput(a.Images.customer(b, nil)), M{"ownerId": owner}))
			st.Customers = append(st.Customers, r)
			return s(r, "id")
		}
		r := item(st.Customers, rid)
		if !customerAccess(*st, u, r) {
			fail(403, "只能管理自己的客户")
		}
		if method == "PATCH" {
			for _, key := range []string{"shootingPreferences", "visualStyles", "shootingRestrictions", "serviceTags", "deliveryRequirements"} {
				if _, present := b[key]; !present {
					b[key] = r[key]
				}
			}
			update(r, customerInput(a.Images.customer(b, r)))
			return ""
		}
		if method == "DELETE" {
			for _, booking := range st.Bookings {
				if s(booking, "customerId") == rid {
					fail(409, "客户仍有关联预约，请先解除关联")
				}
			}
			st.Customers = without(st.Customers, rid)
			return ""
		}
	case "bookings":
		if method == "POST" && rid == "" {
			if len(st.Bookings) >= 30000 {
				fail(400, "预约记录已达上限")
			}
			var pricing any
			if s(b, "kind") != "block" {
				pricing = quote(*st, b["pricing"], nil)
			}
			if !manages(u) && !(userWorks(u, "photographer") && s(b, "photographerId") == memberID(u)) {
				fail(403, "只能创建自己的预约")
			}
			preparation := a.Images.preparation(b["preparation"], nil)
			r := create(bookingInput(merge(b, M{"pricing": pricing, "preparation": preparation, "clientConfirmation": pendingClientConfirmation()})))
			applyConfirmation(r, nil, u, now)
			ensureBooking(*st, r, u)
			st.Bookings = append(st.Bookings, r)
			bookingQuickReceipt(st, u, r, b["quickReceipt"], now)
			return s(r, "id")
		}
		r := item(st.Bookings, rid)
		if method == "PATCH" && s(b, "action") == "confirm" {
			if yes(r, "staffManaged") {
				staffRespond(st, u, r, s(b, "staffVersion"), "accept", "")
				return ""
			}
			if !containsStrings(awaiting(r), memberID(u)) || !(userWorks(u, "photographer") || userWorks(u, "makeup") || manages(u)) {
				fail(403, "只能确认分配给自己的待确认预约")
			}
			c := confirmationState(r)
			c[memberID(u)] = now
			r["confirmations"] = c
			if len(awaiting(r)) == 0 {
				r["status"] = "confirmed"
			}
			r["updatedAt"] = now
			return ""
		}
		if !owns(u, r) {
			fail(403, "不能调整他人的预约")
		}
		if method == "PATCH" && len(b) == 1 && b["costs"] != nil {
			if s(r, "kind") != "shoot" {
				fail(400, "休息时段不能登记拍摄成本")
			}
			update(r, M{"costs": costsInput(b["costs"])})
			return ""
		}
		if method == "PATCH" && s(b, "action") == "client-confirmation" {
			confirmed, ok := b["confirmed"].(bool)
			if !ok {
				fail(400, "请明确选择拍前沟通结果")
			}
			if s(r, "kind") != "shoot" || s(r, "status") == "cancelled" {
				fail(400, "休息或已取消的预约不能登记拍前确认")
			}
			if !confirmed {
				r["clientConfirmation"] = pendingClientConfirmation()
			} else {
				if s(r, "customerId") == "" {
					fail(400, "请先关联客户，再登记拍前确认")
				}
				r["clientConfirmation"] = M{"status": "recorded", "note": textField(b, "note", 500), "recordedAt": now, "recordedBy": u.Name, "snapshot": clientConfirmationSnapshot(r)}
			}
			r["updatedAt"] = now
			return ""
		}
		if method == "PATCH" {
			var pricing any
			if s(b, "kind") != "block" {
				v, exists := b["pricing"]
				if !exists {
					v = r["pricing"]
				}
				pricing = quote(*st, v, r["pricing"])
			}
			// PATCH preserves fields omitted by the editor.
			preparation := a.Images.preparation(def(b, "preparation", r["preparation"]), r)
			next := merge(r, bookingInput(merge(b, M{"pricing": pricing, "serviceTypes": def(b, "serviceTypes", r["serviceTypes"]), "costs": def(b, "costs", r["costs"]), "deliveryStatus": def(b, "deliveryStatus", def(r, "deliveryStatus", "untracked")), "deadlines": def(b, "deadlines", r["deadlines"]), "preparation": preparation, "checklist": def(b, "checklist", r["checklist"]), "clientConfirmation": r["clientConfirmation"]})))
			if len(arr(r["costs"])) > 0 && (s(next, "photographerId") != s(r, "photographerId") || s(next, "kind") != "shoot") {
				fail(409, "已有拍摄成本，请保留原摄影师和拍摄类型以保证统计归属")
			}
			refreshClientConfirmation(next, r)
			applyConfirmation(next, r, u, now)
			for _, p := range st.Payments {
				if s(p, "bookingId") == rid && (s(next, "photographerId") != s(r, "photographerId") || s(next, "kind") != "shoot") {
					fail(409, "已有收退款记录，请保留原摄影师和拍摄类型以保证统计归属")
				}
			}
			ensureBooking(*st, next, u)
			update(r, next)
			bookingQuickReceipt(st, u, r, b["quickReceipt"], now)
			return ""
		}
		if method == "DELETE" {
			if len(arr(r["costs"])) > 0 {
				fail(409, "已有拍摄成本的预约须保留，请核对成本后取消预约")
			}
			for _, p := range st.Payments {
				if s(p, "bookingId") == rid {
					fail(409, "已有收退款记录的预约须保留，可取消预约并登记退款")
				}
			}
			for _, m := range st.Media {
				if s(m, "bookingId") == rid {
					fail(409, "预约仍有关联相册，请先解除关联或取消预约")
				}
			}
			st.Bookings = without(st.Bookings, rid)
			return ""
		}
	case "media":
		fields := M{}
		if method == "POST" || method == "PATCH" {
			fields = mediaInput(b)
		}
		checkLink := func() {
			if s(fields, "kind") == "folder" && s(st.Settings, "galleryRoot") != "" {
				a.validateGalleryMedia(*st, u, fields)

			}

			for key, role := range map[string]string{"photographerId": "photographer", "makeupArtistId": "makeup"} {
				if id := s(fields, key); id != "" {
					m := find(st.Members, id)
					if m == nil || !memberWorks(m, role) {
						fail(400, "关联成员不存在或角色不符")
					}
				}
			}
			if id := s(fields, "customerId"); id != "" {
				c := find(st.Customers, id)
				if c == nil || !customerAccess(*st, u, c) {
					fail(403, "无权关联此客户")
				}
			}
			for _, v := range arr(fields["assistantIds"]) {
				m := find(st.Members, fmt.Sprint(v))
				if m == nil || !memberWorks(m, "assistant") {
					fail(400, "请选择助理成员")
				}
			}
			if s(fields, "shotAt") != "" {
				fields["shotAt"] = timestamp(fields["shotAt"])
			}
			if s(fields, "bookingId") != "" && !owns(u, item(st.Bookings, s(fields, "bookingId"))) {
				fail(403, "只能关联自己有权管理的预约")
			}
		}
		if method == "POST" && rid == "" {
			if len(st.Media) >= 30000 {
				fail(400, "作品关联已达上限")
			}
			checkLink()
			r := create(merge(fields, M{"ownerId": owner}))
			st.Media = append(st.Media, r)
			if manages(u) && s(r, "kind") == "folder" && s(st.Settings, "galleryRoot") != "" {
				root := s(st.Settings, "galleryRoot")
				if within(root, s(r, "path")) {
					prefs := obj(st.Settings["galleryPresentation"])
					oldKey := galleryDisplayKey(root, "folder:"+filepath.ToSlash(mustRelative(root, s(r, "path"))))
					if value := prefs[oldKey]; value != nil {
						prefs[galleryDisplayKey(root, "media:"+s(r, "id"))] = value
						delete(prefs, oldKey)
					}
				}
			}
			return s(r, "id")
		}
		r := item(st.Media, rid)
		if !mediaAccess(*st, u, r) {
			fail(403, "只能修改自己有权管理的相册关联")
		}
		if method == "PATCH" {
			checkLink()
			if _, ok := fields["files"]; !ok {
				delete(r, "files")
			}
			update(r, fields)
			return ""
		}
		if method == "DELETE" {
			st.Media = without(st.Media, rid)
			return ""
		}
	}
	fail(404, "接口不存在")
	return ""
}
func revenue(st State, u User, from, to string) M {
	if !manages(u) && !userWorks(u, "photographer") {
		fail(403, "当前角色无权查看营业统计")
	}
	if from == "" {
		from = "2000-01-01"
	}
	if to == "" {
		to = "2199-12-31"
	}
	from = dateInput(from)
	to = dateInput(to)
	if from > to {
		fail(400, "开始日期不能晚于结束日期")
	}
	zero := func() M {
		return M{"unknownCents": int64(0), "wechatCents": int64(0), "alipayCents": int64(0), "dailyCents": int64(0), "dailyDays": int64(0), "count": int64(0), "unpricedCount": int64(0), "bookedCents": int64(0), "completedCents": int64(0), "receiptsCents": int64(0), "refundsCents": int64(0), "netCents": int64(0), "costCents": int64(0), "paidCostCents": int64(0), "unpaidCostCents": int64(0), "estimatedProfitCents": int64(0)}
	}
	rows := []M{}
	byID := map[string]M{}
	for _, m := range st.Members {
		if memberWorks(m, "photographer") && (manages(u) || s(m, "id") == memberID(u)) {
			row := merge(zero(), M{"photographerId": m["id"], "name": m["name"]})
			rows = append(rows, row)
			byID[s(m, "id")] = row
		}
	}
	for _, b := range st.Bookings {
		row := byID[s(b, "photographerId")]
		date := s(b, "start")[:10]
		if row == nil || s(b, "kind") != "shoot" || date < from || date > to {
			continue
		}
		cost, paid := bookingCosts(b)
		row["costCents"] = n(row, "costCents") + cost
		row["paidCostCents"] = n(row, "paidCostCents") + paid
		row["unpaidCostCents"] = n(row, "unpaidCostCents") + cost - paid
		if s(b, "status") == "cancelled" {
			continue
		}
		row["count"] = n(row, "count") + 1
		p := obj(b["pricing"])
		if s(p, "mode") == "none" {
			row["unpricedCount"] = n(row, "unpricedCount") + 1
		}
		row["bookedCents"] = n(row, "bookedCents") + n(p, "totalCents")
		if s(b, "status") == "completed" {
			row["completedCents"] = n(row, "completedCents") + n(p, "totalCents")
		}
	}
	for _, p := range st.Payments {
		row := byID[s(p, "photographerId")]
		if row == nil || s(p, "date") < from || s(p, "date") > to {
			continue
		}
		key := "receiptsCents"
		if s(p, "type") == "refund" {
			key = "refundsCents"
		}
		row[key] = n(row, key) + n(p, "amountCents")
		channel := s(p, "method")
		if channel != "wechat" && channel != "alipay" {
			channel = "unknown"
		}
		amount := n(p, "amountCents")
		if s(p, "type") == "refund" {
			amount = -amount
		}
		row[channel+"Cents"] = n(row, channel+"Cents") + amount
	}
	incomeDays := map[string]bool{}
	for _, income := range st.DailyIncome {
		if !dailyIncomeAccess(u, income) || s(income, "date") < from || s(income, "date") > to {
			continue
		}
		owner := s(income, "ownerId")
		row := byID[owner]
		if row == nil {
			label := "工作室"
			if member := find(st.Members, owner); member != nil {
				label = s(member, "name")
			}
			row = merge(zero(), M{"photographerId": owner, "name": label})
			rows = append(rows, row)
			byID[owner] = row
		}
		row["dailyCents"] = n(row, "dailyCents") + n(income, "amountCents")
		row["wechatCents"] = n(row, "wechatCents") + n(income, "wechatCents")
		row["alipayCents"] = n(row, "alipayCents") + n(income, "alipayCents")
		row["receiptsCents"] = n(row, "receiptsCents") + n(income, "amountCents")
		dayKey := s(income, "ownerId") + ":" + s(income, "date")
		if n(income, "amountCents") > 0 && !incomeDays[dayKey] {
			row["dailyDays"] = n(row, "dailyDays") + 1
			incomeDays[dayKey] = true
		}
	}
	total := zero()
	for _, row := range rows {
		row["netCents"] = n(row, "receiptsCents") - n(row, "refundsCents")
		row["estimatedProfitCents"] = n(row, "bookedCents") + n(row, "dailyCents") - n(row, "costCents")
		for k := range total {
			total[k] = n(total, k) + n(row, k)
		}
	}
	scope := "self"
	if manages(u) {
		scope = "studio"
	}
	return M{"from": from, "to": to, "scope": scope, "total": total, "rows": rows}
}
