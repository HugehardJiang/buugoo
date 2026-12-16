package gormstore

import (
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// v32：支持对话在侧栏置顶（conversations.pinned_at）。以下为 v32 的快照结构体，不得修改。

type v32Conversation struct {
	PinnedAt tsPtr
}

func (v32Conversation) TableName() string { return "conversations" }

func migrationV32() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202612160032_pinned_conversations",
		Migrate: func(tx *gorm.DB) error {
			return addColumns(tx.Migrator(), &v32Conversation{}, "PinnedAt")
		},
		Rollback: func(tx *gorm.DB) error {
			m := tx.Migrator()
			if m.HasColumn(&v32Conversation{}, "PinnedAt") {
				if err := m.DropColumn(&v32Conversation{}, "PinnedAt"); err != nil {
					return err
				}
			}
			return nil
		},
	}
}
