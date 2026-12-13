package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

const configName = "contexts.json"

var errExitDashboard = errors.New("exit context manager")

type Context struct {
	Description  string            `json:"description,omitempty"`
	Repositories []string          `json:"repositories,omitempty"`
	AWS          *AWSConfig        `json:"aws,omitempty"`
	GitHub       *GitHubConfig     `json:"github,omitempty"`
	Environment  map[string]string `json:"environment,omitempty"`
	VPN          *VPNConfig        `json:"vpn,omitempty"`
}

type AWSConfig struct {
	Profile string `json:"profile"`
}

type GitHubConfig struct {
	Host string `json:"host,omitempty"`
	User string `json:"user,omitempty"`
}

type VPNConfig struct {
	Connect    []string `json:"connect"`
	Disconnect []string `json:"disconnect,omitempty"`
}

type Config struct {
	Contexts map[string]Context `json:"contexts"`
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "ctx:", err)
		var exitErr *commandExitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.code)
		}
		os.Exit(1)
	}
}

type commandExitError struct{ code int }

func (e *commandExitError) Error() string {
	return fmt.Sprintf("command exited with status %d", e.code)
}

func run(args []string) error {
	shellOutput := false
	if len(args) > 0 && args[0] == "--shell-output" {
		shellOutput = true
		args = args[1:]
	}
	if len(args) == 0 {
		return openDashboard()
	}
	switch args[0] {
	case "help", "-h", "--help":
		usage(os.Stdout)
		return nil
	case "init":
		return initConfig()
	case "config":
		if len(args) != 1 {
			return fmt.Errorf("usage: %s config", commandName())
		}
		return editConfig()
	case "setup":
		if len(args) > 2 {
			return fmt.Errorf("usage: %s setup [context]", commandName())
		}
		name := ""
		if len(args) == 2 {
			name = args[1]
		}
		if err := configureContext(name); err != nil {
			return err
		}
		return openDashboard()
	case "use":
		if len(args) != 2 {
			return fmt.Errorf("usage: %s use <context>", commandName())
		}
		return useContext(args[1], shellOutput)
	case "clear":
		if len(args) != 1 {
			return fmt.Errorf("usage: %s clear", commandName())
		}
		return clearContext(shellOutput)
	case "mcp":
		allowExec, allowManage := false, false
		for _, option := range args[1:] {
			switch option {
			case "--allow-exec":
				allowExec = true
			case "--allow-manage":
				allowManage = true
			default:
				return fmt.Errorf("usage: %s mcp [--allow-exec] [--allow-manage]", commandName())
			}
		}
		return serveMCP(allowExec, allowManage)
	case "agent":
		if len(args) < 2 || args[1] != "setup" {
			return errors.New("usage: ctx agent setup [--codex] [--claude] [--dry-run] [--allow-exec] [--allow-manage]")
		}
		return setupAgentClients(args[2:])
	case "select":
		if len(args) != 1 {
			return errors.New("usage: ctx select")
		}
		err := selectAndOpenShell()
		if errors.Is(err, errExitDashboard) {
			return nil
		}
		return err
	case "list":
		return listContexts()
	case "current":
		return showCurrentSession()
	case "doctor":
		return doctor()
	case "plan":
		if len(args) != 2 {
			return errors.New("usage: ctx plan <context>")
		}
		return plan(args[1])
	case "exec":
		return execCommand(args[1:])
	case "shell":
		return shellCommand(args[1:])
	default:
		return fmt.Errorf("unknown command %q (try: ctx help)", args[0])
	}
}

func usage(w io.Writer) {
	command := commandName()
	fmt.Fprintf(w, `%s — operational context manager

Usage:
  %s                            Open the interactive menu (needs fzf)
  %s config                     Edit context configuration
  %s setup [context]             Configure a context with awsp and ghp
  %s use <context>               Switch the current shell to a context (requires shell integration)
  %s clear                       Clear the current ctx environment (requires shell integration)
  %s select                     Choose a context and open its shell
  %s init
  %s list
  %s plan <context>
  %s exec <context> -- <command> [args...]
  %s shell <context>
  %s current
  %s doctor
  %s mcp [options]              Start MCP (management and execution are opt-in)
  %s agent setup [options]      Connect Codex/Claude and install ctx guidance
  %s help

Contexts live in the OS config directory under ctx/contexts.json. See README.md for configuration examples.
`, command, command, command, command, command, command, command, command, command, command, command, command, command, command, command, command, command)
}

func commandName() string {
	name := filepath.Base(os.Args[0])
	if name == "" || name == "." {
		return "ctx"
	}
	return name
}

func configPath() (string, error) {
	if p := os.Getenv("CTX_CONFIG"); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "ctx", configName), nil
}

func loadConfig() (Config, error) {
	p, err := configPath()
	if err != nil {
		return Config{}, err
	}
	return loadConfigAt(p)
}

func loadConfigAt(path string) (Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		command := commandName()
		return Config{}, fmt.Errorf("read %s: %w (run `%s init` to create it)", path, err, command)
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if cfg.Contexts == nil {
		return Config{}, errors.New("configuration must contain a contexts object")
	}
	return cfg, nil
}

func initConfig() error {
	p, err := configPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(p); err == nil {
		return fmt.Errorf("configuration already exists: %s", p)
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		return err
	}
	data := []byte(`{
  "contexts": {
    "example/development": {
      "description": "Example development environment",
      "aws": { "profile": "development" },
      "github": { "host": "github.com", "user": "work" },
      "environment": { "APP_ENV": "development" }
    }
  }
}
`)
	if err := os.WriteFile(p, data, 0600); err != nil {
		return err
	}
	fmt.Printf("Created %s\nEdit it with `%s config`, then run `%s`.\n", p, commandName(), commandName())
	return nil
}

func openDashboard() error {
	if _, err := exec.LookPath("fzf"); err != nil {
		return fmt.Errorf("fzf is required for the interactive menu; use `%s config` or install fzf", commandName())
	}
	printBanner()
	options := "Open a context shell\nConfigure contexts\nConnect AI agents\nExit\n"
	for {
		cmd := exec.Command("fzf", "--prompt=ctx > ", "--header=Choose an action", "--layout=reverse", "--height=~40%", "--border=rounded", "--border-label= ctx ")
		cmd.Stdin = strings.NewReader(options)
		cmd.Stderr = os.Stderr
		selected, err := cmd.Output()
		if err != nil {
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) && (exitErr.ExitCode() == 1 || exitErr.ExitCode() == 130) {
				return nil
			}
			return fmt.Errorf("interactive menu failed: %w", err)
		}
		switch strings.TrimSpace(string(selected)) {
		case "Open a context shell":
			if err := selectAndOpenShell(); err != nil {
				if errors.Is(err, errExitDashboard) {
					return nil
				}
				var exitErr *commandExitError
				if errors.As(err, &exitErr) {
					fmt.Fprintf(os.Stderr, "\nContext shell exited with status %d. Returning to the menu.\n", exitErr.code)
					continue
				}
				fmt.Fprintf(os.Stderr, "\nCould not open context shell: %v\nReturning to the menu.\n", err)
				continue
			}
		case "Configure contexts":
			if err := configureMenu(); err != nil {
				if errors.Is(err, errExitDashboard) {
					return nil
				}
				return err
			}
		case "Connect AI agents":
			if err := setupAgentClients(nil); err != nil {
				fmt.Fprintf(os.Stderr, "\nCould not configure AI agents: %v\nReturning to the menu.\n", err)
			}
		default:
			return nil
		}
	}
}

func printBanner() {
	active := os.Getenv("CTX_CONTEXT")
	if terminalOutput() {
		fmt.Println("\033[1;36m╭──────────────────────────────────────────╮")
		fmt.Println("│  ctx                                     │")
		fmt.Println("│  Operational context manager             │")
		fmt.Println("╰──────────────────────────────────────────╯\033[0m")
	} else {
		fmt.Println("╭──────────────────────────────────────────╮")
		fmt.Println("│  ctx                                     │")
		fmt.Println("│  Operational context manager             │")
		fmt.Println("╰──────────────────────────────────────────╯")
	}
	if active != "" {
		fmt.Printf("  Active session: %s\n", active)
	} else {
		fmt.Println("  No active session")
	}
	fmt.Println()
}

func editConfig() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if err := initConfig(); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	// VS Code is a GUI editor: open the real config without --wait so the
	// command can return to the shell/dashboard while the editor stays open.
	if cmd, ok := vscodeEditorCommand(path); ok {
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("could not open configuration in VS Code: %w", err)
		}
		if err := cmd.Process.Release(); err != nil {
			return fmt.Errorf("VS Code opened, but its process could not be detached: %w", err)
		}
		fmt.Printf("Opened %s in VS Code. The terminal is ready; changes are saved when you save the file.\n", path)
		return nil
	}

	contents, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".contexts-edit-*.json")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	keepTemp := false
	defer func() {
		if !keepTemp {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(contents); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	cmd, err := configEditorCommand(tmpPath)
	if err != nil {
		return err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		keepTemp = true
		return fmt.Errorf("editor failed; edited copy preserved at %s: %w", tmpPath, err)
	}
	cfg, err := loadConfigAt(tmpPath)
	if err == nil {
		for name, context := range cfg.Contexts {
			if err = validate(name, context); err != nil {
				break
			}
		}
	}
	if err != nil {
		keepTemp = true
		return fmt.Errorf("configuration was not saved because it is invalid; edited copy preserved at %s: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		keepTemp = true
		return fmt.Errorf("could not replace configuration; edited copy preserved at %s: %w", tmpPath, err)
	}
	keepTemp = true // The temporary path was renamed into the active config.
	fmt.Printf("Saved context configuration to %s\n", path)
	return nil
}

func configEditorCommand(path string) (*exec.Cmd, error) {
	if editor := os.Getenv("VISUAL"); editor != "" {
		return commandFromEditorSetting(editor, path)
	}
	if editor := os.Getenv("EDITOR"); editor != "" {
		return commandFromEditorSetting(editor, path)
	}
	if editor, err := exec.LookPath("vi"); err == nil {
		return exec.Command(editor, path), nil
	}
	return nil, errors.New("no editor found; install VS Code or set VISUAL/EDITOR")
}

func vscodeEditorCommand(path string) (*exec.Cmd, bool) {
	if visual := os.Getenv("VISUAL"); visual != "" {
		parts := strings.Fields(visual)
		if len(parts) == 0 || filepath.Base(parts[0]) != "code" {
			return nil, false
		}
		return exec.Command(parts[0], "--reuse-window", path), true
	}
	if code, err := exec.LookPath("code"); err == nil {
		return exec.Command(code, "--reuse-window", path), true
	}
	const macOSCode = "/Applications/Visual Studio Code.app/Contents/Resources/app/bin/code"
	if _, err := os.Stat(macOSCode); err == nil {
		return exec.Command(macOSCode, "--reuse-window", path), true
	}
	return nil, false
}

func commandFromEditorSetting(editor, path string) (*exec.Cmd, error) {
	parts := strings.Fields(editor)
	if len(parts) == 0 {
		return nil, errors.New("VISUAL or EDITOR must name an editor executable")
	}
	return exec.Command(parts[0], append(parts[1:], path)...), nil
}

func listContexts() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	names := make([]string, 0, len(cfg.Contexts))
	for name := range cfg.Contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	active := os.Getenv("CTX_CONTEXT")
	if len(names) == 0 {
		fmt.Println("No contexts configured. Run `ctx setup` to create one.")
		return nil
	}
	printTitle("Configured contexts")
	fmt.Printf("%-3s %-24s %-5s %-7s %-5s %-4s  %s\n", "", "NAME", "AWS", "GITHUB", "ENV", "VPN", "DESCRIPTION")
	for _, name := range names {
		c := cfg.Contexts[name]
		marker := " "
		if name == active {
			marker = "●"
		}
		aws, github, vpn := "—", "—", "—"
		if c.AWS != nil {
			aws = c.AWS.Profile
		}
		if c.GitHub != nil {
			github = c.GitHub.Host
			if c.GitHub.User != "" {
				github = c.GitHub.User
			}
		}
		if c.VPN != nil {
			vpn = "yes"
		}
		envCount := "—"
		if len(c.Environment) > 0 {
			envCount = fmt.Sprintf("%d", len(c.Environment))
		}
		fmt.Printf("%-3s %-24s %-5s %-7s %-5s %-4s  %s\n", marker, truncateCell(name, 24), truncateCell(aws, 5), truncateCell(github, 7), envCount, vpn, c.Description)
	}
	if active != "" {
		fmt.Println("\n● Active in this shell")
	}
	return nil
}

func truncateCell(value string, width int) string {
	if len(value) > width && width > 1 {
		return value[:width-1] + "…"
	}
	return value
}

func printTitle(title string) {
	if terminalOutput() {
		fmt.Printf("\033[1;36m%s\033[0m\n", title)
		return
	}
	fmt.Println(title)
}

func showCurrentSession() error {
	name := os.Getenv("CTX_CONTEXT")
	if name == "" {
		printTitle("No active ctx context")
		fmt.Println("This shell has no context managed by ctx.")
		if profile := os.Getenv("AWS_PROFILE"); profile != "" {
			fmt.Printf("AWS profile in shell: %s (not managed by ctx)\n", profile)
		}
		if host := os.Getenv("GH_HOST"); host != "" {
			fmt.Printf("GitHub host in shell: %s (not managed by ctx)\n", host)
		}
		return nil
	}
	c, err := getContext(name)
	if err != nil {
		return fmt.Errorf("active context %q could not be loaded: %w", name, err)
	}
	printContextCard("Active context", name, c)
	fmt.Println("\nSession")
	if c.AWS != nil {
		profile := os.Getenv("AWS_PROFILE")
		if profile == "" {
			profile = "configured, currently unset"
		}
		fmt.Printf("  AWS profile: %s\n", profile)
	}
	if c.GitHub != nil {
		user := c.GitHub.User
		if user == "" {
			user = "account not selected"
		}
		fmt.Printf("  GitHub account: %s@%s\n", user, effectiveGitHubHost(*c.GitHub))
	}
	keys := make([]string, 0, len(c.Environment))
	for key := range c.Environment {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		fmt.Println("  Context variables: none")
	} else {
		set, missing := []string{}, []string{}
		for _, key := range keys {
			if _, ok := os.LookupEnv(key); ok {
				set = append(set, key)
			} else {
				missing = append(missing, key)
			}
		}
		fmt.Printf("  Context variables set: %s\n", joinOrNone(set))
		if len(missing) > 0 {
			fmt.Printf("  Context variables missing: %s\n", strings.Join(missing, ", "))
		}
	}
	if c.VPN != nil {
		fmt.Println("  VPN: configured")
	} else {
		fmt.Println("  VPN: not configured")
	}
	return nil
}

func joinOrNone(values []string) string {
	if len(values) == 0 {
		return "none"
	}
	return strings.Join(values, ", ")
}

func printContextCard(title, name string, c Context) {
	printContextCardTo(os.Stdout, title, name, c)
}

func printContextCardTo(w io.Writer, title, name string, c Context) {
	if terminalOutput() {
		fmt.Fprintf(w, "\033[1;36m%s\033[0m\n", title)
	} else {
		fmt.Fprintln(w, title)
	}
	if terminalOutput() {
		fmt.Fprintf(w, "\033[1m%s\033[0m", name)
	} else {
		fmt.Fprint(w, name)
	}
	if c.Description != "" {
		fmt.Fprintf(w, "  ·  %s", c.Description)
	}
	fmt.Fprintln(w)
	aws, github, vpn := "Not configured", "Not configured", "Not configured"
	if c.AWS != nil {
		aws = c.AWS.Profile
	}
	if c.GitHub != nil {
		github = effectiveGitHubHost(*c.GitHub)
		if c.GitHub.User != "" {
			github = c.GitHub.User + " @ " + github
		}
	}
	if c.VPN != nil {
		vpn = "Configured"
	}
	fmt.Fprintf(w, "  AWS          %s\n", aws)
	fmt.Fprintf(w, "  GitHub       %s\n", github)
	keys := make([]string, 0, len(c.Environment))
	for key := range c.Environment {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	fmt.Fprintf(w, "  Environment  %s\n", joinOrNone(keys))
	fmt.Fprintf(w, "  VPN          %s\n", vpn)
}

func effectiveGitHubHost(c GitHubConfig) string {
	if c.Host == "" {
		return "github.com"
	}
	return c.Host
}

func selectAndOpenShell() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	names := make([]string, 0, len(cfg.Contexts))
	for name := range cfg.Contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	if _, err := exec.LookPath("fzf"); err != nil {
		return errors.New("fzf is required for interactive selection; install fzf or use `ctx shell <context>`")
	}
	var options strings.Builder
	for _, name := range names {
		if err := validate(name, cfg.Contexts[name]); err != nil {
			return err
		}
		if strings.ContainsAny(name, "\t\r\n") || strings.ContainsAny(cfg.Contexts[name].Description, "\t\r\n") {
			return fmt.Errorf("context %q contains a tab or newline and cannot appear in the interactive picker", name)
		}
		options.WriteString("Context: ")
		options.WriteString(name)
		options.WriteByte('\t')
		options.WriteString(cfg.Contexts[name].Description)
		options.WriteByte('\n')
	}
	options.WriteString("Return to previous menu\tReturn\n")
	options.WriteString("Exit ctx\tExit\n")
	cmd := exec.Command("fzf", "--prompt=ctx > ", "--header=Choose a context to open its shell", "--layout=reverse", "--height=~40%", "--border=rounded", "--border-label= ctx ", "--with-nth=1,2")
	cmd.Stdin = strings.NewReader(options.String())
	cmd.Stderr = os.Stderr
	selected, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && (exitErr.ExitCode() == 1 || exitErr.ExitCode() == 130) {
			return nil
		}
		return fmt.Errorf("context picker failed: %w", err)
	}
	selected = []byte(strings.TrimSuffix(string(selected), "\n"))
	if len(selected) == 0 {
		return nil
	}
	selectedName := strings.SplitN(string(selected), "\t", 2)[0]
	if selectedName == "Return to previous menu" {
		return nil
	}
	if selectedName == "Exit ctx" {
		return errExitDashboard
	}
	name := strings.TrimPrefix(selectedName, "Context: ")
	if err := shellCommand([]string{name}); err != nil {
		return err
	}
	// The context picker is opened from the user's shell. Once its child shell
	// exits normally, close the dashboard too so the prompt is returned instead
	// of unexpectedly presenting the ctx menu again.
	return errExitDashboard
}

func getContext(name string) (Context, error) {
	cfg, err := loadConfig()
	if err != nil {
		return Context{}, err
	}
	c, ok := cfg.Contexts[name]
	if !ok {
		return Context{}, fmt.Errorf("context %q not found", name)
	}
	if err := validate(name, c); err != nil {
		return Context{}, err
	}
	return c, nil
}

func validate(name string, c Context) error {
	if strings.TrimSpace(name) == "" || name != strings.TrimSpace(name) || strings.ContainsAny(name, "\t\r\n") {
		return errors.New("context name must be non-empty and contain no surrounding spaces or line breaks")
	}
	for k := range c.Environment {
		if !isShellVariableName(k) {
			return fmt.Errorf("context %q has invalid environment variable name %q", name, k)
		}
	}
	for _, remote := range c.Repositories {
		if _, err := normalizeGitRemote(remote); err != nil {
			return fmt.Errorf("context %q has invalid repository remote: %w", name, err)
		}
	}
	reserved := map[string]bool{
		"AWS_PROFILE": true, "AWS_DEFAULT_PROFILE": true, "AWS_REGION": true, "AWS_DEFAULT_REGION": true,
		"AWS_ACCESS_KEY_ID": true, "AWS_SECRET_ACCESS_KEY": true, "AWS_SESSION_TOKEN": true,
		"AWS_SECURITY_TOKEN": true, "AWS_WEB_IDENTITY_TOKEN_FILE": true, "AWS_ROLE_ARN": true,
		"AWS_CONTAINER_CREDENTIALS_RELATIVE_URI": true, "AWS_CONTAINER_CREDENTIALS_FULL_URI": true,
		"AWS_CONTAINER_AUTHORIZATION_TOKEN": true, "AWS_CONTAINER_AUTHORIZATION_TOKEN_FILE": true,
		"GH_HOST": true, "GH_TOKEN": true, "GH_ENTERPRISE_TOKEN": true, "CTX_CONTEXT": true, "CTX_MANAGED_VARS": true,
		"CTX_BIN": true, "CTX_DEV_BIN": true,
	}
	for k, v := range c.Environment {
		if strings.IndexByte(v, 0) >= 0 {
			return fmt.Errorf("context %q: environment variable %s contains a null byte", name, k)
		}
		if reserved[k] {
			return fmt.Errorf("context %q: environment variable %s is managed by ctx", name, k)
		}
	}
	if c.AWS != nil && strings.TrimSpace(c.AWS.Profile) == "" {
		return fmt.Errorf("context %q: aws.profile is required", name)
	}
	if c.VPN != nil && len(c.VPN.Connect) == 0 {
		return fmt.Errorf("context %q: vpn.connect must be a non-empty argument array", name)
	}
	return nil
}

func plan(name string) error {
	c, err := getContext(name)
	if err != nil {
		return err
	}
	printContextCard("Context plan", name, c)
	fmt.Println("\nActivation steps")
	if c.AWS != nil {
		fmt.Printf("  AWS: awsp use %s (SSO authentication may prompt)\n", c.AWS.Profile)
	}
	if c.GitHub != nil {
		host := c.GitHub.Host
		if host == "" {
			host = "github.com"
		}
		fmt.Printf("  GitHub: host=%s", host)
		if c.GitHub.User != "" {
			fmt.Printf(", user=%s (token scoped to child process)", c.GitHub.User)
		}
		fmt.Println()
	}
	keys := make([]string, 0, len(c.Environment))
	for k := range c.Environment {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("  Export %s=<configured>\n", k)
	}
	if c.VPN != nil {
		fmt.Printf("  VPN connect: %q\n", c.VPN.Connect)
		if len(c.VPN.Disconnect) > 0 {
			fmt.Printf("  VPN cleanup: %q\n", c.VPN.Disconnect)
		}
	}
	fmt.Println("\nPreview only · no commands were run and no credentials were checked.")
	return nil
}

func doctor() error {
	required := make(map[string]bool)
	cfg, err := loadConfig()
	if err != nil {
		fmt.Println("config   invalid or missing:", err)
		return errors.New("fix the context configuration before using ctx")
	}
	for name, c := range cfg.Contexts {
		if err := validate(name, c); err != nil {
			fmt.Printf("config   invalid context %q: %v\n", name, err)
			return errors.New("fix the context configuration before using ctx")
		}
		if c.AWS != nil {
			required["awsp"], required["aws"] = true, true
		}
		if c.GitHub != nil && c.GitHub.User != "" {
			required["ghp"], required["gh"] = true, true
		}
		if c.VPN != nil {
			required[c.VPN.Connect[0]] = true
			if len(c.VPN.Disconnect) > 0 {
				required[c.VPN.Disconnect[0]] = true
			}
		}
	}
	allOK := true
	for _, bin := range []string{"awsp", "ghp", "gh", "aws"} {
		path, err := exec.LookPath(bin)
		if err != nil {
			fmt.Printf("missing  %s\n", bin)
			if required[bin] {
				allOK = false
			}
		} else {
			fmt.Printf("found    %s (%s)\n", bin, path)
		}
	}
	for name := range required {
		switch name {
		case "awsp", "aws", "ghp", "gh":
			continue
		}
		if _, err := exec.LookPath(name); err != nil {
			fmt.Printf("missing  %s\n", name)
			allOK = false
		} else {
			fmt.Printf("found    %s\n", name)
		}
	}
	fmt.Println("config   valid")
	if !allOK {
		return errors.New("one or more required tools or configuration are missing")
	}
	return nil
}

func execCommand(args []string) error {
	sep := -1
	for i, a := range args {
		if a == "--" {
			sep = i
			break
		}
	}
	if sep != 1 || len(args) <= sep+1 {
		return errors.New("usage: ctx exec <context> -- <command> [args...]")
	}
	return runInContext(args[0], args[sep+1:], false)
}

func shellCommand(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: ctx shell <context>")
	}
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	return runInContext(args[0], []string{shell, "-i"}, true)
}

func runInContext(name string, command []string, showSession bool) error {
	c, err := getContext(name)
	if err != nil {
		return err
	}
	env := envMap(os.Environ())
	unsetKeys(env,
		"AWS_PROFILE", "AWS_DEFAULT_PROFILE", "AWS_REGION", "AWS_DEFAULT_REGION",
		"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_SECURITY_TOKEN",
		"AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_ROLE_ARN", "AWS_CONTAINER_CREDENTIALS_RELATIVE_URI",
		"AWS_CONTAINER_CREDENTIALS_FULL_URI", "AWS_CONTAINER_AUTHORIZATION_TOKEN",
		"AWS_CONTAINER_AUTHORIZATION_TOKEN_FILE", "GH_HOST", "GH_TOKEN", "GH_ENTERPRISE_TOKEN", "CTX_CONTEXT",
	)
	if c.AWS != nil {
		updates, err := selectAWS(c.AWS.Profile, env)
		if err != nil {
			return err
		}
		for k, v := range updates {
			env[k] = v
		}
	}
	if c.GitHub != nil {
		updates, err := selectGitHub(*c.GitHub, env)
		if err != nil {
			return err
		}
		for k, v := range updates {
			env[k] = v
		}
	}
	for k, v := range c.Environment {
		env[k] = v
	}
	if c.VPN != nil {
		vpnEnv := envMap(envSlice(env))
		unsetKeys(vpnEnv, "GH_TOKEN", "GH_ENTERPRISE_TOKEN")
		if err := runArgv(c.VPN.Connect, vpnEnv); err != nil {
			return fmt.Errorf("VPN connect failed: %w", err)
		}
		defer func() {
			if len(c.VPN.Disconnect) > 0 {
				if err := runArgv(c.VPN.Disconnect, vpnEnv); err != nil {
					fmt.Fprintln(os.Stderr, "ctx: VPN cleanup failed:", err)
				}
			}
		}()
	}
	env["CTX_CONTEXT"] = name
	env["CTX_MANAGED_VARS"] = strings.Join(contextManagedKeys(c), " ")
	if showSession {
		printContextCard("Context ready", name, c)
		printSessionDetails(c, env)
		fmt.Fprintln(os.Stderr, "\nStarting context shell. Exit the shell to return to ctx.")
	}
	return runForeground(command, env)
}

func printSessionDetails(c Context, env map[string]string) {
	fmt.Fprintln(os.Stderr, "Session")
	if c.AWS != nil {
		fmt.Fprintf(os.Stderr, "  AWS profile: %s\n", env["AWS_PROFILE"])
	}
	if c.GitHub != nil {
		user := c.GitHub.User
		if user == "" {
			user = "account not selected"
		}
		fmt.Fprintf(os.Stderr, "  GitHub account: %s@%s\n", user, effectiveGitHubHost(*c.GitHub))
	}
	keys := make([]string, 0, len(c.Environment))
	for key := range c.Environment {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if len(keys) == 0 {
		fmt.Fprintln(os.Stderr, "  Context variables: none")
	} else {
		set := make([]string, 0, len(keys))
		for _, key := range keys {
			if _, ok := env[key]; ok {
				set = append(set, key)
			}
		}
		fmt.Fprintf(os.Stderr, "  Context variables set: %s\n", joinOrNone(set))
	}
	if c.VPN != nil {
		fmt.Fprintln(os.Stderr, "  VPN: connected")
	} else {
		fmt.Fprintln(os.Stderr, "  VPN: not configured")
	}
}

func selectGitHub(cfg GitHubConfig, env map[string]string) (map[string]string, error) {
	host := cfg.Host
	if host == "" {
		host = "github.com"
	}
	updates := map[string]string{"GH_HOST": host}
	if cfg.User == "" {
		return updates, nil
	}
	listEnv := envMap(envSlice(env))
	listEnv["GH_HOST"] = host
	unsetKeys(listEnv, "GH_TOKEN", "GH_ENTERPRISE_TOKEN")
	list := exec.Command("ghp", "list")
	list.Env = envSlice(listEnv)
	accounts, err := list.Output()
	if err != nil {
		return nil, fmt.Errorf("ghp list failed for GitHub account %q: %w", cfg.User, err)
	}
	found := false
	for _, account := range strings.Split(string(accounts), "\n") {
		if strings.TrimSpace(account) == cfg.User {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("GitHub account %q is not available through ghp for host %s", cfg.User, host)
	}
	ghEnv := envMap(envSlice(env))
	ghEnv["GH_HOST"] = host
	unsetKeys(ghEnv, "GH_TOKEN", "GH_ENTERPRISE_TOKEN")
	tokenCmd := exec.Command("gh", "auth", "token", "--hostname", host, "--user", cfg.User)
	tokenCmd.Env = envSlice(ghEnv)
	token, err := tokenCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("could not get a token for GitHub account %q on %s: %w", cfg.User, host, err)
	}
	tokenValue := strings.TrimSpace(string(token))
	if tokenValue == "" {
		return nil, fmt.Errorf("gh returned an empty token for GitHub account %q", cfg.User)
	}
	if host == "github.com" {
		updates["GH_TOKEN"] = tokenValue
	} else {
		updates["GH_ENTERPRISE_TOKEN"] = tokenValue
	}
	return updates, nil
}

func selectAWS(profile string, env map[string]string) (map[string]string, error) {
	cmd := exec.Command("awsp", "--shell-output", "use", profile)
	cmd.Env = envSlice(env)
	filtered := &statusLineFilter{target: os.Stderr}
	cmd.Stderr = filtered
	cmd.Stdout = io.Discard
	if err := cmd.Run(); err != nil {
		filtered.Flush()
		return nil, fmt.Errorf("awsp use %s failed: %w", profile, err)
	}
	filtered.Flush()
	updates := make(map[string]string)
	updates["AWS_PROFILE"] = profile
	regionCmd := exec.Command("aws", "configure", "get", "region", "--profile", profile)
	regionCmd.Env = envSlice(env)
	region, err := regionCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("read AWS region for profile %s: %w", profile, err)
	}
	if region := strings.TrimSpace(string(region)); region != "" {
		updates["AWS_REGION"] = region
		updates["AWS_DEFAULT_REGION"] = region
	}
	return updates, nil
}

func runArgv(argv []string, env map[string]string) error {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = envSlice(env)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func runForeground(argv []string, env map[string]string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Env = envSlice(env)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return &commandExitError{code: exitErr.ExitCode()}
	}
	return err
}

func envMap(values []string) map[string]string {
	m := make(map[string]string, len(values))
	for _, v := range values {
		if i := strings.IndexByte(v, '='); i >= 0 {
			m[v[:i]] = v[i+1:]
		}
	}
	return m
}

func envSlice(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k, v := range m {
		out = append(out, k+"="+v)
	}
	return out
}

func unsetKeys(m map[string]string, keys ...string) {
	for _, k := range keys {
		delete(m, k)
	}
}
