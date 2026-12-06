package gormstore

import (
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// v30：文章浏览量统计字段（cms_posts.view_count）。以下为 v30 的快照结构体，不得修改。

type v30CmsPost struct {
	ViewCount int64 `gorm:"column:view_count;not null;default:0"`
}

func (v30CmsPost) TableName() string { return "cms_posts" }

func migrationV30() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202612060030_cms_post_views",
		Migrate: func(tx *gorm.DB) error {
			m := tx.Migrator()
			if !m.HasColumn(&v30CmsPost{}, "view_count") {
				return m.AddColumn(&v30CmsPost{}, "ViewCount")
			}
			return nil
		},
		Rollback: func(tx *gorm.DB) error {
			m := tx.Migrator()
			if m.HasColumn(&v30CmsPost{}, "view_count") {
				return m.DropColumn(&v30CmsPost{}, "view_count")
			}
			return nil
		},
	}
}
