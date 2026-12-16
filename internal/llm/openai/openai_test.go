package openai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HugehardJiang/buugoo/internal/config"
	"github.com/HugehardJiang/buugoo/internal/llm"
	"github.com/HugehardJiang/buugoo/internal/netguard"
)

func chatCfg(url string) config.ModelConfig {
	return config.ModelConfig{BaseURL: url + "/v1/", APIKey: "k", Model: "m", Temperature: 0.5, MaxTokens: 100, Timeout: 5 * time.Second}
}

func TestChat(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer k" {
			t.Errorf("unexpected request %s %s", r.URL.Path, r.Header.Get("Authorization"))
		}
		var req chatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Model != "m" || *req.Temperature != 0.5 || req.MaxTokens != 100 || req.ResponseFormat == nil {
			t.Errorf("默认值未生效: %+v", req)
		}
		fmt.Fprint(w, `{"model":"m","choices":[{"message":{"role":"assistant","content":"你好"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":2}}`)
	}))
	defer srv.Close()
	resp, err := NewChat(chatCfg(srv.URL)).Chat(context.Background(), llm.ChatRequest{JSON: true, Messages: []llm.Message{{Role: "user", Content: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "你好" || resp.Usage.Total() != 5 || resp.FinishReason != "stop" {
		t.Fatalf("resp=%+v", resp)
	}
}

func TestChatRetryAndErrors(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":{"message":"slow down","type":"rate_limit"}}`)
		default:
			fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"}}]}`)
		}
	}))
	defer srv.Close()
	c := NewChat(chatCfg(srv.URL))
	c.sleep = func(context.Context, time.Duration) error { return nil }
	resp, err := c.Chat(context.Background(), llm.ChatRequest{})
	if err != nil || resp.Content != "ok" || calls.Load() != 2 {
		t.Fatalf("resp=%v err=%v calls=%d", resp, err, calls.Load())
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error":{"message":"invalid key","type":"auth"}}`)
	}))
	defer bad.Close()
	_, err = NewChat(chatCfg(bad.URL)).Chat(context.Background(), llm.ChatRequest{})
	var apiErr *llm.APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 401 || apiErr.Message != "invalid key" {
		t.Fatalf("err=%v", err)
	}

	noKey := chatCfg(bad.URL)
	noKey.APIKey = ""
	if _, err := NewChat(noKey).Chat(context.Background(), llm.ChatRequest{}); !errors.Is(err, llm.ErrNotConfigured) {
		t.Fatalf("缺少 key 应返回 ErrNotConfigured: %v", err)
	}
}

func TestChatStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if !req.Stream || req.StreamOptions == nil || !req.StreamOptions.IncludeUsage {
			t.Errorf("流式参数错误: %+v", req)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, line := range []string{
			`: keep-alive`,
			`data: {"model":"m","choices":[{"delta":{"role":"assistant","content":""}}]}`,
			`data: {"model":"m","choices":[{"delta":{"content":"你"}}]}`,
			`data:{"model":"m","choices":[{"delta":{"content":"好"},"finish_reason":"stop"}]}`,
			`data: {"model":"m","choices":[],"usage":{"prompt_tokens":4,"completion_tokens":2}}`,
			`data: [DONE]`,
		} {
			fmt.Fprintf(w, "%s\n\n", line)
			w.(http.Flusher).Flush()
		}
	}))
	defer srv.Close()
	st, err := NewChat(chatCfg(srv.URL)).ChatStream(context.Background(), llm.ChatRequest{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var text strings.Builder
	var usage *llm.Usage
	var finish string
	for {
		c, err := st.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		text.WriteString(c.Delta)
		if c.Usage != nil {
			usage = c.Usage
		}
		if c.FinishReason != "" {
			finish = c.FinishReason
		}
	}
	if text.String() != "你好" || usage == nil || usage.Total() != 6 || finish != "stop" {
		t.Fatalf("text=%q usage=%v finish=%q", text.String(), usage, finish)
	}
}

func TestChatStreamErrorEvent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"a\"}}]}\n\ndata: {\"error\":{\"message\":\"boom\"}}\n\n")
	}))
	defer srv.Close()
	st, err := NewChat(chatCfg(srv.URL)).ChatStream(context.Background(), llm.ChatRequest{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if c, err := st.Recv(); err != nil || c.Delta != "a" {
		t.Fatalf("c=%v err=%v", c, err)
	}
	var apiErr *llm.APIError
	if _, err := st.Recv(); !errors.As(err, &apiErr) || apiErr.Message != "boom" {
		t.Fatalf("应解析流中的错误: %v", err)
	}
}

func TestEmbeddingBatches(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req embeddingRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		if req.Model != "bge" || req.Dimensions != 3 || req.EncodingFormat != "float" {
			t.Errorf("req=%+v", req)
		}
		type item struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		}
		var data []item
		// 倒序返回，验证按 index 还原顺序。
		for i := len(req.Input) - 1; i >= 0; i-- {
			data = append(data, item{i, []float32{float32(len(req.Input[i])), 0, 1}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer srv.Close()
	e := NewEmbedding(config.EmbeddingConfig{BaseURL: srv.URL, APIKey: "k", Model: "bge", Dim: 3, BatchSize: 2, Timeout: time.Second})
	vecs, err := e.Embed(context.Background(), []string{"a", "bb", "ccc"})
	if err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || len(vecs) != 3 || vecs[0][0] != 1 || vecs[2][0] != 3 {
		t.Fatalf("calls=%d vecs=%v", calls.Load(), vecs)
	}
}

func TestThinkingStyles(t *testing.T) {
	base := chatCfg("http://x")
	cases := []struct {
		style, level string
		check        func(r chatRequest) bool
	}{
		{"reasoning_effort", "high", func(r chatRequest) bool {
			return r.ReasoningEffort == "high" && r.Temperature == nil && r.MaxTokens == 0
		}},
		{"reasoning_effort", "off", func(r chatRequest) bool { return r.ReasoningEffort == "" && r.Temperature != nil && r.MaxTokens == 100 }},
		{"enable_thinking", "medium", func(r chatRequest) bool {
			return r.EnableThinking != nil && *r.EnableThinking && r.ThinkingBudget == 4096 && r.MaxTokens == 100+4096
		}},
		{"enable_thinking", "off", func(r chatRequest) bool {
			return r.EnableThinking != nil && !*r.EnableThinking && r.ThinkingBudget == 0
		}},
		{"model_switch", "low", func(r chatRequest) bool { return r.Model == "reasoner" && r.Temperature == nil }},
		{"model_switch", "off", func(r chatRequest) bool { return r.Model == "m" }},
		{"deepseek", "off", func(r chatRequest) bool {
			return r.Thinking != nil && r.Thinking.Type == "disabled" && r.ReasoningEffort == "" && r.Temperature != nil
		}},
		{"deepseek", "", func(r chatRequest) bool { return r.Thinking != nil && r.Thinking.Type == "disabled" }},
		{"deepseek", "low", func(r chatRequest) bool {
			return r.Thinking.Type == "enabled" && r.ReasoningEffort == "low" && r.Temperature == nil && r.MaxTokens == 0
		}},
		{"deepseek", "medium", func(r chatRequest) bool { return r.ReasoningEffort == "high" }},
		{"deepseek", "high", func(r chatRequest) bool { return r.ReasoningEffort == "max" }},
		{"none", "high", func(r chatRequest) bool { return r.Model == "m" && r.ReasoningEffort == "" && r.EnableThinking == nil }},
	}
	for _, tc := range cases {
		cfg := base
		cfg.ThinkingStyle, cfg.ThinkingModel = tc.style, "reasoner"
		r := NewChat(cfg).build(context.Background(), llm.ChatRequest{Thinking: tc.level}, true)
		if !tc.check(r) {
			t.Errorf("%s/%s: %+v", tc.style, tc.level, r)
		}
	}
}

func TestStreamReasoning(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"先想\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"reasoning\":\"一想\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"答案\"}}]}\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	st, err := NewChat(chatCfg(srv.URL)).ChatStream(context.Background(), llm.ChatRequest{})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var reasoning, content string
	for {
		c, err := st.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		reasoning += c.Reasoning
		content += c.Delta
	}
	if reasoning != "先想一想" || content != "答案" {
		t.Fatalf("reasoning=%q content=%q", reasoning, content)
	}
}

func TestPublicOnlyBlocksPrivateAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("受限客户端不应连到本机")
	}))
	defer srv.Close()
	c := NewPublicOnlyChat(config.ModelConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"})
	_, err := c.Chat(context.Background(), llm.ChatRequest{Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}}})
	if !errors.Is(err, ErrPrivateAddress) {
		t.Fatalf("应拒绝连接本机地址: %v", err)
	}
	for _, addr := range []string{"10.0.0.1:80", "192.168.1.1:443", "169.254.169.254:80", "[::1]:80", "100.64.0.1:80", "0.0.0.0:80", "[::ffff:127.0.0.1]:80"} {
		if netguard.DenyPrivate("tcp", addr, nil) == nil {
			t.Errorf("%s 应被拒绝", addr)
		}
	}
	if err := netguard.DenyPrivate("tcp", "1.1.1.1:443", nil); err != nil {
		t.Errorf("公网地址应允许: %v", err)
	}
}

func TestWireMessagesAndToolStream(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		fmt.Fprint(w, `data: {"choices":[{"delta":{"reasoning_content":"查一下","tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"web_","arguments":"{\"q"}}]}}]}`+"\n\n")
		fmt.Fprint(w, `data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"search","arguments":"\":1}"}}]},"finish_reason":"tool_calls"}]}`+"\n\ndata: [DONE]\n\n")
	}))
	defer srv.Close()
	cfg := chatCfg(srv.URL)
	cfg.ThinkingStyle = "deepseek"
	st, err := NewChat(cfg).ChatStream(context.Background(), llm.ChatRequest{
		Messages: []llm.Message{
			{Role: llm.RoleUser, Content: "看图", Images: []llm.Image{{Name: "a.png", URL: "data:image/png;base64,AA"}}},
			{Role: llm.RoleAssistant, Reasoning: "想过", ToolCalls: []llm.ToolCall{{ID: "c0", Name: "run_python", Arguments: "{}"}}},
			{Role: llm.RoleTool, ToolCallID: "c0", Content: "42"},
		},
		Tools: []llm.Tool{{Name: "web_search", Description: "搜索", Parameters: map[string]any{"type": "object"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var b llm.ToolCallBuilder
	var finish string
	for {
		c, err := st.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		b.Add(c.ToolCalls)
		if c.FinishReason != "" {
			finish = c.FinishReason
		}
	}
	st.Close()
	calls := b.Calls()
	if finish != "tool_calls" || len(calls) != 1 || calls[0].ID != "call_1" || calls[0].Name != "web_search" || calls[0].Arguments != `{"q":1}` {
		t.Fatalf("finish=%q calls=%+v", finish, calls)
	}
	raw, _ := json.Marshal(got)
	s := string(raw)
	for _, want := range []string{`"type":"image_url"`, `"url":"data:image/png;base64,AA"`, `"text":"看图"`,
		`"reasoning_content":"想过"`, `"tool_call_id":"c0"`, `"name":"run_python"`, `"tools":[{"function":{"description":"搜索"`} {
		if !strings.Contains(s, want) {
			t.Errorf("请求中缺少 %s: %s", want, s)
		}
	}
}

func TestUserAgentAndSessionHeader(t *testing.T) {
	var ua, sid string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua, sid = r.Header.Get("User-Agent"), r.Header.Get("x-opencode-session")
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"hi"}}]}`)
	}))
	defer srv.Close()
	ctx := llm.WithSession(context.Background(), "buugoo-1-2")
	if _, err := NewChat(chatCfg(srv.URL)).Chat(ctx, llm.ChatRequest{Messages: []llm.Message{{Role: "user", Content: "hi"}}}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(ua, "buugoo/") || sid != "" {
		t.Fatalf("ua=%q sid=%q（不是 OpenCode 时不带会话编号）", ua, sid)
	}
	if !isOpenCode("https://opencode.ai/inference/go/openai/v1") || isOpenCode(srv.URL) {
		t.Fatal("isOpenCode")
	}
	// OpenCode：有对话编号用对话编号，没有（测试连接、后台任务）时也要带一个固定的。
	var got []string
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("x-opencode-session"))
		fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"hi"}}]}`)
	}))
	defer srv2.Close()
	oc := newClient("https://opencode.ai/inference/go/openai/v1", "k", false)
	oc.http = &http.Client{Transport: rewrite{srv2.URL}}
	for _, cx := range []context.Context{context.Background(), context.Background(), llm.WithSession(context.Background(), "buugoo-1-2")} {
		resp, err := oc.do(cx, "/chat/completions", map[string]any{"model": "m"}, false)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	if len(got) != 3 || got[0] == "" || got[0] != got[1] || got[2] != "buugoo-1-2" {
		t.Fatalf("sessions %q", got)
	}
}

// rewrite 把请求转到测试服务器（保留原来的地址判断）。
type rewrite struct{ target string }

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	u, _ := url.Parse(r.target)
	req.URL.Scheme, req.URL.Host = u.Scheme, u.Host
	return http.DefaultTransport.RoundTrip(req)
}

// OpenCode 某组服务器满载（429 prefill_cap_refused）时：换会话编号重试，成功后这段对话接着用新编号；
// 流式请求也会重试（还没收到内容）；400 这种不重试。
func TestOpenCodeReroute(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sid := r.Header.Get("x-opencode-session")
		got = append(got, sid)
		switch {
		case strings.Contains(sid, "bad"):
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":{"message":"bad"}}`)
		case sid == "buugoo-9-9" || sid == "buugoo-9-8":
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"error":{"message":"Upstream request failed: [prefill_cap_refused] the cell is at capacity","type":"server_error"}}`)
		default:
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"hi"}}]}`)
		}
	}))
	defer srv.Close()
	oc := newClient("https://opencode.ai/inference/go/openai/v1", "k", false)
	oc.http = &http.Client{Transport: rewrite{srv.URL}}
	oc.sleep = func(context.Context, time.Duration) error { return nil }
	ctx := llm.WithSession(context.Background(), "buugoo-9-9")
	resp, err := oc.do(ctx, "/chat/completions", map[string]any{"model": "m"}, false)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(got) != 2 || got[0] != "buugoo-9-9" || !strings.HasPrefix(got[1], "buugoo-9-9-r") {
		t.Fatalf("应换编号重试：%q", got)
	}
	// 同一段对话的下一个请求直接用换过的编号。
	resp, err = oc.do(ctx, "/chat/completions", map[string]any{"model": "m"}, false)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if len(got) != 3 || got[2] != got[1] {
		t.Fatalf("应记住新编号：%q", got)
	}
	// 流式请求遇到 429 也会重试。
	got = nil
	c := NewChat(chatCfg("https://opencode.ai/inference/go/openai/v1"))
	c.http = &http.Client{Transport: rewrite{srv.URL}}
	c.sleep = func(context.Context, time.Duration) error { return nil }
	if _, err := c.ChatStream(llm.WithSession(context.Background(), "buugoo-9-8"), llm.ChatRequest{}); err != nil || len(got) != 2 {
		t.Fatalf("流式请求应重试：%v %q", err, got)
	}
	// 400 不重试。
	got = nil
	if _, err := oc.do(llm.WithSession(context.Background(), "bad"), "/chat/completions", map[string]any{}, false); err == nil || len(got) != 1 {
		t.Fatalf("400 不应重试：%v %q", err, got)
	}
}

func TestPromptCacheKeyAndBreakpoints(t *testing.T) {
	// 1. OpenAI 官方端点应附带 prompt_cache_key（优先取 WithSession 中的会话标识）。
	openaiChat := NewChat(chatCfg("https://api.openai.com"))
	ctx := llm.WithSession(context.Background(), "conv-42")
	req := openaiChat.build(ctx, llm.ChatRequest{
		Model: "gpt-4o",
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "system"},
			{Role: llm.RoleUser, Content: "hi"},
		},
	}, false)
	if req.PromptCacheKey != "conv-42" {
		t.Fatalf("OpenAI prompt_cache_key=%q want conv-42", req.PromptCacheKey)
	}
	if s, ok := req.Messages[0].Content.(string); !ok || s != "system" {
		t.Fatalf("OpenAI 不应插入 Anthropic cache_control：%T", req.Messages[0].Content)
	}

	// 2. 非 OpenAI 端点（如 DeepSeek）不应下发 prompt_cache_key 或 cache_control。
	dsChat := NewChat(chatCfg("https://api.deepseek.com"))
	dsReq := dsChat.build(ctx, llm.ChatRequest{
		Model: "deepseek-chat",
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "system"},
			{Role: llm.RoleUser, Content: "hi"},
		},
	}, false)
	if dsReq.PromptCacheKey != "" {
		t.Fatalf("非 OpenAI 不应下发 prompt_cache_key: %q", dsReq.PromptCacheKey)
	}
	if _, ok := dsReq.Messages[0].Content.(string); !ok {
		t.Fatalf("非 Claude 不应改写为 parts 数组: %T", dsReq.Messages[0].Content)
	}

	// 3. OpenRouter Claude 与 Anthropic 端点应注入 cache_control 断点，并跳过末尾空的 tool_calls/tool 消息。
	for _, tc := range []struct {
		name    string
		baseURL string
		model   string
	}{
		{"openrouter-claude", "https://openrouter.ai/api", "anthropic/claude-sonnet-4"},
		{"anthropic", "https://api.anthropic.com", "claude-3-7-sonnet"},
	} {
		cc := NewChat(chatCfg(tc.baseURL))
		built := cc.build(ctx, llm.ChatRequest{
			Model: tc.model,
			Messages: []llm.Message{
				{Role: llm.RoleSystem, Content: "system"},
				{Role: llm.RoleUser, Content: "查一下"},
				{Role: llm.RoleAssistant, Content: "", ToolCalls: []llm.ToolCall{{ID: "t1", Name: "fn", Arguments: "{}"}}},
				{Role: llm.RoleTool, Content: "tool out", ToolCallID: "t1"},
			},
		}, false)
		if built.PromptCacheKey != "" {
			t.Fatalf("%s 不应下发 prompt_cache_key", tc.name)
		}
		p0, ok0 := built.Messages[0].Content.([]wirePart)
		if !ok0 || len(p0) != 1 || p0[0].CacheControl == nil || p0[0].CacheControl.Type != "ephemeral" {
			t.Fatalf("%s messages[0] 断点异常: %+v", tc.name, built.Messages[0].Content)
		}
		// 倒数第 2 条助手消息 content 为空，断点应向前落到最后一条非空 user/assistant 消息（索引 1）。
		p1, ok1 := built.Messages[1].Content.([]wirePart)
		if !ok1 || len(p1) != 1 || p1[0].CacheControl == nil || p1[0].CacheControl.Type != "ephemeral" {
			t.Fatalf("%s messages[1] 断点异常: %+v", tc.name, built.Messages[1].Content)
		}
		if _, ok := built.Messages[2].Content.(string); !ok {
			t.Fatalf("%s 空助手消息不应被改为 parts 数组: %+v", tc.name, built.Messages[2].Content)
		}
		if _, ok := built.Messages[3].Content.(string); !ok {
			t.Fatalf("%s tool 消息不应加断点: %+v", tc.name, built.Messages[3].Content)
		}
	}
}
