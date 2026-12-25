// Package toolbridge is a bounded, one-operation-per-session MCP client.
package toolbridge

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"nofx/security"
)

const (
	localOracle = "http://127.0.0.1:8010/mcp"
	timeout     = 20 * time.Second
	maxResponse = 1 << 20
)

type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type session struct {
	endpoint     string
	client       *http.Client
	version, sid string
	seq          int
}

func open(endpoint string) (*session, error) {
	var c *http.Client
	if endpoint == localOracle && os.Getenv("NOFX_LOCAL_ORACLE") == "1" {
		// Strict literal match only. Never send the local session through an HTTP proxy.
		c = &http.Client{Transport: &http.Transport{}, Timeout: timeout}
	} else {
		u, err := url.Parse(endpoint)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(endpoint, "?#") || len(endpoint) > 2048 || security.ValidateURL(endpoint) != nil {
			return nil, errors.New("MCP requires a public HTTPS URL without credentials, query or fragment")
		}
		c = security.SafeHTTPClient(timeout)
	}
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &session{endpoint: endpoint, client: c}, nil
}

func (s *session) init(ctx context.Context) error {
	var result struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	err := s.post(ctx, "initialize", map[string]any{"protocolVersion": "2025-06-18", "capabilities": struct{}{}, "clientInfo": map[string]string{"name": "nofx", "version": "1"}}, &result)
	if err != nil {
		return err
	}
	switch result.ProtocolVersion {
	case "2025-06-18", "2025-03-26", "2024-11-05":
		s.version = result.ProtocolVersion
	default:
		return errors.New("unsupported MCP protocol version")
	}
	return s.post(ctx, "notifications/initialized", struct{}{}, nil)
}

func (s *session) post(ctx context.Context, method string, params, out any) error {
	msg := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	if out != nil {
		s.seq++
		msg["id"] = s.seq
	}
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if s.version != "" {
		req.Header.Set("MCP-Protocol-Version", s.version)
	}
	if s.sid != "" {
		req.Header.Set("Mcp-Session-Id", s.sid)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("MCP %s transport failed", method)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("MCP %s HTTP %d", method, resp.StatusCode)
	}
	if out == nil {
		return nil
	}
	if method == "initialize" {
		s.sid = resp.Header.Get("Mcp-Session-Id")
		if len(s.sid) > 512 {
			return errors.New("MCP session id too long")
		}
	}
	kind, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	return readResponse(resp.Body, kind, s.seq, out)
}

type reply struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code int `json:"code"`
	} `json:"error"`
}

func readResponse(body io.Reader, kind string, id int, out any) error {
	reader := &io.LimitedReader{R: body, N: maxResponse + 1}
	handle := func(raw []byte) (bool, error) {
		if reader.N == 0 {
			return false, errors.New("MCP response too large")
		}
		var r reply
		if json.Unmarshal(raw, &r) != nil || r.JSONRPC != "2.0" {
			return false, errors.New("invalid MCP reply")
		}
		if string(r.ID) != fmt.Sprint(id) {
			return false, nil
		}
		if r.Error != nil {
			return false, fmt.Errorf("MCP error %d", r.Error.Code)
		}
		if len(r.Result) == 0 || r.Result[0] != '{' {
			return false, errors.New("missing MCP result")
		}
		return true, json.Unmarshal(r.Result, out)
	}
	switch kind {
	case "application/json":
		data, err := io.ReadAll(reader)
		if err != nil {
			return err
		}
		if ok, err := handle(data); ok || err != nil {
			return err
		}
	case "text/event-stream":
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(nil, maxResponse+1)
		var event []string
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data:") {
				event = append(event, strings.TrimPrefix(line[5:], " "))
			}
			if line == "" && len(event) > 0 {
				raw := strings.Join(event, "\n")
				event = nil
				if strings.TrimSpace(raw) == "" {
					continue
				}
				if ok, err := handle([]byte(raw)); ok || err != nil {
					return err
				}
			}
		}
		if err := scanner.Err(); err != nil {
			return err
		}
	default:
		return errors.New("unsupported MCP content type")
	}
	return errors.New("missing matching MCP response")
}

func List(ctx context.Context, endpoint string) ([]Tool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	s, err := open(endpoint)
	if err != nil {
		return nil, err
	}
	defer s.client.CloseIdleConnections()
	return s.list(ctx)
}
func (s *session) list(ctx context.Context) ([]Tool, error) {
	if err := s.init(ctx); err != nil {
		return nil, err
	}
	tools := []Tool{}
	params := map[string]string{}
	for page := 0; page < 8; page++ {
		var result struct {
			Tools []Tool `json:"tools"`
			Next  string `json:"nextCursor"`
		}
		if err := s.post(ctx, "tools/list", params, &result); err != nil {
			return nil, err
		}
		if result.Tools == nil || len(tools)+len(result.Tools) > 512 || len(result.Next) > 2048 {
			return nil, errors.New("invalid or excessive MCP catalog")
		}
		tools = append(tools, result.Tools...)
		if result.Next == "" {
			return tools, nil
		}
		params["cursor"] = result.Next
	}
	return nil, errors.New("too many MCP tool pages")
}

func callBudget(endpoint, name string) time.Duration {
	// Oracle aggregates many independent providers with a 55s inner deadline
	// and a 60s tool deadline. Keep discovery and all other tools at 20s.
	if name == "oracle_snapshot" && (endpoint == localOracle || endpoint == "https://oracle.komako.me/mcp") {
		return 70 * time.Second
	}
	return timeout
}

func Call(ctx context.Context, endpoint, name string, args json.RawMessage) (string, error) {
	budget := callBudget(endpoint, name)
	ctx, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	s, err := open(endpoint)
	if err != nil {
		return "", err
	}
	defer s.client.CloseIdleConnections()
	s.client.Timeout = budget
	return s.call(ctx, name, args)
}
func (s *session) call(ctx context.Context, name string, args json.RawMessage) (string, error) {
	args = bytes.TrimSpace(args)
	if len(args) == 0 {
		args = json.RawMessage(`{}`)
	}
	if len(args) > 64<<10 || args[0] != '{' || !json.Valid(args) || strings.TrimSpace(name) == "" || len(name) > 128 {
		return "", errors.New("invalid MCP arguments or name")
	}
	if err := s.init(ctx); err != nil {
		return "", err
	}
	var result struct {
		IsError bool `json:"isError"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Structured json.RawMessage `json:"structuredContent"`
	}
	if err := s.post(ctx, "tools/call", map[string]any{"name": name, "arguments": args}, &result); err != nil {
		return "", err
	}
	if result.IsError {
		return "", errors.New("MCP tool reported failure")
	}
	var text []string
	for _, part := range result.Content {
		if part.Type == "text" && part.Text != "" {
			text = append(text, part.Text)
		}
	}
	if len(text) > 0 {
		return strings.Join(text, "\n"), nil
	}
	if len(result.Structured) > 0 && result.Structured[0] == '{' {
		return string(result.Structured), nil
	}
	return "", errors.New("MCP tool returned no text or structured data")
}
