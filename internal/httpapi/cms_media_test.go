package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/HugehardJiang/buugoo/internal/cms"
	"github.com/HugehardJiang/buugoo/internal/config"
	"github.com/HugehardJiang/buugoo/internal/store/gormstore"
)

func setupCMSMediaServer(t *testing.T, adminPassword string) (http.Handler, *cms.Service) {
	t.Helper()

	rawIndex, err := os.ReadFile(filepath.Join("..", "..", "web", "index.html"))
	if err != nil {
		t.Fatalf("读取 web/index.html 失败: %v", err)
	}
	origFS, origBuilt := loadWebFS, isWebBuilt
	loadWebFS = func() fs.FS {
		return fstest.MapFS{
			"index.html": &fstest.MapFile{Data: rawIndex},
		}
	}
	isWebBuilt = func() bool { return true }
	t.Cleanup(func() {
		loadWebFS = origFS
		isWebBuilt = origBuilt
	})

	db, err := gormstore.Open(config.DatabaseConfig{
		Driver: config.DriverSQLite,
		DSN:    filepath.Join(t.TempDir(), "media.db"),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}

	svc := cms.New(db.Gorm())
	svc.SetMediaDir(t.TempDir())
	cfg := config.Default()
	cfg.Admin.Password = adminPassword
	return New(Deps{Config: cfg, CMS: svc}), svc
}

func loginMediaConsole(t *testing.T, h http.Handler, password string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/console/login", strings.NewReader(fmt.Sprintf(`{"password":%q}`, password)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("管理后台登录失败: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Token == "" {
		t.Fatalf("未返回 token: %s", rec.Body.String())
	}
	return resp.Token
}

func doMultipartMediaUpload(h http.Handler, token, filename string, data []byte) *httptest.ResponseRecorder {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", filename)
	_, _ = fw.Write(data)
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/console/cms/media", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("X-Console-Token", token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestCMSMediaHTTPFlowAndSecurity(t *testing.T) {
	// 1. 默认密码应拦截全部图床管理接口
	weakH, _ := setupCMSMediaServer(t, config.DefaultAdminPassword)
	weakTok := loginMediaConsole(t, weakH, config.DefaultAdminPassword)

	if rec := doMultipartMediaUpload(weakH, weakTok, "a.png", []byte("png")); rec.Code != http.StatusForbidden {
		t.Fatalf("默认密码上传图床应返回 403，实际=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/console/cms/media"},
		{http.MethodDelete, "/api/v1/console/cms/media/1"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("X-Console-Token", weakTok)
		rec := httptest.NewRecorder()
		weakH.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("默认密码请求 %s %s 应返回 403，实际=%d", tc.method, tc.path, rec.Code)
		}
	}

	// 2. 强密码下的鉴权、上传、安全直链、条件缓存、列表与删除
	h, _ := setupCMSMediaServer(t, "strong-media-pass")

	// 未登录 -> 401
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/v1/console/cms/media", nil)
	unauthRec := httptest.NewRecorder()
	h.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("未登录请求列表应返回 401，实际=%d", unauthRec.Code)
	}

	tok := loginMediaConsole(t, h, "strong-media-pass")

	// 缺少文件字段 -> 400
	emptyFormReq := httptest.NewRequest(http.MethodPost, "/api/v1/console/cms/media", strings.NewReader(""))
	emptyFormReq.Header.Set("X-Console-Token", tok)
	emptyFormRec := httptest.NewRecorder()
	h.ServeHTTP(emptyFormRec, emptyFormReq)
	if emptyFormRec.Code != http.StatusBadRequest {
		t.Fatalf("缺少表单文件应返回 400，实际=%d body=%s", emptyFormRec.Code, emptyFormRec.Body.String())
	}

	// 上传安全位图 PNG -> 201
	img := image.NewRGBA(image.Rect(0, 0, 12, 6))
	img.Set(1, 1, color.RGBA{R: 20, G: 80, B: 40, A: 255})
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatal(err)
	}
	pngBytes := pngBuf.Bytes()

	rec := doMultipartMediaUpload(h, tok, "测试封面.png", pngBytes)
	if rec.Code != http.StatusCreated {
		t.Fatalf("上传 PNG 应返回 201，实际=%d body=%s", rec.Code, rec.Body.String())
	}
	var rawMap map[string]map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rawMap); err != nil {
		t.Fatal(err)
	}
	if _, hasPath := rawMap["media"]["path"]; hasPath {
		t.Fatal("返回 JSON 不应暴露内部 path 字段")
	}
	if _, hasSHA := rawMap["media"]["sha256"]; hasSHA {
		t.Fatal("返回 JSON 不应暴露 sha256 字段")
	}

	var imgResp struct {
		Media cms.MediaItem `json:"media"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &imgResp); err != nil {
		t.Fatal(err)
	}
	if imgResp.Media.Kind != cms.MediaKindImage || imgResp.Media.Width != 12 || imgResp.Media.Height != 6 {
		t.Fatalf("图片响应异常: %+v", imgResp.Media)
	}

	// 上传 SVG 与 HTML -> 强制附件下载，禁止内联渲染
	svgBytes := []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	svgRec := doMultipartMediaUpload(h, tok, "xss.svg", svgBytes)
	if svgRec.Code != http.StatusCreated {
		t.Fatalf("上传 SVG 应返回 201，实际=%d body=%s", svgRec.Code, svgRec.Body.String())
	}
	var svgResp struct {
		Media cms.MediaItem `json:"media"`
	}
	if err := json.Unmarshal(svgRec.Body.Bytes(), &svgResp); err != nil {
		t.Fatal(err)
	}
	if svgResp.Media.Kind != cms.MediaKindFile || svgResp.Media.MIME != "application/octet-stream" {
		t.Fatalf("SVG 必须强制转为 file + application/octet-stream，实际=%+v", svgResp.Media)
	}

	htmlBytes := []byte(`<!doctype html><script>alert(document.cookie)</script>`)
	htmlRec := doMultipartMediaUpload(h, tok, "evil.html", htmlBytes)
	if htmlRec.Code != http.StatusCreated {
		t.Fatalf("上传 HTML 应返回 201，实际=%d body=%s", htmlRec.Code, htmlRec.Body.String())
	}
	var htmlResp struct {
		Media cms.MediaItem `json:"media"`
	}
	if err := json.Unmarshal(htmlRec.Body.Bytes(), &htmlResp); err != nil {
		t.Fatal(err)
	}
	if htmlResp.Media.Kind != cms.MediaKindFile || htmlResp.Media.MIME != "application/octet-stream" {
		t.Fatalf("HTML 必须强制转为 file + application/octet-stream，实际=%+v", htmlResp.Media)
	}

	// 公开直链 GET 图片
	sum := sha256.Sum256(pngBytes)
	wantETag := fmt.Sprintf("%q", hex.EncodeToString(sum[:]))

	getImgReq := httptest.NewRequest(http.MethodGet, imgResp.Media.URL, nil)
	getImgRec := httptest.NewRecorder()
	h.ServeHTTP(getImgRec, getImgReq)
	if getImgRec.Code != http.StatusOK {
		t.Fatalf("GET 图片应返回 200，实际=%d", getImgRec.Code)
	}
	if !bytes.Equal(getImgRec.Body.Bytes(), pngBytes) {
		t.Fatal("GET 图片内容不匹配")
	}
	if got := getImgRec.Header().Get("Content-Type"); got != "image/png" {
		t.Fatalf("图片 Content-Type 错误: %q", got)
	}
	if got := getImgRec.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "inline") {
		t.Fatalf("图片 Content-Disposition 应为 inline，实际=%q", got)
	}
	if got := getImgRec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Fatalf("缺少 nosniff 头: %q", got)
	}
	if got := getImgRec.Header().Get("Content-Security-Policy"); got != "default-src 'none'; sandbox" {
		t.Fatalf("CSP 头不匹配: %q", got)
	}
	if got := getImgRec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Fatalf("Cache-Control 头不匹配: %q", got)
	}
	if got := getImgRec.Header().Get("ETag"); got != wantETag {
		t.Fatalf("ETag 不匹配: got=%q want=%q", got, wantETag)
	}

	// HEAD 请求图片
	headReq := httptest.NewRequest(http.MethodHead, imgResp.Media.URL, nil)
	headRec := httptest.NewRecorder()
	h.ServeHTTP(headRec, headReq)
	if headRec.Code != http.StatusOK || headRec.Body.Len() != 0 {
		t.Fatalf("HEAD 应返回 200 且无响应体: code=%d len=%d", headRec.Code, headRec.Body.Len())
	}
	if headRec.Header().Get("ETag") != wantETag || headRec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("HEAD 响应头异常: %+v", headRec.Header())
	}

	// If-None-Match -> 304
	condReq := httptest.NewRequest(http.MethodGet, imgResp.Media.URL, nil)
	condReq.Header.Set("If-None-Match", wantETag)
	condRec := httptest.NewRecorder()
	h.ServeHTTP(condRec, condReq)
	if condRec.Code != http.StatusNotModified || condRec.Body.Len() != 0 {
		t.Fatalf("匹配 ETag 应返回 304，实际=%d len=%d", condRec.Code, condRec.Body.Len())
	}

	// 公开直链 GET SVG / HTML -> 强制 attachment + application/octet-stream
	for _, item := range []cms.MediaItem{svgResp.Media, htmlResp.Media} {
		req := httptest.NewRequest(http.MethodGet, item.URL, nil)
		r := httptest.NewRecorder()
		h.ServeHTTP(r, req)
		if r.Code != http.StatusOK {
			t.Fatalf("GET %s 应返回 200，实际=%d", item.URL, r.Code)
		}
		if got := r.Header().Get("Content-Type"); got != "application/octet-stream" {
			t.Fatalf("%s Content-Type 必须为 application/octet-stream，实际=%q", item.URL, got)
		}
		if got := r.Header().Get("Content-Disposition"); !strings.HasPrefix(got, "attachment") {
			t.Fatalf("%s Content-Disposition 必须为 attachment，实际=%q", item.URL, got)
		}
		if got := r.Header().Get("Content-Security-Policy"); got != "default-src 'none'; sandbox" {
			t.Fatalf("%s 缺少 CSP sandbox，实际=%q", item.URL, got)
		}
	}

	// 404 不应落回 SPA index.html
	for _, missingPath := range []string{
		"/media/20261206-0000000000000000.png",
		"/media/..%2Fetc%2Fpasswd",
	} {
		req := httptest.NewRequest(http.MethodGet, missingPath, nil)
		r := httptest.NewRecorder()
		h.ServeHTTP(r, req)
		if r.Code != http.StatusNotFound {
			t.Fatalf("GET %s 应返回 404，实际=%d", missingPath, r.Code)
		}
		if ct := r.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Fatalf("GET %s 404 应返回 JSON 而非 HTML，实际 Content-Type=%q body=%s", missingPath, ct, r.Body.String())
		}
	}

	// 列表接口筛选
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/console/cms/media?kind=file&q=xss", nil)
	listReq.Header.Set("X-Console-Token", tok)
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("列表查询失败: %d %s", listRec.Code, listRec.Body.String())
	}
	var listResp cms.MediaListResult
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatal(err)
	}
	if listResp.Total != 1 || len(listResp.Items) != 1 || listResp.Items[0].ID != svgResp.Media.ID {
		t.Fatalf("列表筛选结果异常: %+v", listResp)
	}

	// 删除媒体 -> 204，再访问直链 -> 404，再删除 -> 404
	delPath := fmt.Sprintf("/api/v1/console/cms/media/%d", imgResp.Media.ID)
	delReq := httptest.NewRequest(http.MethodDelete, delPath, nil)
	delReq.Header.Set("X-Console-Token", tok)
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("删除媒体应返回 204，实际=%d body=%s", delRec.Code, delRec.Body.String())
	}

	afterDelReq := httptest.NewRequest(http.MethodGet, imgResp.Media.URL, nil)
	afterDelRec := httptest.NewRecorder()
	h.ServeHTTP(afterDelRec, afterDelReq)
	if afterDelRec.Code != http.StatusNotFound {
		t.Fatalf("删除后直链应返回 404，实际=%d", afterDelRec.Code)
	}

	repeatDelReq := httptest.NewRequest(http.MethodDelete, delPath, nil)
	repeatDelReq.Header.Set("X-Console-Token", tok)
	repeatDelRec := httptest.NewRecorder()
	h.ServeHTTP(repeatDelRec, repeatDelReq)
	if repeatDelRec.Code != http.StatusNotFound {
		t.Fatalf("重复删除应返回 404，实际=%d", repeatDelRec.Code)
	}
}

func TestCMSMediaUploadMaxBytesErrorMapping(t *testing.T) {
	h, svc := setupCMSMediaServer(t, "strong-media-pass")
	tok := loginMediaConsole(t, h, "strong-media-pass")

	// 直接构造超过 BodyLimit（33MB）的流式请求（无 Content-Length），触发 MaxBytesReader / BodyLimit 读取错误
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write([]byte("--boundary\r\nContent-Disposition: form-data; name=\"file\"; filename=\"big.bin\"\r\nContent-Type: application/octet-stream\r\n\r\n"))
		chunk := make([]byte, 1<<20)
		limitMB := int(svc.MaxMediaBytes()>>20) + 2
		for i := 0; i < limitMB; i++ {
			if _, err := pw.Write(chunk); err != nil {
				_ = pw.Close()
				return
			}
		}
		_, _ = pw.Write([]byte("\r\n--boundary--\r\n"))
		_ = pw.Close()
	}()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/console/cms/media", pr)
	req.ContentLength = -1
	req.Header.Set("Content-Type", "multipart/form-data; boundary=boundary")
	req.Header.Set("X-Console-Token", tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("超大上传应返回 413，实际=%d body=%s", rec.Code, rec.Body.String())
	}

	// 验证 http.MaxBytesError 映射辅助函数返回 413 invalid_file
	srv := &server{Deps: Deps{CMS: svc}}
	apiErr := srv.mediaMaxBytesAPIError(fmt.Errorf("wrapped: %w", &http.MaxBytesError{Limit: svc.MaxMediaBytes()}))
	if apiErr == nil || apiErr.Status != http.StatusRequestEntityTooLarge || apiErr.Code != "invalid_file" {
		t.Fatalf("MaxBytesError 应映射为 413 invalid_file，实际=%+v", apiErr)
	}
}
