package store

import (
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"
)

type StrategyExtensions struct {
	Mode         string            `json:"mode,omitempty"`
	AllowedTools []string          `json:"allowed_tools,omitempty"`
	Files        map[string]string `json:"files,omitempty"`
	Enabled      bool              `json:"enabled"`
	Endpoint     string            `json:"endpoint"`
	Tool         string            `json:"tool"`
	Arguments    json.RawMessage   `json:"arguments"`
	Skill        string            `json:"skill"`
}

func (x *StrategyExtensions) Validate() error {
	if x == nil {
		return nil
	}
	if len(x.Skill) > 65536 || strings.ContainsRune(x.Skill, 0) || len(x.Endpoint) > 2048 || len(x.Tool) > 128 || len(x.Arguments) > 16384 {
		return errors.New("Skill 最大 64 KiB，参数最大 16 KiB，仅支持文本")
	}
	if !slices.Contains([]string{"", "fixed", "auto"}, x.Mode) || len(x.AllowedTools) > 12 || len(x.Files) > 32 {
		return errors.New("模式无效或工具、文件过多")
	}
	total := 0
	for name, data := range x.Files {
		dir, _, _ := strings.Cut(name, "/")
		total += len(data)
		if !slices.Contains([]string{"references", "assets", "scripts"}, dir) || path.Clean(name) != name || strings.Contains(name, "/.") || strings.ContainsAny(name, "\\\x00\r\n") || len(name) > 240 || strings.ContainsRune(data, 0) || len(data) > 65536 || total > 262144 || !slices.Contains([]string{".md", ".txt", ".json", ".yaml", ".yml", ".csv", ".py", ".js", ".ts", ".sh", ".go", ".sql"}, strings.ToLower(path.Ext(name))) {
			return errors.New("Skill 附件路径、格式或大小不符合要求")
		}
	}
	if !x.Enabled {
		return nil
	}
	if len(x.Files) > 0 && (x.Mode != "auto" || strings.TrimSpace(x.Skill) == "") {
		return errors.New("Skill 附件需搭配自动模式和 SKILL.md")
	}
	if x.Mode == "auto" {
		if len(x.AllowedTools) == 0 && strings.TrimSpace(x.Skill) == "" {
			return errors.New("请勾选工具或上传 Skill")
		}
		if len(x.AllowedTools) > 0 && strings.TrimSpace(x.Endpoint) == "" {
			return errors.New("请提供 MCP 地址")
		}
		seen := map[string]bool{}
		for _, n := range x.AllowedTools {
			if seen[n] || len(n) > 128 || strings.TrimSpace(n) == "" {
				return errors.New("工具名重复或无效")
			}
			seen[n] = true
		}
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
