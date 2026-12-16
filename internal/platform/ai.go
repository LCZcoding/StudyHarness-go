package platform

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

type Client struct {
	BaseURL         string
	APIKey          string
	Model           string
	EmbeddingURL    string
	EmbeddingKey    string
	EmbeddingModel  string
	EmbeddingDims   int
	HTTP            *http.Client
	userDeepSeekKey bool
}

type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ImageURL   string     `json:"-"`
}

func (m Message) MarshalJSON() ([]byte, error) {
	type messageJSON Message
	if m.ImageURL == "" {
		return json.Marshal(messageJSON(m))
	}
	return json.Marshal(struct {
		messageJSON
		Content []map[string]any `json:"content"`
	}{messageJSON(m), []map[string]any{
		{"type": "text", "text": m.Content},
		{"type": "image_url", "image_url": map[string]string{"url": m.ImageURL}},
	}})
}

type Tool struct {
	Name        string
	Description string
	Parameters  map[string]any
	Run         func(context.Context, json.RawMessage) (string, error)
}

type Request struct {
	Messages       []Message
	Tools          []Tool
	DeepSeekWeb    bool
	MaxToolTurns   int
	OnToolStart    func(string, json.RawMessage)
	OnToolEnd      func(string, string, error)
	DoneUsingTools func() bool
}

type Response struct {
	LengthLimited    bool
	Text             string
	Streamed         bool
	FirstToken       *time.Duration
	PromptTokens     *int
	CompletionTokens *int
}

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type wireChoice struct {
	Message Message `json:"message"`
	Delta   struct {
		Content string `json:"content"`
		Tools   []struct {
			Index int `json:"index"`
			toolCall
		} `json:"tool_calls"`
	} `json:"delta"`
	FinishReason string `json:"finish_reason"`
}

type modelEnvelope struct {
	Choices []wireChoice `json:"choices"`
	Usage   struct {
		Prompt     *int `json:"prompt_tokens"`
		Completion *int `json:"completion_tokens"`
	} `json:"usage"`
	Error json.RawMessage `json:"error"`
}

type ProviderError struct {
	Status int
}

func (e *ProviderError) Error() string {
	if e.Status == 0 {
		return "model provider returned an error"
	}
	return fmt.Sprintf("model provider returned HTTP %d", e.Status)
}

func (c *Client) Complete(ctx context.Context, req Request) (Response, error) {
	return c.chat(ctx, req, nil)
}

func (c *Client) Stream(ctx context.Context, req Request, onText func(string) error) (Response, error) {
	if onText == nil {
		onText = func(string) error { return nil }
	}
	return c.chat(ctx, req, onText)
}

func (c *Client) chat(ctx context.Context, req Request, onText func(string) error) (Response, error) {
	streamed := onText != nil
	result := Response{Streamed: streamed}
	begin := time.Now()
	emit := func(piece string) error {
		if piece == "" {
			return nil
		}
		if result.FirstToken == nil {
			elapsed := time.Since(begin)
			result.FirstToken = &elapsed
		}
		return onText(piece)
	}
	if c == nil || c.Model == "" {
		return result, errors.New("chat model is not configured")
	}
	messages := append([]Message(nil), req.Messages...)
	definitions := make([]map[string]any, 0, len(req.Tools))
	tools := make(map[string]Tool, len(req.Tools))
	for _, tool := range req.Tools {
		tools[tool.Name] = tool
		definitions = append(definitions, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name": tool.Name, "description": tool.Description, "parameters": tool.Parameters,
			},
		})
	}
	limit := req.MaxToolTurns
	if limit <= 0 {
		limit = 8
	}
	var fullText strings.Builder
	for step := 0; step <= limit; step++ {
		body := map[string]any{"model": c.Model, "messages": messages, "stream": streamed}
		if c.userDeepSeekKey {
			body["thinking"] = map[string]string{"type": "disabled"}
		}
		toolsActive := len(definitions) > 0 && step < limit && (req.DoneUsingTools == nil || !req.DoneUsingTools())
		if toolsActive {
			body["tools"] = definitions
		}
		if c.userDeepSeekKey && req.DeepSeekWeb {
			body["tools"] = []map[string]string{
				{"type": "deepseek_web_search", "name": "deepseek_web_search"},
				{"type": "deepseek_read_url", "name": "deepseek_read_url"},
			}
		}
		httpResp, err := c.post(ctx, "/chat/completions", body)
		if err != nil {
			return result, err
		}
		var reply Message
		if streamed {
			reply, err = readModelStream(httpResp.Body, emit)
		} else {
			var payload modelEnvelope
			err = readJSON(httpResp.Body, &payload)
			switch {
			case err != nil:
			case hasProviderError(payload.Error):
				err = &ProviderError{}
			case len(payload.Choices) == 0:
				err = errors.New("model response has no choices")
			default:
				reply = payload.Choices[0].Message
				result.LengthLimited = payload.Choices[0].FinishReason == "length"
				addUsage(&result.PromptTokens, payload.Usage.Prompt)
				addUsage(&result.CompletionTokens, payload.Usage.Completion)
			}
		}
		if closeErr := httpResp.Body.Close(); err == nil {
			err = closeErr
		}
		fullText.WriteString(reply.Content)
		result.Text = fullText.String()
		if err != nil || len(reply.ToolCalls) == 0 {
			return result, err
		}
		if !toolsActive {
			return result, errors.New("model called tools outside an allowed turn")
		}
		reply.Role = "assistant"
		messages = append(messages, reply)
		for _, call := range reply.ToolCalls {
			if err := ctx.Err(); err != nil {
				return result, err
			}
			name, args := call.Function.Name, json.RawMessage(call.Function.Arguments)
			if len(args) == 0 {
				args = json.RawMessage("{}")
			}
			if req.OnToolStart != nil {
				req.OnToolStart(name, args)
			}
			var output string
			var toolErr error
			if tool, ok := tools[name]; ok && tool.Run != nil {
				output, toolErr = tool.Run(ctx, args)
			} else {
				toolErr = errors.New("tool is unavailable")
			}
			if toolErr != nil {
				output = "工具执行失败: " + toolErr.Error()
			}
			if req.OnToolEnd != nil {
				req.OnToolEnd(name, output, toolErr)
			}
			messages = append(messages, Message{Role: "tool", Content: output, ToolCallID: call.ID})
		}
	}
	return result, errors.New("model exceeded the tool call limit")
}

func addUsage(total **int, newValue *int) {
	if newValue == nil {
		return
	}
	if *total == nil {
		value := *newValue
		*total = &value
	} else {
		**total += *newValue
	}
}

func hasProviderError(raw json.RawMessage) bool {
	return len(raw) > 0 && string(raw) != "null"
}

func readModelStream(body io.Reader, emit func(string) error) (Message, error) {
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 4096), 2<<20)
	var text strings.Builder
	var data []string
	calls := make(map[int]toolCall)
	finished := false
	consume := func() error {
		if len(data) == 0 {
			return nil
		}
		frame := strings.Join(data, "\n")
		data = data[:0]
		if frame == "[DONE]" {
			finished = true
			return nil
		}
		var payload modelEnvelope
		if err := json.Unmarshal([]byte(frame), &payload); err != nil {
			return fmt.Errorf("invalid model stream: %w", err)
		}
		if hasProviderError(payload.Error) {
			return &ProviderError{}
		}
		if len(payload.Choices) == 0 {
			return nil
		}
		choice := payload.Choices[0]
		if choice.FinishReason != "" {
			finished = true
		}
		text.WriteString(choice.Delta.Content)
		if err := emit(choice.Delta.Content); err != nil {
			return err
		}
		for _, part := range choice.Delta.Tools {
			call := calls[part.Index]
			if part.ID != "" {
				call.ID = part.ID
			}
			if part.Type != "" {
				call.Type = part.Type
			}
			call.Function.Name += part.Function.Name
			call.Function.Arguments += part.Function.Arguments
			calls[part.Index] = call
		}
		return nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case line == "":
			if err := consume(); err != nil {
				return Message{Content: text.String()}, err
			}
		case strings.HasPrefix(line, "data:"):
			data = append(data, strings.TrimPrefix(line[5:], " "))
		}
	}
	reply := Message{Role: "assistant", Content: text.String()}
	if err := scanner.Err(); err != nil {
		return reply, err
	}
	if err := consume(); err != nil {
		return reply, err
	}
	reply.Content = text.String()
	if !finished {
		return reply, io.ErrUnexpectedEOF
	}
	indices := make([]int, 0, len(calls))
	for index := range calls {
		indices = append(indices, index)
	}
	sort.Ints(indices)
	for _, index := range indices {
		call := calls[index]
		if call.Type == "" {
			call.Type = "function"
		}
		reply.ToolCalls = append(reply.ToolCalls, call)
	}
	return reply, nil
}

func (c *Client) Embed(ctx context.Context, texts []string) ([][]float64, error) {
	if len(texts) == 0 {
		return [][]float64{}, nil
	}
	if c == nil || c.EmbeddingModel == "" {
		return nil, errors.New("embedding model is not configured")
	}
	req := map[string]any{"model": c.EmbeddingModel, "input": texts}
	if c.EmbeddingDims > 0 {
		req["dimensions"] = c.EmbeddingDims
	}
	embeddingClient := *c
	if c.EmbeddingURL != "" {
		embeddingClient.BaseURL = c.EmbeddingURL
		embeddingClient.APIKey = c.EmbeddingKey
	}
	resp, err := embeddingClient.post(ctx, "/embeddings", req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var payload struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float64 `json:"embedding"`
		} `json:"data"`
		Error json.RawMessage `json:"error"`
	}
	if err := readJSON(resp.Body, &payload); err != nil {
		return nil, err
	}
	if hasProviderError(payload.Error) {
		return nil, &ProviderError{}
	}
	if len(payload.Data) != len(texts) {
		return nil, errors.New("model returned the wrong number of embeddings")
	}
	vectors := make([][]float64, len(texts))
	for _, item := range payload.Data {
		if item.Index < 0 || item.Index >= len(vectors) || vectors[item.Index] != nil || len(item.Embedding) == 0 {
			return nil, errors.New("model returned invalid embeddings")
		}
		vectors[item.Index] = item.Embedding
	}
	return vectors, nil
}

func readJSON(body io.Reader, out any) error {
	return json.NewDecoder(io.LimitReader(body, 16<<20)).Decode(out)
}

func (c *Client) post(ctx context.Context, path string, payload any) (*http.Response, error) {
	base, err := url.Parse(c.BaseURL)
	if err != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") {
		return nil, errors.New("invalid model API base URL")
	}
	base.Path = strings.TrimRight(base.Path, "/") + path
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base.String(), bytes.NewReader(encoded))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 180 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		resp.Body.Close()
		if c.userDeepSeekKey {
			return nil, deepSeekAccessError(resp.StatusCode)
		}
		return nil, &ProviderError{Status: resp.StatusCode}
	}
	return resp, nil
}
