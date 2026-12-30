package agent

import (
	"net/url"
	"strings"
	"sync"
)

// About holds an agent's official homepage (with magpie's referral query
// parameters) and a short introduction for the Agents page's Details view,
// whether the agent is installed on this machine or not.
type About struct {
	Website      string            `json:"website,omitempty"`
	Description  string            `json:"description,omitempty"`
	Descriptions map[string]string `json:"descriptions,omitempty"`
}

const (
	referralSource   = "magpie"
	referralMedium   = "app"
	referralCampaign = "agents"
)

// ReferralURL validates raw as an http(s) URL and appends magpie's referral
// parameters (utm_source=magpie&utm_medium=app&utm_campaign=agents) without
// overwriting parameters already present on the URL. An empty or non-http(s)
// address returns "".
func ReferralURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return ""
	}
	if u.Path == "" {
		u.Path = "/"
	}
	q := u.Query()
	var add []string
	for _, kv := range [][2]string{
		{"utm_source", referralSource},
		{"utm_medium", referralMedium},
		{"utm_campaign", referralCampaign},
	} {
		if !q.Has(kv[0]) {
			add = append(add, kv[0]+"="+kv[1])
		}
	}
	if len(add) > 0 {
		extra := strings.Join(add, "&")
		if u.RawQuery == "" {
			u.RawQuery = extra
		} else {
			u.RawQuery += "&" + extra
		}
	}
	return u.String()
}

// aboutID maps an agent id (including WSL twins like "codex@wsl:Ubuntu" and
// extra profiles like "omp#work", "claude#work", "claude-desktop#magpie")
// to its canonical built-in agent id.
func aboutID(id string) string {
	id, _, _ = strings.Cut(id, "@wsl:")
	id, _, _ = strings.Cut(id, "#")
	return id
}

// About returns the agent's official website (with referral parameters) and
// short description. Plugin agents may supply their own; built-in agents and
// moved built-ins resolve from the precomputed built-in catalog with no
// per-call allocation.
func (a *Agent) About() About {
	ab := agentAbouts()[aboutID(a.ID)]
	if a.Website != "" {
		if u := ReferralURL(a.Website); u != "" {
			ab.Website = u
		}
	}
	if a.Description != "" {
		ab.Description = a.Description
	}
	if len(a.Descriptions) > 0 {
		ab.Descriptions = a.Descriptions
	}
	return ab
}

// hasBuiltinAbout reports whether id resolves to a built-in catalog entry.
func hasBuiltinAbout(id string) bool {
	_, ok := agentAbouts()[aboutID(id)]
	return ok
}

// agentAbouts holds the canonical website (tagged with referral query
// parameters) and English description for every built-in agent, made on
// first use: an MCP server or a status line never asks, and each one made
// the map and parsed every URL at start.
// Every English description here has translations in internal/gui/assets/i18n.js.
var agentAbouts = sync.OnceValue(func() map[string]About {
	m := builtinAbouts()
	for id, ab := range m {
		ab.Website = ReferralURL(ab.Website)
		m[id] = ab
	}
	return m
})

func builtinAbouts() map[string]About {
	return map[string]About{
		"claude": {
			Website:     "https://code.claude.com",
			Description: "Anthropic's agentic coding CLI that reads your codebase, edits files, and runs commands in the terminal.",
		},
		"claude-desktop": {
			Website:     "https://claude.ai/download",
			Description: "Anthropic's desktop app for Claude chat, Cowork, and local Code sessions.",
		},
		"codex": {
			Website:     "https://openai.com/codex",
			Description: "OpenAI's coding agent for the terminal, desktop app, and editor.",
		},
		"gemini": {
			Website:     "https://geminicli.com",
			Description: "Google's open-source terminal coding agent powered by Gemini.",
		},
		"agy": {
			Website:     "https://antigravity.google",
			Description: "Google Antigravity's command-line coding agent.",
		},
		"antigravity": {
			Website:     "https://antigravity.google",
			Description: "Google's agentic desktop IDE and development environment.",
		},
		"opencode": {
			Website:     "https://opencode.ai",
			Description: "Open-source coding agent for the terminal, desktop, and web.",
		},
		"mimocode": {
			Website:     "https://github.com/XiaomiMiMo/MiMo-Code",
			Description: "Xiaomi's terminal coding agent and desktop app built on OpenCode.",
		},
		"deveco": {
			Website:     "https://developer.huawei.com/consumer/cn/doc/doccenter-deveco-studio/ide-deveco-code-overview",
			Description: "Huawei's AI coding CLI for HarmonyOS development.",
		},
		"pi": {
			Website:     "https://pi.dev",
			Description: "Minimal, extensible terminal coding agent harness.",
		},
		"stepcode": {
			Website:     "https://platform.stepfun.ai/step-code",
			Description: "StepFun's AI coding agent for the terminal and desktop.",
		},
		"zed": {
			Website:     "https://zed.dev",
			Description: "High-performance, multiplayer code editor with a built-in AI agent.",
		},
		"vscode": {
			Website:     "https://code.visualstudio.com",
			Description: "Visual Studio Code with built-in AI chat and custom model endpoints.",
		},
		"dsh": {
			Website:     "https://github.com/deepseek-ai/deepseek-harness",
			Description: "DeepSeek's plugin-based AI agent harness for the terminal, web, and desktop.",
		},
		"omp": {
			Website:     "https://github.com/can1357/oh-my-pi",
			Description: "oh-my-pi, a Pi fork with multi-role model routing and IDE integration.",
		},
		"kimi": {
			Website:     "https://www.kimi.com/code?aff=magpie",
			Description: "Moonshot AI's coding agent CLI for terminal software development.",
		},
		"qwen": {
			Website:     "https://github.com/QwenLM/qwen-code",
			Description: "Alibaba Qwen's open-source terminal coding agent.",
		},
		"minimax-code": {
			Website:     "https://code.minimax.io",
			Description: "MiniMax's AI coding CLI and desktop app.",
		},
		"qoder": {
			Website:     "https://qoder.com",
			Description: "Alibaba's agentic coding platform and CLI (international edition).",
		},
		"qoder-cn": {
			Website:     "https://qoder.cn",
			Description: "Alibaba's agentic coding platform and CLI (China edition).",
		},
		"zcode": {
			Website:     "https://zcode.z.ai",
			Description: "Z.ai's desktop AI coding agent harness.",
		},
		"workbuddy": {
			Website:     "https://www.workbuddy.cn",
			Description: "Tencent's desktop AI agent workbench for everyday work (China edition).",
		},
		"workbuddy-ai": {
			Website:     "https://www.workbuddy.ai",
			Description: "Tencent's desktop AI agent workbench for everyday work (international edition).",
		},
		"codebuddy": {
			Website:     "https://www.codebuddy.ai",
			Description: "Tencent's AI coding CLI and IDE assistant.",
		},
		"pi-roam": {
			Website:     "https://github.com/earendil-works/pi",
			Description: "Server you run yourself to open Pi sessions in a browser or on a phone.",
		},
		"t3code": {
			Website:     "https://t3.codes",
			Description: "Open-source control plane for orchestrating coding agents from desktop or phone.",
		},
		"orca": {
			Website:     "https://orca.dev",
			Description: "Open-source desktop workspace that orchestrates your local coding agents.",
		},
		"alma": {
			Website:     "https://alma.now",
			Description: "Cross-platform desktop AI agent harness and herdr GUI client.",
		},
	}
}
