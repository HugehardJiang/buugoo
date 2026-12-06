package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"

	"github.com/HugehardJiang/buugoo/internal/cms"
)

// 文章 CMS 接口：公开接口只读且只返回已发布文章；管理接口挂在管理后台并拦截默认密码。

func (s *server) routeCMS(e *echo.Echo, api, console *echo.Group) {
	if s.CMS == nil {
		return
	}
	e.GET("/media/:key", s.publicCMSMedia)
	e.HEAD("/media/:key", s.publicCMSMedia)

	pub := api.Group("/cms")
	pub.GET("/posts", s.publicCMSPosts)
	pub.GET("/posts/:slug", s.publicCMSPost)
	pub.POST("/posts/:slug/view", s.publicCMSPostView)
	pub.GET("/home", s.publicCMSHome)

	m := console.Group("/cms", s.requireStrongConsole)
	m.GET("/posts", s.consoleCMSPosts)
	m.POST("/posts", s.consoleCreateCMSPost)
	m.PUT("/posts/:id", s.consoleUpdateCMSPost)
	m.DELETE("/posts/:id", s.consoleDeleteCMSPost)
	m.POST("/seed", s.consoleSeedCMSPosts)
	m.GET("/home", s.consoleGetCMSHome)
	m.PUT("/home", s.consoleSaveCMSHome)
	m.DELETE("/home", s.consoleResetCMSHome)
	m.GET("/media", s.consoleListCMSMedia)
	m.DELETE("/media/:id", s.consoleDeleteCMSMedia)

	limit := fmt.Sprintf("%dK", s.CMS.MaxMediaBytes()/1024+1024)
	e.POST("/api/v1/console/cms/media", s.consoleUploadCMSMedia, middleware.BodyLimit(limit), s.maintenance, s.requireConsole, s.requireStrongConsole)
}

const (
	cmsPublicCacheControl    = "public, max-age=15, stale-while-revalidate=60"
	cmsPublicCacheMaxEntries = 256
	cmsViewDedupeWindow      = 10 * time.Minute
	cmsViewGuardMaxEntries   = 10000
)

var cmsViewBotTokens = []string{
	"googlebot",
	"bingbot",
	"baiduspider",
	"yandexbot",
	"duckduckbot",
	"bytespider",
	"ahrefsbot",
	"semrushbot",
	"slurp",
	"curl/",
	"wget/",
}

type cmsCacheEntry struct {
	body []byte
	etag string
}

type cmsPublicCache struct {
	mu      sync.RWMutex
	version uint64
	entries map[string]cmsCacheEntry
}

func (c *cmsPublicCache) get(ver uint64, key string) (cmsCacheEntry, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.version != ver || c.entries == nil {
		return cmsCacheEntry{}, false
	}
	entry, ok := c.entries[key]
	return entry, ok
}

func (c *cmsPublicCache) set(ver uint64, key string, entry cmsCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ver < c.version {
		return
	}
	if ver > c.version || c.entries == nil {
		c.version = ver
		c.entries = make(map[string]cmsCacheEntry)
	}
	if len(c.entries) >= cmsPublicCacheMaxEntries {
		c.entries = make(map[string]cmsCacheEntry)
	}
	c.entries[key] = entry
}

type cmsViewGuard struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func (g *cmsViewGuard) allow(key string, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.seen == nil {
		g.seen = make(map[string]time.Time)
	}
	if exp, ok := g.seen[key]; ok && now.Before(exp) {
		return false
	}
	if len(g.seen) >= cmsViewGuardMaxEntries {
		for k, exp := range g.seen {
			if !now.Before(exp) {
				delete(g.seen, k)
			}
		}
		if len(g.seen) >= cmsViewGuardMaxEntries {
			// 容量仍满时批量淘汰部分记录，防止异常流量导致内存无限增长。
			evict := cmsViewGuardMaxEntries / 10
			for k := range g.seen {
				delete(g.seen, k)
				evict--
				if evict <= 0 {
					break
				}
			}
		}
	}
	g.seen[key] = now.Add(cmsViewDedupeWindow)
	return true
}

func (g *cmsViewGuard) forget(key string) {
	g.mu.Lock()
	delete(g.seen, key)
	g.mu.Unlock()
}

func isCMSViewBot(ua string) bool {
	lower := strings.ToLower(strings.TrimSpace(ua))
	if lower == "" {
		return false
	}
	for _, tok := range cmsViewBotTokens {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	return false
}

func (s *server) serveCMSCachedJSON(c echo.Context, cacheKey string, fetch func() (any, error)) error {
	ver := s.CMS.Version()
	entry, ok := s.cmsCache.get(ver, cacheKey)
	if !ok {
		data, err := fetch()
		if err != nil {
			return err
		}
		body, err := json.Marshal(data)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		entry = cmsCacheEntry{
			body: body,
			etag: fmt.Sprintf(`W/"cms-%d-%x"`, ver, sum[:8]),
		}
		if s.CMS.Version() == ver {
			s.cmsCache.set(ver, cacheKey, entry)
		}
	}
	h := c.Response().Header()
	h.Set("ETag", entry.etag)
	h.Set("Cache-Control", cmsPublicCacheControl)
	if etagMatches(c.Request().Header.Get("If-None-Match"), entry.etag) {
		return c.NoContent(http.StatusNotModified)
	}
	return c.JSONBlob(http.StatusOK, entry.body)
}

func (s *server) publicCMSPosts(c echo.Context) error {
	limit, err := queryInt(c, "limit", 0, 1, cms.MaxPublicLimit)
	if err != nil {
		return err
	}
	featuredRaw := strings.ToLower(strings.TrimSpace(c.QueryParam("featured")))
	featured := featuredRaw == "1" || featuredRaw == "true"
	filter := cms.PublicListFilter{
		Category: c.QueryParam("category"),
		Tag:      c.QueryParam("tag"),
		Query:    c.QueryParam("q"),
		Featured: featured,
		Limit:    limit,
	}
	cacheKey := fmt.Sprintf("posts\x00%s\x00%s\x00%s\x00%t\x00%d", filter.Category, filter.Tag, filter.Query, filter.Featured, filter.Limit)
	return s.serveCMSCachedJSON(c, cacheKey, func() (any, error) {
		return s.CMS.ListPublic(c.Request().Context(), filter)
	})
}

func (s *server) publicCMSPost(c echo.Context) error {
	slug := strings.TrimSpace(c.Param("slug"))
	if slug == "" {
		return cms.ErrNotFound
	}
	return s.serveCMSCachedJSON(c, "post\x00"+slug, func() (any, error) {
		return s.CMS.GetPublicBySlug(c.Request().Context(), slug)
	})
}

func (s *server) publicCMSPostView(c echo.Context) error {
	slug := strings.TrimSpace(c.Param("slug"))
	if slug == "" {
		return cms.ErrNotFound
	}
	ctx := c.Request().Context()
	if isCMSViewBot(c.Request().UserAgent()) {
		count, err := s.CMS.GetPublicViewCount(ctx, slug)
		if err != nil {
			return err
		}
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.JSON(http.StatusOK, map[string]any{
			"view_count": count,
			"counted":    false,
		})
	}
	key := c.RealIP() + "\x00" + slug
	if !s.cmsView.allow(key, time.Now()) {
		count, err := s.CMS.GetPublicViewCount(ctx, slug)
		if err != nil {
			return err
		}
		c.Response().Header().Set("Cache-Control", "no-store")
		return c.JSON(http.StatusOK, map[string]any{
			"view_count": count,
			"counted":    false,
		})
	}
	count, err := s.CMS.IncrementView(ctx, slug)
	if err != nil {
		s.cmsView.forget(key)
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, map[string]any{
		"view_count": count,
		"counted":    true,
	})
}

func (s *server) consoleCMSPosts(c echo.Context) error {
	list, err := s.CMS.ListAdmin(c.Request().Context(), cms.AdminListFilter{
		Status:   c.QueryParam("status"),
		Category: c.QueryParam("category"),
		Query:    c.QueryParam("q"),
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{"posts": list})
}

type cmsPostPayload struct {
	Slug        string          `json:"slug"`
	Category    string          `json:"category"`
	Tags        []string        `json:"tags"`
	Title       string          `json:"title"`
	Summary     string          `json:"summary"`
	Content     string          `json:"content"`
	Author      string          `json:"author"`
	CoverURL    string          `json:"cover_url"`
	CoverTheme  string          `json:"cover_theme"`
	Status      string          `json:"status"`
	Featured    bool            `json:"featured"`
	Pinned      bool            `json:"pinned"`
	SortOrder   int             `json:"sort_order"`
	PublishedAt json.RawMessage `json:"published_at"`
}

func (p *cmsPostPayload) toInput() (cms.PostInput, error) {
	pubAt, err := parseOptionalTime(p.PublishedAt)
	if err != nil {
		return cms.PostInput{}, err
	}
	return cms.PostInput{
		Slug:        p.Slug,
		Category:    p.Category,
		Tags:        p.Tags,
		Title:       p.Title,
		Summary:     p.Summary,
		Content:     p.Content,
		Author:      p.Author,
		CoverURL:    p.CoverURL,
		CoverTheme:  p.CoverTheme,
		Status:      p.Status,
		Featured:    p.Featured,
		Pinned:      p.Pinned,
		SortOrder:   p.SortOrder,
		PublishedAt: pubAt,
	}, nil
}

func parseOptionalTime(raw json.RawMessage) (*time.Time, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var str string
	if err := json.Unmarshal(raw, &str); err != nil {
		return nil, badRequest("发布时间格式无效")
	}
	str = strings.TrimSpace(str)
	if str == "" {
		return nil, nil
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, str); err == nil {
			u := t.UTC()
			return &u, nil
		}
	}
	return nil, badRequest("发布时间格式无效")
}

func (s *server) consoleCreateCMSPost(c echo.Context) error {
	var payload cmsPostPayload
	if err := bind(c, &payload); err != nil {
		return err
	}
	in, err := payload.toInput()
	if err != nil {
		return err
	}
	post, err := s.CMS.Create(c.Request().Context(), in)
	if err != nil {
		return err
	}
	s.audit(c, "管理后台新建了文章", "cms_post", post.ID, "slug", post.Slug, "status", post.Status)
	return c.JSON(http.StatusCreated, map[string]any{"post": post})
}

func (s *server) consoleUpdateCMSPost(c echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var payload cmsPostPayload
	if err := bind(c, &payload); err != nil {
		return err
	}
	in, err := payload.toInput()
	if err != nil {
		return err
	}
	post, err := s.CMS.Update(c.Request().Context(), id, in)
	if err != nil {
		return err
	}
	s.audit(c, "管理后台修改了文章", "cms_post", post.ID, "slug", post.Slug, "status", post.Status)
	return c.JSON(http.StatusOK, map[string]any{"post": post})
}

func (s *server) consoleDeleteCMSPost(c echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := s.CMS.Delete(c.Request().Context(), id); err != nil {
		return err
	}
	s.audit(c, "管理后台删除了文章", "cms_post", id)
	return c.NoContent(http.StatusNoContent)
}

func (s *server) consoleSeedCMSPosts(c echo.Context) error {
	created, err := s.CMS.SeedDemo(c.Request().Context())
	if err != nil {
		return err
	}
	s.audit(c, "管理后台载入了示例文章", "created", created)
	return c.JSON(http.StatusOK, map[string]any{"created": created})
}

func (s *server) homeFallbacks() (siteName, fallbackTitle, fallbackTagline string) {
	siteName = s.seoSiteName()
	if s.Config != nil {
		fallbackTitle = s.Config.Home.Title
		fallbackTagline = s.Config.Home.Tagline
	}
	return siteName, fallbackTitle, fallbackTagline
}

func (s *server) fetchCMSHomeWithFallbacks(ctx context.Context, siteName, fallbackTitle, fallbackTagline string) (map[string]any, error) {
	cfg, isDefault, err := s.CMS.GetHomeConfig(ctx, siteName, fallbackTitle, fallbackTagline)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"config":     cfg,
		"is_default": isDefault,
	}, nil
}

func (s *server) publicCMSHome(c echo.Context) error {
	siteName, fallbackTitle, fallbackTagline := s.homeFallbacks()
	cacheKey := fmt.Sprintf("home\x00%s\x00%s\x00%s", siteName, fallbackTitle, fallbackTagline)
	return s.serveCMSCachedJSON(c, cacheKey, func() (any, error) {
		return s.fetchCMSHomeWithFallbacks(c.Request().Context(), siteName, fallbackTitle, fallbackTagline)
	})
}

func (s *server) consoleGetCMSHome(c echo.Context) error {
	siteName, fallbackTitle, fallbackTagline := s.homeFallbacks()
	payload, err := s.fetchCMSHomeWithFallbacks(c.Request().Context(), siteName, fallbackTitle, fallbackTagline)
	if err != nil {
		return err
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.JSON(http.StatusOK, payload)
}

func (s *server) consoleSaveCMSHome(c echo.Context) error {
	var payload cms.HomeConfig
	if err := bind(c, &payload); err != nil {
		return err
	}
	saved, err := s.CMS.SaveHomeConfig(c.Request().Context(), payload)
	if err != nil {
		return err
	}
	s.audit(c, "管理后台修改了官网首页配置")
	return c.JSON(http.StatusOK, map[string]any{"config": saved})
}

func (s *server) consoleResetCMSHome(c echo.Context) error {
	siteName, fallbackTitle, fallbackTagline := s.homeFallbacks()
	cfg, err := s.CMS.ResetHomeConfig(c.Request().Context(), siteName, fallbackTitle, fallbackTagline)
	if err != nil {
		return err
	}
	s.audit(c, "管理后台恢复了官网首页默认配置")
	return c.JSON(http.StatusOK, map[string]any{"config": cfg})
}

func (s *server) publicCMSMedia(c echo.Context) error {
	item, err := s.CMS.GetMediaByKey(c.Request().Context(), c.Param("key"))
	if err != nil {
		return err
	}
	f, err := s.CMS.OpenMedia(item)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cms.ErrMediaNotFound
		}
		return err
	}
	defer f.Close()

	etag := fmt.Sprintf("%q", item.SHA256)
	h := c.Response().Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "public, max-age=31536000, immutable")
	h.Set("ETag", etag)

	disposition := "attachment"
	ctype := "application/octet-stream"
	if item.Kind == cms.MediaKindImage {
		disposition = "inline"
		ctype = item.MIME
	}
	cd := mime.FormatMediaType(disposition, map[string]string{"filename": item.Filename})
	if cd == "" {
		cd = disposition
	}
	h.Set(echo.HeaderContentDisposition, cd)

	if etagMatches(c.Request().Header.Get("If-None-Match"), etag) {
		return c.NoContent(http.StatusNotModified)
	}

	size := item.Size
	if info, err := f.Stat(); err == nil {
		size = info.Size()
	}
	h.Set(echo.HeaderContentLength, strconv.FormatInt(size, 10))
	if c.Request().Method == http.MethodHead {
		h.Set(echo.HeaderContentType, ctype)
		return c.NoContent(http.StatusOK)
	}
	return c.Stream(http.StatusOK, ctype, f)
}

func (s *server) consoleListCMSMedia(c echo.Context) error {
	limit, err := queryInt(c, "limit", 60, 1, cms.MaxMediaLimit)
	if err != nil {
		return err
	}
	offset, err := queryInt(c, "offset", 0, 0, 1<<30)
	if err != nil {
		return err
	}
	res, err := s.CMS.ListMedia(c.Request().Context(), cms.MediaListFilter{
		Kind:   c.QueryParam("kind"),
		Query:  c.QueryParam("q"),
		Limit:  limit,
		Offset: offset,
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, res)
}

func (s *server) consoleUploadCMSMedia(c echo.Context) error {
	fh, err := c.FormFile("file")
	if err != nil {
		if maxErr := s.mediaMaxBytesAPIError(err); maxErr != nil {
			return maxErr
		}
		return badRequest("请选择要上传的文件")
	}
	f, err := fh.Open()
	if err != nil {
		return err
	}
	defer f.Close()

	item, err := s.CMS.UploadMedia(c.Request().Context(), fh.Filename, f)
	if err != nil {
		if maxErr := s.mediaMaxBytesAPIError(err); maxErr != nil {
			return maxErr
		}
		return err
	}
	s.audit(c, "管理后台上传了媒体文件", "cms_media", item.ID, "key", item.Key, "kind", item.Kind, "size", item.Size)
	return c.JSON(http.StatusCreated, map[string]any{"media": item})
}

func (s *server) consoleDeleteCMSMedia(c echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := s.CMS.DeleteMedia(c.Request().Context(), id); err != nil {
		return err
	}
	s.audit(c, "管理后台删除了媒体文件", "cms_media", id)
	return c.NoContent(http.StatusNoContent)
}

func (s *server) mediaMaxBytesAPIError(err error) *apiError {
	var mbe *http.MaxBytesError
	var he *echo.HTTPError
	if errors.As(err, &mbe) || (errors.As(err, &he) && he.Code == http.StatusRequestEntityTooLarge) {
		return &apiError{
			Status:  http.StatusRequestEntityTooLarge,
			Code:    "invalid_file",
			Message: fmt.Sprintf("文件太大，单个文件不能超过 %d MB", s.CMS.MaxMediaBytes()>>20),
		}
	}
	return nil
}

func etagMatches(header, etag string) bool {
	if header == "" || etag == "" {
		return false
	}
	want := strings.TrimPrefix(strings.TrimSpace(etag), "W/")
	for _, part := range strings.Split(header, ",") {
		tag := strings.TrimSpace(part)
		if tag == "*" {
			return true
		}
		tag = strings.TrimPrefix(tag, "W/")
		if tag == want {
			return true
		}
	}
	return false
}
