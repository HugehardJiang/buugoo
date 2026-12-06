package cms

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"
)

// 媒体图床类型、上限与错误定义。
const (
	MediaKindImage       = "image"
	MediaKindFile        = "file"
	DefaultMaxMediaBytes = 32 << 20
	MaxMediaLimit        = 200
	defaultMediaLimit    = 60
)

// ErrMediaNotFound 表示请求的媒体文件不存在。
var ErrMediaNotFound = errors.New("没有这个文件")

var mediaKeyRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)

var safeImageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

// mediaRow 是 cms_media 表对应的持久化模型。
type mediaRow struct {
	ID        uint64    `gorm:"primaryKey"`
	Key       string    `gorm:"column:media_key;size:64;uniqueIndex;not null"`
	Filename  string    `gorm:"size:255;not null"`
	Kind      string    `gorm:"size:16;index;not null;default:'file'"`
	MIME      string    `gorm:"size:128;not null"`
	Size      int64     `gorm:"not null"`
	Width     int       `gorm:"not null;default:0"`
	Height    int       `gorm:"not null;default:0"`
	SHA256    string    `gorm:"size:64;index;not null"`
	Path      string    `gorm:"size:255;not null"`
	CreatedAt time.Time `gorm:"index"`
}

func (mediaRow) TableName() string { return "cms_media" }

// MediaItem 是媒体文件的视图模型。
type MediaItem struct {
	ID        uint64    `json:"id"`
	Key       string    `json:"key"`
	URL       string    `json:"url"`
	Filename  string    `json:"filename"`
	Kind      string    `json:"kind"`
	MIME      string    `json:"mime"`
	Size      int64     `json:"size"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	SHA256    string    `json:"-"`
	Path      string    `json:"-"`
	CreatedAt time.Time `json:"created_at"`
}

// MediaListFilter 是媒体文件列表的查询条件。
type MediaListFilter struct {
	Kind   string
	Query  string
	Limit  int
	Offset int
}

// MediaListResult 是媒体文件列表与统计信息的返回结构。
type MediaListResult struct {
	Items      []MediaItem `json:"items"`
	Total      int64       `json:"total"`
	TotalBytes int64       `json:"total_bytes"`
	ImageCount int64       `json:"image_count"`
	FileCount  int64       `json:"file_count"`
}

// UploadMedia 校验并保存上传到图床的图片或附件。
// 仅安全位图（JPEG/PNG/GIF/WebP/AVIF）标记为 image，其余文件一律作为普通下载附件保存。
func (s *Service) UploadMedia(ctx context.Context, filename string, r io.Reader) (*MediaItem, error) {
	if s.mediaDir == "" {
		return nil, errors.New("图床存储目录未配置")
	}
	if r == nil {
		return nil, &UserError{"文件是空的"}
	}

	limit := s.MaxMediaBytes()
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("读取上传文件: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, &UserError{fmt.Sprintf("文件太大，单个文件不能超过 %d MB", limit>>20)}
	}
	if len(data) == 0 {
		return nil, &UserError{"文件是空的"}
	}

	cleanFilename := cleanMediaName(filename)
	kind, mimeType, ext, width, height := detectMedia(cleanFilename, data)

	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return nil, fmt.Errorf("生成文件标识: %w", err)
	}
	now := s.now().UTC()
	key := now.Format("20060102") + "-" + hex.EncodeToString(rnd[:]) + ext
	relPath := path.Join(now.Format("2006"), now.Format("01"), key)
	absPath, err := s.resolveMediaPath(relPath)
	if err != nil {
		return nil, err
	}
	if err := writeMediaAtomic(absPath, data); err != nil {
		return nil, err
	}

	sum := sha256.Sum256(data)
	row := mediaRow{
		Key:       key,
		Filename:  cleanFilename,
		Kind:      kind,
		MIME:      mimeType,
		Size:      int64(len(data)),
		Width:     width,
		Height:    height,
		SHA256:    hex.EncodeToString(sum[:]),
		Path:      relPath,
		CreatedAt: now,
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		_ = os.Remove(absPath)
		return nil, err
	}
	item := toMediaItem(&row)
	return &item, nil
}

// ListMedia 按类型和关键词分页查询图床文件，并返回聚合统计。
func (s *Service) ListMedia(ctx context.Context, filter MediaListFilter) (*MediaListResult, error) {
	kind := strings.ToLower(strings.TrimSpace(filter.Kind))
	if kind != "" && kind != MediaKindImage && kind != MediaKindFile {
		return nil, &UserError{"文件类型筛选无效，可选值：image、file"}
	}

	limit := filter.Limit
	if limit <= 0 {
		limit = defaultMediaLimit
	}
	if limit > MaxMediaLimit {
		limit = MaxMediaLimit
	}
	offset := max(filter.Offset, 0)

	q := strings.ToLower(strings.TrimSpace(filter.Query))
	base := s.db.WithContext(ctx).Model(&mediaRow{})
	if kind != "" {
		base = base.Where("kind = ?", kind)
	}
	if q != "" {
		like := "%" + escapeLike(q) + "%"
		base = base.Where("(LOWER(filename) LIKE ? ESCAPE '!' OR LOWER(media_key) LIKE ? ESCAPE '!')", like, like)
	}

	var agg struct {
		Total      int64 `gorm:"column:total"`
		TotalBytes int64 `gorm:"column:total_bytes"`
		ImageCount int64 `gorm:"column:image_count"`
		FileCount  int64 `gorm:"column:file_count"`
	}
	if err := base.Session(&gorm.Session{}).
		Select(
			"COUNT(*) AS total, "+
				"COALESCE(SUM(size), 0) AS total_bytes, "+
				"COALESCE(SUM(CASE WHEN kind = ? THEN 1 ELSE 0 END), 0) AS image_count, "+
				"COALESCE(SUM(CASE WHEN kind = ? THEN 1 ELSE 0 END), 0) AS file_count",
			MediaKindImage, MediaKindFile,
		).
		Scan(&agg).Error; err != nil {
		return nil, err
	}

	var rows []mediaRow
	if err := base.Session(&gorm.Session{}).
		Order("id DESC").
		Limit(limit).
		Offset(offset).
		Find(&rows).Error; err != nil {
		return nil, err
	}

	items := make([]MediaItem, len(rows))
	for i := range rows {
		items[i] = toMediaItem(&rows[i])
	}
	return &MediaListResult{
		Items:      items,
		Total:      agg.Total,
		TotalBytes: agg.TotalBytes,
		ImageCount: agg.ImageCount,
		FileCount:  agg.FileCount,
	}, nil
}

// GetMediaByKey 按唯一媒体键读取记录，键格式非法或不存在时返回 ErrMediaNotFound。
func (s *Service) GetMediaByKey(ctx context.Context, key string) (*MediaItem, error) {
	if !validMediaKey(key) {
		return nil, ErrMediaNotFound
	}
	var row mediaRow
	if err := s.db.WithContext(ctx).Where("media_key = ?", key).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrMediaNotFound
		}
		return nil, err
	}
	item := toMediaItem(&row)
	return &item, nil
}

// OpenMedia 校验文件路径未越界后打开媒体文件。
func (s *Service) OpenMedia(item *MediaItem) (*os.File, error) {
	if item == nil || item.Path == "" {
		return nil, ErrMediaNotFound
	}
	target, err := s.resolveMediaPath(item.Path)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(target)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		_ = f.Close()
		if err != nil {
			return nil, err
		}
		return nil, ErrMediaNotFound
	}
	return f, nil
}

// DeleteMedia 删除指定的图床记录，并清理磁盘上的对应文件。
func (s *Service) DeleteMedia(ctx context.Context, id uint64) error {
	if id == 0 {
		return ErrMediaNotFound
	}
	var row mediaRow
	if err := s.db.WithContext(ctx).First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrMediaNotFound
		}
		return err
	}
	res := s.db.WithContext(ctx).Delete(&mediaRow{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrMediaNotFound
	}
	if s.mediaDir != "" && row.Path != "" {
		target, err := s.resolveMediaPath(row.Path)
		if err == nil {
			if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

func (s *Service) resolveMediaPath(rel string) (string, error) {
	if s.mediaDir == "" {
		return "", errors.New("图床存储目录未配置")
	}
	base, err := filepath.Abs(s.mediaDir)
	if err != nil {
		return "", err
	}
	cleanRel := filepath.Clean(filepath.FromSlash(strings.TrimSpace(rel)))
	if cleanRel == "" || cleanRel == "." || filepath.IsAbs(cleanRel) ||
		cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) {
		return "", ErrMediaNotFound
	}
	target, err := filepath.Abs(filepath.Join(base, cleanRel))
	if err != nil {
		return "", err
	}
	diff, err := filepath.Rel(base, target)
	if err != nil || diff == "." || diff == ".." || strings.HasPrefix(diff, ".."+string(filepath.Separator)) {
		return "", errors.New("媒体文件路径越界")
	}
	return target, nil
}

func writeMediaAtomic(absPath string, data []byte) error {
	dir := filepath.Dir(absPath)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("创建图床目录: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("创建临时文件: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入图床文件: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件: %w", err)
	}
	_ = os.Chmod(tmpPath, 0o640)
	if err := os.Rename(tmpPath, absPath); err != nil {
		return fmt.Errorf("保存图床文件: %w", err)
	}
	cleanup = false
	return nil
}

func validMediaKey(key string) bool {
	if key == "" || len(key) > 64 || strings.Contains(key, "..") {
		return false
	}
	return mediaKeyRe.MatchString(key)
}

func toMediaItem(r *mediaRow) MediaItem {
	return MediaItem{
		ID:        r.ID,
		Key:       r.Key,
		URL:       "/media/" + r.Key,
		Filename:  r.Filename,
		Kind:      r.Kind,
		MIME:      r.MIME,
		Size:      r.Size,
		Width:     r.Width,
		Height:    r.Height,
		SHA256:    r.SHA256,
		Path:      r.Path,
		CreatedAt: r.CreatedAt,
	}
}

func detectMedia(filename string, data []byte) (kind, mimeType, ext string, width, height int) {
	sniffed := http.DetectContentType(data)
	if imgExt, ok := safeImageTypes[sniffed]; ok {
		if sniffed == "image/webp" {
			width, height = parseWebPDimensions(data)
		} else if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
			width, height = cfg.Width, cfg.Height
		}
		return MediaKindImage, sniffed, imgExt, width, height
	}
	if isAVIF(data) {
		return MediaKindImage, "image/avif", ".avif", 0, 0
	}
	return MediaKindFile, "application/octet-stream", safeExt(filename), 0, 0
}

// isAVIF 检查 ISO BMFF ftyp 容器是否为 avif 或 avis。
func isAVIF(data []byte) bool {
	if len(data) < 12 || string(data[4:8]) != "ftyp" {
		return false
	}
	boxSize := binary.BigEndian.Uint32(data[0:4])
	if boxSize < 12 {
		return false
	}
	end := len(data)
	if uint64(boxSize) < uint64(end) {
		end = int(boxSize)
	}
	major := string(data[8:12])
	if major == "avif" || major == "avis" {
		return true
	}
	for off := 16; off+4 <= end; off += 4 {
		brand := string(data[off : off+4])
		if brand == "avif" || brand == "avis" {
			return true
		}
	}
	return false
}

// parseWebPDimensions 从 RIFF WEBP 容器的 VP8X/VP8/VP8L 块中解析宽高。
func parseWebPDimensions(data []byte) (int, int) {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return 0, 0
	}
	off := 12
	for off+8 <= len(data) {
		chunkType := string(data[off : off+4])
		chunkSize := binary.LittleEndian.Uint32(data[off+4 : off+8])
		payloadStart := off + 8
		if uint64(payloadStart)+uint64(chunkSize) > uint64(len(data)) {
			break
		}
		payload := data[payloadStart : payloadStart+int(chunkSize)]
		switch chunkType {
		case "VP8X":
			if len(payload) >= 10 {
				w := 1 + (int(payload[4]) | int(payload[5])<<8 | int(payload[6])<<16)
				h := 1 + (int(payload[7]) | int(payload[8])<<8 | int(payload[9])<<16)
				return w, h
			}
		case "VP8 ":
			if len(payload) >= 10 && payload[3] == 0x9d && payload[4] == 0x01 && payload[5] == 0x2a {
				w := int(binary.LittleEndian.Uint16(payload[6:8]) & 0x3fff)
				h := int(binary.LittleEndian.Uint16(payload[8:10]) & 0x3fff)
				return w, h
			}
		case "VP8L":
			if len(payload) >= 5 && payload[0] == 0x2f {
				bits := binary.LittleEndian.Uint32(payload[1:5])
				w := int(bits&0x3fff) + 1
				h := int((bits>>14)&0x3fff) + 1
				return w, h
			}
		}
		advance := int(chunkSize) + int(chunkSize&1)
		off = payloadStart + advance
	}
	return 0, 0
}

// cleanMediaName 去掉路径与控制字符，保留原始文件名用于展示。
func cleanMediaName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		name = "未命名"
	}
	if utf8.RuneCountInString(name) > 120 {
		ext := filepath.Ext(name)
		if utf8.RuneCountInString(ext) > 20 {
			ext = ""
		}
		r := []rune(strings.TrimSuffix(name, ext))
		name = string(r[:min(len(r), 100)]) + ext
	}
	return name
}

// safeExt 返回保存到磁盘用的扩展名（只保留小写字母数字）。
func safeExt(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if len(ext) <= 1 || len(ext) > 12 {
		return ""
	}
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return ""
		}
	}
	return ext
}

func escapeLike(s string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(s)
}
