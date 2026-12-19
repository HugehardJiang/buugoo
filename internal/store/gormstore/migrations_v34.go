package gormstore

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/go-gormigrate/gormigrate/v2"
	"gorm.io/gorm"
)

// v34：更新已保存首页配置的顶栏导航：在「文章」前补充「项目」(/projects)，并移除「真实相处」(#spotlight) 与「盲测竞技场」(https://arena.buugoo.com)。
// 以下为 v34 独立快照结构体，不得修改。

type v34SiteSetting struct {
	Key       string    `gorm:"column:key;size:64;primaryKey"`
	ValueJSON string    `gorm:"column:value_json;type:mediumtext;not null"`
	UpdatedAt time.Time `gorm:"column:updated_at"`
}

func (v34SiteSetting) TableName() string { return "cms_site_settings" }

func migrationV34() *gormigrate.Migration {
	return &gormigrate.Migration{
		ID: "202612190034_cms_home_projects_nav",
		Migrate: func(tx *gorm.DB) error {
			if !tx.Migrator().HasTable(&v34SiteSetting{}) {
				return nil
			}
			var row v34SiteSetting
			err := tx.Where(&v34SiteSetting{Key: "home"}).First(&row).Error
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return nil
				}
				return err
			}
			raw := strings.TrimSpace(row.ValueJSON)
			if raw == "" {
				return nil
			}
			var cfg map[string]any
			if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
				return nil
			}
			header, ok := cfg["header"].(map[string]any)
			if !ok {
				return nil
			}
			navRaw, ok := header["nav_links"].([]any)
			if !ok {
				return nil
			}
			filtered := make([]any, 0, len(navRaw)+1)
			hasProjects := false
			postsIdx := -1
			changed := false
			for _, item := range navRaw {
				m, ok := item.(map[string]any)
				if !ok {
					filtered = append(filtered, item)
					continue
				}
				u, _ := m["url"].(string)
				u = strings.TrimSpace(u)
				if u == "#spotlight" || strings.TrimRight(u, "/") == "https://arena.buugoo.com" {
					changed = true
					continue
				}
				if u == "/projects" {
					hasProjects = true
				}
				if u == "/posts" && postsIdx < 0 {
					postsIdx = len(filtered)
				}
				filtered = append(filtered, item)
			}
			if !hasProjects && postsIdx >= 0 && len(filtered) < 12 {
				entry := map[string]any{"label": "项目", "url": "/projects"}
				updated := make([]any, 0, len(filtered)+1)
				updated = append(updated, filtered[:postsIdx]...)
				updated = append(updated, entry)
				updated = append(updated, filtered[postsIdx:]...)
				filtered = updated
				changed = true
			}
			if !changed {
				return nil
			}
			header["nav_links"] = filtered
			encoded, err := json.Marshal(cfg)
			if err != nil {
				return err
			}
			return tx.Model(&v34SiteSetting{}).
				Where(&v34SiteSetting{Key: "home"}).
				Update("value_json", string(encoded)).Error
		},
		Rollback: func(tx *gorm.DB) error {
			return nil
		},
	}
}
