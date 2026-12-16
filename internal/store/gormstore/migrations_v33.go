package gormstore

import (
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// v33：保存用户消息的〔此刻〕上下文快照（messages.prompt_context），保证多轮提示词前缀字节级一致。以下为 v33 的快照结构体，不得修改。

type v33Message struct {
	PromptContext string `gorm:"type:text"`
}

func (v33Message) TableName() string { return "messages" }

func migrationV33() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202612160033_message_prompt_context",
		Migrate: func(tx *gorm.DB) error {
			return addColumns(tx.Migrator(), &v33Message{}, "PromptContext")
		},
		Rollback: func(tx *gorm.DB) error {
			m := tx.Migrator()
			if m.HasColumn(&v33Message{}, "PromptContext") {
				if err := m.DropColumn(&v33Message{}, "PromptContext"); err != nil {
					return err
				}
			}
			return nil
		},
	}
}
