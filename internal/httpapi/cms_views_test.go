package httpapi

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/labstack/echo/v4"

	"github.com/HugehardJiang/buugoo/internal/cms"
	"github.com/HugehardJiang/buugoo/internal/config"
	"github.com/HugehardJiang/buugoo/internal/store/gormstore"
)

func setupCMSViewsServer(t *testing.T, adminPassword string) (http.Handler, *cms.Service) {
	t.Helper()
	db, err := gormstore.Open(config.DatabaseConfig{
		Driver: config.DriverSQLite,
		DSN:    filepath.Join(t.TempDir(), "cms_views.db"),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	svc := cms.New(db.Gorm())
	cfg := config.Default()
	cfg.Admin.Password = adminPassword
	return New(Deps{Config: cfg, CMS: svc}), svc
}

func TestPublicCMSPostViewDedupeAndBots(t *testing.T) {
	h, svc := setupCMSViewsServer(t, "StrongPass#2026")
	ctx := context.Background()

	if _, err := svc.Create(ctx, cms.PostInput{
		Slug:    "hello-views",
		Title:   "浏览量文章",
		Summary: "摘要",
		Content: "正文",
		Status:  cms.StatusPublished,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, cms.PostInput{
		Slug:   "draft-views",
		Title:  "草稿文章",
		Status: cms.StatusDraft,
	}); err != nil {
		t.Fatal(err)
	}

	postView := func(slug, ip, ua string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/cms/posts/"+slug+"/view", nil)
		if ip != "" {
			req.RemoteAddr = ip + ":12345"
		}
		if ua != "" {
			req.Header.Set("User-Agent", ua)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 不存在与未发布文章返回 404。
	if rec := postView("not-found", "203.0.113.1", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("不存在文章期望 404，实际=%d", rec.Code)
	}
	if rec := postView("draft-views", "203.0.113.1", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("草稿文章期望 404，实际=%d", rec.Code)
	}

	type viewResp struct {
		ViewCount int64 `json:"view_count"`
		Counted   bool  `json:"counted"`
	}
	decodeView := func(rec *httptest.ResponseRecorder) viewResp {
		t.Helper()
		if rec.Code != http.StatusOK {
			t.Fatalf("期望 200，实际=%d body=%s", rec.Code, rec.Body.String())
		}
		var out viewResp
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("解析响应失败: %v body=%s", err, rec.Body.String())
		}
		return out
	}

	// 首次浏览计数。
	r1 := decodeView(postView("hello-views", "203.0.113.10", "Mozilla/5.0"))
	if !r1.Counted || r1.ViewCount != 1 {
		t.Fatalf("首次浏览应自增: %+v", r1)
	}

	// 同 IP 10 分钟内重复请求不去重自增。
	r2 := decodeView(postView("hello-views", "203.0.113.10", "Mozilla/5.0"))
	if r2.Counted || r2.ViewCount != 1 {
		t.Fatalf("同 IP 重复访问不应自增: %+v", r2)
	}

	// 换 IP 应自增。
	r3 := decodeView(postView("hello-views", "203.0.113.11", "Mozilla/5.0"))
	if !r3.Counted || r3.ViewCount != 2 {
		t.Fatalf("不同 IP 访问应自增: %+v", r3)
	}

	// 典型爬虫与命令行抓取工具不计数，但仍返回最新浏览量。
	botUAs := []string{
		"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
		"Mozilla/5.0 (compatible; bingbot/2.0)",
		"Baiduspider+(+http://www.baidu.com/search/spider.htm)",
		"curl/8.4.0",
		"Wget/1.21.4",
		"Mozilla/5.0 (compatible; Bytespider)",
	}
	for i, ua := range botUAs {
		ip := fmt.Sprintf("198.51.100.%d", i+1)
		rb := decodeView(postView("hello-views", ip, ua))
		if rb.Counted || rb.ViewCount != 2 {
			t.Fatalf("爬虫/抓取器 UA(%q) 不应计入浏览量: %+v", ua, rb)
		}
	}

	// HeadlessChrome 与 Edg/ 绝不能被屏蔽。
	rChrome := decodeView(postView("hello-views", "198.51.100.50", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) HeadlessChrome/125.0.0.0 Safari/537.36"))
	if !rChrome.Counted || rChrome.ViewCount != 3 {
		t.Fatalf("HeadlessChrome 不应被屏蔽: %+v", rChrome)
	}
	rEdge := decodeView(postView("hello-views", "198.51.100.51", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36 Edg/125.0.0.0"))
	if !rEdge.Counted || rEdge.ViewCount != 4 {
		t.Fatalf("Edg/ 不应被屏蔽: %+v", rEdge)
	}
}

func TestCMSViewGuardCapAndExpiry(t *testing.T) {
	var g cmsViewGuard
	t0 := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)

	if !g.allow("1.1.1.1\x00post-a", t0) {
		t.Fatal("首次访问应允许计数")
	}
	if g.allow("1.1.1.1\x00post-a", t0.Add(5*time.Minute)) {
		t.Fatal("10 分钟内重复访问应被去重")
	}
	if !g.allow("1.1.1.1\x00post-a", t0.Add(10*time.Minute)) {
		t.Fatal("过期后应允许重新计数")
	}

	// 并发下同键只应有 1 个允许计数。
	var wg sync.WaitGroup
	allowed := 0
	var mu sync.Mutex
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if g.allow("2.2.2.2\x00post-b", t0) {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != 1 {
		t.Fatalf("并发同 IP 同文章应仅允许 1 次计数，实际=%d", allowed)
	}

	// 超过 10000 条容量上限时应清理过期项并严控 map 大小。
	for i := range cmsViewGuardMaxEntries + 50 {
		g.allow(fmt.Sprintf("10.0.%d.%d\x00slug", i/256, i%256), t0.Add(time.Duration(i)*time.Millisecond))
	}
	if len(g.seen) > cmsViewGuardMaxEntries {
		t.Fatalf("去重表条数超过上限 %d: len=%d", cmsViewGuardMaxEntries, len(g.seen))
	}
}

func TestPublicCMSCacheETagAndInvalidation(t *testing.T) {
	h, svc := setupCMSViewsServer(t, "StrongPass#2026")
	ctx := context.Background()

	if _, err := svc.Create(ctx, cms.PostInput{
		Slug:    "etag-post",
		Title:   "缓存测试文章",
		Summary: "摘要",
		Content: "正文内容",
		Status:  cms.StatusPublished,
	}); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/api/v1/cms/posts", "/api/v1/cms/posts/etag-post", "/api/v1/cms/home"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s 失败: %d %s", path, rec.Code, rec.Body.String())
		}
		if got := rec.Header().Get("Cache-Control"); got != cmsPublicCacheControl {
			t.Fatalf("GET %s Cache-Control=%q，期望=%q", path, got, cmsPublicCacheControl)
		}
		etag := rec.Header().Get("ETag")
		if !strings.HasPrefix(etag, `W/"cms-`) {
			t.Fatalf("GET %s 应输出弱 ETag，实际=%q", path, etag)
		}

		// 带 If-None-Match 命中 304。
		req304 := httptest.NewRequest(http.MethodGet, path, nil)
		req304.Header.Set("If-None-Match", etag)
		rec304 := httptest.NewRecorder()
		h.ServeHTTP(rec304, req304)
		if rec304.Code != http.StatusNotModified {
			t.Fatalf("GET %s 带匹配 ETag 期望 304，实际=%d", path, rec304.Code)
		}
		if rec304.Header().Get("ETag") != etag {
			t.Fatalf("304 响应应保留 ETag，期望=%q 实际=%q", etag, rec304.Header().Get("ETag"))
		}
	}

	// 记录旧 ETag，随后上报浏览量触发缓存和 ETag 失效。
	reqOld := httptest.NewRequest(http.MethodGet, "/api/v1/cms/posts/etag-post", nil)
	recOld := httptest.NewRecorder()
	h.ServeHTTP(recOld, reqOld)
	oldPostETag := recOld.Header().Get("ETag")

	reqView := httptest.NewRequest(http.MethodPost, "/api/v1/cms/posts/etag-post/view", nil)
	reqView.RemoteAddr = "203.0.113.99:9000"
	recView := httptest.NewRecorder()
	h.ServeHTTP(recView, reqView)
	if recView.Code != http.StatusOK {
		t.Fatalf("POST view 失败: %d", recView.Code)
	}

	reqNew := httptest.NewRequest(http.MethodGet, "/api/v1/cms/posts/etag-post", nil)
	reqNew.Header.Set("If-None-Match", oldPostETag)
	recNew := httptest.NewRecorder()
	h.ServeHTTP(recNew, reqNew)
	if recNew.Code != http.StatusOK {
		t.Fatalf("写后旧 ETag 应失效返回 200，实际=%d", recNew.Code)
	}
	if recNew.Header().Get("ETag") == oldPostETag {
		t.Fatalf("写后 ETag 应变化，仍为 %q", oldPostETag)
	}
	var detail cms.PublicDetailResult
	if err := json.Unmarshal(recNew.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Post.ViewCount != 1 {
		t.Fatalf("失效后应返回最新 view_count=1，实际=%d", detail.Post.ViewCount)
	}

	// consoleGetCMSHome 必须直查数据库并返回 Cache-Control: no-store。
	token := loginMediaConsole(t, h, "StrongPass#2026")
	reqAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/console/cms/home", nil)
	reqAdmin.Header.Set("X-Console-Token", token)
	recAdmin := httptest.NewRecorder()
	h.ServeHTTP(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusOK {
		t.Fatalf("consoleGetCMSHome 失败: %d %s", recAdmin.Code, recAdmin.Body.String())
	}
	if got := recAdmin.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("consoleGetCMSHome Cache-Control 必须为 no-store，实际=%q", got)
	}
	if etag := recAdmin.Header().Get("ETag"); etag != "" {
		t.Fatalf("consoleGetCMSHome 不应带公开缓存 ETag，实际=%q", etag)
	}

	// 测试进程内缓存 256 条上限清空保护。
	var cache cmsPublicCache
	for i := range cmsPublicCacheMaxEntries + 20 {
		cache.set(1, fmt.Sprintf("k-%d", i), cmsCacheEntry{body: []byte(`{}`), etag: `W/"cms-1-x"`})
	}
	if len(cache.entries) > cmsPublicCacheMaxEntries {
		t.Fatalf("公开缓存条数超过上限 %d: len=%d", cmsPublicCacheMaxEntries, len(cache.entries))
	}
}

func TestAPIGzipAndStreamingSkip(t *testing.T) {
	h, svc := setupCMSViewsServer(t, "StrongPass#2026")
	ctx := context.Background()

	if _, err := svc.Create(ctx, cms.PostInput{
		Slug:    "gzip-post",
		Title:   "Gzip 压缩测试文章",
		Summary: strings.Repeat("这是一段足够长的摘要内容用于验证 gzip 压缩。", 4),
		Content: "正文",
		Status:  cms.StatusPublished,
	}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/cms/posts", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/cms/posts 失败: %d", rec.Code)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("期望 Content-Encoding: gzip，实际=%q", got)
	}
	gr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("构造 gzip reader 失败: %v", err)
	}
	defer gr.Close()
	raw, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("解压响应失败: %v", err)
	}
	var list cms.PublicListResult
	if err := json.Unmarshal(raw, &list); err != nil {
		t.Fatalf("解压后 JSON 无效: %v", err)
	}
	if len(list.Posts) != 1 || list.Posts[0].Slug != "gzip-post" {
		t.Fatalf("解压内容与预期不符: %+v", list.Posts)
	}

	// 验证流式、上传、媒体路径跳过 gzip，普通接口启用 gzip。
	e := echo.New()
	skipPaths := []struct {
		path   string
		accept string
		want   bool
	}{
		{"/api/v1/chat", "", true},
		{"/api/v1/conversations/1/regenerate", "", true},
		{"/api/v1/conversations/1/live", "", true},
		{"/api/v1/uploads/99", "", true},
		{"/media/abc", "", true},
		{"/api/v1/tasks/stream", "", true},
		{"/api/v1/events", "", true},
		{"/api/v1/any", "text/event-stream", true},
		{"/api/v1/cms/posts", "application/json", false},
		{"/api/v1/cms/posts/hello", "application/json", false},
		{"/api/v1/cms/home", "application/json", false},
	}
	for _, tc := range skipPaths {
		r := httptest.NewRequest(http.MethodGet, tc.path, nil)
		if tc.accept != "" {
			r.Header.Set("Accept", tc.accept)
		}
		c := e.NewContext(r, httptest.NewRecorder())
		if got := skipAPIGzip(c); got != tc.want {
			t.Fatalf("skipAPIGzip(%q, Accept=%q) = %v，期望=%v", tc.path, tc.accept, got, tc.want)
		}
	}
}
