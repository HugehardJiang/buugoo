package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HugehardJiang/buugoo/internal/auth"
	"github.com/HugehardJiang/buugoo/internal/config"
	"github.com/HugehardJiang/buugoo/internal/ledger"
	"github.com/HugehardJiang/buugoo/internal/models"
	"github.com/HugehardJiang/buugoo/internal/persona"
	"github.com/HugehardJiang/buugoo/internal/secret"
	"github.com/HugehardJiang/buugoo/internal/store/gormstore"
)

func setupLedgerServer(t *testing.T) (http.Handler, string, string) {
	t.Helper()
	tmpDir := t.TempDir()
	db, err := gormstore.Open(config.DatabaseConfig{
		Driver: config.DriverSQLite,
		DSN:    filepath.Join(tmpDir, "ledger_http.db"),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.DataDir = tmpDir
	cfg.Mode = config.ModeMulti
	cfg.Auth.Registration = config.RegistrationOpen
	cfg.Auth.JWTSecret = "0123456789abcdef0123456789abcdef"

	ctx := context.Background()
	authSvc, err := auth.NewService(ctx, cfg, db)
	if err != nil {
		t.Fatal(err)
	}
	s1, err := authSvc.Register(ctx, auth.RegisterInput{Username: "alice", Password: "StrongPass#1", DisplayName: "Alice"})
	if err != nil {
		t.Fatal(err)
	}
	s2, err := authSvc.Register(ctx, auth.RegisterInput{Username: "bob", Password: "StrongPass#2", DisplayName: "Bob"})
	if err != nil {
		t.Fatal(err)
	}

	box, _, err := secret.Load("", tmpDir)
	if err != nil {
		t.Fatal(err)
	}
	modelSvc, err := models.NewService(ctx, db, box, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	personas, err := persona.NewManager("", tmpDir)
	if err != nil {
		t.Fatal(err)
	}

	loc := time.FixedZone("CST", 8*3600)
	h := New(Deps{
		Config:  cfg,
		Store:   db,
		Auth:    authSvc,
		Models:  modelSvc,
		Persona: personas,
		Ledger:  ledger.New(db.Gorm(), loc),
	})
	return h, s1.Token, s2.Token
}

func TestLedgerHTTPAuthIsolationAndFlow(t *testing.T) {
	h, tokAlice, tokBob := setupLedgerServer(t)

	do := func(method, path, token string, body any) *httptest.ResponseRecorder {
		var r *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		} else {
			r = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, r)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// 未登录访问必须被拦截。
	if rec := do(http.MethodGet, "/api/v1/ledger/overview", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	// meta 返回 ledger=true。
	metaRec := do(http.MethodGet, "/api/v1/meta", "", nil)
	if metaRec.Code != http.StatusOK || !strings.Contains(metaRec.Body.String(), `"ledger":true`) {
		t.Fatalf("expected ledger:true in meta, got %d %s", metaRec.Code, metaRec.Body.String())
	}

	// Alice 创建一笔汇总拆解批次。
	createRec := do(http.MethodPost, "/api/v1/ledger/batches", tokAlice, map[string]any{
		"title":                "三天汇总",
		"start_date":           "2026-12-14",
		"end_date":             "2026-12-16",
		"reported_total_cents": 42000,
		"breakdown_items": []map[string]any{
			{"amount_cents": 9800, "category": "娱乐", "title": "看电影"},
			{"amount_cents": 18500, "category": "餐饮", "title": "聚餐"},
		},
	})
	if createRec.Code != http.StatusOK {
		t.Fatalf("create failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created ledger.BatchResult
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Group == nil || created.Receipt.RemainderCents != 13700 {
		t.Fatalf("unexpected created batch: %+v", created.Receipt)
	}

	// Bob 不能拆分、修改或删除 Alice 的批次/明细。
	if rec := do(http.MethodPost, "/api/v1/ledger/groups/"+strconvUint(created.Group.ID)+"/split", tokBob, map[string]any{
		"amount_cents": 1000, "category": "交通", "title": "打车",
	}); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-user split, got %d", rec.Code)
	}
	if rec := do(http.MethodDelete, "/api/v1/ledger/entries/"+strconvUint(created.Entries[0].ID), tokBob, nil); rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-user delete, got %d", rec.Code)
	}

	// Alice 拆分余项 4000 分，再查总览确认金额。
	splitRec := do(http.MethodPost, "/api/v1/ledger/groups/"+strconvUint(created.Group.ID)+"/split", tokAlice, map[string]any{
		"amount_cents": 4000, "category": "交通", "title": "打车",
	})
	if splitRec.Code != http.StatusOK {
		t.Fatalf("split failed: %d %s", splitRec.Code, splitRec.Body.String())
	}
	ovRec := do(http.MethodGet, "/api/v1/ledger/overview?start_date=2026-12-14&end_date=2026-12-16", tokAlice, nil)
	if ovRec.Code != http.StatusOK {
		t.Fatalf("overview failed: %d %s", ovRec.Code, ovRec.Body.String())
	}
	var ov ledger.OverviewResult
	if err := json.Unmarshal(ovRec.Body.Bytes(), &ov); err != nil {
		t.Fatal(err)
	}
	if ov.Summary.NetExpenseCents != 42000 || ov.Summary.UnitemizedExpenseCents != 9700 {
		t.Fatalf("unexpected overview summary: %+v", ov.Summary)
	}

	// 删除并一键撤销恢复。
	delRec := do(http.MethodDelete, "/api/v1/ledger/groups/"+strconvUint(created.Group.ID), tokAlice, nil)
	if delRec.Code != http.StatusOK {
		t.Fatalf("delete group failed: %d %s", delRec.Code, delRec.Body.String())
	}
	restoreRec := do(http.MethodPost, "/api/v1/ledger/restore", tokAlice, json.RawMessage(delRec.Body.Bytes()))
	if restoreRec.Code != http.StatusOK {
		t.Fatalf("restore failed: %d %s", restoreRec.Code, restoreRec.Body.String())
	}
	ovAfter := do(http.MethodGet, "/api/v1/ledger/overview?start_date=2026-12-14&end_date=2026-12-16", tokAlice, nil)
	var ov2 ledger.OverviewResult
	_ = json.Unmarshal(ovAfter.Body.Bytes(), &ov2)
	if ov2.Summary.NetExpenseCents != 42000 {
		t.Fatalf("expected 42000 after restore, got %d", ov2.Summary.NetExpenseCents)
	}

	// CSV 导出。
	csvRec := do(http.MethodGet, "/api/v1/ledger/export?format=csv&start_date=2026-12-14&end_date=2026-12-16", tokAlice, nil)
	if csvRec.Code != http.StatusOK || !strings.Contains(csvRec.Body.String(), "看电影") {
		t.Fatalf("unexpected csv export: %d %s", csvRec.Code, csvRec.Body.String())
	}
}

func strconvUint(v uint64) string {
	b, _ := json.Marshal(v)
	return string(b)
}
