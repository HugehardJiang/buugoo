package ledger

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/HugehardJiang/buugoo/internal/llm"
	"github.com/HugehardJiang/buugoo/internal/store"
	"github.com/HugehardJiang/buugoo/internal/tools"
)

const ledgerHint = "记账工具：对方在聊天里说自己花了多少钱、收了多少钱、报销/AA 返还、发来付款截图或小票时，主动用 ledger_record 记账。" +
	"必须准确区分几种说话方式：1) 单笔直接传 extra_items；2) 报总账再列「其中几项」（例如「这三天一共花了 420，其中看电影 98、吃饭 185」），必须把 420 传到 reported_total，把 98 和 185 放到 breakdown_items，服务端会自动算出「其余未细分 137」避免重复计入；" +
	"3) 「额外 / 另外」花销（例如「日常 65，另外话费 200」）放到 extra_items 独立累加；" +
	"4) 对方先零散记了几笔、晚上报「今天一共花了 180，晚饭 72」，把 reconcile_existing 设为 true，服务端会自动扣除今天已记的金额再算余项；" +
	"5) 若对方补充「刚才那 420 里还有 40 块打车」或一次补充多笔明细（如「其中有手表 560、烤肉 109、火锅 99」），只调用一次 ledger_split_summary 并把所有项目放进 items 数组（不要拆成多次工具调用），不要新建一笔导致总额变大；" +
	"6) AA 返还或退款用 direction: \"refund\"；转账/还信用卡不计入收支用 exclude_from_stats: true。所有金额计算与查账一律用工具，不要自己心算。" +
	"删除前先用 ledger_delete 生成确认码并询问对方，下一轮回复拿到确认后再带上 confirm_code 删除。"

func yuanToCents(v float64) int64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return int64(math.Round(v * 100))
}

// Tools 返回当前用户本轮对话可用的记账工具集合。
func Tools(s *Service, userID uint64, convID *uint64, turn string, now func() time.Time) []tools.Extra {
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	num := func(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }
	boo := func(desc string) map[string]any { return map[string]any{"type": "boolean", "description": desc} }
	obj := func(props map[string]any, required ...string) map[string]any {
		m := map[string]any{"type": "object", "properties": props}
		if len(required) > 0 {
			m["required"] = required
		}
		return m
	}
	fail := func(res tools.Result, err error) tools.Result {
		res.Output, res.Summary = "失败："+err.Error(), "失败"
		return res
	}

	itemSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"direction":          str("方向：expense（支出，默认）/ income（收入）/ refund（退款或AA返还冲抵）"),
			"amount":             num("金额（元，正数，例如 98.5）"),
			"category":           str("分类，例如 餐饮、交通、购物、居住水电、娱乐、通讯、医疗、人情往来、学习办公、其他；收入可用 工资、奖金兼职、理财、红包礼金、其他"),
			"title":              str("简短名称，例如「看电影」「午饭」「微信话费」"),
			"note":               str("备注（可选）"),
			"account":            str("支付方式或账户标签（可选），例如 微信、支付宝、招商银行"),
			"start_date":         str("日期 YYYY-MM-DD（可选，默认继承外层日期或今天）"),
			"end_date":           str("结束日期 YYYY-MM-DD（可选）"),
			"is_large":           boo("是否属于房租/数码/学费等大额低频消费"),
			"exclude_from_stats": boo("是否不计入日常收支统计（如内部转账、还信用卡）"),
		},
		"required": []string{"amount", "category"},
	}

	type toolItem struct {
		Direction        string  `json:"direction"`
		Amount           float64 `json:"amount"`
		Category         string  `json:"category"`
		Title            string  `json:"title"`
		Note             string  `json:"note"`
		Account          string  `json:"account"`
		StartDate        string  `json:"start_date"`
		EndDate          string  `json:"end_date"`
		IsLarge          bool    `json:"is_large"`
		ExcludeFromStats bool    `json:"exclude_from_stats"`
	}

	convertItem := func(ti toolItem, src string) ItemInput {
		return ItemInput{
			Direction:        ti.Direction,
			AmountCents:      yuanToCents(ti.Amount),
			Category:         ti.Category,
			Title:            ti.Title,
			Note:             ti.Note,
			Account:          ti.Account,
			StartDate:        ti.StartDate,
			EndDate:          ti.EndDate,
			IsLarge:          ti.IsLarge,
			ExcludeFromStats: ti.ExcludeFromStats,
			Source:           src,
		}
	}

	formatReceiptOutput := func(res tools.Result, out *BatchResult) tools.Result {
		detail, _ := json.Marshal(map[string]any{"ledger_receipt": out.Receipt})
		res.Detail = string(detail)
		var b strings.Builder
		b.WriteString(fmt.Sprintf("已记账（%s ~ %s）：", out.Receipt.StartDate, out.Receipt.EndDate))
		if out.Receipt.GroupID > 0 {
			if out.Receipt.TotalAddedCents == 0 && out.Receipt.EffectiveTotalCents > 0 {
				b.WriteString(fmt.Sprintf("批次 #G%d，总额 %s 保持不变，剩余未细分 %s",
					out.Receipt.GroupID, formatYuan(out.Receipt.EffectiveTotalCents), formatYuan(out.Receipt.RemainderCents)))
			} else {
				b.WriteString(fmt.Sprintf("批次 #G%d，本次新增 %s", out.Receipt.GroupID, formatYuan(out.Receipt.TotalAddedCents)))
				if out.Receipt.ExistingDeductedCents > 0 {
					b.WriteString(fmt.Sprintf("（原报总额 %s - 同期已记 %s）", formatYuan(out.Receipt.ReportedTotalCents), formatYuan(out.Receipt.ExistingDeductedCents)))
				}
				if out.Receipt.RemainderCents > 0 {
					b.WriteString(fmt.Sprintf("，自动算出其余未细分 %s", formatYuan(out.Receipt.RemainderCents)))
				}
			}
		} else {
			b.WriteString(fmt.Sprintf("共入账 %s", formatYuan(out.Receipt.EffectiveTotalCents)))
		}
		b.WriteString("\n明细：\n")
		for _, e := range out.Entries {
			kind := ""
			if e.RecordKind == store.LedgerKindSummary {
				kind = "〔未细分余项〕"
			}
			dirTag := ""
			if e.Direction == store.LedgerIncome {
				dirTag = "[收入] "
			} else if e.Direction == store.LedgerRefund {
				dirTag = "[退款] "
			}
			b.WriteString(fmt.Sprintf("- #%d %s[%s] %s：%s%s（%s）\n", e.ID, dirTag, e.Category, e.Title, formatYuan(e.AmountCents), kind, e.StartDate))
		}
		res.OK = true
		res.Output = b.String()
		if out.Receipt.GroupID > 0 && out.Receipt.TotalAddedCents == 0 && out.Receipt.EffectiveTotalCents > 0 {
			res.Summary = fmt.Sprintf("已细分 %s，余项 %s",
				formatYuan(out.Receipt.EffectiveTotalCents-out.Receipt.RemainderCents), formatYuan(out.Receipt.RemainderCents))
		} else if len(out.Entries) == 1 {
			e := out.Entries[0]
			res.Summary = fmt.Sprintf("记了 %s %s", e.Title, formatYuan(e.AmountCents))
		} else {
			res.Summary = fmt.Sprintf("入账 %d 笔，共 %s", len(out.Entries), formatYuan(out.Receipt.EffectiveTotalCents))
		}
		return res
	}

	return []tools.Extra{
		{
			Def: llm.Tool{
				Name:        "ledger_record",
				Description: "记账（支持单笔、仅汇总、汇总+其中拆解、额外项以及同日已记流水对账）。",
				Parameters: obj(map[string]any{
					"title":              str("整组记账标题，例如「周末三天花销」「今日晚饭」"),
					"direction":          str("主方向：expense（支出，默认）/ income（收入）/ refund（单笔退款）"),
					"start_date":         str("开始日期 YYYY-MM-DD（默认今天）"),
					"end_date":           str("结束日期 YYYY-MM-DD（跨多天汇总时填写，默认等于 start_date）"),
					"reported_total":     num("对方汇报的总额（元）。传此字段时系统会用它减去 breakdown_items（以及对账已记金额）自动算出「其余未细分」"),
					"reconcile_existing": boo("对方汇报今天或某区间总支出、且之前可能已零散记过几笔时设为 true，自动扣减同区间已有净支出"),
					"account":            str("可选支付账户标签，如 微信、支付宝"),
					"note":               str("可选备注"),
					"source":             str("来源：chat（默认）或 image（图片/小票识别入账）"),
					"breakdown_items":    map[string]any{"type": "array", "description": "属于 reported_total「其中」的明细项", "items": itemSchema},
					"extra_items":        map[string]any{"type": "array", "description": "独立单笔或「额外 / 另外」追加项（不从 reported_total 扣减）", "items": itemSchema},
				}),
			},
			Label: "记一笔账",
			Hint:  ledgerHint,
			Run: func(ctx context.Context, args json.RawMessage) tools.Result {
				var a struct {
					Title             string     `json:"title"`
					Direction         string     `json:"direction"`
					StartDate         string     `json:"start_date"`
					EndDate           string     `json:"end_date"`
					ReportedTotal     float64    `json:"reported_total"`
					ReconcileExisting bool       `json:"reconcile_existing"`
					Account           string     `json:"account"`
					Note              string     `json:"note"`
					Source            string     `json:"source"`
					BreakdownItems    []toolItem `json:"breakdown_items"`
					ExtraItems        []toolItem `json:"extra_items"`
				}
				_ = json.Unmarshal(args, &a)
				src := store.LedgerSourceChat
				if strings.TrimSpace(a.Source) == store.LedgerSourceImage {
					src = store.LedgerSourceImage
				}
				in := BatchInput{
					Title:              a.Title,
					Direction:          a.Direction,
					StartDate:          a.StartDate,
					EndDate:            a.EndDate,
					ReportedTotalCents: yuanToCents(a.ReportedTotal),
					ReconcileExisting:  a.ReconcileExisting,
					Account:            a.Account,
					Note:               a.Note,
					Source:             src,
					ConversationID:     convID,
				}
				for _, bi := range a.BreakdownItems {
					in.BreakdownItems = append(in.BreakdownItems, convertItem(bi, src))
				}
				for _, ex := range a.ExtraItems {
					in.ExtraItems = append(in.ExtraItems, convertItem(ex, src))
				}
				res := tools.Result{Input: a.Title}
				out, err := s.CreateBatch(ctx, userID, in, now())
				if err != nil {
					return fail(res, err)
				}
				return formatReceiptOutput(res, out)
			},
		},
		{
			Def: llm.Tool{
				Name:        "ledger_split_summary",
				Description: "从已有汇总批次（#G 编号）的「其余未细分」中一次性拆出一或多笔明细（多笔请放进 items 数组一次调用），总金额不变。",
				Parameters: obj(map[string]any{
					"group_id":   map[string]any{"type": "integer", "description": "汇总批次编号（数字，去掉 #G）"},
					"items":      map[string]any{"type": "array", "description": "一次要拆出的一或多笔明细（推荐，避免拆成多次调用）", "items": itemSchema},
					"amount":     num("单笔拆出金额（元；与 items 二选一）"),
					"category":   str("单笔明细分类（与 items 二选一）"),
					"title":      str("单笔明细名称"),
					"note":       str("单笔备注（可选）"),
					"start_date": str("开始日期 YYYY-MM-DD（可选）"),
					"end_date":   str("结束日期 YYYY-MM-DD（可选）"),
				}, "group_id"),
			},
			Label: "拆分汇总余项",
			Run: func(ctx context.Context, args json.RawMessage) tools.Result {
				var a struct {
					GroupID   uint64     `json:"group_id"`
					Items     []toolItem `json:"items"`
					Amount    float64    `json:"amount"`
					Category  string     `json:"category"`
					Title     string     `json:"title"`
					Note      string     `json:"note"`
					StartDate string     `json:"start_date"`
					EndDate   string     `json:"end_date"`
				}
				_ = json.Unmarshal(args, &a)
				items := make([]ItemInput, 0, len(a.Items)+1)
				for _, it := range a.Items {
					items = append(items, convertItem(it, store.LedgerSourceChat))
				}
				if len(items) == 0 && a.Amount > 0 {
					items = append(items, ItemInput{
						AmountCents: yuanToCents(a.Amount),
						Category:    a.Category,
						Title:       a.Title,
						Note:        a.Note,
						StartDate:   a.StartDate,
						EndDate:     a.EndDate,
						Source:      store.LedgerSourceChat,
					})
				}
				labelTitle := strings.TrimSpace(a.Title)
				if len(a.Items) == 1 {
					labelTitle = strings.TrimSpace(a.Items[0].Title)
					if labelTitle == "" {
						labelTitle = strings.TrimSpace(a.Items[0].Category)
					}
				} else if len(a.Items) > 1 {
					first := strings.TrimSpace(a.Items[0].Title)
					if first == "" {
						first = strings.TrimSpace(a.Items[0].Category)
					}
					labelTitle = fmt.Sprintf("%s 等 %d 项", first, len(a.Items))
				}
				res := tools.Result{Input: strings.TrimSpace(fmt.Sprintf("#G%d %s", a.GroupID, labelTitle))}
				out, err := s.SplitGroupRemainderBatch(ctx, userID, a.GroupID, items)
				if err != nil {
					return fail(res, err)
				}
				return formatReceiptOutput(res, out)
			},
		},
		{
			Def: llm.Tool{
				Name:        "ledger_query",
				Description: "精确查询指定时间段、分类或关键词的收支明细、汇总统计、预算进度与可拆分批次（所有数字服务端已算好）。",
				Parameters: obj(map[string]any{
					"start_date":    str("开始日期 YYYY-MM-DD（默认本月 1 号）"),
					"end_date":      str("结束日期 YYYY-MM-DD（默认本月末）"),
					"category":      str("按分类过滤（可选）"),
					"direction":     str("按方向过滤：expense / income / refund（可选）"),
					"keyword":       str("按标题、备注或账户关键词搜索（可选）"),
					"exclude_large": boo("是否剔除大额消费"),
				}),
			},
			Label: "查账与统计",
			Run: func(ctx context.Context, args json.RawMessage) tools.Result {
				var a struct {
					StartDate    string `json:"start_date"`
					EndDate      string `json:"end_date"`
					Category     string `json:"category"`
					Direction    string `json:"direction"`
					Keyword      string `json:"keyword"`
					ExcludeLarge bool   `json:"exclude_large"`
				}
				_ = json.Unmarshal(args, &a)
				res := tools.Result{Input: strings.TrimSpace(a.StartDate + " " + a.Keyword)}
				curNow := now()
				ov, err := s.Overview(ctx, userID, OverviewQuery{
					StartDate:    a.StartDate,
					EndDate:      a.EndDate,
					ExcludeLarge: a.ExcludeLarge,
				}, curNow)
				if err != nil {
					return fail(res, err)
				}
				rows, _, _, err := s.QueryEntries(ctx, userID, ov.StartDate, ov.EndDate, a.Category, a.Direction, a.Keyword, curNow)
				if err != nil {
					return fail(res, err)
				}

				var b strings.Builder
				fmt.Fprintf(&b, "账期 %s ~ %s（共 %d 天）：\n", ov.StartDate, ov.EndDate, ov.Summary.Days)
				fmt.Fprintf(&b, "- 净支出：%s（总支出 %s - 退款冲抵 %s）| 收入：%s | 净结余：%s | 日均净支出：%s\n",
					formatYuan(ov.Summary.NetExpenseCents), formatYuan(ov.Summary.GrossExpenseCents), formatYuan(ov.Summary.RefundCents),
					formatYuan(ov.Summary.IncomeCents), formatYuan(ov.Summary.NetBalanceCents), formatYuan(ov.Summary.DailyAvgExpenseCents))
				fmt.Fprintf(&b, "- 精细度：明确明细 %s | 未细分汇总 %s（明细占比 %.0f%%）\n",
					formatYuan(ov.Summary.ItemizedExpenseCents), formatYuan(ov.Summary.UnitemizedExpenseCents), ov.Summary.ItemizedRatioPct)
				if ov.Budget.TotalLimitCents > 0 {
					fmt.Fprintf(&b, "- 本月预算（%s）：额度 %s，本月已用 %s（%.1f%%），剩余 %s，余下 %d 天建议日均可用 %s\n",
						ov.Budget.Month, formatYuan(ov.Budget.TotalLimitCents), formatYuan(ov.Budget.MonthSpentCents),
						ov.Budget.Pct, formatYuan(ov.Budget.RemainingCents), ov.Budget.DaysRemaining, formatYuan(ov.Budget.SafeDailyCents))
				}
				if len(ov.Categories) > 0 {
					b.WriteString("- 分类支出排行：")
					for i, c := range ov.Categories {
						if i >= 6 {
							break
						}
						if i > 0 {
							b.WriteString("、")
						}
						fmt.Fprintf(&b, "%s %s（%.1f%%）", c.Category, formatYuan(c.Cents), c.Pct)
					}
					b.WriteString("\n")
				}
				if len(ov.Groups) > 0 {
					b.WriteString("- 汇总批次：")
					for i, g := range ov.Groups {
						if i >= 5 {
							break
						}
						if i > 0 {
							b.WriteString("；")
						}
						fmt.Fprintf(&b, "#G%d %s（%s~%s，共 %s）", g.ID, g.Title, g.StartDate, g.EndDate, formatYuan(g.ReportedTotalCents))
					}
					b.WriteString("\n")
				}
				if len(rows) == 0 {
					b.WriteString("该筛选条件下没有匹配的流水记录。\n")
				} else {
					b.WriteString(fmt.Sprintf("- 匹配流水（显示前 %d 条，共 %d 条）：\n", min(25, len(rows)), len(rows)))
					for i, e := range rows {
						if i >= 25 {
							break
						}
						gid := ""
						if e.GroupID != nil {
							gid = fmt.Sprintf(" #G%d", *e.GroupID)
						}
						b.WriteString(fmt.Sprintf("  - #%d [%s] %s %s (%s~%s)%s\n",
							e.ID, e.Category, e.Title, formatYuan(e.AmountCents), e.StartDate, e.EndDate, gid))
					}
				}
				res.OK = true
				res.Output = b.String()
				res.Summary = fmt.Sprintf("查到 %d 笔，净支出 %s", len(rows), formatYuan(ov.Summary.NetExpenseCents))
				return res
			},
		},
		{
			Def: llm.Tool{
				Name:        "ledger_update",
				Description: "修改某条已记的账目（先用 ledger_query 确认 #ID）。",
				Parameters: obj(map[string]any{
					"id":               map[string]any{"type": "integer", "description": "记录编号（数字）"},
					"amount":           num("新金额（元，可选）"),
					"category":         str("新分类（可选）"),
					"title":            str("新标题（可选）"),
					"note":             str("新备注（可选）"),
					"start_date":       str("新开始日期 YYYY-MM-DD（可选）"),
					"end_date":         str("新结束日期 YYYY-MM-DD（可选）"),
					"adjust_remainder": boo("若该记录属于汇总批次，修改金额时是否自动从「其余未细分」扣补差额"),
				}, "id"),
			},
			Label: "修改账目",
			Run: func(ctx context.Context, args json.RawMessage) tools.Result {
				var a struct {
					ID              uint64   `json:"id"`
					Amount          *float64 `json:"amount"`
					Category        *string  `json:"category"`
					Title           *string  `json:"title"`
					Note            *string  `json:"note"`
					StartDate       *string  `json:"start_date"`
					EndDate         *string  `json:"end_date"`
					AdjustRemainder bool     `json:"adjust_remainder"`
				}
				_ = json.Unmarshal(args, &a)
				patch := EntryPatch{
					Category:        a.Category,
					Title:           a.Title,
					Note:            a.Note,
					StartDate:       a.StartDate,
					EndDate:         a.EndDate,
					AdjustRemainder: a.AdjustRemainder,
				}
				if a.Amount != nil {
					c := yuanToCents(*a.Amount)
					patch.AmountCents = &c
				}
				res := tools.Result{Input: fmt.Sprintf("#%d", a.ID)}
				e, err := s.UpdateEntry(ctx, userID, a.ID, patch)
				if err != nil {
					return fail(res, err)
				}
				res.OK = true
				res.Output = fmt.Sprintf("已更新 #%d：[%s] %s %s（%s）", e.ID, e.Category, e.Title, formatYuan(e.AmountCents), e.StartDate)
				res.Summary = fmt.Sprintf("更新了 #%d %s", e.ID, e.Title)
				return res
			},
		},
		{
			Def: llm.Tool{
				Name:        "ledger_delete",
				Description: "删除一条账目或整批汇总记录。先不带 confirm_code 调用拿确认码，询问对方同意后，下一轮回复再带上 confirm_code 真删。",
				Parameters: obj(map[string]any{
					"id":           str("要删除的记录号（例如 12 或 #12）或批次号（例如 #G5）"),
					"confirm_code": str("上一轮问过对方后拿到的确认码"),
				}, "id"),
			},
			Label: "删除账目",
			Run: func(ctx context.Context, args json.RawMessage) tools.Result {
				var a struct {
					ID          string `json:"id"`
					ConfirmCode string `json:"confirm_code"`
				}
				_ = json.Unmarshal(args, &a)
				ref := strings.TrimSpace(strings.TrimPrefix(a.ID, "#"))
				target := ""
				res := tools.Result{Input: a.ID}
				if strings.HasPrefix(strings.ToUpper(ref), "G") {
					gid, err := strconv.ParseUint(strings.TrimSpace(ref[1:]), 10, 64)
					if err != nil || gid == 0 {
						return fail(res, &UserError{"批次号格式不对，请传 #G 加数字"})
					}
					target = "g:" + strconv.FormatUint(gid, 10)
				} else {
					eid, err := strconv.ParseUint(ref, 10, 64)
					if err != nil || eid == 0 {
						return fail(res, &UserError{"记录编号格式不对，请先用 ledger_query 确认编号"})
					}
					if strings.TrimSpace(a.ConfirmCode) == "" {
						e, gerr := s.GetEntry(ctx, userID, eid)
						if gerr != nil {
							return fail(res, gerr)
						}
						target = "e:" + strconv.FormatUint(eid, 10)
						code := s.newConfirm(userID, target, turn)
						res.OK = true
						res.Output = fmt.Sprintf("即将删除记录 #%d：[%s] %s %s（%s）。请先向对方确认是否删除；对方同意后在下一轮回复调用 ledger_delete 并传入 confirm_code=%q。",
							e.ID, e.Category, e.Title, formatYuan(e.AmountCents), e.StartDate, code)
						res.Summary = "等待确认删除"
						return res
					}
					target = "e:" + strconv.FormatUint(eid, 10)
				}

				if strings.TrimSpace(a.ConfirmCode) == "" {
					code := s.newConfirm(userID, target, turn)
					res.OK = true
					res.Output = fmt.Sprintf("即将删除整批汇总 %s（含其下所有明细）。请先向对方确认；对方同意后在下一轮回复传入 confirm_code=%q。", a.ID, code)
					res.Summary = "等待确认删除批次"
					return res
				}

				snap, err := s.ConfirmDelete(ctx, userID, target, turn, a.ConfirmCode)
				if err != nil {
					return fail(res, err)
				}
				res.OK = true
				res.Output = fmt.Sprintf("已删除 %d 条记录。", len(snap.Entries))
				res.Summary = fmt.Sprintf("已删除 %s", a.ID)
				return res
			},
		},
		{
			Def: llm.Tool{
				Name:        "ledger_budget",
				Description: "查看或设置月度总预算与分类预算。",
				Parameters: obj(map[string]any{
					"limit":    num("要设置的预算金额（元）。不传则只查看当前预算状态"),
					"category": str("分类预算（可选，留空表示月度总预算）"),
					"month":    str("生效月份 YYYY-MM（可选，留空表示每月默认预算）"),
				}),
			},
			Label: "管理预算",
			Run: func(ctx context.Context, args json.RawMessage) tools.Result {
				var a struct {
					Limit    float64 `json:"limit"`
					Category string  `json:"category"`
					Month    string  `json:"month"`
				}
				_ = json.Unmarshal(args, &a)
				res := tools.Result{Input: a.Category}
				if a.Limit > 0 {
					b, err := s.UpsertBudget(ctx, userID, a.Month, a.Category, yuanToCents(a.Limit))
					if err != nil {
						return fail(res, err)
					}
					scope := "每月默认"
					if b.Month != "" {
						scope = b.Month
					}
					cat := "总预算"
					if b.Category != "" {
						cat = "分类「" + b.Category + "」"
					}
					res.OK = true
					res.Output = fmt.Sprintf("已设置 %s %s 为 %s。", scope, cat, formatYuan(b.LimitCents))
					res.Summary = fmt.Sprintf("设置%s %s", cat, formatYuan(b.LimitCents))
					return res
				}
				ov, err := s.Overview(ctx, userID, OverviewQuery{}, now())
				if err != nil {
					return fail(res, err)
				}
				res.OK = true
				if ov.Budget.TotalLimitCents == 0 && len(ov.Budget.CategoryBudgets) == 0 {
					res.Output = "还没有设置月度预算。"
					res.Summary = "暂无预算"
					return res
				}
				res.Output = fmt.Sprintf("%s 预算 %s，已花 %s（%.1f%%），剩余 %s（余下 %d 天日均可用 %s）。",
					ov.Budget.Month, formatYuan(ov.Budget.TotalLimitCents), formatYuan(ov.Budget.MonthSpentCents),
					ov.Budget.Pct, formatYuan(ov.Budget.RemainingCents), ov.Budget.DaysRemaining, formatYuan(ov.Budget.SafeDailyCents))
				res.Summary = fmt.Sprintf("本月已用 %.0f%%", ov.Budget.Pct)
				return res
			},
		},
	}
}
