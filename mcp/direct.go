// Starry Quant Lab, modified 2026-12-29. GNU AGPL-3.0.
package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"nofx/security"
	"strings"
)

const (
	ProviderDirectChat      = "directchat"
	ProviderDirectResponses = "directresponses"
	ProviderDirectAnthropic = "directanthropic"
)

var directPaths = map[string]string{ProviderDirectChat: "/chat/completions", ProviderDirectResponses: "/responses", ProviderDirectAnthropic: "/messages"}

func init() {
	for name := range directPaths {
		RegisterProvider(name, func(opts ...ClientOption) AIClient {
			cfg := DefaultConfig()
			for _, o := range opts {
				o(cfg)
			}
			cfg.Provider = name
			return &directClient{Client: &Client{Provider: name, BaseURL: cfg.BaseURL, Model: cfg.Model, APIKey: cfg.APIKey, MaxTokens: cfg.MaxTokens, HTTPClient: cfg.HTTPClient, Cfg: cfg, Log: cfg.Logger}}
		})
	}
}

// Use the shared safe HTTP transport, never the default provider, gateway or retry paths.
type directClient struct{ *Client }

func (c *directClient) SetAPIKey(key, base, model string) {
	c.APIKey = strings.TrimSpace(key)
	c.BaseURL = strings.TrimRight(strings.TrimSpace(base), "/")
	c.Model = strings.TrimSpace(model)
}
func (c *directClient) CallWithMessages(system, user string) (string, error) {
	return c.CallWithContext(context.Background(), system, user)
}
func (c *directClient) CallWithContext(ctx context.Context, system, user string) (string, error) {
	return c.CallWithRequest(&Request{Ctx: ctx, Messages: directSeed(system, user)})
}
func directSeed(system, user string) []Message {
	if system == "" {
		return []Message{NewUserMessage(user)}
	}
	return []Message{NewSystemMessage(system), NewUserMessage(user)}
}
func (c *directClient) CallWithRequest(r *Request) (string, error) {
	out, e := c.CallWithRequestFull(r)
	if e != nil {
		return "", e
	}
	if len(out.ToolCalls) > 0 {
		return "", errors.New("unexpected model tool request")
	}
	return out.Content, nil
}

// A single buffered callback keeps all providers on the same validation path.
func (c *directClient) CallWithRequestStream(r *Request, f func(string)) (string, error) {
	s, e := c.CallWithRequest(r)
	if e == nil && f != nil {
		f(s)
	}
	return s, e
}

type directMap = map[string]any

func (c *directClient) payload(r *Request) (directMap, error) {
	if r == nil || len(r.Messages) == 0 {
		return nil, errors.New("missing prompt")
	}
	body := directMap{"model": c.Model}
	if r.Temperature != nil {
		body["temperature"] = *r.Temperature
	}
	if r.TopP != nil {
		body["top_p"] = *r.TopP
	}
	if c.Provider == ProviderDirectChat {
		body["messages"] = r.Messages
		if r.MaxTokens != nil {
			body["max_tokens"] = *r.MaxTokens
		}
		if len(r.Tools) > 0 {
			body["tools"] = r.Tools
			if r.ToolChoice != "" {
				body["tool_choice"] = r.ToolChoice
			}
		}
		return body, nil
	}
	anthropic := c.Provider == ProviderDirectAnthropic
	var system []string
	var messages []directMap
	for _, m := range r.Messages {
		if m.Role == "system" {
			system = append(system, m.Content)
			continue
		}
		if m.Role == "tool" {
			if anthropic {
				block := directMap{"type": "tool_result", "tool_use_id": m.ToolCallID, "content": m.Content}
				// All parallel results must occupy one user message immediately after tool_use.
				if n := len(messages); n > 0 && messages[n-1]["role"] == "user" {
					if a, ok := messages[n-1]["content"].([]directMap); ok {
						messages[n-1]["content"] = append(a, block)
						continue
					}
				}
				messages = append(messages, directMap{"role": "user", "content": []directMap{block}})
			} else {
				messages = append(messages, directMap{"type": "function_call_output", "call_id": m.ToolCallID, "output": m.Content})
			}
			continue
		}
		if len(m.ToolCalls) == 0 {
			messages = append(messages, directMap{"role": m.Role, "content": m.Content})
			continue
		}
		var blocks []directMap
		if m.Content != "" {
			if anthropic {
				blocks = append(blocks, directMap{"type": "text", "text": m.Content})
			} else {
				messages = append(messages, directMap{"role": "assistant", "content": m.Content})
			}
		}
		for _, t := range m.ToolCalls {
			if anthropic {
				blocks = append(blocks, directMap{"type": "tool_use", "id": t.ID, "name": t.Function.Name, "input": json.RawMessage(t.Function.Arguments)})
			} else {
				messages = append(messages, directMap{"type": "function_call", "call_id": t.ID, "name": t.Function.Name, "arguments": t.Function.Arguments})
			}
		}
		if anthropic {
			messages = append(messages, directMap{"role": "assistant", "content": blocks})
		}
	}
	if anthropic {
		body["messages"] = messages
		body["max_tokens"] = c.MaxTokens
		if r.MaxTokens != nil {
			body["max_tokens"] = *r.MaxTokens
		}
		if len(system) > 0 {
			body["system"] = strings.Join(system, "\n\n")
		}
	} else {
		body["input"] = messages
		body["store"] = false
		if r.MaxTokens != nil {
			body["max_output_tokens"] = *r.MaxTokens
		}
		if len(system) > 0 {
			body["instructions"] = strings.Join(system, "\n\n")
		}
	}
	if len(r.Tools) > 0 {
		var defs []directMap
		for _, t := range r.Tools {
			f := t.Function
			d := directMap{"name": f.Name, "description": f.Description}
			if anthropic {
				d["input_schema"] = f.Parameters
			} else {
				d["type"] = "function"
				d["parameters"] = f.Parameters
				d["strict"] = false
			}
			defs = append(defs, d)
		}
		body["tools"] = defs
		if r.ToolChoice != "" {
			if anthropic {
				choice := r.ToolChoice
				if choice == "required" {
					choice = "any"
				}
				body["tool_choice"] = directMap{"type": choice}
			} else {
				body["tool_choice"] = r.ToolChoice
			}
		}
	}
	return body, nil
}

func (c *directClient) CallWithRequestFull(r *Request) (*LLMResponse, error) {
	base, e := url.Parse(c.BaseURL)
	suffix := directPaths[c.Provider]
	if e != nil || base.Scheme != "https" || base.Hostname() == "" || base.User != nil || strings.ContainsAny(c.BaseURL, "?#") || c.APIKey == "" || c.Model == "" || suffix == "" || c.HTTPClient == nil {
		return nil, errors.New("invalid direct model configuration")
	}
	for _, s := range directPaths {
		if strings.HasSuffix(base.Path, s) {
			return nil, errors.New("expected base URL, not full endpoint")
		}
	}
	body, e := c.payload(r)
	if e != nil {
		return nil, e
	}
	payload, e := json.Marshal(body)
	if e != nil {
		return nil, errors.New("invalid model payload")
	}
	ctx := r.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	req, e := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+suffix, bytes.NewReader(payload))
	if e != nil {
		return nil, errors.New("invalid direct endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Provider == ProviderDirectAnthropic {
		req.Header.Set("x-api-key", c.APIKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	} else {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	client := *c.HTTPClient
	if transport := security.ModelGateway(c.BaseURL); transport != nil {
		client.Transport = transport
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, e := client.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("direct model transport error")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("direct model HTTP %d", resp.StatusCode)
	}
	const max = 2 << 20
	data, e := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if e != nil || len(data) > max {
		return nil, errors.New("invalid direct response size")
	}
	return directParse(c.Provider, data)
}

func directParse(provider string, data []byte) (*LLMResponse, error) {
	type block struct {
		Type, ID, Name, Text, Arguments string
		CallID                          string `json:"call_id"`
		Input                           json.RawMessage
		Content                         []struct{ Type, Text string }
	}
	var wire struct {
		Choices []struct {
			Message Message
			Finish  string `json:"finish_reason"`
		}
		Output, Content []block
		Status          string
		Stop            string `json:"stop_reason"`
		Error           any
	}
	bad := errors.New("invalid or incomplete direct model reply")
	if json.Unmarshal(data, &wire) != nil || wire.Error != nil {
		return nil, bad
	}
	out := new(LLMResponse)
	switch provider {
	case ProviderDirectChat:
		if len(wire.Choices) == 0 {
			return nil, bad
		}
		first := wire.Choices[0]
		switch first.Finish {
		case "stop", "tool_calls", "":
		default:
			return nil, bad
		}
		m := first.Message
		out.Content = m.Content
		out.ReasoningContent = m.ReasoningContent
		out.ToolCalls = m.ToolCalls
	case ProviderDirectResponses:
		if wire.Status != "" && wire.Status != "completed" {
			return nil, bad
		}
		for _, b := range wire.Output {
			switch b.Type {
			case "message":
				for _, p := range b.Content {
					if p.Type == "output_text" {
						out.Content += p.Text
					}
				}
			case "function_call":
				out.ToolCalls = append(out.ToolCalls, ToolCall{ID: b.CallID, Type: "function", Function: ToolCallFunction{Name: b.Name, Arguments: b.Arguments}})
			}
		}
	case ProviderDirectAnthropic:
		switch wire.Stop {
		case "end_turn", "stop_sequence", "tool_use", "":
		default:
			return nil, bad
		}
		for _, b := range wire.Content {
			switch b.Type {
			case "text":
				out.Content += b.Text
			case "tool_use":
				out.ToolCalls = append(out.ToolCalls, ToolCall{ID: b.ID, Type: "function", Function: ToolCallFunction{Name: b.Name, Arguments: string(b.Input)}})
			}
		}
	}
	if len(out.ToolCalls) == 0 && strings.TrimSpace(out.Content) == "" {
		return nil, bad
	}
	return out, nil
}

func (c *directClient) CallWithTools(ctx context.Context, system, user string, tools []Function, call func(context.Context, string, json.RawMessage) (string, error)) (string, error) {
	if len(tools) == 0 || call == nil {
		return "", errors.New("missing functions or executor")
	}
	r := &Request{Ctx: ctx, Messages: directSeed(system, user), ToolChoice: "auto"}
	allowed, seen := map[string]bool{}, map[string]bool{}
	for _, f := range tools {
		var params map[string]any
		if !functionName.MatchString(f.Name) || allowed[f.Name] || json.Unmarshal(f.Parameters, &params) != nil || params == nil {
			return "", errors.New("invalid function definition")
		}
		allowed[f.Name] = true
		r.Tools = append(r.Tools, Tool{Type: "function", Function: FunctionDef{Name: f.Name, Description: f.Description, Parameters: params}})
	}
	for round := 1; round <= 3; round++ {
		if round == 3 || len(seen) == 4 {
			r.ToolChoice = "none"
		}
		out, e := c.CallWithRequestFull(r)
		if e != nil {
			return "", e
		}
		if len(out.ToolCalls) == 0 {
			return out.Content, nil
		}
		if r.ToolChoice == "none" || len(seen)+len(out.ToolCalls) > 4 {
			return "", errors.New("function budget exceeded")
		}
		for _, t := range out.ToolCalls {
			var obj map[string]json.RawMessage
			if t.Type != "function" || !allowed[t.Function.Name] || t.ID == "" || seen[t.ID] || len(t.Function.Arguments) > 16384 || json.Unmarshal([]byte(t.Function.Arguments), &obj) != nil || obj == nil {
				return "", errors.New("invalid or unauthorized call")
			}
			seen[t.ID] = true
		}
		r.Messages = append(r.Messages, Message{Role: "assistant", Content: out.Content, ReasoningContent: out.ReasoningContent, ToolCalls: out.ToolCalls})
		for _, t := range out.ToolCalls {
			if e := ctx.Err(); e != nil {
				return "", e
			}
			result, e := call(ctx, t.Function.Name, json.RawMessage(t.Function.Arguments))
			if e != nil || strings.TrimSpace(result) == "" || len(result) > 65536 {
				return "", errors.New("invalid tool result")
			}
			r.Messages = append(r.Messages, Message{Role: "tool", ToolCallID: t.ID, Content: result})
		}
	}
	return "", errors.New("round limit reached")
}
