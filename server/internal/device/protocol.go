// Package device defines the shared protocol, Hub routing, and provider output
// parsers between `ice-server` and the `ice` daemon running on a user's machine.
//
// This package is shared by the server and the `ice` CLI/daemon, so it must not
// import the store (and with it the database driver).
package device

import "encoding/json"

// Version is the current `ice` CLI/daemon protocol & binary version served by ice-server.
const Version = "0.5.0"

// Events the server sends down the device SSE stream (GET /api/device/stream).
const (
	OutTurn      = "turn"       // data: TurnRequest
	OutStop      = "stop"       // data: {"turn_id": …}
	OutProbe     = "probe"      // data: {} (ask daemon to re-probe providers/models)
	OutSetup     = "setup"      // data: SetupRequest (clone repo + run init_script)
	OutListDirs  = "list_dirs"  // data: ListDirsRequest
	OutGetLogs   = "get_logs"   // data: GetLogsRequest
	OutGitStatus = "git_status" // data: GitStatusRequest
)

// Provider IDs supported by Ice devices.
const (
	ProviderClaude = "claude"
	ProviderCodex  = "codex"
	ProviderPi     = "pi"
	ProviderAgy    = "agy"
)

// ModelInfo describes one selectable model for a provider.
type ModelInfo struct {
	ID          string `json:"id"`
	Label       string `json:"label,omitempty"`
	Description string `json:"description,omitempty"`
}

// ProviderCapability describes one local coding agent CLI detected on a device.
type ProviderCapability struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Installed    bool        `json:"installed"`
	Version      string      `json:"version,omitempty"`
	DefaultModel string      `json:"default_model,omitempty"`
	Models       []ModelInfo `json:"models"`
}

// Capabilities is reported by the daemon via POST /api/device/capabilities.
type Capabilities struct {
	Version   string               `json:"version,omitempty"`
	Platform  string               `json:"platform,omitempty"`
	Hostname  string               `json:"hostname,omitempty"`
	HomeDir   string               `json:"home_dir,omitempty"`
	Providers []ProviderCapability `json:"providers"`
}

// MCPServerConfig describes a remote Streamable HTTP MCP server injected into
// a device turn for engines that support MCP (Claude Code, Codex).
type MCPServerConfig struct {
	Name    string            `json:"name"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
}

// TurnRequest asks the device to run one turn with the configured provider.
type TurnRequest struct {
	TurnID         string            `json:"turn_id"`
	BotID          string            `json:"bot_id"`
	Provider       string            `json:"provider"`
	Model          string            `json:"model,omitempty"`
	PermissionMode string            `json:"permission_mode,omitempty"`
	Prompt         string            `json:"prompt"`
	Dir            string            `json:"dir,omitempty"`
	SessionID      string            `json:"session_id,omitempty"`
	System         string            `json:"system,omitempty"`
	Env            map[string]string `json:"env,omitempty"`
	Files          []FileRef         `json:"files,omitempty"`
	MCPServers     []MCPServerConfig `json:"mcp_servers,omitempty"`
}

type FileRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Mime string `json:"mime"`
	Size int64  `json:"size"`
}

// SetupRequest asks the device to prepare an agent's workspace (mkdir, git clone, init_script).
type SetupRequest struct {
	SetupID      string            `json:"setup_id"`
	BotID        string            `json:"bot_id"`
	Dir          string            `json:"dir,omitempty"`
	GitHubRepo   string            `json:"github_repo,omitempty"`
	GitHubBranch string            `json:"github_branch,omitempty"`
	GitHubToken  string            `json:"github_token,omitempty"`
	InitScript   string            `json:"init_script,omitempty"`
	Env          map[string]string `json:"env,omitempty"`
}

// SetupEvent types reported via POST /api/device/setups/{id}/events.
const (
	SetupEvLog   = "log"
	SetupEvAlive = "alive"
	SetupEvDone  = "done"
)

type SetupEvent struct {
	Type        string `json:"type"`
	Text        string `json:"text,omitempty"`
	IsError     bool   `json:"is_error,omitempty"`
	ResolvedDir string `json:"resolved_dir,omitempty"`
}

type SetupEventBatch struct {
	Events []SetupEvent `json:"events"`
}

// ListDirsRequest / Response support browsing directories on an online device.
type ListDirsRequest struct {
	RequestID string `json:"request_id"`
	Path      string `json:"path,omitempty"`
}

type DirEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsGit bool   `json:"is_git,omitempty"`
}

type ListDirsResponse struct {
	Path   string     `json:"path"`
	Parent string     `json:"parent,omitempty"`
	Dirs   []DirEntry `json:"dirs"`
	Error  string     `json:"error,omitempty"`
}

// GetLogsRequest / Response fetch recent daemon logs from an online device.
type GetLogsRequest struct {
	RequestID string `json:"request_id"`
	Lines     int    `json:"lines,omitempty"`
}

type GetLogsResponse struct {
	Path  string   `json:"path,omitempty"`
	Lines []string `json:"lines"`
	Error string   `json:"error,omitempty"`
}

// GitStatusRequest / Response inspect git status in a workspace directory on an online device.
type GitStatusRequest struct {
	RequestID string `json:"request_id"`
	Dir       string `json:"dir,omitempty"`
}

type GitStatusResponse struct {
	Dir         string `json:"dir,omitempty"`
	IsGit       bool   `json:"is_git"`
	Branch      string `json:"branch,omitempty"`
	Ahead       int    `json:"ahead,omitempty"`
	Behind      int    `json:"behind,omitempty"`
	Staged      int    `json:"staged,omitempty"`
	Modified    int    `json:"modified,omitempty"`
	Untracked   int    `json:"untracked,omitempty"`
	ShortStatus string `json:"short_status,omitempty"`
	Error       string `json:"error,omitempty"`
}

// Event types the device reports for a turn.
const (
	EvSession    = "session"     // SessionID: the provider session in use
	EvText       = "text"        // Text: more of the assistant's reply
	EvToolCall   = "tool_call"   // ID, Name, Input
	EvToolBegin  = "tool_begin"  // ID, Name: model began writing this call
	EvMessageEnd = "message_end" // one assistant message is complete
	EvToolResult = "tool_result" // ID, Text, IsError
	EvFile       = "file"        // FileID: a file handed to the user
	EvAlive      = "alive"       // the turn is still running
	EvResult     = "result"      // the turn ended; IsError and Text say how
)

// Event is one thing that happened in a turn on the device.
type Event struct {
	Type      string          `json:"type"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	Text      string          `json:"text,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
	SessionID string          `json:"session_id,omitempty"`
	FileID    string          `json:"file_id,omitempty"`
}

// EventBatch is the body of POST /api/device/turns/{id}/events.
type EventBatch struct {
	Events []Event `json:"events"`
}

// SendFileTool is the MCP tool Claude Code calls to hand a file to the user.
const SendFileTool = "mcp__ice__send_file"
