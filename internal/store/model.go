// Package store 定义领域数据模型与数据访问接口（Repository），
// 具体实现见 gormstore 子包，同时支持 MySQL 与 SQLite。
package store

import (
	"time"

	"gorm.io/gorm"
)

// User 是用户。single 模式下只有一个 ID 为 OwnerID 的用户。
type User struct {
	ID           uint64 `gorm:"primaryKey"`
	Username     string `gorm:"size:64;uniqueIndex;not null"`
	PasswordHash string `gorm:"size:255;not null;default:''"`
	DisplayName  string `gorm:"size:64;not null;default:''"`
	IsAdmin      bool   `gorm:"not null;default:false"`
	// TokenVersion 每次修改密码或"退出所有设备"时加一，使旧的 JWT 全部失效。
	TokenVersion int     `gorm:"not null;default:0"`
	InviteID     *uint64 `gorm:"index"`
	// PersonaPreset 是用户为布谷选的预设性格，空为默认（管理后台设置的人格）。
	PersonaPreset string `gorm:"size:32;not null;default:''"`
	// Proactive 为 true 时布谷可以主动找用户聊天（提醒不受影响）；LastProactiveAt 是上次主动发消息的时间。
	Proactive       bool `gorm:"not null;default:true"`
	LastProactiveAt *time.Time
	// DisabledSkills、DisabledPlugins 是用户自己关掉的 skill 和插件（名字，逗号分隔）。
	DisabledSkills  string `gorm:"size:2000;not null;default:''"`
	DisabledPlugins string `gorm:"size:2000;not null;default:''"`
	// AgentModelID 是牛马助手使用的模型，为空时用默认模型。
	AgentModelID *uint64
	// DisabledAt 不为空表示账号被管理员停用（不能登录、不能聊天），DisabledReason 是原因。
	DisabledAt     *time.Time
	DisabledReason string `gorm:"size:200;not null;default:''"`
	// AvatarSeed 决定随机头像的样子（空时按用户 ID 生成）；AvatarYear 年里已经重新生成了 AvatarRegens 次。
	AvatarSeed   string `gorm:"size:32;not null;default:''"`
	AvatarYear   int    `gorm:"not null;default:0"`
	AvatarRegens int    `gorm:"not null;default:0"`
	// RestrictedModels 为 true 时可以用管理员标为「仅限授权用户」的公共模型（例如用站长 OpenCode Go Key 的模型）。
	RestrictedModels bool `gorm:"not null;default:false"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// OwnerID 是 single 模式下唯一用户的 ID。
const OwnerID uint64 = 1

// OwnerUsername 是 single 模式下唯一用户的用户名。
const OwnerUsername = "owner"

// Invite 是邀请码。
type Invite struct {
	ID        uint64     `gorm:"primaryKey"`
	Code      string     `gorm:"size:32;uniqueIndex;not null"`
	CreatedBy uint64     `gorm:"index;not null"`
	MaxUses   int        `gorm:"not null"` // 0 表示不限次数（不写默认值，否则 0 会被存成 1）
	UsedCount int        `gorm:"not null;default:0"`
	ExpiresAt *time.Time ``
	Note      string     `gorm:"size:255;not null;default:''"`
	CreatedAt time.Time
}

// Usable 报告邀请码在 now 时刻是否仍可使用。
func (i *Invite) Usable(now time.Time) bool {
	if i.ExpiresAt != nil && !now.Before(*i.ExpiresAt) {
		return false
	}
	return i.MaxUses == 0 || i.UsedCount < i.MaxUses
}

// 思考等级。
const (
	ThinkingOff    = "off"
	ThinkingLow    = "low"
	ThinkingMedium = "medium"
	ThinkingHigh   = "high"
)

// ValidThinking 报告思考等级是否合法。
func ValidThinking(t string) bool {
	switch t {
	case ThinkingOff, ThinkingLow, ThinkingMedium, ThinkingHigh:
		return true
	}
	return false
}

// Conversation 是一段对话。每个用户可以有多段对话，记忆在所有对话之间共享。
type Conversation struct {
	ID     uint64 `gorm:"primaryKey"`
	UserID uint64 `gorm:"index:idx_conv_user_last,priority:1;not null"`
	Title  string `gorm:"size:255;not null;default:''"`
	// ModelID 是这段对话使用的模型（model_configs.id），为空表示使用默认模型。
	ModelID *uint64 ``
	// Thinking 是思考等级：off | low | medium | high。
	Thinking      string `gorm:"size:16;not null;default:'off'"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
	LastMessageAt *time.Time `gorm:"index:idx_conv_user_last,priority:2"`
	// Summary 是较早消息的摘要，SummaryUntil 是已经整理进摘要的最后一条消息 ID（之后的消息原样放进提示词）。
	Summary      string `gorm:"size:4000"`
	SummaryUntil uint64 `gorm:"not null;default:0"`
	// Channel 是这段对话来自哪个聊天软件（weixin、qq、telegram），网页上的对话为空。
	Channel string `gorm:"size:16;not null;default:''"`
	// ContextUsed 是最近一轮大约用了多少上下文（token）；超过压缩阈值时 CompactPending 为 true，
	// 下一条消息处理前先压缩。
	ContextUsed    int  `gorm:"not null;default:0"`
	CompactPending bool `gorm:"not null;default:false"`
	// Temporary 表示临时对话：不出现在对话列表，不写记忆、不影响情绪，结束后（或闲置太久）删除。
	// UseContext 表示临时对话里是否参考已有的记忆和现在的心情（只读，不会改变它们）。
	Temporary  bool `gorm:"not null;default:false"`
	UseContext bool `gorm:"not null;default:false"`
	// PinnedAt 不为空表示已在侧栏置顶，按置顶时间倒序排在前面。
	PinnedAt *time.Time
	// CharacterID 不为空表示 Cosplay 对话：AI 扮演这张角色卡（CharacterName 是建对话时的卡名）。
	// CharacterMemory 是这段对话和布谷的记忆怎么相处，见 CharacterMemory* 常量。
	CharacterID     *uint64 `gorm:"index"`
	CharacterName   string  `gorm:"size:64;not null;default:''"`
	CharacterMemory string  `gorm:"size:8;not null;default:''"`
}

// Cosplay 对话的记忆方式。
const (
	// CharacterMemoryFull：和普通对话一样，参考记忆，也写记忆、影响布谷的心情。
	CharacterMemoryFull = "full"
	// CharacterMemoryRead：参考布谷记住的关于对方的事，但不写记忆、不影响心情。
	CharacterMemoryRead = "read"
	// CharacterMemoryOff：完全隔离，不参考也不写。
	CharacterMemoryOff = "off"
)

// Cosplay 报告这是不是扮演角色卡的对话。
func (c *Conversation) Cosplay() bool { return c.CharacterID != nil }

// ReadsContext 报告这段对话是否参考已有的记忆（临时对话看 UseContext，Cosplay 对话看记忆方式）。
func (c *Conversation) ReadsContext() bool {
	switch {
	case c.Temporary:
		return c.UseContext
	case c.Cosplay():
		return c.CharacterMemory != CharacterMemoryOff
	}
	return true
}

// Remembers 报告这段对话的内容是否写进记忆、影响心情（临时对话和非「全部互通」的 Cosplay 对话不会）。
func (c *Conversation) Remembers() bool {
	if c.Temporary {
		return false
	}
	return !c.Cosplay() || c.CharacterMemory == CharacterMemoryFull
}

// 消息角色。
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleSystem    = "system"
)

// 消息状态。
const (
	MessageComplete    = "complete"
	MessageInterrupted = "interrupted" // 流式输出被客户端中断，保存了已生成部分
	MessageError       = "error"
)

// Message 是对话中的一条消息。
type Message struct {
	ID               uint64 `gorm:"primaryKey"`
	ConversationID   uint64 `gorm:"index:idx_msg_conv,priority:1;not null"`
	UserID           uint64 `gorm:"index;not null"`
	Role             string `gorm:"size:16;not null"`
	Content          string `gorm:"size:65536;not null"`
	Model            string `gorm:"size:128;not null;default:''"`
	PromptTokens     int    `gorm:"not null;default:0"`
	CompletionTokens int    `gorm:"not null;default:0"`
	// CachedTokens 是输入里命中服务商缓存的 token 数；为空表示服务商没返回缓存信息。
	CachedTokens *int
	Status       string `gorm:"size:16;not null;default:'complete'"`
	// Reasoning 是模型的思考过程，用于展示；DeepSeek 使用工具时按要求回传，其他情况不放进之后的提示词。
	// 不参与记忆提取。
	Reasoning string  `gorm:"size:65536"`
	ModelID   *uint64 ``
	// ToolLog 是本轮回复中的工具调用记录（JSON 数组，见 chat.ToolRecord），用于展示。
	ToolLog string `gorm:"size:65536"`
	// Error 是这条回复失败的原因（密钥已打码），成功时为空。
	Error string `gorm:"type:text"`
	// PromptContext 冻结并保存发送这条用户消息时附带的〔此刻〕动态上下文，后续轮次原样回放以保持前缀缓存命中。
	PromptContext string `gorm:"type:text"`
	CreatedAt     time.Time
}

// 思考参数格式：不同服务开启思考的方式不同。
const (
	ThinkingStyleNone      = "none"             // 不支持
	ThinkingStyleEffort    = "reasoning_effort" // OpenAI 风格：reasoning_effort = low | medium | high
	ThinkingStyleEnable    = "enable_thinking"  // 通义千问 / 硅基流动风格：enable_thinking + thinking_budget
	ThinkingStyleSwitchMod = "model_switch"     // 换用单独的推理模型（旧版 DeepSeek 的 deepseek-reasoner）
	ThinkingStyleDeepSeek  = "deepseek"         // DeepSeek：thinking.type + reasoning_effort = low | high | max
)

// ValidThinkingStyle 报告思考参数格式是否合法。
func ValidThinkingStyle(s string) bool {
	switch s {
	case ThinkingStyleNone, ThinkingStyleEffort, ThinkingStyleEnable, ThinkingStyleSwitchMod, ThinkingStyleDeepSeek:
		return true
	}
	return false
}

// PublicOwner 是公共模型的 OwnerID（由管理员添加，所有用户可用）。
const PublicOwner uint64 = 0

// ModelConfig 是在网页中添加的聊天模型（OpenAI 兼容协议）。APIKey 保存的是加密后的值。
type ModelConfig struct {
	ID            uint64 `gorm:"primaryKey"`
	OwnerID       uint64 `gorm:"index;not null;default:0"`
	Name          string `gorm:"size:64;not null"`
	BaseURL       string `gorm:"size:512;not null"`
	APIKey        string `gorm:"column:api_key_enc;size:2048;not null;default:''"`
	Model         string `gorm:"size:128;not null"`
	ThinkingStyle string `gorm:"size:32;not null;default:'none'"`
	ThinkingModel string `gorm:"size:128;not null;default:''"`
	// Temperature、MaxTokens、Tools 不写默认值：GORM 建记录时会跳过和默认值不同的零值（0、false），
	// 让数据库填上默认值，结果「最大输出 0（用服务的默认值）」变成了 1024、关掉的工具又变成开着。
	Temperature float64 `gorm:"not null"`
	// MaxTokens 是回复的最大长度，0 表示不限（用服务的默认值）。
	MaxTokens int `gorm:"not null"`
	// Vision 表示模型能理解图片。
	Vision bool `gorm:"not null;default:false"`
	// Tools 表示模型支持工具调用（联网搜索、运行代码）。
	Tools bool `gorm:"not null"`
	// ContextTokens 是上下文长度（token），0 表示自动识别。
	ContextTokens int  `gorm:"not null;default:0"`
	IsDefault     bool `gorm:"not null;default:false"`
	// Restricted 为 true 的公共模型只有管理员在用户管理里授权的用户能用。
	Restricted bool `gorm:"not null;default:false"`
	// ProviderID 是所属的供应商。BaseURL、APIKey 和供应商保持一致（改供应商时一起改），其他代码照旧读模型自己的。
	ProviderID *uint64 `gorm:"index"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// Public 报告是否为公共模型。
func (m *ModelConfig) Public() bool { return m.OwnerID == PublicOwner }

// ModelProvider 是模型供应商：一个接口地址和 API Key，下面可以挂多个模型。OwnerID 为 PublicOwner 时是公共的。
type ModelProvider struct {
	ID        uint64 `gorm:"primaryKey"`
	OwnerID   uint64 `gorm:"index;not null;default:0"`
	Name      string `gorm:"size:64;not null"`
	BaseURL   string `gorm:"size:512;not null"`
	APIKey    string `gorm:"column:api_key_enc;size:2048;not null;default:''"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Public 报告是否为公共供应商。
func (p *ModelProvider) Public() bool { return p.OwnerID == PublicOwner }

// 附件类型。
const (
	AttachmentImage    = "image"
	AttachmentDocument = "document"
	// AttachmentFile 是读不出文字的其他文件（表格、压缩包等），只能在运行代码时从 input/ 读取。
	AttachmentFile = "file"
)

// Attachment 是聊天中上传的文件。上传后先处于未发送状态（MessageID 为空），随消息发送后关联到用户消息。
// 文件本身存放在上传目录中，Path 是相对路径。
type Attachment struct {
	ID             uint64  `gorm:"primaryKey"`
	UserID         uint64  `gorm:"index;not null"`
	ConversationID *uint64 `gorm:"index"`
	MessageID      *uint64 `gorm:"index"`
	Kind           string  `gorm:"size:16;not null"`
	Filename       string  `gorm:"size:255;not null"`
	MIME           string  `gorm:"column:mime;size:128;not null"`
	Size           int64   `gorm:"not null"`
	Path           string  `gorm:"size:512;not null"`
	SHA256         string  `gorm:"column:sha256;size:64;not null"`
	// Text 是从文档中提取的文字（图片为空）。
	Text string `gorm:"size:16777215"`
	// Description 是看图模型对图片的文字描述，供不能看图的模型和记忆提取使用；生成后缓存。
	Description string `gorm:"size:8192"`
	CreatedAt   time.Time
	// Source 是附件的来源：用户上传（upload）或代码生成（generated）。
	Source string `gorm:"size:16;not null;default:''"`
	// DeletedAt 是在文件管理中删除的时间：文件已经删掉、不再计入用量，记录保留用于在聊天记录中显示「文件已删除」。
	DeletedAt *time.Time `gorm:"index"`
}

// Reminder 是用户让布谷设的提醒或定时任务。
type Reminder struct {
	ID     uint64 `gorm:"primaryKey"`
	UserID uint64 `gorm:"index;not null"`
	// Kind：remind 到点提醒一句；task 到点执行一件事（可以搜索、运行代码），把结果发给用户。
	Kind string `gorm:"size:16;not null;default:'remind'"`
	// Content 是提醒的事，或者定时任务要做的事。
	Content string `gorm:"size:512;not null"`
	// DueAt 是下次的时间（UTC 保存）。
	DueAt time.Time `gorm:"index:idx_reminder_due,priority:2;not null"`
	// Repeat 是重复方式：空（一次）、daily、weekdays、weekly、monthly、interval（每隔 Every 分钟）、cron（按 Cron 表达式）。
	Repeat string `gorm:"size:16;not null;default:''"`
	Every  int    `gorm:"not null;default:0"`
	// Cron 是 5 段 cron 表达式（分 时 日 月 周，本地时间），Repeat 为 cron 时使用。
	Cron   string `gorm:"size:64;not null;default:''"`
	Status string `gorm:"size:16;index:idx_reminder_due,priority:1;not null;default:'pending'"`
	// FiredAt 是最近一次提醒的时间。
	FiredAt   *time.Time
	CreatedAt time.Time
}

// 提醒状态与重复方式。
const (
	ReminderPending  = "pending"
	ReminderPaused   = "paused"
	ReminderDone     = "done"
	ReminderCanceled = "canceled"

	KindRemind = "remind"
	KindTask   = "task"

	RepeatNone     = ""
	RepeatDaily    = "daily"
	RepeatWeekdays = "weekdays"
	RepeatWeekly   = "weekly"
	RepeatMonthly  = "monthly"
	RepeatInterval = "interval"
	RepeatCron     = "cron"
)

// ChannelBinding 把聊天软件（微信、QQ、Telegram）里的一个人绑定到布谷的账号。
type ChannelBinding struct {
	ID       uint64 `gorm:"primaryKey"`
	UserID   uint64 `gorm:"index;not null"`
	Channel  string `gorm:"size:16;not null;uniqueIndex:idx_binding_peer,priority:1"`
	PeerID   string `gorm:"size:128;not null;uniqueIndex:idx_binding_peer,priority:2"`
	PeerName string `gorm:"size:128;not null;default:''"`
	// ConversationID 是在这个聊天软件里聊天使用的对话（删除后自动新建）。
	ConversationID *uint64
	CreatedAt      time.Time
	LastMessageAt  *time.Time
}

// 附件来源。
const (
	AttachmentUploaded  = "upload"
	AttachmentGenerated = "generated"
)

// EmotionState 是布谷对某个用户的情绪状态，每个用户各自一份。各情绪强度为 0-1，Mood 为 -1-1。
type EmotionState struct {
	UserID     uint64 `gorm:"primaryKey;autoIncrement:false"`
	Joy        float64
	Sadness    float64
	Anger      float64
	Worry      float64
	Surprise   float64
	Impatience float64
	Longing    float64
	// Mood 是缓慢变化的心境（负为低落，正为愉快）。
	Mood float64
	// Affinity 是亲近程度，Trust 是信任程度，都随相处缓慢变化。
	Affinity float64
	Trust    float64
	// Cause 是最近一次明显情绪变化的原因（布谷视角）。
	Cause string `gorm:"size:255"`
	// Pace 记录最近几条消息的时间与摘要（JSON），用于判断催促与重复提问。
	Pace          string `gorm:"size:4096"`
	LastMessageAt *time.Time
	// UpdatedAt 是情绪最后一次计算的时间（由情绪引擎维护，不让 GORM 自动改写）。
	UpdatedAt time.Time `gorm:"autoUpdateTime:false"`
}

// EmotionEvent 是一次情绪变化的记录，用于在「大脑皮层」中展示。
type EmotionEvent struct {
	ID     uint64 `gorm:"primaryKey"`
	UserID uint64 `gorm:"index:idx_emo_user,priority:1;not null"`
	Kind   string `gorm:"size:16;not null"` // message | absence | pace
	Cause  string `gorm:"size:255"`
	// Changes 是各情绪的变化量（JSON 对象）。
	Changes   string    `gorm:"size:1024"`
	CreatedAt time.Time `gorm:"index:idx_emo_user,priority:2"`
}

// 记忆类型。
const (
	MemoryEpisodic = "episodic" // 情景记忆：具体发生的事
	MemorySemantic = "semantic" // 语义记忆：提炼出的事实
)

// 记忆来源。
const (
	SourceStated   = "stated"   // 用户亲口说的
	SourceInferred = "inferred" // AI 推断的
)

// Memory 是一条记忆。
//
// 用户删除记忆时立即清空 Content 与 Embedding，只保留 ID、时间戳和删除标记，不可恢复。
type Memory struct {
	ID     uint64 `gorm:"primaryKey"`
	UserID uint64 `gorm:"index:idx_mem_user_del,priority:1;index:idx_mem_user_type,priority:1;index:idx_mem_user_model,priority:1;not null"`
	Type   string `gorm:"size:16;index:idx_mem_user_type,priority:2;not null"`
	// Content 是记忆文本。
	Content string `gorm:"size:65536;not null"`
	// Embedding 是归一化后的 float32 小端序向量，见 vector.Encode。
	Embedding      []byte `gorm:"size:65536"`
	EmbeddingModel string `gorm:"size:128;index:idx_mem_user_model,priority:2;not null;default:''"`
	EmbeddingDim   int    `gorm:"not null;default:0"`
	// Importance 为 1-10，写入时由 LLM 打分。
	Importance int `gorm:"not null;default:5"`
	// Emotion 为情绪强度 0-1。
	Emotion float64 `gorm:"not null;default:0"`
	// Strength 是记忆强度（遗忘曲线中的 S），每次被检索使用时增强。
	Strength float64 `gorm:"not null;default:1"`
	// Source 区分用户亲口所说与 AI 推断，防止记忆失真。
	Source          string  `gorm:"size:16;not null"`
	SourceMessageID *uint64 `gorm:"index"`
	ConversationID  *uint64 ``
	// SupersededBy 指向更新后的记忆（第二阶段：记忆冲突更新）。
	SupersededBy *uint64 `gorm:"index"`
	// ConsolidatedAt 是最近一次被巩固的时间（第二阶段：每日巩固）。
	ConsolidatedAt *time.Time ``
	// Metadata 是扩展字段（JSON）。
	Metadata       string `gorm:"size:65536;not null"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
	LastAccessedAt *time.Time     ``
	AccessCount    int            `gorm:"not null;default:0"`
	DeletedAt      gorm.DeletedAt `gorm:"index:idx_mem_user_del,priority:2"`
}

// MemoryUsage 记录某条回复用到了哪些记忆，便于调试与后续巩固。
type MemoryUsage struct {
	ID        uint64  `gorm:"primaryKey"`
	MessageID uint64  `gorm:"index;not null"`
	MemoryID  uint64  `gorm:"index;not null"`
	UserID    uint64  `gorm:"index;not null"`
	Score     float64 `gorm:"not null;default:0"`
	CreatedAt time.Time
}

// UsageDaily 是每个用户每天的用量，用于限额。Day 为配置时区下的 YYYY-MM-DD。
type UsageDaily struct {
	ID               uint64 `gorm:"primaryKey"`
	UserID           uint64 `gorm:"uniqueIndex:idx_usage_user_day,priority:1;not null"`
	Day              string `gorm:"size:10;uniqueIndex:idx_usage_user_day,priority:2;not null"`
	Messages         int    `gorm:"not null;default:0"`
	PromptTokens     int    `gorm:"not null;default:0"`
	CompletionTokens int    `gorm:"not null;default:0"`
	// Searches 是联网搜索的次数（读网页不算）。
	Searches  int `gorm:"not null;default:0"`
	UpdatedAt time.Time
}

// TotalTokens 返回当日总 token 数。
func (u UsageDaily) TotalTokens() int { return u.PromptTokens + u.CompletionTokens }

// 任务运行状态。
const (
	JobRunning   = "running"
	JobSucceeded = "succeeded"
	JobFailed    = "failed"
)

// JobRun 是一次后台任务运行记录。
type JobRun struct {
	ID         uint64    `gorm:"primaryKey"`
	JobName    string    `gorm:"size:64;index:idx_job_name_start,priority:1;not null"`
	StartedAt  time.Time `gorm:"index:idx_job_name_start,priority:2;not null"`
	FinishedAt *time.Time
	Status     string `gorm:"size:16;not null"`
	Error      string `gorm:"size:4096;not null;default:''"`
}

// AppMeta 是全局键值对（实例 ID、上次检查更新时间等）。
type AppMeta struct {
	Key       string `gorm:"column:meta_key;primaryKey;size:64"`
	Value     string `gorm:"type:mediumtext;not null"` // MySQL 上是 MEDIUMTEXT（v20），能存下较大的 JSON
	UpdatedAt time.Time
}

// Skill 是管理员安装的 skill（标准的 SKILL.md 格式），文件放在 <data_dir>/skills/<Name>/。
type Skill struct {
	ID          uint64 `gorm:"primaryKey"`
	Name        string `gorm:"size:64;uniqueIndex;not null"`
	Description string `gorm:"size:1024;not null;default:''"`
	// Source 是安装方式：github、zip、paste；SourceURL 是 GitHub 地址。
	Source    string `gorm:"size:16;not null;default:''"`
	SourceURL string `gorm:"size:512;not null;default:''"`
	// AllowNetwork 为 true 时这个 skill 的脚本可以联网。
	AllowNetwork bool  `gorm:"not null;default:false"`
	Enabled      bool  `gorm:"not null;default:true"`
	Files        int   `gorm:"not null;default:0"`
	Size         int64 `gorm:"not null;default:0"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// MCP 插件的接入方式。
const (
	MCPStdio = "stdio" // 在服务器上启动一个命令
	MCPHTTP  = "http"  // Streamable HTTP
	MCPSSE   = "sse"   // 旧版 SSE
)

// MCPServer 是管理员添加的 MCP 插件。环境变量与请求头可能带密钥，加密保存。
type MCPServer struct {
	ID        uint64 `gorm:"primaryKey"`
	Name      string `gorm:"size:64;uniqueIndex;not null"`
	Transport string `gorm:"size:16;not null"`
	Command   string `gorm:"size:512;not null;default:''"`
	// Args 是命令参数（JSON 数组）。
	Args string `gorm:"type:text"`
	// EnvEnc、HeadersEnc 是加密后的 JSON 对象。
	EnvEnc     string `gorm:"type:text"`
	URL        string `gorm:"size:1024;not null;default:''"`
	HeadersEnc string `gorm:"type:text"`
	Enabled    bool   `gorm:"not null;default:true"`
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// AgentMessage 是和牛马助手的一条聊天记录（和布谷的对话、记忆、情绪完全分开）。
type AgentMessage struct {
	ID     uint64 `gorm:"primaryKey"`
	UserID uint64 `gorm:"index;not null"`
	Role   string `gorm:"size:16;not null"`
	// Content 是消息内容；助手调用工具的过程记在 ToolLog（JSON）。
	Content   string `gorm:"type:text"`
	ToolLog   string `gorm:"type:text"`
	CreatedAt time.Time
}

// 牛马助手提出的修改的状态。
const (
	ActionPending  = "pending"
	ActionDone     = "done"
	ActionCanceled = "canceled"
	ActionFailed   = "failed"
)

// AgentAction 是牛马助手提出的一项修改，用户确认后才执行。
type AgentAction struct {
	ID     uint64 `gorm:"primaryKey"`
	UserID uint64 `gorm:"index;not null"`
	Kind   string `gorm:"size:64;not null"`
	// Params 是参数（JSON），Summary 是给用户看的说明，Result 是执行结果。
	Params  string `gorm:"type:text"`
	Summary string `gorm:"size:1000;not null;default:''"`
	// Admin 表示这是系统级的修改（需要管理后台登录）。
	Admin     bool   `gorm:"not null;default:false"`
	Status    string `gorm:"size:16;not null;default:'pending'"`
	Result    string `gorm:"size:2000;not null;default:''"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// MemoPage 是用户备忘录里的一页（标题 + Markdown 正文）。不主动删除就一直保留，
// 布谷只在对方明确要读写备忘录时才用到，平时不进入对话上下文。
type MemoPage struct {
	ID        uint64 `gorm:"primaryKey"`
	UserID    uint64 `gorm:"index;not null"`
	Title     string `gorm:"size:64;not null"`
	Content   string `gorm:"type:text"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CharacterRevision 是角色卡改之前的样子（自我进化或手动修改前保存），可以恢复。
// UserID 是改动的人；每张卡只留最近的若干条。
type CharacterRevision struct {
	ID          uint64    `gorm:"primaryKey" json:"id"`
	CharacterID uint64    `gorm:"index;not null" json:"-"`
	UserID      uint64    `gorm:"index;not null" json:"-"`
	Prompt      string    `gorm:"type:mediumtext;not null" json:"-"`
	Note        string    `gorm:"size:200;not null;default:''" json:"note"`
	CreatedAt   time.Time `json:"created_at"`
}

// 后台任务的状态。
const (
	TaskPending     = "pending"     // 等对方确认
	TaskQueued      = "queued"      // 排队等着跑
	TaskRunning     = "running"     // 正在跑
	TaskDone        = "done"        // 做完了
	TaskFailed      = "failed"      // 出错了
	TaskCanceled    = "canceled"    // 取消了（确认前放弃也算）
	TaskInterrupted = "interrupted" // 服务器重启打断了，可以接着做
)

// BgTask 是一个后台长任务：聊天里的模型判断要做的事比较大时提出，对方确认后在后台用更多轮工具慢慢做，
// 做完把结果发回原来的对话。Steps 是工具步骤（JSON），Transcript 是工作过程（JSON，中断后接着做用），Result 是最后的报告。
type BgTask struct {
	ID             uint64  `gorm:"primaryKey" json:"id"`
	UserID         uint64  `gorm:"index:idx_bgtask_user,priority:1;not null" json:"-"`
	ConversationID uint64  `gorm:"not null;default:0" json:"conversation_id"`
	Title          string  `gorm:"size:120;not null;default:''" json:"title"`
	Goal           string  `gorm:"type:text" json:"goal"`
	Status         string  `gorm:"size:16;index;not null" json:"status"`
	BudgetTokens   int64   `gorm:"not null;default:0" json:"budget_tokens"`
	UsedTokens     int64   `gorm:"not null;default:0" json:"used_tokens"`
	Rounds         int     `gorm:"not null;default:0" json:"rounds"`
	ModelID        *uint64 `json:"model_id"`
	// Network 是这个任务的沙箱能不能联网（确认时按套餐定）。
	Network    bool       `gorm:"not null;default:false" json:"network"`
	Steps      string     `gorm:"type:mediumtext" json:"-"`
	Transcript string     `gorm:"type:mediumtext" json:"-"`
	Result     string     `gorm:"type:mediumtext" json:"result"`
	MessageID  *uint64    `json:"message_id"`
	Error      string     `gorm:"size:500;not null;default:''" json:"error,omitempty"`
	CreatedAt  time.Time  `gorm:"index:idx_bgtask_user,priority:2" json:"created_at"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// Notice 是管理员发布的通知：用户打开网页时强制弹出，至少看 Seconds 秒才能关，关了就不再弹。
type Notice struct {
	ID        uint64    `gorm:"primaryKey" json:"id"`
	Title     string    `gorm:"size:120;not null" json:"title"`
	Content   string    `gorm:"type:text" json:"content"`
	Seconds   int       `gorm:"not null;default:10" json:"seconds"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NoticeRead 记录用户看过的通知：ShownAt 是第一次弹出的时间（服务器据此检查看够了没有），ReadAt 是关掉的时间。
type NoticeRead struct {
	UserID   uint64 `gorm:"primaryKey;autoIncrement:false"`
	NoticeID uint64 `gorm:"primaryKey;autoIncrement:false;index"`
	ShownAt  time.Time
	ReadAt   *time.Time
}

// APIKey 是用户的 API 接入密钥。只存 SHA-256（Hash），原文只在生成时给用户看一次；Hint 是打码后的样子。
type APIKey struct {
	ID         uint64 `gorm:"primaryKey"`
	UserID     uint64 `gorm:"index;not null"`
	Name       string `gorm:"size:64;not null;default:''"`
	Hash       string `gorm:"size:64;uniqueIndex;not null"`
	Hint       string `gorm:"size:32;not null;default:''"`
	LastUsedAt *time.Time
	CreatedAt  time.Time
}

// Character 是 Cosplay 用的角色卡：一段完整的角色提示词。UserID 是导入的人；
// Public 为 true 的是管理员发布的公共卡，所有人都能用。删除是软删除，用过它的对话照样能继续聊。
type Character struct {
	ID          uint64 `gorm:"primaryKey"`
	UserID      uint64 `gorm:"index;not null"`
	Public      bool   `gorm:"index;not null;default:false"`
	Name        string `gorm:"size:64;not null"`
	Description string `gorm:"size:600;not null;default:''"`
	Prompt      string `gorm:"type:mediumtext;not null"`
	// Source 是从哪个网址导入的（手动粘贴的为空）。
	Source    string `gorm:"size:512;not null;default:''"`
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt gorm.DeletedAt `gorm:"index"`
}

// Todo 是用户待办清单里的一项：一件要持续去做、做完打勾的事，可以有截止时间和备注。
type Todo struct {
	ID     uint64 `gorm:"primaryKey"`
	UserID uint64 `gorm:"index:idx_todo_user;not null"`
	Title  string `gorm:"size:255;not null"`
	Note   string `gorm:"type:text"`
	// DueAt 是截止时间（UTC 保存）；AllDay 表示只定了日期，DueAt 是那天 0 点（本地时间）。
	DueAt  *time.Time `gorm:"index:idx_todo_due,priority:2"`
	AllDay bool       `gorm:"not null;default:false"`
	Done   bool       `gorm:"index:idx_todo_due,priority:1;not null;default:false"`
	DoneAt *time.Time
	// NudgedAt 是快到期时布谷主动问过的时间（每项只问一次，改了截止时间会清空）。
	NudgedAt  *time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
}

// 套餐的种类、计费单位和额度周期。
const (
	PlanPeriod   = "period"   // 时长套餐：有效期内每天（或每月）有固定额度
	PlanRecharge = "recharge" // 充值：兑换后往余额里加一笔钱
	PlanAddon    = "addon"    // 附加包：只加权限（API 接入、后台任务），不改额度，可以和时长套餐、充值叠加
	PlanPack     = "pack"     // 旧的余额包（条数 / token），已停用，不能再新建和兑换

	UnitMessages = "messages"
	UnitTokens   = "tokens"

	CycleDay   = "day"
	CycleMonth = "month"
)

// Plan 是一种会员套餐，管理员可以随时修改、显示或隐藏。
type Plan struct {
	ID          uint64 `gorm:"primaryKey"`
	Name        string `gorm:"size:64;not null"`
	Description string `gorm:"type:text"`
	// Price 是给用户看的价格文字（例如「¥19.9 / 月」），不参与计算。
	Price string `gorm:"size:64;not null;default:''"`
	Kind  string `gorm:"size:16;not null"`
	Unit  string `gorm:"size:16;not null"`
	// 时长套餐：Days 天，每个 Cycle（天或自然月）Quota 额度。
	Days  int    `gorm:"not null;default:0"`
	Cycle string `gorm:"size:16;not null;default:''"`
	// Quota 是旧版的单项额度（只在迁移和旧余额包里用）。
	Quota int64 `gorm:"not null;default:0"`
	// 时长套餐每周期的额度：消息条数、token、联网搜索次数，0 表示这一项不限。
	QuotaMessages int64 `gorm:"not null;default:0"`
	QuotaTokens   int64 `gorm:"not null;default:0"`
	QuotaSearches int64 `gorm:"not null;default:0"`
	// Amount 是充值套餐到账的金额（微元，1 元 = 1000000）。
	Amount int64 `gorm:"not null;default:0"`
	// ValidDays 是余额包的有效天数，0 表示永久。
	ValidDays int    `gorm:"not null;default:0"`
	BuyURL    string `gorm:"size:512;not null;default:''"`
	// APIAccess 表示开通这个套餐后可以用 API 接入（OpenAI / Anthropic 格式的接口）。
	APIAccess bool `gorm:"not null;default:false"`
	// TaskAccess 表示包含后台长任务；SandboxNetwork 表示后台任务里运行代码的沙箱可以联网。
	TaskAccess     bool `gorm:"not null;default:false"`
	SandboxNetwork bool `gorm:"not null;default:false"`
	Visible        bool `gorm:"not null;default:true"`
	Sort           int  `gorm:"not null;default:0"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// UserAddon 是用户开通的附加包（开通时从套餐复制权限，之后改套餐不影响已开通的）。
// 同一个附加包再次兑换时在原来的到期时间上往后加；ExpiresAt 为空表示永久。
type UserAddon struct {
	ID             uint64     `gorm:"primaryKey" json:"id"`
	UserID         uint64     `gorm:"index;not null" json:"-"`
	PlanID         uint64     `gorm:"not null" json:"plan_id"`
	PlanName       string     `gorm:"size:64;not null" json:"plan_name"`
	APIAccess      bool       `gorm:"not null;default:false" json:"api_access"`
	TaskAccess     bool       `gorm:"not null;default:false" json:"task_access"`
	SandboxNetwork bool       `gorm:"not null;default:false" json:"sandbox_network"`
	ExpiresAt      *time.Time `json:"expires_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"-"`
}

// Subscription 是用户开通的时长套餐（记下开通时的额度，之后改套餐不影响已开通的）。
type Subscription struct {
	ID       uint64 `gorm:"primaryKey" json:"-"`
	UserID   uint64 `gorm:"index;not null" json:"-"`
	PlanID   uint64 `gorm:"not null" json:"plan_id"`
	PlanName string `gorm:"size:64;not null" json:"plan_name"`
	Unit     string `gorm:"size:16;not null" json:"unit"`
	Cycle    string `gorm:"size:16;not null" json:"cycle"`
	Quota    int64  `gorm:"not null" json:"-"`
	// 每周期的额度（开通时从套餐复制），0 表示不限。
	QuotaMessages int64 `gorm:"not null;default:0" json:"quota_messages"`
	QuotaTokens   int64 `gorm:"not null;default:0" json:"quota_tokens"`
	QuotaSearches int64 `gorm:"not null;default:0" json:"quota_searches"`
	// APIAccess 是开通时套餐是否包含 API 接入。
	APIAccess bool `gorm:"not null;default:false" json:"api_access"`
	// TaskAccess、SandboxNetwork 是开通时套餐是否包含后台任务、后台任务的沙箱能否联网。
	TaskAccess     bool      `gorm:"not null;default:false" json:"task_access"`
	SandboxNetwork bool      `gorm:"not null;default:false" json:"sandbox_network"`
	ExpiresAt      time.Time `json:"expires_at"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"-"`
}

// CreditPack 是用户的一笔余额（余额包），用完或过期为止。
type CreditPack struct {
	ID        uint64     `gorm:"primaryKey" json:"id"`
	UserID    uint64     `gorm:"index;not null" json:"-"`
	PlanID    uint64     `gorm:"not null;default:0" json:"plan_id"`
	Name      string     `gorm:"size:64;not null" json:"name"`
	Unit      string     `gorm:"size:16;not null" json:"unit"`
	Total     int64      `gorm:"not null" json:"total"`
	Remaining int64      `gorm:"not null" json:"remaining"`
	ExpiresAt *time.Time `json:"expires_at"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"-"`
}

// 卡密状态。
const (
	CardUnused   = "unused"
	CardUsed     = "used"
	CardDisabled = "disabled"
)

// CardKey 是一张卡密，兑换后开通绑定的套餐。
// 数据库里只存卡密的 HMAC（CodeHash），不存原文：数据库泄露也拿不到能用的卡密。
// 原文只在生成时给管理员看一次；Hint 是打码后的样子（例如 BG-****-****-7K2Q），用来对账。
type CardKey struct {
	ID       uint64 `gorm:"primaryKey"`
	CodeHash string `gorm:"size:64;uniqueIndex;not null"`
	Hint     string `gorm:"size:64;not null;default:''"`
	PlanID   uint64 `gorm:"index;not null"`
	// Batch 是生成批次的编号，Note 是备注（例如渠道）。
	Batch  string `gorm:"size:32;index;not null"`
	Note   string `gorm:"size:200;not null;default:''"`
	Status string `gorm:"size:16;index;not null;default:'unused'"`
	// ExpiresAt 是卡密本身的兑换截止时间，为空表示不过期。
	ExpiresAt *time.Time
	UsedBy    *uint64 `gorm:"index"`
	UsedAt    *time.Time
	CreatedAt time.Time
}

// BillingLog 是会员相关的一条记录：兑换卡密、管理员开通或调整额度。
type BillingLog struct {
	ID     uint64 `gorm:"primaryKey" json:"id"`
	UserID uint64 `gorm:"index;not null" json:"-"`
	// Kind：redeem 兑换卡密、grant 管理员开通套餐、adjust 管理员调整余额。
	Kind      string    `gorm:"size:16;not null" json:"kind"`
	Detail    string    `gorm:"size:500;not null" json:"detail"`
	CreatedAt time.Time `json:"created_at"`
}

// Wallet 是用户的余额（微元，1 元 = 1000000）。额度用完后按价格从这里扣，可能被扣到略低于 0。
type Wallet struct {
	UserID    uint64 `gorm:"primaryKey;autoIncrement:false"`
	Balance   int64  `gorm:"not null;default:0"`
	UpdatedAt time.Time
}

// CostDaily 是用户每天在每一项上花的钱（扣余额的部分）。Key 是计价项（见 billing 包）。
type CostDaily struct {
	ID        uint64 `gorm:"primaryKey"`
	UserID    uint64 `gorm:"uniqueIndex:idx_cost_user_day_key,priority:1;not null"`
	Day       string `gorm:"size:10;uniqueIndex:idx_cost_user_day_key,priority:2;not null"`
	Key       string `gorm:"size:48;uniqueIndex:idx_cost_user_day_key,priority:3;not null"`
	Amount    int64  `gorm:"not null;default:0"`
	Calls     int    `gorm:"not null;default:0"`
	Tokens    int64  `gorm:"not null;default:0"`
	UpdatedAt time.Time
}

// BillingSetting 是计费设置（价格、扣费方式），保存后立即生效。
type BillingSetting struct {
	Key       string `gorm:"primaryKey;size:64"`
	Value     string `gorm:"type:text"`
	UpdatedAt time.Time
}

// 记账系统方向、记录类型与来源常量。
const (
	LedgerExpense = "expense"
	LedgerIncome  = "income"
	LedgerRefund  = "refund"

	LedgerKindItem    = "item"
	LedgerKindSummary = "summary"

	LedgerSourceChat   = "chat"
	LedgerSourceManual = "manual"
	LedgerSourceImage  = "image"
)

// LedgerGroup 是一次记账批次（尤其用于汇总 + 其中拆解 + 额外追加的关联归档）。
type LedgerGroup struct {
	ID                 uint64    `gorm:"primaryKey" json:"id"`
	UserID             uint64    `gorm:"index:idx_ledger_groups_user_date,priority:1;not null" json:"-"`
	Title              string    `gorm:"size:120;not null;default:''" json:"title"`
	Direction          string    `gorm:"size:16;not null;default:'expense'" json:"direction"`
	ReportedTotalCents int64     `gorm:"not null;default:0" json:"reported_total_cents"`
	StartDate          string    `gorm:"size:10;index:idx_ledger_groups_user_date,priority:2;not null" json:"start_date"`
	EndDate            string    `gorm:"size:10;index:idx_ledger_groups_user_date,priority:3;not null" json:"end_date"`
	Source             string    `gorm:"size:16;not null;default:'manual'" json:"source"`
	ConversationID     *uint64   `gorm:"index" json:"conversation_id,omitempty"`
	Note               string    `gorm:"size:500;not null;default:''" json:"note"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// LedgerEntry 是用户的一笔收支、退款冲抵或自动算出的未细分汇总余项。金额一律用整数「分」存储。
type LedgerEntry struct {
	ID               uint64    `gorm:"primaryKey" json:"id"`
	UserID           uint64    `gorm:"index:idx_ledger_entries_user_range,priority:1;index:idx_ledger_entries_user_group,priority:1;not null" json:"-"`
	GroupID          *uint64   `gorm:"index:idx_ledger_entries_user_group,priority:2" json:"group_id,omitempty"`
	Direction        string    `gorm:"size:16;not null;default:'expense'" json:"direction"`
	RecordKind       string    `gorm:"size:16;not null;default:'item'" json:"record_kind"`
	AmountCents      int64     `gorm:"not null" json:"amount_cents"`
	Category         string    `gorm:"size:40;not null" json:"category"`
	Title            string    `gorm:"size:120;not null;default:''" json:"title"`
	Note             string    `gorm:"size:500;not null;default:''" json:"note"`
	Account          string    `gorm:"size:40;not null;default:''" json:"account"`
	StartDate        string    `gorm:"size:10;index:idx_ledger_entries_user_range,priority:3;not null" json:"start_date"`
	EndDate          string    `gorm:"size:10;index:idx_ledger_entries_user_range,priority:2;not null" json:"end_date"`
	ExcludeFromStats bool      `gorm:"not null;default:false" json:"exclude_from_stats"`
	IsLarge          bool      `gorm:"not null;default:false" json:"is_large"`
	Source           string    `gorm:"size:16;not null;default:'manual'" json:"source"`
	ConversationID   *uint64   `gorm:"index" json:"conversation_id,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

// LedgerBudget 是月度总预算或分类预算（Month 为空表示每月默认，Category 为空表示总预算）。
type LedgerBudget struct {
	ID         uint64    `gorm:"primaryKey" json:"id"`
	UserID     uint64    `gorm:"uniqueIndex:idx_ledger_budgets_user_month_cat,priority:1;not null" json:"-"`
	Month      string    `gorm:"size:7;uniqueIndex:idx_ledger_budgets_user_month_cat,priority:2;not null;default:''" json:"month"`
	Category   string    `gorm:"size:40;uniqueIndex:idx_ledger_budgets_user_month_cat,priority:3;not null;default:''" json:"category"`
	LimitCents int64     `gorm:"not null;default:0" json:"limit_cents"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// LedgerCategory 是用户自定义的记账分类。
type LedgerCategory struct {
	ID        uint64    `gorm:"primaryKey" json:"id"`
	UserID    uint64    `gorm:"uniqueIndex:idx_ledger_cats_user_dir_name,priority:1;not null" json:"-"`
	Direction string    `gorm:"size:16;uniqueIndex:idx_ledger_cats_user_dir_name,priority:2;not null" json:"direction"`
	Name      string    `gorm:"size:40;uniqueIndex:idx_ledger_cats_user_dir_name,priority:3;not null" json:"name"`
	Color     string    `gorm:"size:16;not null;default:''" json:"color"`
	SortOrder int       `gorm:"not null;default:0" json:"sort_order"`
	CreatedAt time.Time `json:"created_at"`
}
