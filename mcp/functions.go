package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

// Function is an allowlisted Chat Completions function, not an executable.
type Function struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Parameters  json.RawMessage `json:"parameters"`
}

var functionName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type functionMessage struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	ToolCalls []struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
}

// CallWithTools is optional, leaving AIClient and ordinary completions unchanged.
// A round includes one model request. Never retry a partially completed sequence.
func (c *Client) CallWithTools(ctx context.Context, system, user string, tools []Function, call func(context.Context, string, json.RawMessage) (string, error)) (string, error) {
	switch c.Provider {
	case ProviderCustom, ProviderOpenAI, ProviderDeepSeek, ProviderGemini, ProviderKimi, ProviderGrok, ProviderQwen:
	default:
		return "", errors.New("native function calling requires an OpenAI-compatible Chat Completions provider")
	}
	if _, claude := c.hooks.(*ClaudeClient); claude {
		return "", errors.New("native function calling does not support Claude Messages")
	}
	if c.APIKey == "" || c.httpClient == nil {
		return "", errors.New("model API not configured")
	}
	if len(tools) == 0 || call == nil {
		return "", errors.New("missing function definitions or executor")
	}
	allowed := map[string]bool{}
	defs := make([]map[string]any, 0, len(tools))
	for _, f := range tools {
		var schema map[string]json.RawMessage
		if !functionName.MatchString(f.Name) || allowed[f.Name] || json.Unmarshal(f.Parameters, &schema) != nil || schema == nil {
			return "", errors.New("invalid or duplicate function definition")
		}
		allowed[f.Name] = true
		defs = append(defs, map[string]any{"type": "function", "function": f})
	}
	body := c.hooks.buildMCPRequestBody(system, user)
	seed, ok := body["messages"].([]map[string]string)
	if !ok {
		return "", errors.New("unsupported model message format")
	}
	messages := make([]any, 0, len(seed)+6)
	for _, m := range seed {
		messages = append(messages, m)
	}
	body["tools"] = defs
	seen := map[string]bool{}
	const maxRounds, maxCalls = 3, 4
	for round := 1; round <= maxRounds; round++ {
		body["messages"] = messages
		final := round == maxRounds || len(seen) == maxCalls
		body["tool_choice"] = "auto"
		if final {
			body["tool_choice"] = "none"
		}
		raw, err := c.toolCompletion(ctx, body)
		if err != nil {
			return "", err
		}
		var msg functionMessage
		if json.Unmarshal(raw, &msg) != nil || msg.Role != "assistant" {
			return "", errors.New("invalid assistant message")
		}
		if len(msg.ToolCalls) == 0 {
			if strings.TrimSpace(msg.Content) == "" {
				return "", errors.New("empty assistant reply")
			}
			return msg.Content, nil
		}
		if final || len(seen)+len(msg.ToolCalls) > maxCalls {
			return "", errors.New("model function calling budget exceeded")
		}
		// Check the whole batch before performing any external work.
		for _, tc := range msg.ToolCalls {
			var obj map[string]json.RawMessage
			if tc.Type != "function" || !allowed[tc.Function.Name] || tc.ID == "" || seen[tc.ID] || len(tc.Function.Arguments) > 16384 || json.Unmarshal([]byte(tc.Function.Arguments), &obj) != nil || obj == nil {
				return "", errors.New("model requested invalid or unauthorized function call")
			}
			seen[tc.ID] = true
		}
		// Preserve provider-specific fields verbatim (e.g. DeepSeek reasoning_content).
		messages = append(messages, raw)
		for _, tc := range msg.ToolCalls {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			result, err := call(ctx, tc.Function.Name, json.RawMessage(tc.Function.Arguments))
			if err != nil || strings.TrimSpace(result) == "" || len(result) > 65536 {
				return "", errors.New("tool call failed or returned empty/oversized data")
			}
			messages = append(messages, map[string]string{"role": "tool", "tool_call_id": tc.ID, "content": result})
		}
	}
	return "", errors.New("model round limit reached")
}

func (c *Client) toolCompletion(ctx context.Context, body map[string]any) (json.RawMessage, error) {
	payload, err := c.hooks.marshalRequestBody(body)
	if err != nil {
		return nil, errors.New("invalid model payload")
	}
	req, err := c.hooks.buildRequest(c.hooks.buildUrl(), payload)
	if err != nil {
		return nil, errors.New("invalid model request")
	}
	client := *c.httpClient
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(req.WithContext(ctx))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("model request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("model HTTP %d: check Chat Completions function calling support", resp.StatusCode)
	}
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	var reply struct {
		Choices []struct {
			Message json.RawMessage `json:"message"`
			Finish  string          `json:"finish_reason"`
		} `json:"choices"`
	}
	if err != nil || len(data) > limit || json.Unmarshal(data, &reply) != nil || len(reply.Choices) == 0 {
		return nil, errors.New("invalid model response")
	}
	choice := reply.Choices[0]
	switch choice.Finish {
	case "stop", "tool_calls", "":
	default:
		return nil, errors.New("incomplete or unsupported model reply")
	}
	return choice.Message, nil
}
