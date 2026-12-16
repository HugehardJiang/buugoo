// Package ledger 是用户的智能记账与财务分析系统：支持聊天随口记账、汇总拆解（其中）与额外累加（额外）、
// 当日已记账单自动对账、跨多天按日均摊与记录日双口径统计、退款冲抵、月度/分类预算以及 CSV/JSON 导出。
package ledger

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gorm.io/gorm"

	"github.com/HugehardJiang/buugoo/internal/store"
)

// 常量与内置分类定义。
const (
	MaxTitleRunes    = 80
	MaxNoteRunes     = 400
	MaxCategoryRunes = 24
	MaxAccountRunes  = 32
	MaxCategories    = 60
	MaxSpanDays      = 1096
	CategorySummary  = "未细分"
	confirmTTL       = 30 * time.Minute
)

// ErrNotFound 表示记录、批次、预算或分类不存在。
var ErrNotFound = errors.New("账本里没有这条记录")

// UserError 表示输入参数、金额或状态不合法。
type UserError struct{ Msg string }

func (e *UserError) Error() string { return e.Msg }

// CategoryDef 描述一个内置或自定义分类。
type CategoryDef struct {
	ID        uint64 `json:"id,omitempty"`
	Direction string `json:"direction"`
	Name      string `json:"name"`
	Color     string `json:"color"`
	Custom    bool   `json:"custom"`
}

var defaultExpenseCategories = []CategoryDef{
	{Direction: store.LedgerExpense, Name: "餐饮", Color: "#5b7a4a"},
	{Direction: store.LedgerExpense, Name: "交通", Color: "#3b82f6"},
	{Direction: store.LedgerExpense, Name: "购物", Color: "#d97706"},
	{Direction: store.LedgerExpense, Name: "居住水电", Color: "#0f766e"},
	{Direction: store.LedgerExpense, Name: "娱乐", Color: "#8b5cf6"},
	{Direction: store.LedgerExpense, Name: "通讯", Color: "#0284c7"},
	{Direction: store.LedgerExpense, Name: "医疗", Color: "#dc2626"},
	{Direction: store.LedgerExpense, Name: "人情往来", Color: "#db2777"},
	{Direction: store.LedgerExpense, Name: "学习办公", Color: "#4f46e5"},
	{Direction: store.LedgerExpense, Name: "其他", Color: "#71717a"},
}

var defaultIncomeCategories = []CategoryDef{
	{Direction: store.LedgerIncome, Name: "工资", Color: "#16a34a"},
	{Direction: store.LedgerIncome, Name: "奖金兼职", Color: "#0d9488"},
	{Direction: store.LedgerIncome, Name: "理财", Color: "#2563eb"},
	{Direction: store.LedgerIncome, Name: "红包礼金", Color: "#ea580c"},
	{Direction: store.LedgerIncome, Name: "其他", Color: "#71717a"},
}

var defaultColorMap = func() map[string]string {
	m := map[string]string{CategorySummary: "#a1a1aa"}
	for _, c := range defaultExpenseCategories {
		m[c.Direction+":"+c.Name] = c.Color
	}
	for _, c := range defaultIncomeCategories {
		m[c.Direction+":"+c.Name] = c.Color
	}
	return m
}()

// ItemInput 描述一笔收支明细或额外项。
type ItemInput struct {
	Direction        string `json:"direction,omitempty"`
	AmountCents      int64  `json:"amount_cents"`
	Category         string `json:"category"`
	Title            string `json:"title,omitempty"`
	Note             string `json:"note,omitempty"`
	Account          string `json:"account,omitempty"`
	StartDate        string `json:"start_date,omitempty"`
	EndDate          string `json:"end_date,omitempty"`
	IsLarge          bool   `json:"is_large,omitempty"`
	ExcludeFromStats bool   `json:"exclude_from_stats,omitempty"`
	Source           string `json:"source,omitempty"`
}

// BatchInput 是一次记账请求的完整载荷（可单笔、可汇总拆解、可同时追加额外项、可自动对账）。
type BatchInput struct {
	Title              string      `json:"title,omitempty"`
	Direction          string      `json:"direction,omitempty"`
	StartDate          string      `json:"start_date,omitempty"`
	EndDate            string      `json:"end_date,omitempty"`
	ReportedTotalCents int64       `json:"reported_total_cents,omitempty"`
	ReconcileExisting  bool        `json:"reconcile_existing,omitempty"`
	Account            string      `json:"account,omitempty"`
	Note               string      `json:"note,omitempty"`
	Source             string      `json:"source,omitempty"`
	ConversationID     *uint64     `json:"conversation_id,omitempty"`
	BreakdownItems     []ItemInput `json:"breakdown_items,omitempty"`
	ExtraItems         []ItemInput `json:"extra_items,omitempty"`
}

// Receipt 是入账完成后用于前端或聊天卡片核对的结构化回执。
type Receipt struct {
	GroupID               uint64              `json:"group_id,omitempty"`
	Title                 string              `json:"title"`
	Direction             string              `json:"direction"`
	StartDate             string              `json:"start_date"`
	EndDate               string              `json:"end_date"`
	ReportedTotalCents    int64               `json:"reported_total_cents"`
	ExistingDeductedCents int64               `json:"existing_deducted_cents"`
	RemainderCents        int64               `json:"remainder_cents"`
	TotalAddedCents       int64               `json:"total_added_cents"`
	EffectiveTotalCents   int64               `json:"effective_total_cents"`
	Entries               []store.LedgerEntry `json:"entries"`
}

// BatchResult 包含写入数据库后的批次、条目列表以及精确核算回执。
type BatchResult struct {
	Group   *store.LedgerGroup  `json:"group,omitempty"`
	Entries []store.LedgerEntry `json:"entries"`
	Receipt Receipt             `json:"receipt"`
}

// EntryPatch 是更新单条账目时允许修改的字段。
type EntryPatch struct {
	Direction        *string `json:"direction"`
	AmountCents      *int64  `json:"amount_cents"`
	Category         *string `json:"category"`
	Title            *string `json:"title"`
	Note             *string `json:"note"`
	Account          *string `json:"account"`
	StartDate        *string `json:"start_date"`
	EndDate          *string `json:"end_date"`
	IsLarge          *bool   `json:"is_large"`
	ExcludeFromStats *bool   `json:"exclude_from_stats"`
	AdjustRemainder  bool    `json:"adjust_remainder"`
}

// DeleteSnapshot 返回删除前的记录快照，支持前端一键撤销恢复。
type DeleteSnapshot struct {
	Group   *store.LedgerGroup  `json:"group,omitempty"`
	Entries []store.LedgerEntry `json:"entries"`
}

// OverviewQuery 是分析总览接口的筛选条件。
type OverviewQuery struct {
	StartDate    string
	EndDate      string
	ExcludeLarge bool
	Mode         string // "prorated"（默认按天均摊） | "recorded"（按结束日归入记录日）
}

// SummaryStats 是周期内的精确财务指标（全部分为单位）。
type SummaryStats struct {
	NetExpenseCents        int64   `json:"net_expense_cents"`
	GrossExpenseCents      int64   `json:"gross_expense_cents"`
	RefundCents            int64   `json:"refund_cents"`
	IncomeCents            int64   `json:"income_cents"`
	NetBalanceCents        int64   `json:"net_balance_cents"`
	DailyAvgExpenseCents   int64   `json:"daily_avg_expense_cents"`
	PrevNetExpenseCents    int64   `json:"prev_net_expense_cents"`
	PrevIncomeCents        int64   `json:"prev_income_cents"`
	PrevNetBalanceCents    int64   `json:"prev_net_balance_cents"`
	ExpenseDeltaPct        float64 `json:"expense_delta_pct"`
	IncomeDeltaPct         float64 `json:"income_delta_pct"`
	ItemizedExpenseCents   int64   `json:"itemized_expense_cents"`
	UnitemizedExpenseCents int64   `json:"unitemized_expense_cents"`
	ItemizedRatioPct       float64 `json:"itemized_ratio_pct"`
	LargeExpenseCents      int64   `json:"large_expense_cents"`
	ExcludedExpenseCents   int64   `json:"excluded_expense_cents"`
	EntryCount             int     `json:"entry_count"`
	Days                   int     `json:"days"`
}

// CategoryBudgetProgress 是单个分类的预算使用情况。
type CategoryBudgetProgress struct {
	ID         uint64  `json:"id"`
	Month      string  `json:"month"`
	Category   string  `json:"category"`
	LimitCents int64   `json:"limit_cents"`
	SpentCents int64   `json:"spent_cents"`
	Pct        float64 `json:"pct"`
	OverBudget bool    `json:"over_budget"`
}

// BudgetStatus 描述当前月份预算水位与消费节奏预测。
type BudgetStatus struct {
	Month               string                   `json:"month"`
	TotalBudgetID       uint64                   `json:"total_budget_id,omitempty"`
	TotalLimitCents     int64                    `json:"total_limit_cents"`
	MonthSpentCents     int64                    `json:"month_spent_cents"`
	RemainingCents      int64                    `json:"remaining_cents"`
	Pct                 float64                  `json:"pct"`
	DaysInMonth         int                      `json:"days_in_month"`
	DaysElapsed         int                      `json:"days_elapsed"`
	DaysRemaining       int                      `json:"days_remaining"`
	SafeDailyCents      int64                    `json:"safe_daily_cents"`
	ProjectedMonthCents int64                    `json:"projected_month_cents"`
	Warn                bool                     `json:"warn"`
	OverBudget          bool                     `json:"over_budget"`
	CategoryBudgets     []CategoryBudgetProgress `json:"category_budgets"`
}

// DailyPoint 是趋势图与日历热力图的单日精确数值。
type DailyPoint struct {
	Date                 string  `json:"date"`
	ExpenseCents         int64   `json:"expense_cents"`
	IncomeCents          int64   `json:"income_cents"`
	BalanceCents         int64   `json:"balance_cents"`
	PrevExpenseCents     int64   `json:"prev_expense_cents"`
	PrevIncomeCents      int64   `json:"prev_income_cents"`
	PrevBalanceCents     int64   `json:"prev_balance_cents"`
	ProratedExpenseCents int64   `json:"prorated_expense_cents"`
	HasSummary           bool    `json:"has_summary"`
	Segments             []int64 `json:"segments"`
}

// CategoryStat 描述各分类支出/收入占比与笔数。
type CategoryStat struct {
	Direction string  `json:"direction"`
	Category  string  `json:"category"`
	Color     string  `json:"color"`
	Cents     int64   `json:"cents"`
	Count     int     `json:"count"`
	Pct       float64 `json:"pct"`
	IsSummary bool    `json:"is_summary"`
}

// TrendEvent 是图表上的关键事件标记（例如大额支出日或消费峰值）。
type TrendEvent struct {
	Date  string `json:"date"`
	Label string `json:"label"`
}

// OverviewResult 是分析页一次请求拿齐的全部数据。
type OverviewResult struct {
	StartDate           string               `json:"start_date"`
	EndDate             string               `json:"end_date"`
	Mode                string               `json:"mode"`
	ExcludeLarge        bool                 `json:"exclude_large"`
	Summary             SummaryStats         `json:"summary"`
	Budget              BudgetStatus         `json:"budget"`
	SegmentNames        []string             `json:"segment_names"`
	Daily               []DailyPoint         `json:"daily"`
	Events              []TrendEvent         `json:"events"`
	Categories          []CategoryStat       `json:"categories"`
	AvailableCategories []CategoryDef        `json:"available_categories"`
	Budgets             []store.LedgerBudget `json:"budgets"`
	Groups              []store.LedgerGroup  `json:"groups"`
	Entries             []store.LedgerEntry  `json:"entries"`
}

// Service 管理记账读写与分析聚合。
type Service struct {
	db  *gorm.DB
	loc *time.Location

	mu      sync.Mutex
	pending map[string]pendingDelete
}

type pendingDelete struct {
	UserID  uint64
	Target  string // "e:<id>" 或 "g:<id>"
	Turn    string
	Expires time.Time
}

// New 创建记账服务。
func New(db *gorm.DB, loc *time.Location) *Service {
	if loc == nil {
		loc = time.Local
	}
	return &Service{db: db, loc: loc, pending: map[string]pendingDelete{}}
}

func (s *Service) today(now time.Time) string {
	return now.In(s.loc).Format("2006-01-02")
}

func parseDateStrict(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, &UserError{"日期不能为空"}
	}
	t, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return time.Time{}, &UserError{fmt.Sprintf("日期格式不对（要用 YYYY-MM-DD）：%q", raw)}
	}
	return t, nil
}

func parseMonthStrict(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	t, err := time.Parse("2006-01", raw)
	if err != nil {
		return "", &UserError{fmt.Sprintf("月份格式不对（要用 YYYY-MM）：%q", raw)}
	}
	return t.Format("2006-01"), nil
}

func daysBetween(a, b time.Time) int {
	return int(b.Sub(a) / (24 * time.Hour))
}

func cleanBounded(raw, field string, maxRunes int, fallback string) (string, error) {
	s := strings.Join(strings.Fields(raw), " ")
	if s == "" {
		return fallback, nil
	}
	if utf8.RuneCountInString(s) > maxRunes {
		return "", &UserError{fmt.Sprintf("%s最多 %d 个字", field, maxRunes)}
	}
	return s, nil
}

func normalizeDirection(raw string, allowRefund bool) (string, error) {
	d := strings.TrimSpace(strings.ToLower(raw))
	if d == "" {
		return store.LedgerExpense, nil
	}
	switch d {
	case store.LedgerExpense, store.LedgerIncome:
		return d, nil
	case store.LedgerRefund:
		if !allowRefund {
			return "", &UserError{"汇总批次只支持支出或收入"}
		}
		return d, nil
	default:
		return "", &UserError{"收支方向只能是 expense（支出）、income（收入）或 refund（退款）"}
	}
}

func normalizeSource(raw string) string {
	switch strings.TrimSpace(strings.ToLower(raw)) {
	case store.LedgerSourceChat:
		return store.LedgerSourceChat
	case store.LedgerSourceImage:
		return store.LedgerSourceImage
	default:
		return store.LedgerSourceManual
	}
}

func resolveDates(startRaw, endRaw, defStart, defEnd string) (string, string, time.Time, time.Time, error) {
	if strings.TrimSpace(startRaw) == "" {
		startRaw = defStart
	}
	st, err := parseDateStrict(startRaw)
	if err != nil {
		return "", "", time.Time{}, time.Time{}, err
	}
	if strings.TrimSpace(endRaw) == "" {
		if defEnd != "" && strings.TrimSpace(startRaw) == defStart {
			endRaw = defEnd
		} else {
			endRaw = startRaw
		}
	}
	et, err := parseDateStrict(endRaw)
	if err != nil {
		return "", "", time.Time{}, time.Time{}, err
	}
	if et.Before(st) {
		return "", "", time.Time{}, time.Time{}, &UserError{"结束日期不能早于开始日期"}
	}
	if daysBetween(st, et)+1 > MaxSpanDays {
		return "", "", time.Time{}, time.Time{}, &UserError{fmt.Sprintf("单次跨度不能超过 %d 天", MaxSpanDays)}
	}
	return st.Format("2006-01-02"), et.Format("2006-01-02"), st, et, nil
}

// prorateShareExact 把一笔跨 totalDays 天的整数分精确分配到第 idx 天（余数从前向后每天补 1 分），保证总和 100% 一致。
func prorateShareExact(amountCents int64, totalDays, dayIdx int) int64 {
	if totalDays <= 1 {
		return amountCents
	}
	n := int64(totalDays)
	q := amountCents / n
	r := int(amountCents % n)
	if dayIdx < r {
		return q + 1
	}
	return q
}

// overlapProratedCents 计算记录在目标区间 [qStart, qEnd] 内按天均摊的精确金额（分）。
func overlapProratedCents(e *store.LedgerEntry, qStart, qEnd time.Time) (int64, error) {
	es, err := parseDateStrict(e.StartDate)
	if err != nil {
		return 0, err
	}
	ee, err := parseDateStrict(e.EndDate)
	if err != nil {
		return 0, err
	}
	totalDays := daysBetween(es, ee) + 1
	if totalDays <= 0 {
		totalDays = 1
	}
	os := es
	if qStart.After(os) {
		os = qStart
	}
	oe := ee
	if qEnd.Before(oe) {
		oe = qEnd
	}
	if oe.Before(os) {
		return 0, nil
	}
	if !os.After(es) && !oe.Before(ee) {
		return e.AmountCents, nil
	}
	startIdx := daysBetween(es, os)
	endIdx := daysBetween(es, oe)
	var sum int64
	for idx := startIdx; idx <= endIdx; idx++ {
		sum += prorateShareExact(e.AmountCents, totalDays, idx)
	}
	return sum, nil
}

// CreateBatch 原子创建一个记账批次：支持单笔、仅汇总、汇总+其中拆解、额外追加以及当日已有账单自动对账。
func (s *Service) CreateBatch(ctx context.Context, userID uint64, in BatchInput, now time.Time) (*BatchResult, error) {
	todayStr := s.today(now)
	dir, err := normalizeDirection(in.Direction, in.ReportedTotalCents == 0)
	if err != nil {
		return nil, err
	}
	startStr, endStr, st, et, err := resolveDates(in.StartDate, in.EndDate, todayStr, todayStr)
	if err != nil {
		return nil, err
	}
	source := normalizeSource(in.Source)
	batchTitle, err := cleanBounded(in.Title, "标题", MaxTitleRunes, "")
	if err != nil {
		return nil, err
	}
	batchNote, err := cleanBounded(in.Note, "备注", MaxNoteRunes, "")
	if err != nil {
		return nil, err
	}
	batchAccount, err := cleanBounded(in.Account, "账户", MaxAccountRunes, "")
	if err != nil {
		return nil, err
	}
	if in.ReportedTotalCents < 0 {
		return nil, &UserError{"汇总总额必须大于 0"}
	}
	if in.ReportedTotalCents == 0 && len(in.BreakdownItems) == 0 && len(in.ExtraItems) == 0 {
		return nil, &UserError{"至少填写一项收支或汇总总额"}
	}

	buildEntry := func(it ItemInput, defaultDir, defaultCat, defaultTitle string, kind string, groupID *uint64) (store.LedgerEntry, error) {
		d, err := normalizeDirection(it.Direction, true)
		if err != nil {
			return store.LedgerEntry{}, err
		}
		if strings.TrimSpace(it.Direction) == "" {
			d = defaultDir
		}
		if it.AmountCents <= 0 {
			return store.LedgerEntry{}, &UserError{"金额必须大于 0"}
		}
		cat, err := cleanBounded(it.Category, "分类", MaxCategoryRunes, defaultCat)
		if err != nil {
			return store.LedgerEntry{}, err
		}
		title, err := cleanBounded(it.Title, "项目名称", MaxTitleRunes, defaultTitle)
		if err != nil {
			return store.LedgerEntry{}, err
		}
		if title == "" {
			title = cat
		}
		note, err := cleanBounded(it.Note, "备注", MaxNoteRunes, "")
		if err != nil {
			return store.LedgerEntry{}, err
		}
		acct, err := cleanBounded(it.Account, "账户", MaxAccountRunes, batchAccount)
		if err != nil {
			return store.LedgerEntry{}, err
		}
		es, ee, _, _, err := resolveDates(it.StartDate, it.EndDate, startStr, endStr)
		if err != nil {
			return store.LedgerEntry{}, err
		}
		src := source
		if strings.TrimSpace(it.Source) != "" {
			src = normalizeSource(it.Source)
		}
		return store.LedgerEntry{
			UserID:           userID,
			GroupID:          groupID,
			Direction:        d,
			RecordKind:       kind,
			AmountCents:      it.AmountCents,
			Category:         cat,
			Title:            title,
			Note:             note,
			Account:          acct,
			StartDate:        es,
			EndDate:          ee,
			IsLarge:          it.IsLarge,
			ExcludeFromStats: it.ExcludeFromStats,
			Source:           src,
			ConversationID:   in.ConversationID,
		}, nil
	}

	var result BatchResult
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var created []store.LedgerEntry
		var group *store.LedgerGroup
		var existingDeducted int64
		var remainderCents int64

		if in.ReportedTotalCents > 0 {
			if in.ReconcileExisting {
				var existing []store.LedgerEntry
				if err := tx.Where("user_id = ? AND exclude_from_stats = ? AND end_date >= ? AND start_date <= ?",
					userID, false, startStr, endStr).Find(&existing).Error; err != nil {
					return err
				}
				var net int64
				for i := range existing {
					share, serr := overlapProratedCents(&existing[i], st, et)
					if serr != nil {
						return serr
					}
					switch {
					case dir == store.LedgerExpense && existing[i].Direction == store.LedgerExpense:
						net += share
					case dir == store.LedgerExpense && existing[i].Direction == store.LedgerRefund:
						net -= share
					case dir == store.LedgerIncome && existing[i].Direction == store.LedgerIncome:
						net += share
					}
				}
				if net > 0 {
					existingDeducted = net
				}
			}

			var breakdownSum int64
			for _, bi := range in.BreakdownItems {
				if bi.AmountCents <= 0 {
					return &UserError{"明细金额必须大于 0"}
				}
				breakdownSum += bi.AmountCents
			}
			if existingDeducted+breakdownSum > in.ReportedTotalCents {
				return &UserError{fmt.Sprintf("已记账金额（%s）与本次明细之和（%s）合计 %s，已超过所报总额 %s，请核对后改用额外追加或直接调整明细",
					formatYuan(existingDeducted), formatYuan(breakdownSum), formatYuan(existingDeducted+breakdownSum), formatYuan(in.ReportedTotalCents))}
			}

			netGroupTotal := in.ReportedTotalCents - existingDeducted
			if netGroupTotal == 0 {
				return &UserError{fmt.Sprintf("该日期范围内已有 %s 同向账目，与所报总额相等，无需重复入账", formatYuan(existingDeducted))}
			}
			remainderCents = netGroupTotal - breakdownSum

			if batchTitle == "" {
				spanDays := daysBetween(st, et) + 1
				if spanDays > 1 {
					batchTitle = fmt.Sprintf("%d 日汇总", spanDays)
				} else {
					batchTitle = "当日汇总"
				}
			}
			groupNote := batchNote
			if existingDeducted > 0 {
				reconcileNote := fmt.Sprintf("原报总计 %s，已自动扣减同期已记 %s", formatYuan(in.ReportedTotalCents), formatYuan(existingDeducted))
				if groupNote == "" {
					groupNote = reconcileNote
				} else {
					groupNote += "；" + reconcileNote
				}
			}

			g := store.LedgerGroup{
				UserID:             userID,
				Title:              batchTitle,
				Direction:          dir,
				ReportedTotalCents: netGroupTotal,
				StartDate:          startStr,
				EndDate:            endStr,
				Source:             source,
				ConversationID:     in.ConversationID,
				Note:               groupNote,
			}
			if err := tx.Create(&g).Error; err != nil {
				return err
			}
			group = &g

			for _, bi := range in.BreakdownItems {
				ent, berr := buildEntry(bi, dir, "其他", "", store.LedgerKindItem, &g.ID)
				if berr != nil {
					return berr
				}
				if err := tx.Create(&ent).Error; err != nil {
					return err
				}
				created = append(created, ent)
			}

			if remainderCents > 0 {
				remTitle := "其余未细分"
				if len(in.BreakdownItems) == 0 {
					remTitle = batchTitle
				}
				rem := store.LedgerEntry{
					UserID:         userID,
					GroupID:        &g.ID,
					Direction:      dir,
					RecordKind:     store.LedgerKindSummary,
					AmountCents:    remainderCents,
					Category:       CategorySummary,
					Title:          remTitle,
					Note:           groupNote,
					Account:        batchAccount,
					StartDate:      startStr,
					EndDate:        endStr,
					Source:         source,
					ConversationID: in.ConversationID,
				}
				if err := tx.Create(&rem).Error; err != nil {
					return err
				}
				created = append(created, rem)
			}
		} else {
			// 没有汇总总额时，breakdown_items 与 extra_items 都作为独立单笔流水写入。
			for _, it := range in.BreakdownItems {
				ent, berr := buildEntry(it, dir, "其他", batchTitle, store.LedgerKindItem, nil)
				if berr != nil {
					return berr
				}
				if err := tx.Create(&ent).Error; err != nil {
					return err
				}
				created = append(created, ent)
			}
		}

		for _, ex := range in.ExtraItems {
			ent, berr := buildEntry(ex, dir, "其他", batchTitle, store.LedgerKindItem, nil)
			if berr != nil {
				return berr
			}
			if err := tx.Create(&ent).Error; err != nil {
				return err
			}
			created = append(created, ent)
		}

		var totalAdded int64
		for i := range created {
			if created[i].Direction == store.LedgerRefund {
				totalAdded -= created[i].AmountCents
			} else {
				totalAdded += created[i].AmountCents
			}
		}
		effectiveTotal := totalAdded + existingDeducted
		rTitle := batchTitle
		if rTitle == "" && len(created) == 1 {
			rTitle = created[0].Title
		} else if rTitle == "" {
			rTitle = "记账入账"
		}
		var gid uint64
		if group != nil {
			gid = group.ID
		}
		result = BatchResult{
			Group:   group,
			Entries: created,
			Receipt: Receipt{
				GroupID:               gid,
				Title:                 rTitle,
				Direction:             dir,
				StartDate:             startStr,
				EndDate:               endStr,
				ReportedTotalCents:    in.ReportedTotalCents,
				ExistingDeductedCents: existingDeducted,
				RemainderCents:        remainderCents,
				TotalAddedCents:       totalAdded,
				EffectiveTotalCents:   effectiveTotal,
				Entries:               created,
			},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// SplitGroupRemainder 从已有汇总批次的「其余未细分」余项中继续拆出一笔明细，总金额保持不变。
func (s *Service) SplitGroupRemainder(ctx context.Context, userID, groupID uint64, item ItemInput) (*BatchResult, error) {
	return s.SplitGroupRemainderBatch(ctx, userID, groupID, []ItemInput{item})
}

// SplitGroupRemainderBatch 一次性从已有汇总批次的「其余未细分」余项中拆出一或多笔明细，总金额保持不变。
func (s *Service) SplitGroupRemainderBatch(ctx context.Context, userID, groupID uint64, items []ItemInput) (*BatchResult, error) {
	if len(items) == 0 {
		return nil, &UserError{"请至少填写一条要拆分的明细"}
	}
	type cleanedSplitItem struct {
		in    ItemInput
		cat   string
		title string
		note  string
		acct  string
	}
	prepared := make([]cleanedSplitItem, 0, len(items))
	var totalSplitCents int64
	for _, it := range items {
		if it.AmountCents <= 0 {
			return nil, &UserError{"拆分金额必须大于 0"}
		}
		cat, err := cleanBounded(it.Category, "分类", MaxCategoryRunes, "其他")
		if err != nil {
			return nil, err
		}
		title, err := cleanBounded(it.Title, "项目名称", MaxTitleRunes, cat)
		if err != nil {
			return nil, err
		}
		note, err := cleanBounded(it.Note, "备注", MaxNoteRunes, "")
		if err != nil {
			return nil, err
		}
		acct, err := cleanBounded(it.Account, "账户", MaxAccountRunes, "")
		if err != nil {
			return nil, err
		}
		totalSplitCents += it.AmountCents
		prepared = append(prepared, cleanedSplitItem{
			in:    it,
			cat:   cat,
			title: title,
			note:  note,
			acct:  acct,
		})
	}

	var out BatchResult
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var g store.LedgerGroup
		if err := tx.Where("id = ? AND user_id = ?", groupID, userID).First(&g).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		var rem store.LedgerEntry
		err := tx.Where("user_id = ? AND group_id = ? AND record_kind = ?", userID, groupID, store.LedgerKindSummary).First(&rem).Error
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return &UserError{"该汇总批次没有可继续拆分的未细分余项"}
			}
			return err
		}
		if totalSplitCents > rem.AmountCents {
			return &UserError{fmt.Sprintf("本次拆分总额 %s 超过了当前剩余未细分额度 %s", formatYuan(totalSplitCents), formatYuan(rem.AmountCents))}
		}

		for _, item := range prepared {
			es, ee := rem.StartDate, rem.EndDate
			if strings.TrimSpace(item.in.StartDate) != "" || strings.TrimSpace(item.in.EndDate) != "" {
				var derr error
				es, ee, _, _, derr = resolveDates(item.in.StartDate, item.in.EndDate, rem.StartDate, rem.EndDate)
				if derr != nil {
					return derr
				}
			}
			src := rem.Source
			if strings.TrimSpace(item.in.Source) != "" {
				src = normalizeSource(item.in.Source)
			}
			acct := item.acct
			if acct == "" {
				acct = rem.Account
			}
			newEntry := store.LedgerEntry{
				UserID:           userID,
				GroupID:          &g.ID,
				Direction:        g.Direction,
				RecordKind:       store.LedgerKindItem,
				AmountCents:      item.in.AmountCents,
				Category:         item.cat,
				Title:            item.title,
				Note:             item.note,
				Account:          acct,
				StartDate:        es,
				EndDate:          ee,
				IsLarge:          item.in.IsLarge,
				ExcludeFromStats: item.in.ExcludeFromStats,
				Source:           src,
				ConversationID:   g.ConversationID,
			}
			if err := tx.Create(&newEntry).Error; err != nil {
				return err
			}
		}

		newRem := rem.AmountCents - totalSplitCents
		if newRem == 0 {
			if err := tx.Where("id = ? AND user_id = ?", rem.ID, userID).Delete(&store.LedgerEntry{}).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Model(&store.LedgerEntry{}).Where("id = ? AND user_id = ?", rem.ID, userID).Update("amount_cents", newRem).Error; err != nil {
				return err
			}
		}

		var entries []store.LedgerEntry
		if err := tx.Where("user_id = ? AND group_id = ?", userID, g.ID).Order("id ASC").Find(&entries).Error; err != nil {
			return err
		}
		out = BatchResult{
			Group:   &g,
			Entries: entries,
			Receipt: Receipt{
				GroupID:             g.ID,
				Title:               g.Title,
				Direction:           g.Direction,
				StartDate:           g.StartDate,
				EndDate:             g.EndDate,
				ReportedTotalCents:  g.ReportedTotalCents,
				RemainderCents:      newRem,
				TotalAddedCents:     0,
				EffectiveTotalCents: g.ReportedTotalCents,
				Entries:             entries,
			},
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// GetEntry 返回单条账目。
func (s *Service) GetEntry(ctx context.Context, userID, entryID uint64) (*store.LedgerEntry, error) {
	var e store.LedgerEntry
	err := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", entryID, userID).First(&e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

// UpdateEntry 修改已有账目；若启用 AdjustRemainder，会在所属汇总批次内联动增减「其余未细分」。
func (s *Service) UpdateEntry(ctx context.Context, userID, entryID uint64, patch EntryPatch) (*store.LedgerEntry, error) {
	var updated store.LedgerEntry
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cur store.LedgerEntry
		if err := tx.Where("id = ? AND user_id = ?", entryID, userID).First(&cur).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		fields := map[string]any{}
		if patch.Direction != nil {
			d, derr := normalizeDirection(*patch.Direction, cur.GroupID == nil)
			if derr != nil {
				return derr
			}
			fields["direction"] = d
		}
		if patch.AmountCents != nil {
			if *patch.AmountCents <= 0 {
				return &UserError{"金额必须大于 0"}
			}
			delta := *patch.AmountCents - cur.AmountCents
			if delta != 0 && patch.AdjustRemainder && cur.GroupID != nil && cur.RecordKind == store.LedgerKindItem {
				var rem store.LedgerEntry
				rerr := tx.Where("user_id = ? AND group_id = ? AND record_kind = ?", userID, *cur.GroupID, store.LedgerKindSummary).First(&rem).Error
				if rerr == nil {
					nextRem := rem.AmountCents - delta
					if nextRem < 0 {
						return &UserError{fmt.Sprintf("修改后需要额外占用 %s，超过当前剩余未细分额度 %s", formatYuan(delta), formatYuan(rem.AmountCents))}
					}
					if nextRem == 0 {
						if err := tx.Where("id = ? AND user_id = ?", rem.ID, userID).Delete(&store.LedgerEntry{}).Error; err != nil {
							return err
						}
					} else {
						if err := tx.Model(&store.LedgerEntry{}).Where("id = ? AND user_id = ?", rem.ID, userID).Update("amount_cents", nextRem).Error; err != nil {
							return err
						}
					}
				} else if !errors.Is(rerr, gorm.ErrRecordNotFound) {
					return rerr
				} else if delta > 0 {
					return &UserError{"该批次没有剩余未细分额度，不能在不改总额的情况下直接调高明细金额"}
				}
			}
			fields["amount_cents"] = *patch.AmountCents
		}
		if patch.Category != nil {
			cat, cerr := cleanBounded(*patch.Category, "分类", MaxCategoryRunes, "")
			if cerr != nil {
				return cerr
			}
			if cat == "" {
				return &UserError{"分类不能为空"}
			}
			fields["category"] = cat
		}
		if patch.Title != nil {
			title, terr := cleanBounded(*patch.Title, "标题", MaxTitleRunes, "")
			if terr != nil {
				return terr
			}
			if title == "" {
				return &UserError{"标题不能为空"}
			}
			fields["title"] = title
		}
		if patch.Note != nil {
			note, nerr := cleanBounded(*patch.Note, "备注", MaxNoteRunes, "")
			if nerr != nil {
				return nerr
			}
			fields["note"] = note
		}
		if patch.Account != nil {
			acct, aerr := cleanBounded(*patch.Account, "账户", MaxAccountRunes, "")
			if aerr != nil {
				return aerr
			}
			fields["account"] = acct
		}
		if patch.StartDate != nil || patch.EndDate != nil {
			sRaw, eRaw := cur.StartDate, cur.EndDate
			if patch.StartDate != nil {
				sRaw = *patch.StartDate
			}
			if patch.EndDate != nil {
				eRaw = *patch.EndDate
			}
			es, ee, _, _, derr := resolveDates(sRaw, eRaw, cur.StartDate, cur.EndDate)
			if derr != nil {
				return derr
			}
			fields["start_date"] = es
			fields["end_date"] = ee
		}
		if patch.IsLarge != nil {
			fields["is_large"] = *patch.IsLarge
		}
		if patch.ExcludeFromStats != nil {
			fields["exclude_from_stats"] = *patch.ExcludeFromStats
		}
		if len(fields) > 0 {
			if err := tx.Model(&store.LedgerEntry{}).Where("id = ? AND user_id = ?", entryID, userID).Updates(fields).Error; err != nil {
				return err
			}
		}
		return tx.Where("id = ? AND user_id = ?", entryID, userID).First(&updated).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}

// DeleteEntry 删除单条记录并返回删除快照（用于撤销恢复）。
func (s *Service) DeleteEntry(ctx context.Context, userID, entryID uint64) (*DeleteSnapshot, error) {
	var snap DeleteSnapshot
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cur store.LedgerEntry
		if err := tx.Where("id = ? AND user_id = ?", entryID, userID).First(&cur).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		if err := tx.Where("id = ? AND user_id = ?", entryID, userID).Delete(&store.LedgerEntry{}).Error; err != nil {
			return err
		}
		snap.Entries = []store.LedgerEntry{cur}
		// 若所属汇总批次已无任何子记录，清理空的汇总头。
		if cur.GroupID != nil {
			var remain int64
			if err := tx.Model(&store.LedgerEntry{}).Where("user_id = ? AND group_id = ?", userID, *cur.GroupID).Count(&remain).Error; err != nil {
				return err
			}
			if remain == 0 {
				var g store.LedgerGroup
				if err := tx.Where("id = ? AND user_id = ?", *cur.GroupID, userID).First(&g).Error; err == nil {
					snap.Group = &g
					if err := tx.Where("id = ? AND user_id = ?", g.ID, userID).Delete(&store.LedgerGroup{}).Error; err != nil {
						return err
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &snap, nil
}

// DeleteGroup 删除整个汇总批次及其下所有记录，并返回快照支持撤销恢复。
func (s *Service) DeleteGroup(ctx context.Context, userID, groupID uint64) (*DeleteSnapshot, error) {
	var snap DeleteSnapshot
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var g store.LedgerGroup
		if err := tx.Where("id = ? AND user_id = ?", groupID, userID).First(&g).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			}
			return err
		}
		var entries []store.LedgerEntry
		if err := tx.Where("user_id = ? AND group_id = ?", userID, groupID).Order("id ASC").Find(&entries).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ? AND group_id = ?", userID, groupID).Delete(&store.LedgerEntry{}).Error; err != nil {
			return err
		}
		if err := tx.Where("id = ? AND user_id = ?", groupID, userID).Delete(&store.LedgerGroup{}).Error; err != nil {
			return err
		}
		snap = DeleteSnapshot{Group: &g, Entries: entries}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &snap, nil
}

// Restore 撤销删除时按原样重建被删批次与条目（赋予当前 userID 并生成新主键，安全无越权）。
func (s *Service) Restore(ctx context.Context, userID uint64, snap DeleteSnapshot) error {
	if len(snap.Entries) == 0 && snap.Group == nil {
		return nil
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var newGroupID *uint64
		if snap.Group != nil {
			g := *snap.Group
			g.ID = 0
			g.UserID = userID
			if err := tx.Create(&g).Error; err != nil {
				return err
			}
			newGroupID = &g.ID
		} else if len(snap.Entries) > 0 && snap.Entries[0].GroupID != nil {
			// 若只删了一条子记录且原批次还在，恢复回原批次（确认该批次仍归属本人）。
			var g store.LedgerGroup
			if err := tx.Where("id = ? AND user_id = ?", *snap.Entries[0].GroupID, userID).First(&g).Error; err == nil {
				newGroupID = &g.ID
			}
		}
		for _, e := range snap.Entries {
			dir, derr := normalizeDirection(e.Direction, true)
			if derr != nil {
				return derr
			}
			if e.AmountCents <= 0 {
				return &UserError{"金额必须大于 0"}
			}
			es, ee, _, _, derr := resolveDates(e.StartDate, e.EndDate, e.StartDate, e.EndDate)
			if derr != nil {
				return derr
			}
			rec := store.LedgerEntry{
				UserID:           userID,
				GroupID:          newGroupID,
				Direction:        dir,
				RecordKind:       e.RecordKind,
				AmountCents:      e.AmountCents,
				Category:         e.Category,
				Title:            e.Title,
				Note:             e.Note,
				Account:          e.Account,
				StartDate:        es,
				EndDate:          ee,
				ExcludeFromStats: e.ExcludeFromStats,
				IsLarge:          e.IsLarge,
				Source:           normalizeSource(e.Source),
				ConversationID:   e.ConversationID,
			}
			if rec.RecordKind != store.LedgerKindSummary {
				rec.RecordKind = store.LedgerKindItem
			}
			if err := tx.Create(&rec).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// UpsertBudget 新增或更新月度预算或分类预算。
func (s *Service) UpsertBudget(ctx context.Context, userID uint64, month, category string, limitCents int64) (*store.LedgerBudget, error) {
	m, err := parseMonthStrict(month)
	if err != nil {
		return nil, err
	}
	cat, err := cleanBounded(category, "分类", MaxCategoryRunes, "")
	if err != nil {
		return nil, err
	}
	if limitCents <= 0 {
		return nil, &UserError{"预算金额必须大于 0"}
	}
	var out store.LedgerBudget
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing store.LedgerBudget
		q := tx.Where("user_id = ? AND month = ? AND category = ?", userID, m, cat).First(&existing)
		if q.Error == nil {
			if err := tx.Model(&store.LedgerBudget{}).Where("id = ? AND user_id = ?", existing.ID, userID).
				Update("limit_cents", limitCents).Error; err != nil {
				return err
			}
			return tx.Where("id = ? AND user_id = ?", existing.ID, userID).First(&out).Error
		}
		if !errors.Is(q.Error, gorm.ErrRecordNotFound) {
			return q.Error
		}
		out = store.LedgerBudget{
			UserID:     userID,
			Month:      m,
			Category:   cat,
			LimitCents: limitCents,
		}
		return tx.Create(&out).Error
	})
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// DeleteBudget 删除一条预算设置。
func (s *Service) DeleteBudget(ctx context.Context, userID, budgetID uint64) error {
	r := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", budgetID, userID).Delete(&store.LedgerBudget{})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateCategory 新增用户自定义分类。
func (s *Service) CreateCategory(ctx context.Context, userID uint64, direction, name, color string) (*CategoryDef, error) {
	dir, err := normalizeDirection(direction, false)
	if err != nil {
		return nil, err
	}
	cleanName, err := cleanBounded(name, "分类名称", MaxCategoryRunes, "")
	if err != nil {
		return nil, err
	}
	if cleanName == "" || cleanName == CategorySummary {
		return nil, &UserError{"请填写有效的分类名称"}
	}
	for _, c := range defaultCategoriesFor(dir) {
		if c.Name == cleanName {
			return nil, &UserError{"内置分类里已经有「" + cleanName + "」了"}
		}
	}
	cleanColor := strings.TrimSpace(color)
	if cleanColor == "" {
		cleanColor = "#5b7a4a"
	} else if len(cleanColor) > 16 {
		return nil, &UserError{"颜色格式不正确"}
	}
	var cnt int64
	if err := s.db.WithContext(ctx).Model(&store.LedgerCategory{}).Where("user_id = ?", userID).Count(&cnt).Error; err != nil {
		return nil, err
	}
	if cnt >= MaxCategories {
		return nil, &UserError{fmt.Sprintf("最多创建 %d 个自定义分类", MaxCategories)}
	}
	rec := store.LedgerCategory{
		UserID:    userID,
		Direction: dir,
		Name:      cleanName,
		Color:     cleanColor,
		SortOrder: int(cnt) + 1,
	}
	if err := s.db.WithContext(ctx).Create(&rec).Error; err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") || strings.Contains(strings.ToLower(err.Error()), "duplicate") {
			return nil, &UserError{"已经有一个叫「" + cleanName + "」的分类"}
		}
		return nil, err
	}
	return &CategoryDef{ID: rec.ID, Direction: rec.Direction, Name: rec.Name, Color: rec.Color, Custom: true}, nil
}

// DeleteCategory 删除用户自定义分类。
func (s *Service) DeleteCategory(ctx context.Context, userID, catID uint64) error {
	r := s.db.WithContext(ctx).Where("id = ? AND user_id = ?", catID, userID).Delete(&store.LedgerCategory{})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

func defaultCategoriesFor(dir string) []CategoryDef {
	if dir == store.LedgerIncome {
		return defaultIncomeCategories
	}
	return defaultExpenseCategories
}

// Overview 在单次聚合中计算指定周期的指标、对比环比、预算进度、日趋势序列、分类占比与批次流水。
func (s *Service) Overview(ctx context.Context, userID uint64, q OverviewQuery, now time.Time) (*OverviewResult, error) {
	nowLocal := now.In(s.loc)
	monthStart := time.Date(nowLocal.Year(), nowLocal.Month(), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, -1)

	startStr, endStr, st, et, err := resolveDates(q.StartDate, q.EndDate, monthStart.Format("2006-01-02"), monthEnd.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	mode := strings.TrimSpace(strings.ToLower(q.Mode))
	if mode != "recorded" {
		mode = "prorated"
	}

	numDays := daysBetween(st, et) + 1
	prevEnd := st.AddDate(0, 0, -1)
	prevStart := prevEnd.AddDate(0, 0, -(numDays - 1))

	// 同时涵盖当前周期、上一对比周期以及当前所在自然月（供预算进度计算），仅一次索引查询。
	curMonthStr := nowLocal.Format("2006-01")
	curMonthEnd := monthEnd
	fetchStart := prevStart
	fetchEnd := et
	if curMonthEnd.After(fetchEnd) {
		fetchEnd = curMonthEnd
	}
	if monthStart.Before(fetchStart) {
		fetchStart = monthStart
	}

	var allEntries []store.LedgerEntry
	if err := s.db.WithContext(ctx).
		Where("user_id = ? AND end_date >= ? AND start_date <= ?", userID, fetchStart.Format("2006-01-02"), fetchEnd.Format("2006-01-02")).
		Order("end_date DESC, id DESC").
		Find(&allEntries).Error; err != nil {
		return nil, err
	}

	var groups []store.LedgerGroup
	if err := s.db.WithContext(ctx).
		Where("user_id = ? AND end_date >= ? AND start_date <= ?", userID, startStr, endStr).
		Order("end_date DESC, id DESC").
		Find(&groups).Error; err != nil {
		return nil, err
	}

	var budgets []store.LedgerBudget
	if err := s.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("month DESC, category ASC").
		Find(&budgets).Error; err != nil {
		return nil, err
	}

	var customCats []store.LedgerCategory
	if err := s.db.WithContext(ctx).
		Where("user_id = ?", userID).
		Order("sort_order ASC, id ASC").
		Find(&customCats).Error; err != nil {
		return nil, err
	}

	// 构建分类列表与色板索引。
	colorMap := make(map[string]string, len(defaultColorMap)+len(customCats))
	for k, v := range defaultColorMap {
		colorMap[k] = v
	}
	var availCats []CategoryDef
	availCats = append(availCats, defaultExpenseCategories...)
	availCats = append(availCats, defaultIncomeCategories...)
	for _, cc := range customCats {
		c := CategoryDef{ID: cc.ID, Direction: cc.Direction, Name: cc.Name, Color: cc.Color, Custom: true}
		availCats = append(availCats, c)
		if cc.Color != "" {
			colorMap[cc.Direction+":"+cc.Name] = cc.Color
		}
	}
	pickColor := func(dir, cat string) string {
		if cat == CategorySummary {
			return "#a1a1aa"
		}
		if c, ok := colorMap[dir+":"+cat]; ok {
			return c
		}
		if c, ok := colorMap[store.LedgerExpense+":"+cat]; ok {
			return c
		}
		return "#71717a"
	}

	// 初始化逐日槽位。
	dailyExp := make([]int64, numDays)
	dailyInc := make([]int64, numDays)
	dailyProrated := make([]int64, numDays)
	dailyHasSummary := make([]bool, numDays)
	prevDailyExp := make([]int64, numDays)
	prevDailyInc := make([]int64, numDays)

	var summary SummaryStats
	summary.Days = numDays
	catExpenseNet := map[string]int64{}
	catExpenseCount := map[string]int{}
	catExpenseSummary := map[string]bool{}
	monthCatSpent := map[string]int64{}
	var monthTotalSpent int64
	var visibleEntries []store.LedgerEntry

	addToRange := func(e *store.LedgerEntry, rStart, rEnd time.Time, expArr, incArr, proratedArr []int64, hasSummaryArr []bool) (int64, error) {
		es, derr := parseDateStrict(e.StartDate)
		if derr != nil {
			return 0, derr
		}
		ee, derr := parseDateStrict(e.EndDate)
		if derr != nil {
			return 0, derr
		}
		if mode == "recorded" {
			if ee.Before(rStart) || ee.After(rEnd) {
				return 0, nil
			}
			idx := daysBetween(rStart, ee)
			if e.RecordKind == store.LedgerKindSummary || !ee.Equal(es) {
				if hasSummaryArr != nil {
					hasSummaryArr[idx] = true
				}
			}
			switch e.Direction {
			case store.LedgerExpense:
				if expArr != nil {
					expArr[idx] += e.AmountCents
				}
				if proratedArr != nil && !ee.Equal(es) {
					proratedArr[idx] += e.AmountCents
				}
			case store.LedgerRefund:
				if expArr != nil {
					expArr[idx] -= e.AmountCents
				}
			case store.LedgerIncome:
				if incArr != nil {
					incArr[idx] += e.AmountCents
				}
			}
			return e.AmountCents, nil
		}

		// prorated 模式：按天整数分均摊。
		totalDays := daysBetween(es, ee) + 1
		os := es
		if rStart.After(os) {
			os = rStart
		}
		oe := ee
		if rEnd.Before(oe) {
			oe = rEnd
		}
		if oe.Before(os) {
			return 0, nil
		}
		startIdx := daysBetween(es, os)
		endIdx := daysBetween(es, oe)
		var matched int64
		for srcIdx := startIdx; srcIdx <= endIdx; srcIdx++ {
			share := prorateShareExact(e.AmountCents, totalDays, srcIdx)
			matched += share
			dstIdx := daysBetween(rStart, es.AddDate(0, 0, srcIdx))
			if e.RecordKind == store.LedgerKindSummary || totalDays > 1 {
				if hasSummaryArr != nil {
					hasSummaryArr[dstIdx] = true
				}
			}
			switch e.Direction {
			case store.LedgerExpense:
				if expArr != nil {
					expArr[dstIdx] += share
				}
				if proratedArr != nil && totalDays > 1 {
					proratedArr[dstIdx] += share
				}
			case store.LedgerRefund:
				if expArr != nil {
					expArr[dstIdx] -= share
				}
			case store.LedgerIncome:
				if incArr != nil {
					incArr[dstIdx] += share
				}
			}
		}
		return matched, nil
	}

	for i := range allEntries {
		e := &allEntries[i]
		es, derr := parseDateStrict(e.StartDate)
		if derr != nil {
			return nil, derr
		}
		ee, derr := parseDateStrict(e.EndDate)
		if derr != nil {
			return nil, derr
		}

		// 1) 流水列表筛选：当前查询区间内匹配记录。
		inCurList := !ee.Before(st) && !es.After(et)
		if mode == "recorded" {
			inCurList = !ee.Before(st) && !ee.After(et)
		}
		if inCurList {
			visibleEntries = append(visibleEntries, *e)
		}

		if e.ExcludeFromStats {
			if inCurList && e.Direction == store.LedgerExpense {
				curMatched, cerr := overlapProratedCents(e, st, et)
				if cerr == nil {
					summary.ExcludedExpenseCents += curMatched
				}
			}
			continue
		}

		// 2) 当月预算消耗（不受界面大额开关隐藏真实预算压力，也不因切到 7 天视图而失真）。
		if !ee.Before(monthStart) && !es.After(monthEnd) {
			mShare, merr := overlapProratedCents(e, monthStart, monthEnd)
			if merr == nil && mShare > 0 {
				if e.Direction == store.LedgerExpense {
					monthTotalSpent += mShare
					monthCatSpent[e.Category] += mShare
				} else if e.Direction == store.LedgerRefund {
					monthTotalSpent -= mShare
					monthCatSpent[e.Category] -= mShare
				}
			}
		}

		// 3) 统计大额并写入当前周期每日序列（零临时切片分配）。
		if q.ExcludeLarge && e.IsLarge {
			curShare, cerr := addToRange(e, st, et, nil, nil, nil, nil)
			if cerr != nil {
				return nil, cerr
			}
			if curShare > 0 && e.Direction == store.LedgerExpense {
				summary.LargeExpenseCents += curShare
			}
			continue
		}

		// 4) 写入当前周期每日序列与汇总指标。
		curShare, cerr := addToRange(e, st, et, dailyExp, dailyInc, dailyProrated, dailyHasSummary)
		if cerr != nil {
			return nil, cerr
		}
		if curShare > 0 && e.IsLarge && e.Direction == store.LedgerExpense {
			summary.LargeExpenseCents += curShare
		}
		if curShare > 0 {
			summary.EntryCount++
			switch e.Direction {
			case store.LedgerExpense:
				summary.GrossExpenseCents += curShare
				catExpenseNet[e.Category] += curShare
				catExpenseCount[e.Category]++
				if e.RecordKind == store.LedgerKindSummary || e.Category == CategorySummary {
					summary.UnitemizedExpenseCents += curShare
					catExpenseSummary[e.Category] = true
				} else {
					summary.ItemizedExpenseCents += curShare
				}
			case store.LedgerRefund:
				summary.RefundCents += curShare
				catExpenseNet[e.Category] -= curShare
				catExpenseCount[e.Category]++
			case store.LedgerIncome:
				summary.IncomeCents += curShare
			}
		}

		// 5) 写入上一对比周期。
		prevShare, perr := addToRange(e, prevStart, prevEnd, prevDailyExp, prevDailyInc, nil, nil)
		if perr != nil {
			return nil, perr
		}
		if prevShare > 0 {
			switch e.Direction {
			case store.LedgerExpense:
				summary.PrevNetExpenseCents += prevShare
			case store.LedgerRefund:
				summary.PrevNetExpenseCents -= prevShare
			case store.LedgerIncome:
				summary.PrevIncomeCents += prevShare
			}
		}
	}

	summary.NetExpenseCents = summary.GrossExpenseCents - summary.RefundCents
	summary.NetBalanceCents = summary.IncomeCents - summary.NetExpenseCents
	summary.PrevNetBalanceCents = summary.PrevIncomeCents - summary.PrevNetExpenseCents
	if numDays > 0 {
		effectiveDays := numDays
		if !et.Before(nowLocal) && !st.After(nowLocal) {
			elapsed := daysBetween(st, time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, time.UTC)) + 1
			if elapsed > 0 && elapsed < effectiveDays {
				effectiveDays = elapsed
			}
		}
		summary.DailyAvgExpenseCents = summary.NetExpenseCents / int64(effectiveDays)
	}
	if summary.PrevNetExpenseCents > 0 {
		summary.ExpenseDeltaPct = float64(summary.NetExpenseCents-summary.PrevNetExpenseCents) / float64(summary.PrevNetExpenseCents)
	}
	if summary.PrevIncomeCents > 0 {
		summary.IncomeDeltaPct = float64(summary.IncomeCents-summary.PrevIncomeCents) / float64(summary.PrevIncomeCents)
	}
	if totalKnown := summary.ItemizedExpenseCents + summary.UnitemizedExpenseCents; totalKnown > 0 {
		summary.ItemizedRatioPct = float64(summary.ItemizedExpenseCents) / float64(totalKnown) * 100
	}

	// 组装分类排行（「未细分」固定置底）。
	var positiveTotal int64
	var categories []CategoryStat
	for cat, cents := range catExpenseNet {
		if cents <= 0 {
			continue
		}
		positiveTotal += cents
		categories = append(categories, CategoryStat{
			Direction: store.LedgerExpense,
			Category:  cat,
			Color:     pickColor(store.LedgerExpense, cat),
			Cents:     cents,
			Count:     catExpenseCount[cat],
			IsSummary: cat == CategorySummary || catExpenseSummary[cat],
		})
	}
	sort.Slice(categories, func(i, j int) bool {
		if categories[i].IsSummary != categories[j].IsSummary {
			return !categories[i].IsSummary
		}
		if categories[i].Cents != categories[j].Cents {
			return categories[i].Cents > categories[j].Cents
		}
		return categories[i].Category < categories[j].Category
	})
	if positiveTotal > 0 {
		for i := range categories {
			categories[i].Pct = float64(categories[i].Cents) / float64(positiveTotal) * 100
		}
	}

	// 选出前 3 大明确支出分类 + 其余/未细分，供趋势图分段切换聚焦。
	var segmentNames []string
	var segMap = map[string]int{}
	for _, c := range categories {
		if c.IsSummary {
			continue
		}
		if len(segmentNames) < 3 {
			segMap[c.Category] = len(segmentNames)
			segmentNames = append(segmentNames, c.Category)
		}
	}
	otherIdx := len(segmentNames)
	segmentNames = append(segmentNames, "其他与未细分")
	segCount := len(segmentNames)
	dailySegs := make([][]int64, numDays)
	for d := 0; d < numDays; d++ {
		dailySegs[d] = make([]int64, segCount)
	}
	for i := range allEntries {
		e := &allEntries[i]
		if e.ExcludeFromStats || (q.ExcludeLarge && e.IsLarge) || e.Direction == store.LedgerIncome {
			continue
		}
		segIdx, ok := segMap[e.Category]
		if !ok {
			segIdx = otherIdx
		}
		es, _ := parseDateStrict(e.StartDate)
		ee, _ := parseDateStrict(e.EndDate)
		sign := int64(1)
		if e.Direction == store.LedgerRefund {
			sign = -1
		}
		if mode == "recorded" {
			if !ee.Before(st) && !ee.After(et) {
				dailySegs[daysBetween(st, ee)][segIdx] += sign * e.AmountCents
			}
			continue
		}
		totalDays := daysBetween(es, ee) + 1
		os := es
		if st.After(os) {
			os = st
		}
		oe := ee
		if et.Before(oe) {
			oe = et
		}
		if !oe.Before(os) {
			for srcIdx := daysBetween(es, os); srcIdx <= daysBetween(es, oe); srcIdx++ {
				dstIdx := daysBetween(st, es.AddDate(0, 0, srcIdx))
				dailySegs[dstIdx][segIdx] += sign * prorateShareExact(e.AmountCents, totalDays, srcIdx)
			}
		}
	}

	daily := make([]DailyPoint, numDays)
	var peakIdx = -1
	var peakVal int64
	for d := 0; d < numDays; d++ {
		dayStr := st.AddDate(0, 0, d).Format("2006-01-02")
		if dailyExp[d] > peakVal {
			peakVal = dailyExp[d]
			peakIdx = d
		}
		daily[d] = DailyPoint{
			Date:                 dayStr,
			ExpenseCents:         dailyExp[d],
			IncomeCents:          dailyInc[d],
			BalanceCents:         dailyInc[d] - dailyExp[d],
			PrevExpenseCents:     prevDailyExp[d],
			PrevIncomeCents:      prevDailyInc[d],
			PrevBalanceCents:     prevDailyInc[d] - prevDailyExp[d],
			ProratedExpenseCents: dailyProrated[d],
			HasSummary:           dailyHasSummary[d],
			Segments:             dailySegs[d],
		}
	}

	// 自动钉住大额日或最高消费峰值日作为趋势图关键事件点（最多 3 个）。
	var events []TrendEvent
	eventSeen := map[string]bool{}
	for i := range visibleEntries {
		e := &visibleEntries[i]
		if e.IsLarge && !e.ExcludeFromStats && e.Direction == store.LedgerExpense && len(events) < 2 {
			d := e.EndDate
			if !eventSeen[d] {
				eventSeen[d] = true
				events = append(events, TrendEvent{Date: d, Label: "大额支出 · " + e.Title})
			}
		}
	}
	if peakIdx >= 0 && peakVal > 0 && !eventSeen[daily[peakIdx].Date] && len(events) < 3 {
		events = append(events, TrendEvent{Date: daily[peakIdx].Date, Label: "本期支出峰值"})
	}

	// 计算本月预算进度（具体月份覆写优先于默认月预算）。
	resolvedBudgets := map[string]store.LedgerBudget{}
	for _, b := range budgets {
		if b.Month != "" && b.Month != curMonthStr {
			continue
		}
		cur, exists := resolvedBudgets[b.Category]
		if !exists || (cur.Month == "" && b.Month == curMonthStr) {
			resolvedBudgets[b.Category] = b
		}
	}
	if monthTotalSpent < 0 {
		monthTotalSpent = 0
	}
	daysInMonth := monthEnd.Day()
	daysElapsed := nowLocal.Day()
	if daysElapsed < 1 {
		daysElapsed = 1
	}
	daysRemaining := daysInMonth - daysElapsed + 1
	if daysRemaining < 1 {
		daysRemaining = 1
	}
	bs := BudgetStatus{
		Month:           curMonthStr,
		MonthSpentCents: monthTotalSpent,
		DaysInMonth:     daysInMonth,
		DaysElapsed:     daysElapsed,
		DaysRemaining:   daysRemaining,
	}
	if totalB, ok := resolvedBudgets[""]; ok && totalB.LimitCents > 0 {
		bs.TotalBudgetID = totalB.ID
		bs.TotalLimitCents = totalB.LimitCents
		bs.RemainingCents = totalB.LimitCents - monthTotalSpent
		bs.Pct = float64(monthTotalSpent) / float64(totalB.LimitCents) * 100
		if bs.RemainingCents > 0 {
			bs.SafeDailyCents = bs.RemainingCents / int64(daysRemaining)
		}
		bs.ProjectedMonthCents = (monthTotalSpent * int64(daysInMonth)) / int64(daysElapsed)
		bs.OverBudget = monthTotalSpent > totalB.LimitCents
		bs.Warn = bs.Pct >= 85
	}
	for cat, b := range resolvedBudgets {
		if cat == "" || b.LimitCents <= 0 {
			continue
		}
		spent := monthCatSpent[cat]
		if spent < 0 {
			spent = 0
		}
		pct := float64(spent) / float64(b.LimitCents) * 100
		bs.CategoryBudgets = append(bs.CategoryBudgets, CategoryBudgetProgress{
			ID:         b.ID,
			Month:      b.Month,
			Category:   cat,
			LimitCents: b.LimitCents,
			SpentCents: spent,
			Pct:        pct,
			OverBudget: spent > b.LimitCents,
		})
	}
	sort.Slice(bs.CategoryBudgets, func(i, j int) bool {
		return bs.CategoryBudgets[i].Pct > bs.CategoryBudgets[j].Pct
	})

	if visibleEntries == nil {
		visibleEntries = []store.LedgerEntry{}
	}
	if groups == nil {
		groups = []store.LedgerGroup{}
	}
	if budgets == nil {
		budgets = []store.LedgerBudget{}
	}
	if categories == nil {
		categories = []CategoryStat{}
	}
	if events == nil {
		events = []TrendEvent{}
	}
	if bs.CategoryBudgets == nil {
		bs.CategoryBudgets = []CategoryBudgetProgress{}
	}

	return &OverviewResult{
		StartDate:           startStr,
		EndDate:             endStr,
		Mode:                mode,
		ExcludeLarge:        q.ExcludeLarge,
		Summary:             summary,
		Budget:              bs,
		SegmentNames:        segmentNames,
		Daily:               daily,
		Events:              events,
		Categories:          categories,
		AvailableCategories: availCats,
		Budgets:             budgets,
		Groups:              groups,
		Entries:             visibleEntries,
	}, nil
}

// QueryEntries 按条件筛选明细（主要供聊天工具精准查账使用）。
func (s *Service) QueryEntries(ctx context.Context, userID uint64, startRaw, endRaw, category, direction, keyword string, now time.Time) ([]store.LedgerEntry, string, string, error) {
	nowLocal := now.In(s.loc)
	monthStart := time.Date(nowLocal.Year(), nowLocal.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	monthEnd := time.Date(nowLocal.Year(), nowLocal.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, -1).Format("2006-01-02")
	startStr, endStr, _, _, err := resolveDates(startRaw, endRaw, monthStart, monthEnd)
	if err != nil {
		return nil, "", "", err
	}
	tx := s.db.WithContext(ctx).Where("user_id = ? AND end_date >= ? AND start_date <= ?", userID, startStr, endStr)
	if strings.TrimSpace(category) != "" {
		tx = tx.Where("category = ?", strings.TrimSpace(category))
	}
	if strings.TrimSpace(direction) != "" {
		d, derr := normalizeDirection(direction, true)
		if derr != nil {
			return nil, "", "", derr
		}
		tx = tx.Where("direction = ?", d)
	}
	var rows []store.LedgerEntry
	if err := tx.Order("end_date DESC, id DESC").Limit(200).Find(&rows).Error; err != nil {
		return nil, "", "", err
	}
	kw := strings.ToLower(strings.TrimSpace(keyword))
	if kw == "" {
		return rows, startStr, endStr, nil
	}
	var filtered []store.LedgerEntry
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.Title), kw) ||
			strings.Contains(strings.ToLower(r.Category), kw) ||
			strings.Contains(strings.ToLower(r.Note), kw) ||
			strings.Contains(strings.ToLower(r.Account), kw) {
			filtered = append(filtered, r)
		}
	}
	return filtered, startStr, endStr, nil
}

// ExportCSV 输出带 UTF-8 BOM 的规范 CSV 账单。
func (s *Service) ExportCSV(ctx context.Context, userID uint64, startRaw, endRaw string, now time.Time) ([]byte, string, string, error) {
	rows, startStr, endStr, err := s.QueryEntries(ctx, userID, startRaw, endRaw, "", "", "", now)
	if err != nil {
		return nil, "", "", err
	}
	var buf bytes.Buffer
	// 写入 UTF-8 BOM，确保 Excel 直接打开不乱码。
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"编号", "开始日期", "结束日期", "方向", "形态", "分类", "标题", "金额(元)", "账户", "备注", "大额", "不计入统计", "来源", "批次号"})
	dirLabel := map[string]string{store.LedgerExpense: "支出", store.LedgerIncome: "收入", store.LedgerRefund: "退款冲抵"}
	kindLabel := map[string]string{store.LedgerKindItem: "明细", store.LedgerKindSummary: "汇总余项"}
	srcLabel := map[string]string{store.LedgerSourceChat: "聊天", store.LedgerSourceImage: "识图", store.LedgerSourceManual: "网页"}
	boolLabel := func(b bool) string {
		if b {
			return "是"
		}
		return "否"
	}
	for _, r := range rows {
		gid := ""
		if r.GroupID != nil {
			gid = strconv.FormatUint(*r.GroupID, 10)
		}
		_ = w.Write([]string{
			strconv.FormatUint(r.ID, 10),
			r.StartDate,
			r.EndDate,
			dirLabel[r.Direction],
			kindLabel[r.RecordKind],
			r.Category,
			r.Title,
			fmt.Sprintf("%.2f", float64(r.AmountCents)/100),
			r.Account,
			r.Note,
			boolLabel(r.IsLarge),
			boolLabel(r.ExcludeFromStats),
			srcLabel[r.Source],
			gid,
		})
	}
	w.Flush()
	return buf.Bytes(), startStr, endStr, w.Error()
}

// ExportJSON 输出指定区间的完整流水与批次 JSON。
func (s *Service) ExportJSON(ctx context.Context, userID uint64, startRaw, endRaw string, now time.Time) ([]byte, string, string, error) {
	ov, err := s.Overview(ctx, userID, OverviewQuery{StartDate: startRaw, EndDate: endRaw}, now)
	if err != nil {
		return nil, "", "", err
	}
	b, err := json.MarshalIndent(ov, "", "  ")
	return b, ov.StartDate, ov.EndDate, err
}

func (s *Service) newConfirm(userID uint64, target, turn string) string {
	var raw [3]byte
	_, _ = rand.Read(raw[:])
	code := hex.EncodeToString(raw[:])
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, v := range s.pending {
		if v.Expires.Before(now) {
			delete(s.pending, k)
		}
	}
	s.pending[code] = pendingDelete{UserID: userID, Target: target, Turn: turn, Expires: now.Add(confirmTTL)}
	return code
}

// ConfirmDelete 完成两轮删除确认：必须由同一用户在之后的轮次带上正确确认码才执行真删。
func (s *Service) ConfirmDelete(ctx context.Context, userID uint64, target, turn, code string) (*DeleteSnapshot, error) {
	code = strings.TrimSpace(code)
	s.mu.Lock()
	p, ok := s.pending[code]
	if ok {
		if p.Expires.Before(time.Now()) || p.UserID != userID {
			ok = false
		} else if p.Turn == turn {
			s.mu.Unlock()
			return nil, &UserError{"要先告诉对方要删哪条账目并等对方回复确认，下一次回复再带上确认码"}
		} else if target != "" && p.Target != target {
			ok = false
		} else {
			delete(s.pending, code)
		}
	}
	s.mu.Unlock()
	if !ok {
		return nil, &UserError{"删除确认码无效或已过期，请重新调用 ledger_delete 获取新的确认码"}
	}
	if strings.HasPrefix(p.Target, "g:") {
		gid, err := strconv.ParseUint(strings.TrimPrefix(p.Target, "g:"), 10, 64)
		if err != nil {
			return nil, ErrNotFound
		}
		return s.DeleteGroup(ctx, userID, gid)
	}
	id, err := strconv.ParseUint(strings.TrimPrefix(p.Target, "e:"), 10, 64)
	if err != nil {
		return nil, ErrNotFound
	}
	return s.DeleteEntry(ctx, userID, id)
}

func formatYuan(cents int64) string {
	return fmt.Sprintf("¥%.2f", float64(cents)/100)
}
