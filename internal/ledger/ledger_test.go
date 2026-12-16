package ledger

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HugehardJiang/buugoo/internal/config"
	"github.com/HugehardJiang/buugoo/internal/store"
	"github.com/HugehardJiang/buugoo/internal/store/gormstore"
	"github.com/HugehardJiang/buugoo/internal/tools"
)

var shanghai = time.FixedZone("CST", 8*3600)

func newTestService(t *testing.T) *Service {
	t.Helper()
	db, err := gormstore.Open(config.DatabaseConfig{Driver: config.DriverSQLite, DSN: filepath.Join(t.TempDir(), "ledger.db")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatal(err)
	}
	return New(db.Gorm(), shanghai)
}

func callTool(t *testing.T, list []tools.Extra, name string, args any) tools.Result {
	t.Helper()
	b, _ := json.Marshal(args)
	for _, x := range list {
		if x.Def.Name == name {
			return x.Run(context.Background(), b)
		}
	}
	t.Fatalf("missing tool %s", name)
	return tools.Result{}
}

func TestBatchSummaryBreakdownExtraAndReconcile(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	now := time.Date(2026, 12, 16, 20, 0, 0, 0, shanghai)

	// 1. 跨 3 天「汇总 420，其中看电影 98、吃饭 185，额外话费 200」。
	res, err := s.CreateBatch(ctx, 1, BatchInput{
		Title:              "三天开销",
		StartDate:          "2026-12-14",
		EndDate:            "2026-12-16",
		ReportedTotalCents: 42000,
		BreakdownItems: []ItemInput{
			{AmountCents: 9800, Category: "娱乐", Title: "看电影"},
			{AmountCents: 18500, Category: "餐饮", Title: "聚餐"},
		},
		ExtraItems: []ItemInput{
			{AmountCents: 20000, Category: "通讯", Title: "充话费", StartDate: "2026-12-16"},
		},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Group == nil || res.Receipt.RemainderCents != 13700 || res.Receipt.TotalAddedCents != 62000 {
		t.Fatalf("unexpected receipt: %+v", res.Receipt)
	}
	if len(res.Entries) != 4 {
		t.Fatalf("expected 4 entries, got %d", len(res.Entries))
	}

	// 2. 继续从该汇总批次拆出 40 元打车：余项应变为 97 元，总支出仍为 620 元。
	splitRes, err := s.SplitGroupRemainder(ctx, 1, res.Group.ID, ItemInput{
		AmountCents: 4000,
		Category:    "交通",
		Title:       "打车",
	})
	if err != nil {
		t.Fatal(err)
	}
	if splitRes.Receipt.RemainderCents != 9700 {
		t.Fatalf("expected 9700 remainder, got %d", splitRes.Receipt.RemainderCents)
	}

	// 再拆光剩余 97 元，余项行应自动清除。
	splitAll, err := s.SplitGroupRemainder(ctx, 1, res.Group.ID, ItemInput{
		AmountCents: 9700,
		Category:    "餐饮",
		Title:       "咖啡零食",
	})
	if err != nil {
		t.Fatal(err)
	}
	if splitAll.Receipt.RemainderCents != 0 {
		t.Fatalf("expected 0 remainder, got %d", splitAll.Receipt.RemainderCents)
	}
	for _, e := range splitAll.Entries {
		if e.RecordKind == store.LedgerKindSummary {
			t.Fatalf("summary remainder entry should be deleted when split to 0: %+v", e)
		}
	}

	// 3. 当日已有 53 元流水 + 晚上报总账 180（其中晚饭 72），开启 reconcile_existing 自动算出补记 55 元余项。
	_, err = s.CreateBatch(ctx, 2, BatchInput{
		StartDate: "2026-12-16",
		EndDate:   "2026-12-16",
		ExtraItems: []ItemInput{
			{AmountCents: 1800, Category: "餐饮", Title: "早饭"},
			{AmountCents: 3500, Category: "交通", Title: "打车"},
		},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	recRes, err := s.CreateBatch(ctx, 2, BatchInput{
		Title:              "今日汇总",
		StartDate:          "2026-12-16",
		EndDate:            "2026-12-16",
		ReportedTotalCents: 18000,
		ReconcileExisting:  true,
		BreakdownItems: []ItemInput{
			{AmountCents: 7200, Category: "餐饮", Title: "晚饭"},
		},
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	if recRes.Receipt.ExistingDeductedCents != 5300 || recRes.Receipt.RemainderCents != 5500 || recRes.Receipt.TotalAddedCents != 12700 {
		t.Fatalf("reconcile mismatch: %+v", recRes.Receipt)
	}

	ov2, err := s.Overview(ctx, 2, OverviewQuery{StartDate: "2026-12-16", EndDate: "2026-12-16"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if ov2.Summary.NetExpenseCents != 18000 {
		t.Fatalf("expected net 18000 after reconcile, got %d", ov2.Summary.NetExpenseCents)
	}

	// 超额报错校验（用户 2 今天已记 180，再报今天共 150 必须拦截）。
	if _, err := s.CreateBatch(ctx, 2, BatchInput{
		StartDate:          "2026-12-16",
		EndDate:            "2026-12-16",
		ReportedTotalCents: 15000,
		ReconcileExisting:  true,
	}, now); err == nil {
		t.Fatal("expected over-total reconcile error")
	}
}

func TestProrateExactAndOverviewAndIsolation(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, shanghai)

	// 1000 分跨 3 天均摊（334 + 333 + 333 = 1000，不丢 1 分）。
	_, err := s.CreateBatch(ctx, 1, BatchInput{
		Title:              "3天汇总",
		StartDate:          "2026-12-14",
		EndDate:            "2026-12-16",
		ReportedTotalCents: 1000,
	}, now)
	if err != nil {
		t.Fatal(err)
	}
	// 加一笔大额 50000、一笔退款 200、一笔不计入统计 99900、一笔收入 100000。
	_, err = s.CreateBatch(ctx, 1, BatchInput{
		StartDate: "2026-12-16",
		EndDate:   "2026-12-16",
		ExtraItems: []ItemInput{
			{Direction: store.LedgerExpense, AmountCents: 50000, Category: "购物", Title: "买电脑配件", IsLarge: true},
			{Direction: store.LedgerRefund, AmountCents: 200, Category: "未细分", Title: "群AA返还"},
			{Direction: store.LedgerExpense, AmountCents: 99900, Category: "其他", Title: "还信用卡", ExcludeFromStats: true},
			{Direction: store.LedgerIncome, AmountCents: 100000, Category: "工资", Title: "奖金"},
		},
	}, now)
	if err != nil {
		t.Fatal(err)
	}

	ov, err := s.Overview(ctx, 1, OverviewQuery{StartDate: "2026-12-14", EndDate: "2026-12-16", Mode: "prorated"}, now)
	if err != nil {
		t.Fatal(err)
	}
	// 1000 + 50000 - 200 = 50800
	if ov.Summary.NetExpenseCents != 50800 || ov.Summary.IncomeCents != 100000 || ov.Summary.NetBalanceCents != 49200 {
		t.Fatalf("unexpected overview summary: %+v", ov.Summary)
	}
	if ov.Daily[0].ExpenseCents != 334 || ov.Daily[1].ExpenseCents != 333 {
		t.Fatalf("expected exact prorated 334/333, got %d/%d", ov.Daily[0].ExpenseCents, ov.Daily[1].ExpenseCents)
	}

	// 剔除大额开关校验。
	ovSmall, err := s.Overview(ctx, 1, OverviewQuery{StartDate: "2026-12-14", EndDate: "2026-12-16", ExcludeLarge: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	if ovSmall.Summary.NetExpenseCents != 800 || ovSmall.Summary.LargeExpenseCents != 50000 {
		t.Fatalf("exclude large mismatch: %+v", ovSmall.Summary)
	}

	// 跨用户数据隔离校验（用户 2 看不到也删不了用户 1 的数据）。
	if _, err := s.DeleteEntry(ctx, 2, ov.Entries[0].ID); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound for cross-user delete, got %v", err)
	}
	if _, err := s.UpdateEntry(ctx, 2, ov.Entries[0].ID, EntryPatch{}); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound for cross-user update, got %v", err)
	}
	if _, err := s.SplitGroupRemainder(ctx, 2, ov.Groups[0].ID, ItemInput{AmountCents: 100, Category: "其他"}); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound for cross-user split, got %v", err)
	}

	// 预算计算校验。
	_, err = s.UpsertBudget(ctx, 1, "", "", 100000)
	if err != nil {
		t.Fatal(err)
	}
	ovB, err := s.Overview(ctx, 1, OverviewQuery{StartDate: "2026-12-14", EndDate: "2026-12-16"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if ovB.Budget.TotalLimitCents != 100000 || ovB.Budget.MonthSpentCents != 50800 || ovB.Budget.RemainingCents != 49200 {
		t.Fatalf("budget mismatch: %+v", ovB.Budget)
	}

	// CSV 导出校验。
	csvBytes, _, _, err := s.ExportCSV(ctx, 1, "2026-12-14", "2026-12-16", now)
	if err != nil {
		t.Fatal(err)
	}
	csvText := string(csvBytes)
	if !strings.Contains(csvText, "买电脑配件") || !strings.Contains(csvText, "500.00") {
		t.Fatalf("unexpected CSV: %s", csvText)
	}
}

func TestAIToolsAndConfirmDelete(t *testing.T) {
	ctx := context.Background()
	s := newTestService(t)
	now := func() time.Time { return time.Date(2026, 12, 16, 18, 30, 0, 0, shanghai) }
	convID := uint64(7)

	t1 := Tools(s, 1, &convID, "turn-1", now)
	rec := callTool(t, t1, "ledger_record", map[string]any{
		"title":          "周末逛街",
		"reported_total": 300,
		"breakdown_items": []map[string]any{
			{"amount": 68.5, "category": "餐饮", "title": "奶茶火锅"},
		},
	})
	if !rec.OK || !strings.Contains(rec.Detail, "ledger_receipt") {
		t.Fatalf("expected receipt detail, got ok=%v detail=%s out=%s", rec.OK, rec.Detail, rec.Output)
	}
	var payload struct {
		LedgerReceipt Receipt `json:"ledger_receipt"`
	}
	if err := json.Unmarshal([]byte(rec.Detail), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.LedgerReceipt.RemainderCents != 23150 {
		t.Fatalf("expected remainder 23150, got %d", payload.LedgerReceipt.RemainderCents)
	}

	// 批量拆分汇总余项（AI 工具 items 数组与超额回滚）。
	gid := payload.LedgerReceipt.GroupID
	splitTool := callTool(t, t1, "ledger_split_summary", map[string]any{
		"group_id": gid,
		"items": []map[string]any{
			{"amount": 100, "category": "交通", "title": "打车"},
			{"amount": 31.5, "category": "购物", "title": "小礼物"},
		},
	})
	if !splitTool.OK {
		t.Fatalf("batch split tool failed: %s", splitTool.Output)
	}
	var splitPayload struct {
		LedgerReceipt Receipt `json:"ledger_receipt"`
	}
	if err := json.Unmarshal([]byte(splitTool.Detail), &splitPayload); err != nil {
		t.Fatal(err)
	}
	if splitPayload.LedgerReceipt.RemainderCents != 10000 || splitPayload.LedgerReceipt.EffectiveTotalCents != 30000 {
		t.Fatalf("unexpected batch split receipt: %+v", splitPayload.LedgerReceipt)
	}
	if !strings.Contains(splitTool.Output, "总额 ¥300.00 保持不变") {
		t.Fatalf("expected split output to preserve total, got: %s", splitTool.Output)
	}
	// 超出剩余额度应整体失败并回滚。
	overSplit := callTool(t, t1, "ledger_split_summary", map[string]any{
		"group_id": gid,
		"items": []map[string]any{
			{"amount": 60, "category": "餐饮", "title": "夜宵"},
			{"amount": 50, "category": "娱乐", "title": "电玩"},
		},
	})
	if overSplit.OK {
		t.Fatal("over-limit batch split should fail")
	}
	// 刚好拆完余项时，「其余未细分」条目应被清除。
	exactSplit, err := s.SplitGroupRemainderBatch(ctx, 1, gid, []ItemInput{
		{AmountCents: 6000, Category: "餐饮", Title: "夜宵"},
		{AmountCents: 4000, Category: "娱乐", Title: "电玩"},
	})
	if err != nil {
		t.Fatalf("exact full batch split failed: %v", err)
	}
	if exactSplit.Receipt.RemainderCents != 0 || len(exactSplit.Receipt.Entries) != 5 {
		t.Fatalf("expected 0 remainder and 5 itemized entries, got rem=%d entries=%d", exactSplit.Receipt.RemainderCents, len(exactSplit.Receipt.Entries))
	}

	q := callTool(t, t1, "ledger_query", map[string]any{})
	if !q.OK || !strings.Contains(q.Output, "¥300.00") {
		t.Fatalf("unexpected query output: %s", q.Output)
	}

	// 同轮确认删除必须被拒绝。
	entryID := payload.LedgerReceipt.Entries[0].ID
	del1 := callTool(t, t1, "ledger_delete", map[string]any{"id": "#" + strings.TrimSpace(strconvFormat(entryID))})
	if !del1.OK || !strings.Contains(del1.Output, "confirm_code=") {
		t.Fatalf("expected confirm code prompt, got: %s", del1.Output)
	}
	code := extractCode(del1.Output)
	sameTurn := callTool(t, t1, "ledger_delete", map[string]any{"id": strconvFormat(entryID), "confirm_code": code})
	if sameTurn.OK {
		t.Fatal("same-turn confirm should fail")
	}

	// 下一轮确认删除成功。
	t2 := Tools(s, 1, &convID, "turn-2", now)
	del2 := callTool(t, t2, "ledger_delete", map[string]any{"id": strconvFormat(entryID), "confirm_code": code})
	if !del2.OK {
		t.Fatalf("next-turn confirm should succeed: %s", del2.Output)
	}
	rows, _, _, err := s.QueryEntries(ctx, 1, "2026-12-01", "2026-12-31", "", "", "", now())
	if err != nil || len(rows) != 4 {
		t.Fatalf("expected 4 remaining itemized entries after delete, got %d err=%v", len(rows), err)
	}
}

func strconvFormat(v uint64) string {
	return json.Number(uint64ToString(v)).String()
}

func uint64ToString(v uint64) string {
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

func extractCode(out string) string {
	idx := strings.Index(out, `confirm_code="`)
	if idx < 0 {
		return ""
	}
	rest := out[idx+len(`confirm_code="`):]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		return ""
	}
	return rest[:end]
}
