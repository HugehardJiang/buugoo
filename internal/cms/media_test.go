package cms_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HugehardJiang/buugoo/internal/cms"
	"github.com/HugehardJiang/buugoo/internal/store/gormstore"
)

func TestMediaMigrationIdempotent(t *testing.T) {
	forEachDB(t, func(t *testing.T, db *gormstore.DB) {
		ctx := context.Background()
		if err := db.Migrate(ctx); err != nil {
			t.Fatalf("重复执行迁移失败: %v", err)
		}
		pending, err := db.Pending(ctx)
		if err != nil || pending {
			t.Fatalf("迁移后不应有未完成项: pending=%v err=%v", pending, err)
		}
		statuses, err := db.Status(ctx)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, st := range statuses {
			if st.ID == "202612060029_cms_media" {
				found = st.Applied
			}
		}
		if !found {
			t.Fatal("未找到已应用的 202612060029_cms_media 迁移记录")
		}
		if !db.Gorm().Migrator().HasTable("cms_media") {
			t.Fatal("迁移后缺少 cms_media 表")
		}
	})
}

func TestServiceMediaDefaultsAndUnconfiguredDir(t *testing.T) {
	forEachDB(t, func(t *testing.T, db *gormstore.DB) {
		db.Gorm().Exec("DELETE FROM cms_media")
		ctx := context.Background()
		svc := cms.New(db.Gorm())

		if got := svc.MaxMediaBytes(); got != cms.DefaultMaxMediaBytes {
			t.Fatalf("未设置媒体目录时 MaxMediaBytes 应为 %d，实际=%d", cms.DefaultMaxMediaBytes, got)
		}
		if _, err := svc.UploadMedia(ctx, "a.png", bytes.NewReader(makePNG(t, 4, 4))); err == nil {
			t.Fatal("未配置媒体目录时上传应返回明确错误")
		}
		if _, err := svc.OpenMedia(&cms.MediaItem{Path: "2026/12/test.png"}); err == nil {
			t.Fatal("未配置媒体目录时打开文件应返回明确错误")
		}

		res, err := svc.ListMedia(ctx, cms.MediaListFilter{})
		if err != nil {
			t.Fatalf("空表 ListMedia 失败: %v", err)
		}
		if len(res.Items) != 0 || res.Total != 0 || res.TotalBytes != 0 || res.ImageCount != 0 || res.FileCount != 0 {
			t.Fatalf("空表统计应全为 0，实际=%+v", res)
		}
	})
}

func TestUploadMediaTypesAndDimensions(t *testing.T) {
	forEachDB(t, func(t *testing.T, db *gormstore.DB) {
		db.Gorm().Exec("DELETE FROM cms_media")
		ctx := context.Background()
		mediaDir := t.TempDir()
		svc := cms.New(db.Gorm())
		svc.SetMediaDir(mediaDir)
		fixedTime := time.Date(2026, 12, 6, 8, 30, 0, 0, time.UTC)
		svc.SetNow(func() time.Time { return fixedTime })

		cases := []struct {
			name     string
			filename string
			data     []byte
			wantKind string
			wantMIME string
			wantExt  string
			wantW    int
			wantH    int
		}{
			{
				name:     "png",
				filename: "demo.png",
				data:     makePNG(t, 17, 9),
				wantKind: cms.MediaKindImage,
				wantMIME: "image/png",
				wantExt:  ".png",
				wantW:    17,
				wantH:    9,
			},
			{
				name:     "jpeg",
				filename: "photo.jpeg",
				data:     makeJPEG(t, 23, 13),
				wantKind: cms.MediaKindImage,
				wantMIME: "image/jpeg",
				wantExt:  ".jpg",
				wantW:    23,
				wantH:    13,
			},
			{
				name:     "gif",
				filename: "anim.gif",
				data:     makeGIF(t, 11, 7),
				wantKind: cms.MediaKindImage,
				wantMIME: "image/gif",
				wantExt:  ".gif",
				wantW:    11,
				wantH:    7,
			},
			{
				name:     "webp-vp8",
				filename: "lossy.webp",
				data:     makeWebPVP8(320, 240),
				wantKind: cms.MediaKindImage,
				wantMIME: "image/webp",
				wantExt:  ".webp",
				wantW:    320,
				wantH:    240,
			},
			{
				name:     "webp-vp8l",
				filename: "lossless.webp",
				data:     makeWebPVP8L(640, 480),
				wantKind: cms.MediaKindImage,
				wantMIME: "image/webp",
				wantExt:  ".webp",
				wantW:    640,
				wantH:    480,
			},
			{
				name:     "webp-vp8x",
				filename: "ext.webp",
				data:     makeWebPVP8X(1280, 720),
				wantKind: cms.MediaKindImage,
				wantMIME: "image/webp",
				wantExt:  ".webp",
				wantW:    1280,
				wantH:    720,
			},
			{
				name:     "avif-major",
				filename: "modern.avif",
				data:     makeAVIF("avif"),
				wantKind: cms.MediaKindImage,
				wantMIME: "image/avif",
				wantExt:  ".avif",
			},
			{
				name:     "avif-compatible",
				filename: "compat.avif",
				data:     makeAVIF("mif1", "avif"),
				wantKind: cms.MediaKindImage,
				wantMIME: "image/avif",
				wantExt:  ".avif",
			},
			{
				name:     "svg-disguised-as-png",
				filename: "fake.png",
				data:     []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
				wantKind: cms.MediaKindFile,
				wantMIME: "application/octet-stream",
				wantExt:  ".png",
			},
			{
				name:     "html-xss",
				filename: "page.html",
				data:     []byte(`<!doctype html><html><body><script>alert(1)</script></body></html>`),
				wantKind: cms.MediaKindFile,
				wantMIME: "application/octet-stream",
				wantExt:  ".html",
			},
			{
				name:     "pdf-doc",
				filename: "../../docs\\report\r\n.pdf",
				data:     []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n"),
				wantKind: cms.MediaKindFile,
				wantMIME: "application/octet-stream",
				wantExt:  ".pdf",
			},
			{
				name:     "zip-archive",
				filename: "bundle.zip",
				data:     []byte("PK\x03\x04\x14\x00\x00\x00\x00\x00"),
				wantKind: cms.MediaKindFile,
				wantMIME: "application/octet-stream",
				wantExt:  ".zip",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				item, err := svc.UploadMedia(ctx, tc.filename, bytes.NewReader(tc.data))
				if err != nil {
					t.Fatalf("UploadMedia 失败: %v", err)
				}
				if item.Kind != tc.wantKind || item.MIME != tc.wantMIME {
					t.Fatalf("类型识别错误: got=(%q,%q) want=(%q,%q)", item.Kind, item.MIME, tc.wantKind, tc.wantMIME)
				}
				if item.Width != tc.wantW || item.Height != tc.wantH {
					t.Fatalf("宽高解析错误: got=%dx%d want=%dx%d", item.Width, item.Height, tc.wantW, tc.wantH)
				}
				if !strings.HasPrefix(item.Key, "20261206-") || !strings.HasSuffix(item.Key, tc.wantExt) {
					t.Fatalf("key 格式不符: %q (want ext %q)", item.Key, tc.wantExt)
				}
				if item.URL != "/media/"+item.Key {
					t.Fatalf("url 格式不符: %q", item.URL)
				}
				if item.Size != int64(len(tc.data)) {
					t.Fatalf("size 不符: got=%d want=%d", item.Size, len(tc.data))
				}

				expectedDiskPath := filepath.Join(mediaDir, "2026", "12", item.Key)
				diskBytes, err := os.ReadFile(expectedDiskPath)
				if err != nil || !bytes.Equal(diskBytes, tc.data) {
					t.Fatalf("磁盘落盘校验失败: path=%s err=%v", expectedDiskPath, err)
				}

				f, err := svc.OpenMedia(item)
				if err != nil {
					t.Fatalf("OpenMedia 失败: %v", err)
				}
				gotBytes, err := io.ReadAll(f)
				_ = f.Close()
				if err != nil || !bytes.Equal(gotBytes, tc.data) {
					t.Fatalf("OpenMedia 读取内容不符: err=%v", err)
				}
			})
		}
	})
}

func TestUploadMediaLimitsAndValidation(t *testing.T) {
	forEachDB(t, func(t *testing.T, db *gormstore.DB) {
		db.Gorm().Exec("DELETE FROM cms_media")
		ctx := context.Background()
		svc := cms.New(db.Gorm())
		svc.SetMediaDir(t.TempDir())

		_, err := svc.UploadMedia(ctx, "empty.png", bytes.NewReader(nil))
		var ue *cms.UserError
		if !errors.As(err, &ue) || ue.Msg != "文件是空的" {
			t.Fatalf("空文件应返回指定 UserError，实际=%v", err)
		}

		oversize := io.LimitReader(zeroReader{}, svc.MaxMediaBytes()+1)
		_, err = svc.UploadMedia(ctx, "huge.bin", oversize)
		if !errors.As(err, &ue) || ue.Msg != "文件太大，单个文件不能超过 32 MB" {
			t.Fatalf("超限文件应返回指定 UserError，实际=%v", err)
		}

		res, err := svc.ListMedia(ctx, cms.MediaListFilter{})
		if err != nil {
			t.Fatal(err)
		}
		if res.Total != 0 {
			t.Fatalf("失败的上传不应写入数据库，实际 total=%d", res.Total)
		}
	})
}

func TestListGetOpenDeleteMedia(t *testing.T) {
	forEachDB(t, func(t *testing.T, db *gormstore.DB) {
		db.Gorm().Exec("DELETE FROM cms_media")
		ctx := context.Background()
		mediaDir := t.TempDir()
		svc := cms.New(db.Gorm())
		svc.SetMediaDir(mediaDir)

		img1, err := svc.UploadMedia(ctx, "hero_banner.png", bytes.NewReader(makePNG(t, 10, 10)))
		if err != nil {
			t.Fatal(err)
		}
		img2, err := svc.UploadMedia(ctx, "100%cover.jpg", bytes.NewReader(makeJPEG(t, 8, 8)))
		if err != nil {
			t.Fatal(err)
		}
		file1, err := svc.UploadMedia(ctx, "guide.pdf", bytes.NewReader([]byte("%PDF-1.4\ntest\n")))
		if err != nil {
			t.Fatal(err)
		}

		// 全量列表倒序与聚合
		all, err := svc.ListMedia(ctx, cms.MediaListFilter{})
		if err != nil {
			t.Fatal(err)
		}
		if all.Total != 3 || all.ImageCount != 2 || all.FileCount != 1 {
			t.Fatalf("统计异常: %+v", all)
		}
		if all.TotalBytes != img1.Size+img2.Size+file1.Size {
			t.Fatalf("总字节数异常: got=%d want=%d", all.TotalBytes, img1.Size+img2.Size+file1.Size)
		}
		if len(all.Items) != 3 || all.Items[0].ID != file1.ID || all.Items[2].ID != img1.ID {
			t.Fatalf("倒序排列异常: %+v", all.Items)
		}

		// 按类型筛选
		imgs, err := svc.ListMedia(ctx, cms.MediaListFilter{Kind: cms.MediaKindImage})
		if err != nil || imgs.Total != 2 || len(imgs.Items) != 2 {
			t.Fatalf("筛选图片失败: imgs=%+v err=%v", imgs, err)
		}

		// 无效类型筛选
		if _, err := svc.ListMedia(ctx, cms.MediaListFilter{Kind: "video"}); err == nil {
			t.Fatal("无效 kind 应返回错误")
		}

		// 按关键词模糊搜索（包含 _ 和 % 转义）
		qUnderscore, err := svc.ListMedia(ctx, cms.MediaListFilter{Query: "HERO_BANNER"})
		if err != nil || qUnderscore.Total != 1 || qUnderscore.Items[0].ID != img1.ID {
			t.Fatalf("下划线关键词搜索异常: res=%+v err=%v", qUnderscore, err)
		}
		qPercent, err := svc.ListMedia(ctx, cms.MediaListFilter{Query: "100%"})
		if err != nil || qPercent.Total != 1 || qPercent.Items[0].ID != img2.ID {
			t.Fatalf("百分号关键词搜索异常: res=%+v err=%v", qPercent, err)
		}
		qByKey, err := svc.ListMedia(ctx, cms.MediaListFilter{Query: file1.Key})
		if err != nil || qByKey.Total != 1 || qByKey.Items[0].ID != file1.ID {
			t.Fatalf("按 media_key 搜索异常: res=%+v err=%v", qByKey, err)
		}

		// 分页
		paged, err := svc.ListMedia(ctx, cms.MediaListFilter{Limit: 1, Offset: 1})
		if err != nil || paged.Total != 3 || len(paged.Items) != 1 || paged.Items[0].ID != img2.ID {
			t.Fatalf("分页异常: res=%+v err=%v", paged, err)
		}

		// GetMediaByKey 安全校验
		badKeys := []string{
			"",
			"../etc/passwd",
			"20261206-abc..png",
			"UPPER.png",
			"has/slash.png",
			"-leading-dash.png",
			strings.Repeat("a", 65),
		}
		for _, k := range badKeys {
			if _, err := svc.GetMediaByKey(ctx, k); !errors.Is(err, cms.ErrMediaNotFound) {
				t.Fatalf("非法 key %q 应返回 ErrMediaNotFound，实际=%v", k, err)
			}
		}
		gotByKey, err := svc.GetMediaByKey(ctx, img1.Key)
		if err != nil || gotByKey.ID != img1.ID {
			t.Fatalf("GetMediaByKey 失败: got=%+v err=%v", gotByKey, err)
		}

		// OpenMedia 防路径穿越
		for _, badPath := range []string{"../secret.txt", "2026/12/../../secret.txt", "/etc/passwd"} {
			if _, err := svc.OpenMedia(&cms.MediaItem{Path: badPath}); err == nil {
				t.Fatalf("越界路径 %q 必须被拦截", badPath)
			}
		}

		// DeleteMedia 删除数据库与磁盘文件
		if err := svc.DeleteMedia(ctx, 999999); !errors.Is(err, cms.ErrMediaNotFound) {
			t.Fatalf("删除不存在记录应返回 ErrMediaNotFound，实际=%v", err)
		}
		if err := svc.DeleteMedia(ctx, img1.ID); err != nil {
			t.Fatalf("删除媒体失败: %v", err)
		}
		if _, err := svc.GetMediaByKey(ctx, img1.Key); !errors.Is(err, cms.ErrMediaNotFound) {
			t.Fatalf("删除后应查不到记录: %v", err)
		}
		if _, err := os.Stat(filepath.Join(mediaDir, filepath.FromSlash(img1.Path))); !os.IsNotExist(err) {
			t.Fatalf("删除后磁盘文件应不存在，实际 err=%v", err)
		}

		// 磁盘文件已被外部清理时 DeleteMedia 仍能正常删除记录
		_ = os.Remove(filepath.Join(mediaDir, filepath.FromSlash(file1.Path)))
		if err := svc.DeleteMedia(ctx, file1.ID); err != nil {
			t.Fatalf("磁盘文件缺失时 DeleteMedia 不应报错: %v", err)
		}
	})
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func makePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 120, G: 140, B: 80, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 200, G: 100, B: 50, A: 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeGIF(t *testing.T, w, h int) []byte {
	t.Helper()
	pal := color.Palette{color.Black, color.White}
	img := image.NewPaletted(image.Rect(0, 0, w, h), pal)
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeWebPVP8(w, h int) []byte {
	payload := make([]byte, 10)
	payload[3], payload[4], payload[5] = 0x9d, 0x01, 0x2a
	binary.LittleEndian.PutUint16(payload[6:8], uint16(w))
	binary.LittleEndian.PutUint16(payload[8:10], uint16(h))
	return wrapRIFFWebP("VP8 ", payload)
}

func makeWebPVP8L(w, h int) []byte {
	payload := make([]byte, 5)
	payload[0] = 0x2f
	bits := uint32(w-1) | (uint32(h-1) << 14)
	binary.LittleEndian.PutUint32(payload[1:5], bits)
	return wrapRIFFWebP("VP8L", payload)
}

func makeWebPVP8X(w, h int) []byte {
	payload := make([]byte, 10)
	cw := w - 1
	ch := h - 1
	payload[4], payload[5], payload[6] = byte(cw), byte(cw>>8), byte(cw>>16)
	payload[7], payload[8], payload[9] = byte(ch), byte(ch>>8), byte(ch>>16)
	return wrapRIFFWebP("VP8X", payload)
}

func wrapRIFFWebP(chunk string, payload []byte) []byte {
	pad := len(payload) & 1
	total := 4 + 8 + len(payload) + pad
	buf := make([]byte, 8+total)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(total))
	copy(buf[8:12], "WEBP")
	copy(buf[12:16], chunk)
	binary.LittleEndian.PutUint32(buf[16:20], uint32(len(payload)))
	copy(buf[20:], payload)
	return buf
}

func makeAVIF(major string, compat ...string) []byte {
	boxSize := 16 + len(compat)*4
	buf := make([]byte, boxSize)
	binary.BigEndian.PutUint32(buf[0:4], uint32(boxSize))
	copy(buf[4:8], "ftyp")
	copy(buf[8:12], major)
	for i, c := range compat {
		copy(buf[16+i*4:20+i*4], c)
	}
	return buf
}
