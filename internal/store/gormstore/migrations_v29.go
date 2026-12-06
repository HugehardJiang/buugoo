package gormstore

import (
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// v29：官网媒体图床（cms_media 表）。以下为 v29 的快照结构体，不得修改。

type v29CmsMedia struct {
	ID        uint64 `gorm:"primaryKey"`
	Key       string `gorm:"column:media_key;size:64;uniqueIndex;not null"`
	Filename  string `gorm:"size:255;not null"`
	Kind      string `gorm:"size:16;index;not null;default:'file'"`
	MIME      string `gorm:"size:128;not null"`
	Size      int64  `gorm:"not null"`
	Width     int    `gorm:"not null;default:0"`
	Height    int    `gorm:"not null;default:0"`
	SHA256    string `gorm:"size:64;index;not null"`
	Path      string `gorm:"size:255;not null"`
	CreatedAt ts     `gorm:"index"`
}

func (v29CmsMedia) TableName() string { return "cms_media" }

func migrationV29() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202612060029_cms_media",
		Migrate: func(tx *gorm.DB) error {
			return autoMigrate(tx, &v29CmsMedia{})
		},
		Rollback: func(tx *gorm.DB) error {
			return tx.Migrator().DropTable(&v29CmsMedia{})
		},
	}
}
