// Package openai 实现 OpenAI 兼容协议的聊天补全与向量化，可接 DeepSeek、通义千问、
// 硅基流动、阿里云百炼、OpenAI 等服务。
package openai

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/HugehardJiang/buugoo/internal/buildinfo"
	"github.com/HugehardJiang/buugoo/internal/config"
	"github.com/HugehardJiang/buugoo/internal/llm"
	"github.com/HugehardJiang/buugoo/internal/netguard"
)

const maxRetries = 2

// userAgent 标明请求来自布谷（OpenCode Go 等服务要求客户端用自己的名字，而不是通用的 HTTP 库名）。
var userAgent = "buugoo/" + strings.TrimPrefix(buildinfo.Version, "v")

// isOpenCode 报告是不是 OpenCode 的接口（要带上会话编号）。
func isOpenCode(baseURL string) bool {
	u, err := url.Parse(baseURL)
	return err == nil && (u.Hostname() == "opencode.ai" || strings.HasSuffix(u.Hostname(), ".opencode.ai"))
}

// isOpenAI 报告是不是 OpenAI 官方接口（支持 prompt_cache_key 路由到同一缓存桶）。
func isOpenAI(baseURL string) bool {
	u, err := url.Parse(baseURL)
	return err == nil && (u.Hostname() == "api.openai.com" || strings.HasSuffix(u.Hostname(), ".openai.com"))
}

// supportsCacheControl 报告模型是否需要显式 cache_control 断点（Anthropic / OpenRouter Claude）。
func supportsCacheControl(baseURL, model string) bool {
	u, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "api.anthropic.com" || strings.HasSuffix(host, ".anthropic.com") {
		return true
	}
	if host == "openrouter.ai" || strings.HasSuffix(host, ".openrouter.ai") {
		m := strings.ToLower(model)
		return strings.HasPrefix(m, "anthropic/") || strings.Contains(m, "claude")
	}
	return false
}

type client struct {
	baseURL string
	apiKey  string
	// session 是没有对话编号时用的会话编号（每个客户端一个）。
	session string
	http    *http.Client
	// sleep 便于测试替换。
	sleep func(context.Context, time.Duration) error
}

// sharedTransport 被所有客户端共用：模型可以在网页中随时增删，每次请求都会构造客户端，
// 共用连接池避免连接泄漏。总超时由 context 控制（流式输出可能持续较久）。
var sharedTransport = &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	ResponseHeaderTimeout: 180 * time.Second,
	IdleConnTimeout:       90 * time.Second,
	MaxIdleConnsPerHost:   10,
}

// ErrPrivateAddress 表示受限客户端试图连接内网地址。
var ErrPrivateAddress = errors.New("出于安全考虑，自行添加的模型不能连接内网或本机地址")

// publicTransport 只允许连接公网地址，用于多用户模式下普通用户自行添加的模型，
// 防止借模型地址访问服务器内网（SSRF）。
var publicTransport = netguard.PublicTransport()

func newClient(baseURL, apiKey string, publicOnly bool) client {
	t := sharedTransport
	if publicOnly {
		t = publicTransport
	}
	return client{
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		session: "buugoo-" + randomID(),
		http:    &http.Client{Transport: t},
		sleep:   sleepCtx,
	}
}

func randomID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (c client) sessionKey(ctx context.Context) string {
	session := llm.SessionFrom(ctx)
	if session == "" {
		return c.session
	}
	return session
}

// do 发送 POST 请求。服务返回 429、5xx 时总会重试几次（这时还没收到任何内容，流式请求重试也安全）；
// retry 为 true 时网络错误也重试（流式请求不重试网络错误，免得等好几个超时）。
func (c client) do(ctx context.Context, path string, body any, retry bool) (*http.Response, error) {
	if c.apiKey == "" {
		return nil, fmt.Errorf("%w：缺少 API Key", llm.ErrNotConfigured)
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("编码请求: %w", err)
	}
	opencode := isOpenCode(c.baseURL)
	// OpenCode Go 要求每个请求都带会话编号：聊天时用对话的编号；测试连接、起标题、提取记忆这类
	// 不属于某段对话的请求，用这个客户端固定的一个编号。
	session := c.sessionKey(ctx)
	sid := reroutes.get(session)
	var lastErr error
	for i := 0; i <= maxRetries; i++ {
		if i > 0 {
			if err := c.sleep(ctx, time.Duration(1<<(i-1))*time.Second); err != nil {
				return nil, err
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
		if err != nil {
			return nil, fmt.Errorf("创建请求: %w", err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("User-Agent", userAgent)
		if opencode {
			req.Header.Set("x-opencode-session", sid)
		}
		resp, err := c.http.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = fmt.Errorf("请求模型服务: %w", err)
			if errors.Is(err, netguard.ErrPrivateAddress) {
				return nil, fmt.Errorf("请求模型服务: %w", ErrPrivateAddress)
			}
			if !retry {
				return nil, lastErr
			}
			continue
		}
		if resp.StatusCode/100 == 2 {
			if sid != session {
				reroutes.set(session, sid)
			}
			return resp, nil
		}
		apiErr := readAPIError(resp)
		lastErr = apiErr
		if !apiErr.Retryable() {
			return nil, apiErr
		}
		// OpenCode 按会话编号把同一段对话固定发到同一组服务器（为了提示词缓存）；那组服务器满载时
		// 这段对话会一直失败，换一个会话编号就会分到别的服务器（这一次用不上缓存）。
		if opencode {
			sid = session + "-r" + randomID()[:6]
		}
	}
	return nil, lastErr
}

// reroutes 记下换过会话编号的对话：换到的服务器能用，接下来一段时间都用新编号，免得又撞回满载的那组。
var reroutes = &rerouteMap{m: map[string]reroute{}}

type reroute struct {
	sid string
	at  time.Time
}

type rerouteMap struct {
	mu sync.Mutex
	m  map[string]reroute
}

const rerouteTTL = 30 * time.Minute

func (r *rerouteMap) get(session string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if x, ok := r.m[session]; ok && time.Since(x.at) < rerouteTTL {
		return x.sid
	}
	return session
}

func (r *rerouteMap) set(session, sid string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, x := range r.m {
		if time.Since(x.at) >= rerouteTTL {
			delete(r.m, k)
		}
	}
	r.m[session] = reroute{sid: sid, at: time.Now()}
}

func readAPIError(resp *http.Response) *llm.APIError {
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	e := &llm.APIError{StatusCode: resp.StatusCode}
	var parsed struct {
		Error struct {
			Message string `json:"message"`
			Type    string `json:"type"`
			Code    any    `json:"code"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(b, &parsed) == nil && (parsed.Error.Message != "" || parsed.Message != "") {
		e.Message = parsed.Error.Message
		if e.Message == "" {
			e.Message = parsed.Message
		}
		e.Type = parsed.Error.Type
	} else {
		e.Message = strings.TrimSpace(string(b))
		if e.Message == "" {
			e.Message = http.StatusText(resp.StatusCode)
		}
	}
	return e
}

// ---------- 聊天补全 ----------

// Chat 是 OpenAI 兼容的聊天补全客户端。
type Chat struct {
	client
	cfg config.ModelConfig
}

var _ llm.ChatProvider = (*Chat)(nil)

// NewChat 创建聊天补全客户端。
func NewChat(cfg config.ModelConfig) *Chat {
	return &Chat{client: newClient(cfg.BaseURL, cfg.APIKey, false), cfg: cfg}
}

// NewPublicOnlyChat 创建只能连接公网地址的聊天补全客户端（用于不受信任的用户配置）。
func NewPublicOnlyChat(cfg config.ModelConfig) *Chat {
	return &Chat{client: newClient(cfg.BaseURL, cfg.APIKey, true), cfg: cfg}
}

// Model 实现 llm.ChatProvider。
func (c *Chat) Model() string { return c.cfg.Model }

type chatRequest struct {
	Model           string         `json:"model"`
	PromptCacheKey  string         `json:"prompt_cache_key,omitempty"`
	ReasoningEffort string         `json:"reasoning_effort,omitempty"`
	EnableThinking  *bool          `json:"enable_thinking,omitempty"`
	Thinking        *thinkingParam `json:"thinking,omitempty"`
	ThinkingBudget  int            `json:"thinking_budget,omitempty"`
	Messages        []wireMessage  `json:"messages"`
	Tools           []wireTool     `json:"tools,omitempty"`
	Temperature     *float32       `json:"temperature,omitempty"`
	MaxTokens       int            `json:"max_tokens,omitempty"`
	Stream          bool           `json:"stream,omitempty"`
	StreamOptions   *streamOptions `json:"stream_options,omitempty"`
	ResponseFormat  *respFormat    `json:"response_format,omitempty"`
}

type cacheControl struct {
	Type string `json:"type"`
}

type streamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

type respFormat struct {
	Type string `json:"type"`
}

// wireMessage 是 OpenAI 格式的消息。Content 为字符串，或带图片/缓存标记时为内容块数组。
type wireMessage struct {
	Role             string         `json:"role"`
	Content          any            `json:"content"`
	ReasoningContent string         `json:"reasoning_content,omitempty"`
	ToolCalls        []wireToolCall `json:"tool_calls,omitempty"`
	ToolCallID       string         `json:"tool_call_id,omitempty"`
}

type wirePart struct {
	Type         string        `json:"type"`
	Text         string        `json:"text,omitempty"`
	ImageURL     *imageURL     `json:"image_url,omitempty"`
	CacheControl *cacheControl `json:"cache_control,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

type wireToolCall struct {
	Index    *int         `json:"index,omitempty"`
	ID       string       `json:"id,omitempty"`
	Type     string       `json:"type,omitempty"`
	Function wireFunction `json:"function"`
}

type wireFunction struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments"`
}

type wireTool struct {
	Type     string      `json:"type"`
	Function wireToolDef `json:"function"`
}

type wireToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

func attachCacheBreakpoint(w *wireMessage) {
	bp := &cacheControl{Type: "ephemeral"}
	switch v := w.Content.(type) {
	case string:
		if v == "" {
			return
		}
		w.Content = []wirePart{{Type: "text", Text: v, CacheControl: bp}}
	case []wirePart:
		if len(v) == 0 {
			return
		}
		v[len(v)-1].CacheControl = bp
		w.Content = v
	}
}

func hasWireContent(w wireMessage) bool {
	switch v := w.Content.(type) {
	case string:
		return v != ""
	case []wirePart:
		return len(v) > 0
	}
	return false
}

// wireMessages 转换为 OpenAI 格式。思考过程只在 DeepSeek 格式下回传（DeepSeek 使用工具时要求回传，
// 其他服务可能不接受这个字段）。
func (c *Chat) wireMessages(msgs []llm.Message, cacheBreakpoints bool) []wireMessage {
	out := make([]wireMessage, 0, len(msgs))
	for _, m := range msgs {
		w := wireMessage{Role: m.Role, Content: m.Content, ToolCallID: m.ToolCallID}
		if len(m.Images) > 0 {
			parts := make([]wirePart, 0, len(m.Images)+1)
			if m.Content != "" {
				parts = append(parts, wirePart{Type: "text", Text: m.Content})
			}
			for _, img := range m.Images {
				parts = append(parts, wirePart{Type: "image_url", ImageURL: &imageURL{URL: img.URL}})
			}
			w.Content = parts
		}
		if c.cfg.ThinkingStyle == "deepseek" {
			w.ReasoningContent = m.Reasoning
		}
		for _, tc := range m.ToolCalls {
			w.ToolCalls = append(w.ToolCalls, wireToolCall{ID: tc.ID, Type: "function",
				Function: wireFunction{Name: tc.Name, Arguments: tc.Arguments}})
		}
		out = append(out, w)
	}
	if cacheBreakpoints && len(out) > 0 {
		// 断点 1 放在系统提示词，断点 2 从倒数第 2 条往前找最近一条非空 user/assistant 消息，
		// 避开空 content 的 tool_calls 助手消息和 tool 角色消息。
		attachCacheBreakpoint(&out[0])
		for i := len(out) - 2; i >= 1; i-- {
			if (out[i].Role == llm.RoleUser || out[i].Role == llm.RoleAssistant) && hasWireContent(out[i]) {
				attachCacheBreakpoint(&out[i])
				break
			}
		}
	}
	return out
}

func (c *Chat) build(ctx context.Context, req llm.ChatRequest, stream bool) chatRequest {
	model := req.Model
	if model == "" {
		model = c.cfg.Model
	}
	r := chatRequest{
		Model:       model,
		Messages:    c.wireMessages(req.Messages, supportsCacheControl(c.cfg.BaseURL, model)),
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
		Stream:      stream,
	}
	if isOpenAI(c.cfg.BaseURL) {
		r.PromptCacheKey = c.sessionKey(ctx)
	}
	if r.Temperature == nil {
		t := c.cfg.Temperature
		r.Temperature = &t
	}
	if r.MaxTokens == 0 {
		r.MaxTokens = c.cfg.MaxTokens
	}
	if stream {
		r.StreamOptions = &streamOptions{IncludeUsage: true}
	}
	if req.JSON {
		r.ResponseFormat = &respFormat{Type: "json_object"}
	}
	for _, t := range req.Tools {
		r.Tools = append(r.Tools, wireTool{Type: "function", Function: wireToolDef{Name: t.Name, Description: t.Description, Parameters: llm.CleanSchema(t.Parameters)}})
	}
	c.applyThinking(&r, req.Thinking)
	return r
}

// thinkingParam 是 DeepSeek 的思考开关：{"type": "enabled" | "disabled"}。
type thinkingParam struct {
	Type string `json:"type"`
}

// deepseekEffort 把思考等级映射为 DeepSeek 的 reasoning_effort（只有 low、high、max 三档）。
var deepseekEffort = map[string]string{"low": "low", "medium": "high", "high": "max"}

// thinkingBudget 是 enable_thinking 方式下各等级的思考 token 预算。
var thinkingBudget = map[string]int{"low": 1024, "medium": 4096, "high": 16384}

// applyThinking 按模型配置的思考参数格式开启或关闭思考。
func (c *Chat) applyThinking(r *chatRequest, level string) {
	on := level != "" && level != "off"
	switch c.cfg.ThinkingStyle {
	case "reasoning_effort":
		if on {
			r.ReasoningEffort = level
			// 推理模型通常不接受 temperature，max_tokens 也会被思考占用，交给服务端默认值。
			r.Temperature = nil
			r.MaxTokens = 0
		}
	case "enable_thinking":
		r.EnableThinking = &on
		if on {
			r.ThinkingBudget = thinkingBudget[level]
			if r.MaxTokens > 0 {
				r.MaxTokens += r.ThinkingBudget
			}
		}
	case "deepseek":
		// DeepSeek 默认开启思考，关闭时必须显式传 disabled。思考模式下 temperature 不生效。
		if !on {
			r.Thinking = &thinkingParam{Type: "disabled"}
			return
		}
		r.Thinking = &thinkingParam{Type: "enabled"}
		r.ReasoningEffort = deepseekEffort[level]
		if r.ReasoningEffort == "" {
			r.ReasoningEffort = "high"
		}
		r.Temperature = nil
		r.MaxTokens = 0
	case "model_switch":
		if on && c.cfg.ThinkingModel != "" {
			r.Model = c.cfg.ThinkingModel
			r.Temperature = nil
			r.MaxTokens = 0
		}
	}
}

type respMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	// DeepSeek、通义千问、硅基流动使用 reasoning_content；OpenRouter 等使用 reasoning。
	ReasoningContent string         `json:"reasoning_content"`
	Reasoning        string         `json:"reasoning"`
	ToolCalls        []wireToolCall `json:"tool_calls"`
}

func (m respMessage) reasoning() string {
	if m.ReasoningContent != "" {
		return m.ReasoningContent
	}
	return m.Reasoning
}

type chatResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		Message      respMessage `json:"message"`
		Delta        respMessage `json:"delta"`
		FinishReason *string     `json:"finish_reason"`
	} `json:"choices"`
	Usage *llm.Usage `json:"usage"`
}

// Chat 实现 llm.ChatProvider。
func (c *Chat) Chat(ctx context.Context, req llm.ChatRequest) (*llm.ChatResponse, error) {
	if c.cfg.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.cfg.Timeout)
		defer cancel()
	}
	resp, err := c.do(ctx, "/chat/completions", c.build(ctx, req, false), true)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var out chatResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("解析模型响应: %w", err)
	}
	if len(out.Choices) == 0 {
		return nil, errors.New("模型响应中没有 choices")
	}
	msg := out.Choices[0].Message
	r := &llm.ChatResponse{Content: msg.Content, Reasoning: msg.reasoning(), Model: out.Model}
	for _, tc := range msg.ToolCalls {
		r.ToolCalls = append(r.ToolCalls, llm.ToolCall{ID: tc.ID, Name: tc.Function.Name, Arguments: tc.Function.Arguments})
	}
	if fr := out.Choices[0].FinishReason; fr != nil {
		r.FinishReason = *fr
	}
	if out.Usage != nil {
		r.Usage = *out.Usage
	}
	return r, nil
}

// ChatStream 实现 llm.ChatProvider。流式请求不重试（避免重复输出）。
func (c *Chat) ChatStream(ctx context.Context, req llm.ChatRequest) (llm.ChatStream, error) {
	resp, err := c.do(ctx, "/chat/completions", c.build(ctx, req, true), false)
	if err != nil {
		return nil, err
	}
	return newSSEStream(resp.Body), nil
}

// sseStream 解析 text/event-stream 格式的流式响应。
type sseStream struct {
	body    io.ReadCloser
	scanner *bufio.Scanner
	pending []llm.Chunk
	done    bool
}

func newSSEStream(body io.ReadCloser) *sseStream {
	s := bufio.NewScanner(body)
	s.Buffer(make([]byte, 64<<10), 4<<20)
	return &sseStream{body: body, scanner: s}
}

func (s *sseStream) Recv() (llm.Chunk, error) {
	for {
		if len(s.pending) > 0 {
			c := s.pending[0]
			s.pending = s.pending[1:]
			return c, nil
		}
		if s.done {
			return llm.Chunk{}, io.EOF
		}
		if !s.scanner.Scan() {
			if err := s.scanner.Err(); err != nil {
				return llm.Chunk{}, fmt.Errorf("读取流式响应: %w", err)
			}
			// 部分服务不发送 [DONE]，连接关闭即视为结束。
			s.done = true
			continue
		}
		line := strings.TrimSpace(s.scanner.Text())
		if line == "" || strings.HasPrefix(line, ":") {
			continue
		}
		data, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue // 忽略 event:、id: 等字段
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			s.done = true
			continue
		}
		var ev chatResponse
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			return llm.Chunk{}, fmt.Errorf("解析流式片段: %w", err)
		}
		// 有的服务在流中途以错误对象结束。
		if len(ev.Choices) == 0 && ev.Usage == nil {
			var e struct {
				Error *struct {
					Message string `json:"message"`
					Type    string `json:"type"`
				} `json:"error"`
			}
			if json.Unmarshal([]byte(data), &e) == nil && e.Error != nil {
				return llm.Chunk{}, &llm.APIError{StatusCode: http.StatusOK, Type: e.Error.Type, Message: e.Error.Message}
			}
		}
		for _, ch := range ev.Choices {
			c := llm.Chunk{Delta: ch.Delta.Content, Reasoning: ch.Delta.reasoning(), Model: ev.Model}
			if ch.FinishReason != nil {
				c.FinishReason = *ch.FinishReason
			}
			for i, tc := range ch.Delta.ToolCalls {
				idx := i
				if tc.Index != nil {
					idx = *tc.Index
				}
				c.ToolCalls = append(c.ToolCalls, llm.ToolCallDelta{Index: idx, ID: tc.ID, Name: tc.Function.Name, Arguments: tc.Function.Arguments})
			}
			if c.Delta != "" || c.Reasoning != "" || c.FinishReason != "" || len(c.ToolCalls) > 0 {
				s.pending = append(s.pending, c)
			}
		}
		if ev.Usage != nil {
			s.pending = append(s.pending, llm.Chunk{Usage: ev.Usage, Model: ev.Model})
		}
	}
}

func (s *sseStream) Close() error { return s.body.Close() }

// ---------- 向量化 ----------

// Embedding 是 OpenAI 兼容的向量化客户端。
type Embedding struct {
	client
	cfg config.EmbeddingConfig
}

var _ llm.EmbeddingProvider = (*Embedding)(nil)

// NewEmbedding 创建向量化客户端。
func NewEmbedding(cfg config.EmbeddingConfig) *Embedding {
	return &Embedding{client: newClient(cfg.BaseURL, cfg.APIKey, false), cfg: cfg}
}

// Model 实现 llm.EmbeddingProvider。
func (e *Embedding) Model() string { return e.cfg.Model }

type embeddingRequest struct {
	Model          string   `json:"model"`
	Input          []string `json:"input"`
	Dimensions     int      `json:"dimensions,omitempty"`
	EncodingFormat string   `json:"encoding_format"`
}

type embeddingResponse struct {
	Data []struct {
		Index     int       `json:"index"`
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
}

// Embed 实现 llm.EmbeddingProvider，按 batch_size 分批请求。
func (e *Embedding) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	batch := e.cfg.BatchSize
	if batch <= 0 {
		batch = 32
	}
	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += batch {
		end := min(start+batch, len(texts))
		vecs, err := e.embedBatch(ctx, texts[start:end])
		if err != nil {
			return nil, err
		}
		out = append(out, vecs...)
	}
	return out, nil
}

func (e *Embedding) embedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if e.cfg.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.cfg.Timeout)
		defer cancel()
	}
	resp, err := e.do(ctx, "/embeddings", embeddingRequest{
		Model: e.cfg.Model, Input: texts, Dimensions: e.cfg.Dim, EncodingFormat: "float",
	}, true)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var r embeddingResponse
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
		return nil, fmt.Errorf("解析向量响应: %w", err)
	}
	if len(r.Data) != len(texts) {
		return nil, fmt.Errorf("向量数量不匹配：请求 %d 条，返回 %d 条", len(texts), len(r.Data))
	}
	out := make([][]float32, len(texts))
	for _, d := range r.Data {
		if d.Index < 0 || d.Index >= len(texts) || out[d.Index] != nil {
			return nil, fmt.Errorf("向量响应中的 index %d 无效", d.Index)
		}
		if len(d.Embedding) == 0 {
			return nil, fmt.Errorf("第 %d 条向量为空", d.Index)
		}
		out[d.Index] = d.Embedding
	}
	return out, nil
}
