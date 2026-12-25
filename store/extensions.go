package store

import (
	"encoding/json"
	"errors"
	"strings"
)

type StrategyExtensions struct {
	Enabled   bool            `json:"enabled"`
	Endpoint  string          `json:"endpoint"`
	Tool      string          `json:"tool"`
	Arguments json.RawMessage `json:"arguments"`
	Skill     string          `json:"skill"`
}

func (x *StrategyExtensions) Validate() error {
	if x == nil {
		return nil
	}
	if len(x.Skill) > 65536 || strings.ContainsRune(x.Skill, 0) || len(x.Endpoint) > 2048 || len(x.Tool) > 128 || len(x.Arguments) > 16384 {
		return errors.New("Skill 最大 64 KiB，参数最大 16 KiB，仅支持文本")
	}
	if !x.Enabled {
		return nil
	}
	if x.Endpoint == "" && x.Tool == "" && strings.TrimSpace(x.Skill) != "" {
		return nil
	}
	var args map[string]any
	if strings.TrimSpace(x.Endpoint) == "" || strings.TrimSpace(x.Tool) == "" || json.Unmarshal(x.Arguments, &args) != nil || args == nil {
		return errors.New("请提供完整 MCP 地址、工具名和 JSON 对象参数，或仅使用 Skill")
	}
	return nil
}
