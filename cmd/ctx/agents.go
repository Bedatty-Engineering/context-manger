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

func setupAgentClients(args []string) error {
	selected := map[string]bool{}
	dryRun, allowExec, explicit := false, false, false
	for _, arg := range args {
		switch arg {
		case "--help", "-h":
			fmt.Fprintf(os.Stdout, "Usage: %s agent setup [--codex] [--claude] [--dry-run] [--allow-exec]\n", commandName())
			return nil
		case "--codex":
			selected["codex"], explicit = true, true
		case "--claude":
			selected["claude"], explicit = true, true
		case "--dry-run":
			dryRun = true
		case "--allow-exec":
			allowExec = true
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

	for _, client := range clients {
		exists, err := agentMCPExists(client)
		if err != nil {
			return fmt.Errorf("inspect %s MCP settings: %w", client.name, err)
		}
		if exists {
			fmt.Printf("  %s: a server named ctx already exists; left unchanged", client.name)
			if allowExec {
				fmt.Print(" (remove it and rerun setup to change its command permissions)")
			}
			fmt.Println()
			continue
		}
		command := append([]string{executable}, mcpArgs...)
		var addArgs []string
		switch client.name {
		case "codex":
			addArgs = append([]string{"mcp", "add", "ctx", "--"}, command...)
		case "claude":
			addArgs = append([]string{"mcp", "add", "--transport", "stdio", "--scope", "user", "ctx", "--"}, command...)
		}
		if dryRun {
			fmt.Printf("  %s: would add user MCP server `ctx` using %q\n", client.name, command)
			continue
		}
		output, err := exec.Command(client.bin, addArgs...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("register ctx with %s: %w: %s", client.name, err, strings.TrimSpace(string(output)))
		}
		fmt.Printf("  %s: MCP server registered\n", client.name)
	}

	for _, client := range clients {
		path, body, err := agentInstructionFile(client.name)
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
		fmt.Println("\nNext: add a repository remote to a context with `ctx setup`, then restart the agent client.")
	}
	return nil
}

func agentMCPExists(client agentClient) (bool, error) {
	// Query only the ctx entry. Claude's `mcp list` health-checks all approved
	// remote servers, which is unrelated to configuring this local integration.
	output, err := exec.Command(client.bin, "mcp", "get", "ctx").CombinedOutput()
	if err != nil {
		message := strings.ToLower(string(output))
		if strings.Contains(message, "no mcp server named") || strings.Contains(message, "not found") {
			return false, nil
		}
		return false, fmt.Errorf("inspect ctx MCP entry: %w: %s", err, strings.TrimSpace(string(output)))
	}
	return true, nil
}

func agentInstructionFile(client string) (string, string, error) {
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
	body := fmt.Sprintf(`## ctx context manager (%s)

- For tasks that use AWS, GitHub, VPN, or configured environment settings, call the `+"`context.detect`"+` MCP tool first; omit `+"`remote`"+` to use this repository's origin remote.
- If no context matches, inspect `+"`context.list`"+` and choose only when the context description makes the intended environment clear.
- Use `+"`context.plan`"+` or `+"`context.resolve`"+` before activation. Do not request or print configured environment variable values.
- Run commands in a context with `+"`%s exec <context> -- <command> [args...]`"+`. Treat VPN and cloud operations as external actions and get user direction before invoking them.
- `+"`context.exec`"+` is available only when the registered server was configured with `+"`ctx mcp --allow-exec`"+`. The normal setup keeps it disabled, and agent setup leaves existing server registrations unchanged.
	`, title, commandName())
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
		parts := strings.SplitN(remote, ":", 2)
		if len(parts) != 2 {
			return "", fmt.Errorf("unsupported Git remote %q", remote)
		}
		host := strings.TrimPrefix(parts[0], "git@")
		if at := strings.LastIndex(host, "@"); at >= 0 {
			host = host[at+1:]
		}
		return canonicalRepository(host, parts[1])
	}
	parsed, err := url.Parse(remote)
	if err != nil {
		return "", fmt.Errorf("parse %q: %w", remote, err)
	}
	if parsed.Scheme == "" {
		parsed, err = url.Parse("https://" + remote)
		if err != nil {
			return "", fmt.Errorf("parse %q: %w", remote, err)
		}
	}
	if parsed.Hostname() == "" {
		return "", fmt.Errorf("unsupported Git remote %q", remote)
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
