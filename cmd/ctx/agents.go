package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	ctxInstructionsStart = "<!-- ctx:agent-instructions:start -->"
	ctxInstructionsEnd   = "<!-- ctx:agent-instructions:end -->"
)

type agentClient struct {
	name string
	bin  string
}

type providerMCP struct {
	name string
	bin  string
}

func setupAgentClients(args []string) error {
	selected := map[string]bool{}
	dryRun, allowExec, allowManage, explicit := false, false, false, false
	for _, arg := range args {
		switch arg {
		case "--help", "-h":
			fmt.Fprintf(os.Stdout, "Usage: %s agent setup [--codex] [--claude] [--dry-run] [--allow-exec] [--allow-manage]\n", commandName())
			return nil
		case "--codex":
			selected["codex"], explicit = true, true
		case "--claude":
			selected["claude"], explicit = true, true
		case "--dry-run":
			dryRun = true
		case "--allow-exec":
			allowExec = true
		case "--allow-manage":
			allowManage = true
		default:
			return fmt.Errorf("unknown agent setup option %q (try: %s agent setup --help)", arg, commandName())
		}
	}
	if !explicit {
		for _, name := range []string{"codex", "claude"} {
			if _, err := exec.LookPath(name); err == nil {
				selected[name] = true
			}
		}
	}
	if len(selected) == 0 {
		return errors.New("no supported AI agent CLI found; install Codex or Claude Code, or select one with --codex/--claude")
	}

	clients := make([]agentClient, 0, len(selected))
	for _, name := range []string{"codex", "claude"} {
		if !selected[name] {
			continue
		}
		bin, err := exec.LookPath(name)
		if err != nil {
			return fmt.Errorf("%s was selected but is not installed or not on PATH", name)
		}
		clients = append(clients, agentClient{name: name, bin: bin})
	}
	providers := discoverProviderMCPs()

	if dryRun {
		fmt.Println("AI agent setup preview (no files or agent settings will be changed)")
	} else {
		fmt.Println("Connecting AI agents to ctx")
	}
	if allowExec {
		fmt.Println("  MCP command access: requested (--allow-exec; existing servers are left unchanged)")
	} else {
		fmt.Println("  MCP command access: off (read-only discovery)")
	}
	if allowManage {
		fmt.Println("  Context management: requested (--allow-manage; existing servers are left unchanged)")
	} else {
		fmt.Println("  Context management: off (read-only discovery)")
	}
	for _, provider := range providers {
		if provider.bin == "" {
			fmt.Printf("  %s: binary not found on PATH; provider MCP skipped\n", provider.name)
		} else {
			fmt.Printf("  %s: read-only provider MCP available (%s)\n", provider.name, provider.bin)
		}
	}

	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("find ctx executable: %w", err)
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		return fmt.Errorf("resolve ctx executable: %w", err)
	}
	mcpArgs := []string{"mcp"}
	if allowExec {
		mcpArgs = append(mcpArgs, "--allow-exec")
	}
	if allowManage {
		mcpArgs = append(mcpArgs, "--allow-manage")
	}

	for _, client := range clients {
		command := append([]string{executable}, mcpArgs...)
		if err := registerAgentMCP(client, "ctx", command, dryRun, allowExec || allowManage); err != nil {
			return err
		}
		for _, provider := range providers {
			if provider.bin == "" {
				continue
			}
			if err := registerAgentMCP(client, provider.name, []string{provider.bin, "mcp"}, dryRun, false); err != nil {
				return err
			}
		}
	}

	for _, client := range clients {
		path, body, err := agentInstructionFile(client.name, allowManage, allowExec)
		if err != nil {
			return err
		}
		if dryRun {
			fmt.Printf("  %s instructions: would add or update %s\n", client.name, path)
			continue
		}
		if err := updateManagedInstructions(path, body); err != nil {
			return fmt.Errorf("update %s agent instructions: %w", client.name, err)
		}
		fmt.Printf("  %s instructions: updated %s\n", client.name, path)
	}
	if !dryRun {
		fmt.Println("\nNext: add a repository remote to a context with `ctx setup`, then restart the agent client. awsp and ghp MCPs stay read-only; authentication and account changes remain opt-in in their provider CLIs.")
	}
	return nil
}

func discoverProviderMCPs() []providerMCP {
	providers := make([]providerMCP, 0, 2)
	for _, name := range []string{"awsp", "ghp"} {
		bin, err := exec.LookPath(name)
		if err != nil {
			providers = append(providers, providerMCP{name: name})
			continue
		}
		providers = append(providers, providerMCP{name: name, bin: bin})
	}
	return providers
}

func registerAgentMCP(client agentClient, serverName string, command []string, dryRun, permissionChangeRequested bool) error {
	exists, err := agentMCPExists(client, serverName)
	if err != nil {
		return fmt.Errorf("inspect %s MCP settings: %w", client.name, err)
	}
	if exists {
		fmt.Printf("  %s: MCP server %q already exists; left unchanged", client.name, serverName)
		if serverName == "ctx" && permissionChangeRequested {
			fmt.Print(" (remove it and rerun setup to change its permissions)")
		}
		fmt.Println()
		return nil
	}
	var addArgs []string
	switch client.name {
	case "codex":
		addArgs = append([]string{"mcp", "add", serverName, "--"}, command...)
	case "claude":
		addArgs = append([]string{"mcp", "add", "--transport", "stdio", "--scope", "user", serverName, "--"}, command...)
	default:
		return fmt.Errorf("unsupported agent client %q", client.name)
	}
	if dryRun {
		fmt.Printf("  %s: would run %s %q\n", client.name, client.bin, addArgs)
		return nil
	}
	output, err := exec.Command(client.bin, addArgs...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("register MCP server %q with %s: %w: %s", serverName, client.name, err, strings.TrimSpace(string(output)))
	}
	fmt.Printf("  %s: MCP server %q registered\n", client.name, serverName)
	return nil
}

func agentMCPExists(client agentClient, serverName string) (bool, error) {
	// Query only this entry. Claude's `mcp list` health-checks all approved
	// remote servers, which is unrelated to configuring local integrations.
	output, err := exec.Command(client.bin, "mcp", "get", serverName).CombinedOutput()
	if err != nil {
		message := strings.ToLower(string(output))
		if strings.Contains(message, "no mcp server named") || strings.Contains(message, "not found") {
			return false, nil
		}
		return false, fmt.Errorf("inspect MCP entry %q: %w: %s", serverName, err, strings.TrimSpace(string(output)))
	}
	return true, nil
}

func agentInstructionFile(client string, allowManage, allowExec bool) (string, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", err
	}
	path, title := "", ""
	switch client {
	case "codex":
		path, title = filepath.Join(home, ".codex", "AGENTS.md"), "Codex"
	case "claude":
		path, title = filepath.Join(home, ".claude", "CLAUDE.md"), "Claude Code"
	default:
		return "", "", fmt.Errorf("unsupported agent client %q", client)
	}
	managementGuidance := "- Context creation and changes are disabled. Ask the user to rerun `ctx agent setup --allow-manage` if context management is needed."
	if allowManage {
		managementGuidance = strings.Join([]string{
			"- Use `context.create` and `context.update` to prepare environments when needed. Ask only for missing choices; do not ask for or print secrets.",
			"- Context values are stored in the local JSON file and are not a secrets manager. Keep secret values in the existing provider credential stores.",
			"- Delete a context only when the user explicitly asks; `context.delete` requires its exact name as `confirmName`.",
			"- `--allow-manage` permits local context configuration changes. It does not permit command execution; that separately requires `--allow-exec`.",
			"- Existing `ctx` MCP registrations are not replaced by setup. Remove and re-add the server to change its permission flags.",
			"- If a context management tool is unavailable, this client may have had an older `ctx` MCP registration; remove it and rerun `ctx agent setup --allow-manage`.",
		}, "\n")
	}
	executionGuidance := "- This setup does not grant the `context.exec` MCP tool. If it is unavailable, do not invoke `ctx exec` or `ctx shell` through a shell tool as a workaround; ask the user before running commands in a context. `--allow-exec` controls MCP access only; the CLI remains directly callable by a human."
	if allowExec {
		executionGuidance = "- When the `context.exec` MCP tool is available, use it to run commands in a context. It starts AWS/VPN sessions and may have external side effects, so get user direction before cloud or VPN operations. `--allow-exec` enables this MCP tool; the CLI remains separately callable by a human."
	}
	body := fmt.Sprintf(`## ctx context manager (%s)

- For tasks that use AWS, GitHub, VPN, or configured environment settings, call the `+"`context.detect`"+` MCP tool first; omit `+"`remote`"+` to use this repository's origin remote.
- When the `+"`awsp`"+` MCP is available, call `+"`awsp.profiles.list`"+` to choose a valid local AWS profile name and use it in `+"`awsProfile`"+`.
- When the `+"`ghp`"+` MCP is available, call `+"`ghp.accounts.list`"+` to choose a valid GitHub account name and use it in `+"`githubUser`"+`.
- If no context matches, inspect `+"`context.list`"+` and choose only when the context description makes the intended environment clear.
- Use `+"`context.plan`"+` or `+"`context.resolve`"+` before activation. Do not request or print configured environment variable values.

%s

%s
	`, title, managementGuidance, executionGuidance)
	return path, managedInstructionBlock(body), nil
}

func managedInstructionBlock(body string) string {
	return ctxInstructionsStart + "\n" + strings.TrimSpace(body) + "\n" + ctxInstructionsEnd
}

func updateManagedInstructions(path, block string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	contents, err := os.ReadFile(path)
	mode := os.FileMode(0600)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if err == nil {
		if info, statErr := os.Stat(path); statErr == nil {
			mode = info.Mode().Perm()
		}
	}
	updated, err := replaceManagedInstructionBlock(string(contents), block)
	if err != nil {
		return err
	}
	if updated == string(contents) {
		return nil
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ctx-instructions-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.WriteString(updated); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

func replaceManagedInstructionBlock(contents, block string) (string, error) {
	start := strings.Index(contents, ctxInstructionsStart)
	end := strings.Index(contents, ctxInstructionsEnd)
	if (start == -1) != (end == -1) || (start != -1 && end < start) {
		return "", errors.New("managed ctx instruction markers are incomplete or out of order; edit the file manually")
	}
	if start >= 0 {
		end += len(ctxInstructionsEnd)
		return contents[:start] + block + contents[end:], nil
	}
	if contents == "" {
		return block + "\n", nil
	}
	separator := "\n"
	if !strings.HasSuffix(contents, "\n") {
		separator = "\n\n"
	}
	return contents + separator + block + "\n", nil
}

func normalizeGitRemote(remote string) (string, error) {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return "", errors.New("value cannot be empty")
	}
	if strings.HasPrefix(remote, "git@") || strings.Contains(remote, ":") && !strings.Contains(remote, "://") {
		// SCP-style remotes may contain an SSH user (or even a legacy
		// user:password prefix). Drop everything before the final @ before
		// canonicalizing so summaries can never echo embedded credentials.
		if at := strings.LastIndex(remote, "@"); at >= 0 {
			remote = remote[at+1:]
		}
		parts := strings.SplitN(remote, ":", 2)
		if len(parts) != 2 {
			return "", errors.New("unsupported Git remote format")
		}
		return canonicalRepository(parts[0], parts[1])
	}
	parsed, err := url.Parse(remote)
	if err != nil {
		return "", errors.New("invalid Git remote URL")
	}
	if parsed.Scheme == "" {
		parsed, err = url.Parse("https://" + remote)
		if err != nil {
			return "", errors.New("invalid Git remote URL")
		}
	}
	if parsed.Hostname() == "" {
		return "", errors.New("unsupported Git remote URL")
	}
	return canonicalRepository(parsed.Hostname(), parsed.Path)
}

func canonicalRepository(host, path string) (string, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	path = strings.Trim(strings.TrimSpace(path), "/")
	path = strings.TrimSuffix(path, ".git")
	path = strings.ToLower(path)
	if host == "" || path == "" || strings.ContainsAny(host+path, "\t\r\n") {
		return "", errors.New("remote must include a host and repository path")
	}
	return host + "/" + path, nil
}

func detectContext(remote string) (string, error) {
	if strings.TrimSpace(remote) == "" {
		cmd := exec.Command("git", "remote", "get-url", "origin")
		output, err := cmd.Output()
		if err != nil {
			return "", errors.New("could not detect a repository origin remote; pass remote explicitly or run this tool from a Git checkout")
		}
		remote = strings.TrimSpace(string(output))
	}
	normalized, err := normalizeGitRemote(remote)
	if err != nil {
		return "", fmt.Errorf("invalid repository remote: %w", err)
	}
	cfg, err := loadConfig()
	if err != nil {
		return "", err
	}
	matches := []string{}
	for name, context := range cfg.Contexts {
		if err := validate(name, context); err != nil {
			return "", err
		}
		for _, candidate := range context.Repositories {
			canonical, err := normalizeGitRemote(candidate)
			if err != nil {
				return "", fmt.Errorf("context %q has invalid repository mapping: %w", name, err)
			}
			if canonical == normalized {
				matches = append(matches, name)
				break
			}
		}
	}
	sort.Strings(matches)
	switch len(matches) {
	case 0:
		return marshalToolResult(map[string]any{"status": "not_found", "remote": normalized, "nextStep": "Run ctx setup and associate this repository remote with a context."})
	case 1:
		context, err := getContext(matches[0])
		if err != nil {
			return "", err
		}
		return marshalToolResult(map[string]any{"status": "matched", "remote": normalized, "context": summarizeContext(matches[0], context)})
	default:
		return "", fmt.Errorf("repository %s matches multiple contexts (%s); remove duplicate repository mappings", normalized, strings.Join(matches, ", "))
	}
}
