package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/HugehardJiang/buugoo/internal/auth"
	"github.com/HugehardJiang/buugoo/internal/chat"
	"github.com/HugehardJiang/buugoo/internal/config"
	"github.com/HugehardJiang/buugoo/internal/models"
	"github.com/HugehardJiang/buugoo/internal/persona"
	"github.com/HugehardJiang/buugoo/internal/secret"
	"github.com/HugehardJiang/buugoo/internal/store/gormstore"
)

func TestConversationPinHTTPAndIsolation(t *testing.T) {
	tmpDir := t.TempDir()
	db, err := gormstore.Open(config.DatabaseConfig{
		Driver: config.DriverSQLite,
		DSN:    filepath.Join(tmpDir, "conv_pin_http.db"),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	if err := db.Migrate(ctx); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.DataDir = tmpDir
	cfg.Mode = config.ModeMulti
	cfg.Auth.Registration = config.RegistrationOpen
	cfg.Auth.JWTSecret = "0123456789abcdef0123456789abcdef"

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
	chatSvc := chat.New(chat.Deps{Store: db, Models: modelSvc, Config: cfg.Chat})
	h := New(Deps{
		Config:  cfg,
		Store:   db,
		Auth:    authSvc,
		Chat:    chatSvc,
		Models:  modelSvc,
		Persona: personas,
	})

	do := func(method, path, token string, body any) *httptest.ResponseRecorder {
		var r *bytes.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			r = bytes.NewReader(b)
		} else {
			r = bytes.NewReader(nil)
		}
		req := httptest.NewRequest(method, path, r)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Alice 创建两段对话，并将较早的第一段置顶。
	rec1 := do(http.MethodPost, "/api/v1/conversations", s1.Token, map[string]any{"title": "日常记账"})
	if rec1.Code != http.StatusCreated {
		t.Fatalf("create 1 failed: %d %s", rec1.Code, rec1.Body.String())
	}
	var c1 conversationDTO
	_ = json.Unmarshal(rec1.Body.Bytes(), &c1)

	rec2 := do(http.MethodPost, "/api/v1/conversations", s1.Token, map[string]any{"title": "闲聊"})
	if rec2.Code != http.StatusCreated {
		t.Fatalf("create 2 failed: %d %s", rec2.Code, rec2.Body.String())
	}
	var c2 conversationDTO
	_ = json.Unmarshal(rec2.Body.Bytes(), &c2)

	patchPin := do(http.MethodPatch, "/api/v1/conversations/"+json.Number(uint64ToStr(c1.ID)).String(), s1.Token, map[string]any{"pinned": true})
	if patchPin.Code != http.StatusOK {
		t.Fatalf("pin failed: %d %s", patchPin.Code, patchPin.Body.String())
	}
	var pinned conversationDTO
	_ = json.Unmarshal(patchPin.Body.Bytes(), &pinned)
	if !pinned.Pinned || pinned.PinnedAt == nil {
		t.Fatalf("expected pinned=true & pinned_at, got %+v", pinned)
	}

	// 列表中已置顶的 c1 应排在第一位。
	listRec := do(http.MethodGet, "/api/v1/conversations", s1.Token, nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list failed: %d %s", listRec.Code, listRec.Body.String())
	}
	var listResp struct {
		Conversations []conversationDTO `json:"conversations"`
	}
	_ = json.Unmarshal(listRec.Body.Bytes(), &listResp)
	if len(listResp.Conversations) < 2 || listResp.Conversations[0].ID != c1.ID || !listResp.Conversations[0].Pinned {
		t.Fatalf("expected pinned conversation first, got %+v", listResp.Conversations)
	}

	// Bob 不能越权置顶 Alice 的对话。
	bobPin := do(http.MethodPatch, "/api/v1/conversations/"+json.Number(uint64ToStr(c1.ID)).String(), s2.Token, map[string]any{"pinned": true})
	if bobPin.Code != http.StatusNotFound {
		t.Fatalf("expected 404 cross-user pin attempt, got %d %s", bobPin.Code, bobPin.Body.String())
	}

	// 非法类型与临时对话置顶应返回 400。
	badPin := do(http.MethodPatch, "/api/v1/conversations/"+json.Number(uint64ToStr(c1.ID)).String(), s1.Token, map[string]any{"pinned": "yes"})
	if badPin.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on invalid pinned type, got %d", badPin.Code)
	}
	tempRec := do(http.MethodPost, "/api/v1/conversations", s1.Token, map[string]any{"temporary": true, "pinned": true})
	if tempRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 pinning temporary conversation, got %d %s", tempRec.Code, tempRec.Body.String())
	}

	// 取消置顶成功。
	unpin := do(http.MethodPatch, "/api/v1/conversations/"+json.Number(uint64ToStr(c1.ID)).String(), s1.Token, map[string]any{"pinned": false})
	if unpin.Code != http.StatusOK {
		t.Fatalf("unpin failed: %d %s", unpin.Code, unpin.Body.String())
	}
	var unpinned conversationDTO
	_ = json.Unmarshal(unpin.Body.Bytes(), &unpinned)
	if unpinned.Pinned || unpinned.PinnedAt != nil {
		t.Fatalf("expected pinned=false & pinned_at=nil, got %+v", unpinned)
	}
}

func uint64ToStr(v uint64) string {
	if v == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
