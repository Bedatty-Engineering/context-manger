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
	"strings"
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

func serveMCP(allowExec, allowManage bool) error {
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
		response := handleMCP(request, allowExec, allowManage)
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

func handleMCP(request mcpRequest, allowExec, allowManage bool) mcpResponse {
	response := mcpResponse{JSONRPC: "2.0", ID: request.ID}
	switch request.Method {
	case "initialize":
		response.Result = map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]string{"name": "ctx", "version": "0.1.0"},
			"instructions":    "Use context.detect to match this repository to a configured context. Use context.list and context.describe when no repository mapping exists. Context create/update/delete tools are available only when the server is started with --allow-manage. context.exec is separately available only with --allow-exec.",
		}
	case "ping":
		response.Result = map[string]any{}
	case "tools/list":
		response.Result = map[string]any{"tools": mcpTools(allowExec, allowManage)}
	case "tools/call":
		var params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(request.Params, &params); err != nil {
			response.Error = &mcpError{Code: -32602, Message: "invalid tool call parameters"}
			return response
		}
		result, err := callMCPTool(params.Name, params.Arguments, allowExec, allowManage)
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

func mcpTools(allowExec, allowManage bool) []map[string]any {
	tools := []map[string]any{
		{"name": "context.list", "description": "List configured contexts and their non-secret provider summary.", "inputSchema": objectSchema(nil)},
		{"name": "context.describe", "description": "Describe one context without returning secret values.", "inputSchema": objectSchema(map[string]any{"name": stringSchema("Context name.")}, "name")},
		{"name": "context.resolve", "description": "Resolve a named context into its providers and configured environment variable names.", "inputSchema": objectSchema(map[string]any{"name": stringSchema("Context name.")}, "name")},
		{"name": "context.plan", "description": "Preview a context session without authenticating or running provider commands.", "inputSchema": objectSchema(map[string]any{"name": stringSchema("Context name.")}, "name")},
		{"name": "context.current", "description": "Return the context name for the current ctx child process, if set.", "inputSchema": objectSchema(nil)},
		{"name": "context.detect", "description": "Find the configured context associated with a Git repository remote. If remote is omitted, uses this process working directory's origin remote.", "inputSchema": objectSchema(map[string]any{"remote": stringSchema("Optional HTTPS or SSH Git remote URL. Omit to detect the current repository.")})},
		{"name": "context.health", "description": "Check configured tools and context validity without starting a session.", "inputSchema": objectSchema(nil)},
	}
	if allowManage {
		properties := contextManagementProperties()
		tools = append(tools,
			map[string]any{"name": "context.create", "description": "Create a local context from selected provider identities and settings. Does not authenticate or execute commands. Environment values are saved in the local config and must not contain secrets.", "inputSchema": objectSchema(properties, "name")},
			map[string]any{"name": "context.update", "description": "Update only the supplied fields of a local context; omitted fields remain unchanged. Environment keys are merged. Use explicit removal fields to remove settings.", "inputSchema": objectSchema(updateContextProperties(properties), "name")},
			map[string]any{"name": "context.delete", "description": "Delete a local context. Requires confirmName to exactly match name and refuses to delete the context active in this process.", "inputSchema": objectSchema(map[string]any{"name": stringSchema("Context name."), "confirmName": stringSchema("Must exactly match name to confirm deletion.")}, "name", "confirmName")},
		)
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

func contextManagementProperties() map[string]any {
	return map[string]any{
		"name":          stringSchema("Short, recognizable context name."),
		"description":   stringSchema("When to use this context. Do not put secrets here."),
		"repositories":  map[string]any{"type": "array", "items": stringSchema("HTTPS or SSH Git remote URL associated with this context.")},
		"awsProfile":    stringSchema("Existing local AWS profile name managed by awsp."),
		"githubHost":    stringSchema("GitHub host, default github.com."),
		"githubUser":    stringSchema("Existing ghp account name; credentials remain in GitHub CLI."),
		"environment":   map[string]any{"type": "object", "description": "Non-secret local environment values only; values are stored in plaintext in the owner-only config file.", "additionalProperties": stringSchema("Environment variable value; never provide a secret.")},
		"vpnConnect":    map[string]any{"type": "array", "items": stringSchema("VPN command and argument, invoked directly without a shell.")},
		"vpnDisconnect": map[string]any{"type": "array", "items": stringSchema("VPN cleanup command and argument, invoked directly without a shell.")},
	}
}

func updateContextProperties(properties map[string]any) map[string]any {
	updated := make(map[string]any, len(properties)+2)
	for name, property := range properties {
		updated[name] = property
	}
	updated["removeEnvironment"] = map[string]any{
		"type":        "array",
		"description": "Remove only these keys from the context environment map.",
		"items":       stringSchema("Environment variable name to remove."),
	}
	updated["removeProviders"] = map[string]any{
		"type":        "array",
		"description": "Remove the named provider or context field before applying the supplied updates.",
		"items": map[string]any{
			"type": "string",
			"enum": []string{"aws", "github", "vpn", "repositories", "environment", "description"},
		},
	}
	return updated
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

func callMCPTool(toolName string, args map[string]any, allowExec, allowManage bool) (string, error) {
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
	case "context.create":
		if !allowManage {
			return "", errors.New("context management is disabled; start the server with --allow-manage to enable context.create")
		}
		return createMCPContext(args)
	case "context.update":
		if !allowManage {
			return "", errors.New("context management is disabled; start the server with --allow-manage to enable context.update")
		}
		return updateMCPContext(args)
	case "context.delete":
		if !allowManage {
			return "", errors.New("context management is disabled; start the server with --allow-manage to enable context.delete")
		}
		return deleteMCPContext(args)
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

func contextManagementConfig() (string, Config, error) {
	path, err := configPath()
	if err != nil {
		return "", Config{}, err
	}
	cfg, err := loadConfigAt(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return "", Config{}, err
		}
		cfg = Config{Contexts: map[string]Context{}}
	}
	if cfg.Contexts == nil {
		cfg.Contexts = map[string]Context{}
	}
	return path, cfg, nil
}

func createMCPContext(args map[string]any) (string, error) {
	name, ok := args["name"].(string)
	if !ok || strings.TrimSpace(name) == "" {
		return "", errors.New("name is required and must be a string")
	}
	path, cfg, err := contextManagementConfig()
	if err != nil {
		return "", err
	}
	if _, exists := cfg.Contexts[name]; exists {
		return "", fmt.Errorf("context %q already exists; use context.update to change it", name)
	}
	ctx := Context{}
	if err := applyContextFields(&ctx, args); err != nil {
		return "", err
	}
	if err := validate(name, ctx); err != nil {
		return "", err
	}
	cfg.Contexts[name] = ctx
	if err := writeConfigFile(path, cfg); err != nil {
		return "", err
	}
	return marshalToolResult(summarizeContext(name, ctx))
}

func updateMCPContext(args map[string]any) (string, error) {
	name, ok := args["name"].(string)
	if !ok || strings.TrimSpace(name) == "" {
		return "", errors.New("name is required and must be a string")
	}
	path, cfg, err := contextManagementConfig()
	if err != nil {
		return "", err
	}
	ctx, exists := cfg.Contexts[name]
	if !exists {
		return "", fmt.Errorf("context %q not found; use context.create to add it", name)
	}
	if err := removeContextFields(&ctx, args["removeProviders"]); err != nil {
		return "", err
	}
	if err := removeEnvironmentFields(&ctx, args["removeEnvironment"]); err != nil {
		return "", err
	}
	if err := applyContextFields(&ctx, args); err != nil {
		return "", err
	}
	if err := validate(name, ctx); err != nil {
		return "", err
	}
	cfg.Contexts[name] = ctx
	if err := writeConfigFile(path, cfg); err != nil {
		return "", err
	}
	return marshalToolResult(summarizeContext(name, ctx))
}

func deleteMCPContext(args map[string]any) (string, error) {
	name, ok := args["name"].(string)
	if !ok || strings.TrimSpace(name) == "" {
		return "", errors.New("name is required and must be a string")
	}
	confirmation, ok := args["confirmName"].(string)
	if !ok || confirmation != name {
		return "", errors.New("confirmName must exactly match name to delete this context")
	}
	if os.Getenv("CTX_CONTEXT") == name {
		return "", fmt.Errorf("cannot delete %q while it is active in this process; clear or switch the context first", name)
	}
	path, cfg, err := contextManagementConfig()
	if err != nil {
		return "", err
	}
	if _, exists := cfg.Contexts[name]; !exists {
		return "", fmt.Errorf("context %q not found", name)
	}
	delete(cfg.Contexts, name)
	if err := writeConfigFile(path, cfg); err != nil {
		return "", err
	}
	return marshalToolResult(map[string]string{"status": "deleted", "context": name})
}

func applyContextFields(ctx *Context, args map[string]any) error {
	if description, exists, err := optionalStringArg(args, "description"); err != nil {
		return err
	} else if exists {
		ctx.Description = description
	}
	if repositories, exists, err := optionalStringSliceArg(args, "repositories"); err != nil {
		return err
	} else if exists {
		ctx.Repositories = make([]string, 0, len(repositories))
		for _, remote := range repositories {
			normalized, err := normalizeGitRemote(remote)
			if err != nil {
				return errors.New("repository remote must be a valid HTTPS or SSH URL without credentials")
			}
			ctx.Repositories = append(ctx.Repositories, normalized)
		}
	}
	if profile, exists, err := optionalStringArg(args, "awsProfile"); err != nil {
		return err
	} else if exists {
		if strings.TrimSpace(profile) == "" {
			return errors.New("awsProfile cannot be blank; use removeProviders with aws to remove AWS")
		}
		ctx.AWS = &AWSConfig{Profile: profile}
	}
	githubHost, hostExists, err := optionalStringArg(args, "githubHost")
	if err != nil {
		return err
	}
	githubUser, userExists, err := optionalStringArg(args, "githubUser")
	if err != nil {
		return err
	}
	if hostExists || userExists {
		if ctx.GitHub == nil {
			ctx.GitHub = &GitHubConfig{Host: "github.com"}
		}
		if hostExists {
			ctx.GitHub.Host = githubHost
		}
		if userExists {
			ctx.GitHub.User = githubUser
		}
	}
	if environment, exists, err := stringMapArg(args, "environment"); err != nil {
		return err
	} else if exists {
		if ctx.Environment == nil {
			ctx.Environment = make(map[string]string, len(environment))
		}
		for key, value := range environment {
			ctx.Environment[key] = value
		}
	}
	vpnConnect, connectExists, err := optionalStringSliceArg(args, "vpnConnect")
	if err != nil {
		return err
	}
	vpnDisconnect, disconnectExists, err := optionalStringSliceArg(args, "vpnDisconnect")
	if err != nil {
		return err
	}
	if connectExists || disconnectExists {
		if ctx.VPN == nil {
			ctx.VPN = &VPNConfig{}
		}
		if connectExists {
			ctx.VPN.Connect = vpnConnect
		}
		if disconnectExists {
			ctx.VPN.Disconnect = vpnDisconnect
		}
	}
	return nil
}

func removeContextFields(ctx *Context, raw any) error {
	providers, err := stringSliceArg(raw, "removeProviders")
	if err != nil {
		return err
	}
	for _, provider := range providers {
		switch provider {
		case "aws":
			ctx.AWS = nil
		case "github":
			ctx.GitHub = nil
		case "vpn":
			ctx.VPN = nil
		case "repositories":
			ctx.Repositories = nil
		case "environment":
			ctx.Environment = nil
		case "description":
			ctx.Description = ""
		default:
			return fmt.Errorf("unsupported removeProviders value %q; use aws, github, vpn, repositories, environment, or description", provider)
		}
	}
	return nil
}

func removeEnvironmentFields(ctx *Context, raw any) error {
	keys, err := stringSliceArg(raw, "removeEnvironment")
	if err != nil {
		return err
	}
	for _, key := range keys {
		delete(ctx.Environment, key)
	}
	if len(ctx.Environment) == 0 {
		ctx.Environment = nil
	}
	return nil
}

func optionalStringArg(args map[string]any, name string) (string, bool, error) {
	raw, exists := args[name]
	if !exists {
		return "", false, nil
	}
	value, ok := raw.(string)
	if !ok {
		return "", true, fmt.Errorf("%s must be a string", name)
	}
	return value, true, nil
}

func optionalStringSliceArg(args map[string]any, name string) ([]string, bool, error) {
	raw, exists := args[name]
	if !exists {
		return nil, false, nil
	}
	values, err := stringSliceArg(raw, name)
	return values, true, err
}

func stringSliceArg(raw any, name string) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	values, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be an array of strings", name)
	}
	result := make([]string, len(values))
	for i, value := range values {
		item, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("%s item %d must be a string", name, i)
		}
		result[i] = item
	}
	return result, nil
}

func stringMapArg(args map[string]any, name string) (map[string]string, bool, error) {
	raw, exists := args[name]
	if !exists {
		return nil, false, nil
	}
	values, ok := raw.(map[string]any)
	if !ok {
		return nil, true, fmt.Errorf("%s must be an object of string values", name)
	}
	result := make(map[string]string, len(values))
	for key, rawValue := range values {
		value, ok := rawValue.(string)
		if !ok {
			return nil, true, fmt.Errorf("%s.%s must be a string", name, key)
		}
		result[key] = value
	}
	return result, true, nil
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
	repositories := make([]string, 0, len(ctx.Repositories))
	for _, remote := range ctx.Repositories {
		// Summaries are exposed to MCP clients; canonicalization removes any
		// username/password or token embedded in an older manually edited URL.
		if canonical, err := normalizeGitRemote(remote); err == nil {
			repositories = append(repositories, canonical)
		}
	}
	summary := mcpContextSummary{Name: name, Description: ctx.Description, Repositories: repositories, Providers: providers, Environment: envKeys}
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
