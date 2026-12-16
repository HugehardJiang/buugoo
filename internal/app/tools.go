package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"time"

	"github.com/HugehardJiang/buugoo/internal/bgtask"
	"github.com/HugehardJiang/buugoo/internal/config"
	"github.com/HugehardJiang/buugoo/internal/cosplay"
	"github.com/HugehardJiang/buugoo/internal/ledger"
	"github.com/HugehardJiang/buugoo/internal/mcp"
	"github.com/HugehardJiang/buugoo/internal/memo"
	"github.com/HugehardJiang/buugoo/internal/models"
	"github.com/HugehardJiang/buugoo/internal/proactive"
	"github.com/HugehardJiang/buugoo/internal/quota"
	"github.com/HugehardJiang/buugoo/internal/skills"
	"github.com/HugehardJiang/buugoo/internal/store"
	"github.com/HugehardJiang/buugoo/internal/todo"
	"github.com/HugehardJiang/buugoo/internal/tools"
	"github.com/HugehardJiang/buugoo/internal/uploads"
)

// toolProvider 按模型与用户决定一轮对话可用的工具：
//   - 联网搜索与读取网页：按 tools.search 选择 DeepSeek（使用当前模型的 Key）、博查或 Tavily；
//     搜索服务不能读网页时由服务器直接读取（direct_fetch）；
//   - 运行 Python：Docker 沙箱可用时所有用户可用；本机 Python 只在 single 模式或管理员可用；
//   - 安装 Python 库：开启 allow_install 时，single 模式或管理员的对话可用。
type toolProvider struct {
	cfg    *config.Config
	log    *slog.Logger
	docker *tools.Docker
	local  *tools.Local
	direct *tools.Direct
	// files 与 attachments 用于准备对话的文件环境（运行代码时的 input/ 与工作目录），可以为空。
	files       *uploads.Service
	attachments store.AttachmentRepo
	// reminders 不为空时提供设提醒的工具。
	reminders store.ReminderRepo
	loc       *time.Location
	// skills 不为空时提供已安装的 skill。
	skills *skills.Manager
	// plugins 不为空时提供管理员安装的 MCP 插件。
	plugins *mcp.Manager
	// memos 不为空时提供读写备忘录的工具。
	memos *memo.Service
	// todos 不为空时提供待办清单的工具。
	todos *todo.Service
	// ledger 不为空时提供聊天记账与查账工具。
	ledger *ledger.Service
	// limiter 不为空时给联网搜索和读网页计量（多用户版）。
	limiter *quota.Limiter
	// store 不为空时提供翻看记忆出处的工具。
	store store.Store
	// characters 不为空时，Cosplay 对话里提供自我进化（改自己的角色卡）的工具。
	characters *cosplay.Service
	// tasks 不为空时，普通对话里可以提出后台长任务。
	tasks *bgtask.Service
}

func newToolProvider(cfg *config.Config, log *slog.Logger) *toolProvider {
	p := &toolProvider{cfg: cfg, log: log, direct: tools.NewDirect()}
	switch cfg.Tools.Python.Runner {
	case config.PythonDocker:
		p.docker = tools.NewDocker(cfg.Tools.Python, log)
	case config.PythonLocal:
		p.local = tools.NewLocal(cfg.Tools.Python, log)
	}
	return p
}

// prepare 在启动时检查运行环境（拉取镜像），在后台执行。
func (p *toolProvider) prepare(ctx context.Context) {
	switch {
	case p.docker != nil:
		p.docker.Prepare(ctx)
	case p.local != nil && !p.local.Available():
		p.log.Warn("找不到 Python 解释器，运行代码功能不可用", "python", p.cfg.Tools.Python.Python)
	case p.local != nil:
		p.local.Prepare(ctx)
	}
}

func (p *toolProvider) python(ctx context.Context, u *store.User) tools.Runner {
	switch {
	case p.docker != nil && p.docker.Available(ctx):
		return p.docker
	case p.local != nil && (p.cfg.Mode == config.ModeSingle || u.IsAdmin) && p.local.Available():
		return p.local
	}
	return nil
}

// search 选择联网搜索与读取网页的服务。
func (p *toolProvider) search(model *models.Resolved) (tools.Searcher, tools.Fetcher) {
	sc := p.cfg.Tools.Search
	var searcher tools.Searcher
	var fetcher tools.Fetcher
	use := func(s tools.Searcher) {
		if s == nil || searcher != nil {
			return
		}
		searcher = s
		if f, ok := s.(tools.Fetcher); ok {
			fetcher = f
		}
	}
	// 接口的值为 nil 指针时也不能放进 interface，所以逐个判断。
	// 填了专用的 DeepSeek Key 就用它（聊天用什么模型都行），否则只有聊天模型本身是 DeepSeek 时用它的 Key。
	deepseek := func() {
		ds := tools.NewDeepSeek(tools.DeepSeekBase, sc.DeepSeekAPIKey)
		if ds == nil && model != nil {
			ds = tools.NewDeepSeek(model.BaseURL, model.APIKey)
		}
		if ds != nil {
			use(ds)
		}
	}
	bocha := func() {
		if b := tools.NewBocha(sc.BochaAPIKey); b != nil {
			use(b)
		}
	}
	tavily := func() {
		if t := tools.NewTavily(sc.TavilyAPIKey); t != nil {
			use(t)
		}
	}
	switch sc.Provider {
	case config.SearchOff:
	case config.SearchDeepSeek:
		deepseek()
	case config.SearchBocha:
		bocha()
	case config.SearchTavily:
		tavily()
	default:
		deepseek()
		bocha()
		tavily()
	}
	// 博查不能读网页：如果也配了 Tavily，用 Tavily 读。
	if fetcher == nil && sc.Provider != config.SearchOff {
		if t := tools.NewTavily(sc.TavilyAPIKey); t != nil {
			fetcher = t
		}
	}
	if fetcher == nil && sc.DirectFetch && sc.Provider != config.SearchOff {
		fetcher = p.direct
	}
	return searcher, fetcher
}

// workspace 准备这段对话运行代码的文件环境：上传过的文件（没有删除的）放进 input/，
// 工作目录保存在 <workspace_dir>/<用户>/<对话>，计入用户的文件空间，用满后不再保存改动。
func (p *toolProvider) workspace(ctx context.Context, u *store.User, conv *store.Conversation, pending []store.Attachment) (*tools.DirWorkspace, []string) {
	if p.files == nil || conv == nil || conv.ID == 0 {
		return nil, nil
	}
	dir := p.files.WorkspaceDir(u.ID, conv.ID)
	if dir == "" {
		return nil, nil
	}
	ws := &tools.DirWorkspace{Dir: dir, Staging: p.files.StagingDir(), Max: p.cfg.Tools.Python.WorkspaceMB << 20,
		CanSave: func(ctx context.Context) error {
			usage, err := p.files.Usage(ctx, u.ID)
			if err == nil && usage.Full() {
				err = errors.New("文件空间已经用满")
			}
			return err
		}}
	if list, err := p.attachments.ListByConversation(ctx, u.ID, conv.ID); err == nil {
		list = append(list, pending...)
		for i := range list {
			if list[i].DeletedAt == nil {
				ws.Inputs = append(ws.Inputs, tools.InputFile{Name: list[i].Filename, Path: p.files.Path(&list[i])})
			}
		}
	}
	return ws, tools.InputNames(ws.Inputs)
}

// For 实现 chat.ToolProvider。
func (p *toolProvider) For(ctx context.Context, u *store.User, conv *store.Conversation, model *models.Resolved, pending []store.Attachment) *tools.Set {
	return p.build(ctx, u, conv, model, pending, false, false)
}

// ForTask 实现 chat.TaskToolProvider：后台任务用宽松的资源档运行代码，按套餐决定沙箱能不能联网；不能再提新的后台任务。
func (p *toolProvider) ForTask(ctx context.Context, u *store.User, conv *store.Conversation, model *models.Resolved, network bool) *tools.Set {
	return p.build(ctx, u, conv, model, nil, true, network)
}

func (p *toolProvider) build(ctx context.Context, u *store.User, conv *store.Conversation, model *models.Resolved, pending []store.Attachment, task, network bool) *tools.Set {
	opts := tools.Options{Heavy: task, Network: task && network}
	opts.Search, opts.Fetch = p.search(model)
	// 用户自己的 DeepSeek 模型用它自己的 Key 搜索，不花站长的钱，不计量。
	if !(model != nil && model.Personal && p.cfg.Tools.Search.DeepSeekAPIKey == "" && providerName(opts.Search) == "deepseek") {
		opts.Search, opts.Fetch = meterSearch(opts.Search, opts.Fetch, u.ID, p.limiter, p.log)
	}
	var runner tools.Runner
	var ws tools.Workspace
	if r := p.python(ctx, u); r != nil {
		runner = r
		opts.Python = r
		opts.Packages = p.cfg.Tools.Python.Packages
		opts.CJKFont = tools.HasCJKFont()
		if d, ok := r.(*tools.Docker); ok {
			opts.CJKFont = d.HasCJKFont()
		}
		if dws, inputs := p.workspace(ctx, u, conv, pending); dws != nil {
			ws = dws
			opts.Workspace, opts.Inputs, opts.Saved = dws, inputs, tools.ListWorkspace(dws.Dir, 30)
		}
		// 安装库需要联网：single 模式或管理员的对话才可以。
		if p.cfg.Tools.Python.AllowInstall && (p.cfg.Mode == config.ModeSingle || u.IsAdmin) {
			if in, ok := r.(tools.Installer); ok {
				opts.Installer = in
			}
		}
	}
	if p.reminders != nil {
		opts.Extra = append(opts.Extra, proactive.ReminderTools(p.reminders, u.ID, p.loc, time.Now)...)
	}
	if p.skills != nil {
		opts.Extra = append(opts.Extra, skills.Tools(p.skills, p.skills.For(ctx, u), runner, ws)...)
	}
	if p.memos != nil {
		opts.Extra = append(opts.Extra, memo.Tools(p.memos, u.ID, turnID())...)
	}
	// 翻看记忆出处的工具：不参考记忆的临时对话和 Cosplay 对话里不提供。
	if p.store != nil && (conv == nil || conv.ReadsContext()) {
		opts.Extra = append(opts.Extra, recallTools(p.store, u.ID, p.loc)...)
	}
	if p.todos != nil {
		opts.Extra = append(opts.Extra, todo.Tools(p.todos, u.ID, turnID(), time.Now)...)
	}
	if p.ledger != nil && !task && (conv == nil || !conv.Temporary) {
		var convID *uint64
		if conv != nil && conv.ID > 0 {
			id := conv.ID
			convID = &id
		}
		opts.Extra = append(opts.Extra, ledger.Tools(p.ledger, u.ID, convID, turnID(), time.Now)...)
	}
	if p.characters != nil && p.store != nil && conv != nil && conv.Cosplay() && !task {
		opts.Extra = append(opts.Extra, evolveTools(p.store, p.characters, u, conv)...)
	}
	// 提出后台任务：普通对话里、套餐包含后台任务时才有（后台任务里不能再提新的）。
	if p.tasks != nil && !task && conv != nil && conv.ID != 0 && !conv.Temporary && !conv.Cosplay() && p.tasks.Allowed(ctx, u) {
		opts.Extra = append(opts.Extra, taskTools(p.tasks, u, conv)...)
	}
	if p.plugins != nil {
		opts.Extra = append(opts.Extra, p.plugins.Tools(ctx, p.plugins.For(ctx, skills.SplitNames(u.DisabledPlugins)))...)
	}
	if opts.Search == nil && opts.Fetch == nil && opts.Python == nil && len(opts.Extra) == 0 {
		return nil
	}
	return tools.New(opts)
}

// turnID 是每一轮对话不同的编号（备忘录的删除要在提出之后的回复里确认）。
func turnID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
