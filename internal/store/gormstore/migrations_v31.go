package gormstore

import (
	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// v31：AI 记账系统数据表（ledger_groups、ledger_entries、ledger_budgets、ledger_categories）。以下为 v31 快照结构体，不得修改。

type v31LedgerGroup struct {
	ID                 uint64  `gorm:"primaryKey"`
	UserID             uint64  `gorm:"index:idx_ledger_groups_user_date,priority:1;not null"`
	Title              string  `gorm:"size:120;not null;default:''"`
	Direction          string  `gorm:"size:16;not null;default:'expense'"`
	ReportedTotalCents int64   `gorm:"not null;default:0"`
	StartDate          string  `gorm:"size:10;index:idx_ledger_groups_user_date,priority:2;not null"`
	EndDate            string  `gorm:"size:10;index:idx_ledger_groups_user_date,priority:3;not null"`
	Source             string  `gorm:"size:16;not null;default:'manual'"`
	ConversationID     *uint64 `gorm:"index"`
	Note               string  `gorm:"size:500;not null;default:''"`
	CreatedAt          ts
	UpdatedAt          ts
}

func (v31LedgerGroup) TableName() string { return "ledger_groups" }

type v31LedgerEntry struct {
	ID               uint64  `gorm:"primaryKey"`
	UserID           uint64  `gorm:"index:idx_ledger_entries_user_range,priority:1;index:idx_ledger_entries_user_group,priority:1;not null"`
	GroupID          *uint64 `gorm:"index:idx_ledger_entries_user_group,priority:2"`
	Direction        string  `gorm:"size:16;not null;default:'expense'"`
	RecordKind       string  `gorm:"size:16;not null;default:'item'"`
	AmountCents      int64   `gorm:"not null"`
	Category         string  `gorm:"size:40;not null"`
	Title            string  `gorm:"size:120;not null;default:''"`
	Note             string  `gorm:"size:500;not null;default:''"`
	Account          string  `gorm:"size:40;not null;default:''"`
	StartDate        string  `gorm:"size:10;index:idx_ledger_entries_user_range,priority:3;not null"`
	EndDate          string  `gorm:"size:10;index:idx_ledger_entries_user_range,priority:2;not null"`
	ExcludeFromStats bool    `gorm:"not null;default:false"`
	IsLarge          bool    `gorm:"not null;default:false"`
	Source           string  `gorm:"size:16;not null;default:'manual'"`
	ConversationID   *uint64 `gorm:"index"`
	CreatedAt        ts
	UpdatedAt        ts
}

func (v31LedgerEntry) TableName() string { return "ledger_entries" }

type v31LedgerBudget struct {
	ID         uint64 `gorm:"primaryKey"`
	UserID     uint64 `gorm:"uniqueIndex:idx_ledger_budgets_user_month_cat,priority:1;not null"`
	Month      string `gorm:"size:7;uniqueIndex:idx_ledger_budgets_user_month_cat,priority:2;not null;default:''"`
	Category   string `gorm:"size:40;uniqueIndex:idx_ledger_budgets_user_month_cat,priority:3;not null;default:''"`
	LimitCents int64  `gorm:"not null;default:0"`
	UpdatedAt  ts
}

func (v31LedgerBudget) TableName() string { return "ledger_budgets" }

type v31LedgerCategory struct {
	ID        uint64 `gorm:"primaryKey"`
	UserID    uint64 `gorm:"uniqueIndex:idx_ledger_cats_user_dir_name,priority:1;not null"`
	Direction string `gorm:"size:16;uniqueIndex:idx_ledger_cats_user_dir_name,priority:2;not null"`
	Name      string `gorm:"size:40;uniqueIndex:idx_ledger_cats_user_dir_name,priority:3;not null"`
	Color     string `gorm:"size:16;not null;default:''"`
	SortOrder int    `gorm:"not null;default:0"`
	CreatedAt ts
}

func (v31LedgerCategory) TableName() string { return "ledger_categories" }

func migrationV31() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202612160031_ledger",
		Migrate: func(tx *gorm.DB) error {
			return autoMigrate(tx, &v31LedgerGroup{}, &v31LedgerEntry{}, &v31LedgerBudget{}, &v31LedgerCategory{})
		},
		Rollback: func(tx *gorm.DB) error {
			m := tx.Migrator()
			for _, tbl := range []any{&v31LedgerCategory{}, &v31LedgerBudget{}, &v31LedgerEntry{}, &v31LedgerGroup{}} {
				if m.HasTable(tbl) {
					if err := m.DropTable(tbl); err != nil {
						return err
					}
				}
			}
			return nil
		},
	}
}
