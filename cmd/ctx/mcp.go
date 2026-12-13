package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sort"
)

type mcpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type mcpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *mcpError       `json:"error,omitempty"`
}

type mcpError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type mcpToolResult struct {
	Content []map[string]string `json:"content"`
	IsError bool                `json:"isError,omitempty"`
}

type mcpContextSummary struct {
	Name         string   `json:"name"`
	Description  string   `json:"description,omitempty"`
	Repositories []string `json:"repositories,omitempty"`
	Providers    []string `json:"providers"`
	Environment  []string `json:"environmentVariables,omitempty"`
	AWSProfile   string   `json:"awsProfile,omitempty"`
	GitHubHost   string   `json:"githubHost,omitempty"`
	GitHubUser   string   `json:"githubUser,omitempty"`
	VPN          bool     `json:"vpnConfigured,omitempty"`
}

func serveMCP(allowExec bool) error {
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	writer := bufio.NewWriter(os.Stdout)
	defer writer.Flush()
	for scanner.Scan() {
		var request mcpRequest
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
			if err := writeMCP(writer, mcpResponse{JSONRPC: "2.0", Error: &mcpError{Code: -32700, Message: "parse error"}}); err != nil {
				return err
			}
			continue
		}
		if request.Method == "notifications/initialized" || request.Method == "notifications/cancelled" {
			continue
		}
		response := handleMCP(request, allowExec)
		if len(request.ID) == 0 || string(request.ID) == "null" {
			continue
		}
		if err := writeMCP(writer, response); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	return nil
}

func writeMCP(w *bufio.Writer, response mcpResponse) error {
	if err := json.NewEncoder(w).Encode(response); err != nil {
		return err
	}
	return w.Flush()
}

func handleMCP(request mcpRequest, allowExec bool) mcpResponse {
	response := mcpResponse{JSONRPC: "2.0", ID: request.ID}
	switch request.Method {
	case "initialize":
		response.Result = map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]string{"name": "ctx", "version": "0.1.0"},
			"instructions":    "Use context.detect to match this repository to a configured context. Use context.list and context.describe when no repository mapping exists. context.exec is available only when the server is started with --allow-exec; it runs the supplied argument array inside the selected context.",
		}
	case "ping":
		response.Result = map[string]any{}
	case "tools/list":
		response.Result = map[string]any{"tools": mcpTools(allowExec)}
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(request.Params, &params); err != nil {
			response.Error = &mcpError{Code: -32602, Message: "invalid tool call parameters"}
			return response
		}
		result, err := callMCPTool(params.Name, params.Arguments, allowExec)
		if err != nil {
			response.Result = mcpToolResult{IsError: true, Content: []map[string]string{{"type": "text", "text": err.Error()}}}
		} else {
			response.Result = mcpToolResult{Content: []map[string]string{{"type": "text", "text": result}}}
		}
	default:
		response.Error = &mcpError{Code: -32601, Message: "method not found: " + request.Method}
	}
	return response
}

func mcpTools(allowExec bool) []map[string]any {
	tools := []map[string]any{
		{"name": "context.list", "description": "List configured contexts and their non-secret provider summary.", "inputSchema": objectSchema(nil)},
		{"name": "context.describe", "description": "Describe one context without returning secret values.", "inputSchema": objectSchema(map[string]any{"name": stringSchema("Context name.")}, "name")},
		{"name": "context.resolve", "description": "Resolve a named context into its providers and configured environment variable names.", "inputSchema": objectSchema(map[string]any{"name": stringSchema("Context name.")}, "name")},
		{"name": "context.plan", "description": "Preview a context session without authenticating or running provider commands.", "inputSchema": objectSchema(map[string]any{"name": stringSchema("Context name.")}, "name")},
		{"name": "context.current", "description": "Return the context name for the current ctx child process, if set.", "inputSchema": objectSchema(nil)},
		{"name": "context.detect", "description": "Find the configured context associated with a Git repository remote. If remote is omitted, uses this process working directory's origin remote.", "inputSchema": objectSchema(map[string]any{"remote": stringSchema("Optional HTTPS or SSH Git remote URL. Omit to detect the current repository.")})},
		{"name": "context.health", "description": "Check configured tools and context validity without starting a session.", "inputSchema": objectSchema(nil)},
	}
	if allowExec {
		tools = append(tools, map[string]any{
			"name":        "context.exec",
			"description": "Run one command in a named context. This starts the configured AWS/VPN session and may have external side effects. Arguments are passed directly without a shell.",
			"inputSchema": objectSchema(map[string]any{
				"name":    stringSchema("Context name."),
				"command": map[string]any{"type": "array", "items": stringSchema("Command name or argument."), "minItems": 1},
			}, "name", "command"),
		})
	}
	return tools
}

func objectSchema(properties map[string]any, required ...string) map[string]any {
	if properties == nil {
		properties = map[string]any{}
	}
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func stringSchema(description string) map[string]any {
	return map[string]any{"type": "string", "description": description}
}

func callMCPTool(toolName string, args map[string]any, allowExec bool) (string, error) {
	switch toolName {
	case "context.list":
		cfg, err := loadConfig()
		if err != nil {
			return "", err
		}
		summaries := make([]mcpContextSummary, 0, len(cfg.Contexts))
		names := make([]string, 0, len(cfg.Contexts))
		for name := range cfg.Contexts {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, contextName := range names {
			ctx := cfg.Contexts[contextName]
			if err := validate(contextName, ctx); err != nil {
				return "", err
			}
			summaries = append(summaries, summarizeContext(contextName, ctx))
		}
		return marshalToolResult(summaries)
	case "context.describe", "context.resolve", "context.plan":
		contextName, _ := args["name"].(string)
		if contextName == "" {
			return "", errors.New("name is required")
		}
		ctx, err := getContext(contextName)
		if err != nil {
			return "", err
		}
		if toolName == "context.plan" {
			return marshalToolResult(contextPlan(contextName, ctx))
		}
		return marshalToolResult(summarizeContext(contextName, ctx))
	case "context.current":
		name := os.Getenv("CTX_CONTEXT")
		if name == "" {
			return marshalToolResult(map[string]string{"context": "", "status": "no ctx session"})
		}
		return marshalToolResult(map[string]string{"context": name, "status": "active"})
	case "context.detect":
		remote := ""
		if raw, exists := args["remote"]; exists {
			var ok bool
			remote, ok = raw.(string)
			if !ok {
				return "", errors.New("remote must be a string when provided")
			}
		}
		return detectContext(remote)
	case "context.health":
		return healthSummary()
	case "context.exec":
		if !allowExec {
			return "", errors.New("context.exec is disabled; start the server with --allow-exec to enable it")
		}
		contextName, _ := args["name"].(string)
		if contextName == "" {
			return "", errors.New("name is required")
		}
		command, err := commandArgument(args["command"])
		if err != nil {
			return "", err
		}
		if _, err := getContext(contextName); err != nil {
			return "", err
		}
		return runMCPCommand(contextName, command)
	default:
		return "", fmt.Errorf("unknown tool %q", toolName)
	}
}

func commandArgument(raw any) ([]string, error) {
	values, ok := raw.([]any)
	if !ok || len(values) == 0 {
		return nil, errors.New("command must be a non-empty array of strings")
	}
	command := make([]string, len(values))
	for i, value := range values {
		arg, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("command argument %d must be a string", i)
		}
		command[i] = arg
	}
	return command, nil
}

func runMCPCommand(contextName string, command []string) (string, error) {
	executable, err := os.Executable()
	if err != nil {
		return "", err
	}
	args := []string{"exec", contextName, "--"}
	args = append(args, command...)
	cmd := exec.Command(executable, args...)
	cmd.Env = os.Environ()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	result := map[string]any{
		"context": contextName,
		"command": command,
		"stdout":  string(output),
		"stderr":  stderr.String(),
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result["exitCode"] = exitErr.ExitCode()
			encoded, marshalErr := json.Marshal(result)
			return string(encoded), marshalErr
		}
		return "", err
	}
	result["exitCode"] = 0
	return marshalToolResult(result)
}

func summarizeContext(name string, ctx Context) mcpContextSummary {
	providers := make([]string, 0, 4)
	if ctx.AWS != nil {
		providers = append(providers, "aws")
	}
	if ctx.GitHub != nil {
		providers = append(providers, "github")
	}
	if len(ctx.Environment) > 0 {
		providers = append(providers, "environment")
	}
	if ctx.VPN != nil {
		providers = append(providers, "vpn")
	}
	envKeys := make([]string, 0, len(ctx.Environment))
	for k := range ctx.Environment {
		envKeys = append(envKeys, k)
	}
	sort.Strings(envKeys)
	summary := mcpContextSummary{Name: name, Description: ctx.Description, Repositories: ctx.Repositories, Providers: providers, Environment: envKeys}
	if ctx.AWS != nil {
		summary.AWSProfile = ctx.AWS.Profile
	}
	if ctx.GitHub != nil {
		summary.GitHubHost, summary.GitHubUser = ctx.GitHub.Host, ctx.GitHub.User
		if summary.GitHubHost == "" {
			summary.GitHubHost = "github.com"
		}
	}
	summary.VPN = ctx.VPN != nil
	return summary
}

func contextPlan(name string, ctx Context) map[string]any {
	steps := make([]string, 0, 4)
	if ctx.AWS != nil {
		steps = append(steps, "validate AWS profile and SSO session via awsp: "+ctx.AWS.Profile)
	}
	if ctx.GitHub != nil {
		steps = append(steps, "scope GitHub host and optional account token to child process")
	}
	if ctx.VPN != nil {
		steps = append(steps, "run configured VPN connect command; run cleanup when child exits")
	}
	if len(ctx.Environment) > 0 {
		steps = append(steps, "apply configured environment variables to child process")
	}
	return map[string]any{"context": name, "description": ctx.Description, "steps": steps, "sideEffects": false, "secretsReturned": false}
}

func healthSummary() (string, error) {
	cfg, err := loadConfig()
	if err != nil {
		return "", err
	}
	required := make(map[string]bool)
	for name, ctx := range cfg.Contexts {
		if err := validate(name, ctx); err != nil {
			return "", err
		}
		if ctx.AWS != nil {
			required["awsp"], required["aws"] = true, true
		}
		if ctx.GitHub != nil && ctx.GitHub.User != "" {
			required["ghp"], required["gh"] = true, true
		}
		if ctx.VPN != nil {
			required[ctx.VPN.Connect[0]] = true
			if len(ctx.VPN.Disconnect) > 0 {
				required[ctx.VPN.Disconnect[0]] = true
			}
		}
	}
	tools := make(map[string]string)
	for tool := range required {
		if path, err := exec.LookPath(tool); err == nil {
			tools[tool] = path
		} else {
			tools[tool] = "missing"
		}
	}
	status := "ready"
	for _, state := range tools {
		if state == "missing" {
			status = "missing_tools"
			break
		}
	}
	return marshalToolResult(map[string]any{"status": status, "contexts": len(cfg.Contexts), "requiredTools": tools})
}

func marshalToolResult(value any) (string, error) {
	data, err := json.Marshal(value)
	return string(data), err
}
