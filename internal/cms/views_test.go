package cms_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/HugehardJiang/buugoo/internal/cms"
	"github.com/HugehardJiang/buugoo/internal/store/gormstore"
)

func TestMigrationV30Idempotent(t *testing.T) {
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
		applied := false
		for _, st := range statuses {
			if st.ID == "202612060030_cms_post_views" {
				applied = st.Applied
			}
		}
		if !applied {
			t.Fatal("未找到已应用的 202612060030_cms_post_views 迁移记录")
		}
		if !db.Gorm().Migrator().HasColumn("cms_posts", "view_count") {
			t.Fatal("cms_posts 表缺少 view_count 列")
		}
	})
}

func TestViewCountIncrementAndQueries(t *testing.T) {
	forEachDB(t, func(t *testing.T, db *gormstore.DB) {
		ctx := context.Background()
		svc := cms.New(db.Gorm())

		pub, err := svc.Create(ctx, cms.PostInput{
			Slug:    "pub-view-post",
			Title:   "公开文章",
			Summary: "摘要",
			Content: "正文",
			Status:  cms.StatusPublished,
		})
		if err != nil {
			t.Fatal(err)
		}
		if pub.ViewCount != 0 {
			t.Fatalf("新建文章默认浏览量应为 0，实际=%d", pub.ViewCount)
		}
		if _, err := svc.Create(ctx, cms.PostInput{
			Slug:   "draft-view-post",
			Title:  "草稿文章",
			Status: cms.StatusDraft,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Create(ctx, cms.PostInput{
			Slug:   "arch-view-post",
			Title:  "归档文章",
			Status: cms.StatusArchived,
		}); err != nil {
			t.Fatal(err)
		}

		for _, badSlug := range []string{"", "   ", "not-exist", "draft-view-post", "arch-view-post"} {
			if _, err := svc.IncrementView(ctx, badSlug); !errors.Is(err, cms.ErrNotFound) {
				t.Fatalf("IncrementView(%q) 期望 ErrNotFound，实际=%v", badSlug, err)
			}
			if _, err := svc.GetPublicViewCount(ctx, badSlug); !errors.Is(err, cms.ErrNotFound) {
				t.Fatalf("GetPublicViewCount(%q) 期望 ErrNotFound，实际=%v", badSlug, err)
			}
		}

		verBefore := svc.Version()
		count, err := svc.IncrementView(ctx, "pub-view-post")
		if err != nil {
			t.Fatalf("IncrementView 失败: %v", err)
		}
		if count != 1 {
			t.Fatalf("首次浏览量应为 1，实际=%d", count)
		}
		if svc.Version() <= verBefore {
			t.Fatalf("IncrementView 后版本号应递增: before=%d after=%d", verBefore, svc.Version())
		}

		gotCount, err := svc.GetPublicViewCount(ctx, "pub-view-post")
		if err != nil || gotCount != 1 {
			t.Fatalf("GetPublicViewCount 返回异常: count=%d err=%v", gotCount, err)
		}

		detail, err := svc.GetPublicBySlug(ctx, "pub-view-post")
		if err != nil {
			t.Fatal(err)
		}
		if detail.Post.ViewCount != 1 {
			t.Fatalf("详情页 view_count 应为 1，实际=%d", detail.Post.ViewCount)
		}
		if !detail.Post.UpdatedAt.Equal(pub.UpdatedAt) {
			t.Fatalf("IncrementView 不应修改 updated_at: before=%v after=%v", pub.UpdatedAt, detail.Post.UpdatedAt)
		}

		list, err := svc.ListPublic(ctx, cms.PublicListFilter{})
		if err != nil {
			t.Fatal(err)
		}
		if len(list.Posts) != 1 || list.Posts[0].ViewCount != 1 {
			t.Fatalf("列表页应返回 view_count=1，实际=%+v", list.Posts)
		}
	})
}

func TestViewCountConcurrentIncrement(t *testing.T) {
	forEachDB(t, func(t *testing.T, db *gormstore.DB) {
		ctx := context.Background()
		svc := cms.New(db.Gorm())

		if _, err := svc.Create(ctx, cms.PostInput{
			Slug:   "concurrent-view-post",
			Title:  "并发浏览测试",
			Status: cms.StatusPublished,
		}); err != nil {
			t.Fatal(err)
		}

		const workers = 20
		var wg sync.WaitGroup
		errs := make(chan error, workers)
		for range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := svc.IncrementView(ctx, "concurrent-view-post"); err != nil {
					errs <- err
				}
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatalf("并发递增失败: %v", err)
		}

		finalCount, err := svc.GetPublicViewCount(ctx, "concurrent-view-post")
		if err != nil {
			t.Fatal(err)
		}
		if finalCount != workers {
			t.Fatalf("并发递增后总浏览量应为 %d，实际=%d", workers, finalCount)
		}
	})
}

func TestServiceVersionBumpsOnMutations(t *testing.T) {
	forEachDB(t, func(t *testing.T, db *gormstore.DB) {
		ctx := context.Background()
		svc := cms.New(db.Gorm())

		v := svc.Version()
		if v != 1 {
			t.Fatalf("初始版本应为 1，实际=%d", v)
		}

		created, err := svc.Create(ctx, cms.PostInput{
			Slug:   "version-post",
			Title:  "版本测试",
			Status: cms.StatusPublished,
		})
		if err != nil {
			t.Fatal(err)
		}
		if svc.Version() <= v {
			t.Fatal("Create 后版本号应递增")
		}
		v = svc.Version()

		if _, err := svc.Update(ctx, created.ID, cms.PostInput{
			Slug:   "version-post",
			Title:  "版本测试更新",
			Status: cms.StatusPublished,
		}); err != nil {
			t.Fatal(err)
		}
		if svc.Version() <= v {
			t.Fatal("Update 后版本号应递增")
		}
		v = svc.Version()

		cfg := cms.DefaultHomeConfig("布谷", "", "")
		if _, err := svc.SaveHomeConfig(ctx, cfg); err != nil {
			t.Fatal(err)
		}
		if svc.Version() <= v {
			t.Fatal("SaveHomeConfig 后版本号应递增")
		}
		v = svc.Version()

		if _, err := svc.ResetHomeConfig(ctx, "布谷", "", ""); err != nil {
			t.Fatal(err)
		}
		if svc.Version() <= v {
			t.Fatal("ResetHomeConfig 后版本号应递增")
		}
		v = svc.Version()

		n, err := svc.SeedDemo(ctx)
		if err != nil || n == 0 {
			t.Fatalf("SeedDemo 失败: n=%d err=%v", n, err)
		}
		if svc.Version() <= v {
			t.Fatal("SeedDemo 后版本号应递增")
		}
		v = svc.Version()

		if err := svc.Delete(ctx, created.ID); err != nil {
			t.Fatal(err)
		}
		if svc.Version() <= v {
			t.Fatal("Delete 后版本号应递增")
		}
	})
}
