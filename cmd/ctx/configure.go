package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

func configureMenu() error {
	for {
		selected, err := selectOption("Configure contexts", []string{
			"Guided setup with awsp and ghp",
			"Edit JSON directly in VS Code",
			"Delete a context",
			"Return",
			"Exit",
		})
		if err != nil {
			return err
		}
		switch selected {
		case "Guided setup with awsp and ghp":
			return configureContext("")
		case "Edit JSON directly in VS Code":
			return editConfig()
		case "Delete a context":
			if err := deleteContextMenu(); err != nil {
				return err
			}
		case "Exit":
			return errExitDashboard
		default: // Return to the main dashboard.
			return nil
		}
	}
}

func deleteContextMenu() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		fmt.Println("There are no contexts to delete yet.")
		return nil
	} else if err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if len(cfg.Contexts) == 0 {
		fmt.Println("There are no contexts to delete.")
		return nil
	}
	active := os.Getenv("CTX_CONTEXT")
	names := make([]string, 0, len(cfg.Contexts))
	for name := range cfg.Contexts {
		names = append(names, name)
	}
	sort.Strings(names)
	options := make([]string, 0, len(names)+2)
	selectedNames := make(map[string]string, len(names))
	for _, name := range names {
		label := "Context: " + name
		if name == active {
			label += "  [active]"
		}
		options = append(options, label)
		selectedNames[label] = name
	}
	options = append(options, "Return", "Exit")
	selected, err := selectOption("Choose a context to delete", options)
	if err != nil {
		return err
	}
	if selected == "Exit" {
		return errExitDashboard
	}
	name, ok := selectedNames[selected]
	if !ok {
		return nil
	}
	if name == active {
		fmt.Printf("Cannot delete %q while it is active. Run `%s clear`, then try again.\n", name, commandName())
		return nil
	}

	confirmed, err := selectOption("Delete context "+name+"? This cannot be undone.", []string{
		"Delete permanently",
		"Return",
		"Exit",
	})
	if err != nil {
		return err
	}
	switch confirmed {
	case "Delete permanently":
		if err := removeConfiguredContext(name); err != nil {
			return err
		}
		fmt.Printf("Context %q deleted.\n", name)
	case "Exit":
		return errExitDashboard
	}
	return nil
}

func removeConfiguredContext(name string) error {
	if name == os.Getenv("CTX_CONTEXT") {
		return fmt.Errorf("cannot delete %q while it is active; run `%s clear` first", name, commandName())
	}
	path, err := configPath()
	if err != nil {
		return err
	}
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if _, ok := cfg.Contexts[name]; !ok {
		return fmt.Errorf("context %q no longer exists", name)
	}
	delete(cfg.Contexts, name)
	return writeConfigFile(path, cfg)
}

func configureContext(initialName string) error {
	reader := bufio.NewReader(os.Stdin)
	fmt.Println()
	setupHeading("Create a context", "A context groups the accounts and settings you want to activate together.")
	setupStep(1, 7, "Identity", "Give this context a short, recognizable name.")
	name, err := promptValue(reader, "Name (required)", initialName)
	if err != nil {
		return err
	}
	if name == "" {
		return errors.New("context name is required")
	}

	cfg := Config{Contexts: map[string]Context{}}
	if path, pathErr := configPath(); pathErr != nil {
		return pathErr
	} else if _, statErr := os.Stat(path); statErr == nil {
		cfg, err = loadConfig()
		if err != nil {
			return err
		}
	} else if !os.IsNotExist(statErr) {
		return statErr
	}

	context := cfg.Contexts[name]
	setupStep(2, 7, "Description", "Add a note to help you recognize when to use it. Leave blank to skip.")
	if context.Description, err = promptValue(reader, "Description (optional)", context.Description); err != nil {
		return err
	}
	repositoryDefault := strings.Join(context.Repositories, ", ")
	repositoryHelp := "Associate Git remotes so AI agents can find this context automatically. Leave blank to keep current associations, or enter none to remove them."
	if len(context.Repositories) == 0 {
		if remote, remoteErr := currentOriginRemote(); remoteErr == nil && remote != "" {
			repositoryDefault = remote
			repositoryHelp = "Found this repository's origin remote. Press Enter to associate it with this context, or enter none to skip."
		}
	}
	setupStep(3, 7, "Repository", repositoryHelp)
	repositories, err := promptValue(reader, "Repository remote(s), comma-separated (optional)", repositoryDefault)
	if err != nil {
		return err
	}
	if strings.EqualFold(strings.TrimSpace(repositories), "none") {
		context.Repositories = nil
	} else if strings.TrimSpace(repositories) != "" {
		context.Repositories = nil
		for _, remote := range strings.Split(repositories, ",") {
			normalized, normalizeErr := normalizeGitRemote(remote)
			if normalizeErr != nil {
				return fmt.Errorf("repository remote: %w", normalizeErr)
			}
			context.Repositories = append(context.Repositories, normalized)
		}
	}
	setupStep(4, 7, "AWS", "Select an awsp profile, enter one manually, or skip AWS.")
	if context.AWS, err = configureAWS(reader, context.AWS); err != nil {
		return err
	}
	setupStep(5, 7, "GitHub", "Select a ghp account for a host, or skip GitHub.")
	if context.GitHub, err = configureGitHub(reader, context.GitHub); err != nil {
		return err
	}
	setupStep(6, 7, "Environment variables", "Add NAME=value entries. Values are saved in your local context config; press Enter on an empty line when done.")
	if err := configureEnvironment(reader, name, &context); err != nil {
		return err
	}
	setupStep(7, 7, "VPN", "Optionally provide connect and disconnect commands.")
	if context.VPN, err = configureVPN(reader, context.VPN); err != nil {
		return err
	}
	if err := validate(name, context); err != nil {
		return err
	}
	if err := saveConfiguredContext(name, context); err != nil {
		return err
	}
	printContextSummary(name, context)
	return nil
}

func setupHeading(title, subtitle string) {
	if terminalOutput() {
		fmt.Printf("\033[1;36m%s\033[0m\n", title)
		fmt.Printf("\033[2m%s\033[0m\n\n", subtitle)
		return
	}
	fmt.Printf("%s\n%s\n\n", title, subtitle)
}

func setupStep(number, total int, title, help string) {
	if terminalOutput() {
		fmt.Printf("\n\033[1;34m[%d/%d] %s\033[0m\n\033[2m%s\033[0m\n", number, total, title, help)
		return
	}
	fmt.Printf("\n[%d/%d] %s\n%s\n", number, total, title, help)
}

func terminalOutput() bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	info, err := os.Stdout.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func printContextSummary(name string, context Context) {
	fmt.Println()
	printContextCard("Context saved", name, context)
	fmt.Printf("\nNext steps\n  %s plan %s   Review the activation plan\n  %s use %s    Activate it in this shell\n", commandName(), name, commandName(), name)
}

func configureAWS(reader *bufio.Reader, current *AWSConfig) (*AWSConfig, error) {
	options := []string{}
	if current != nil {
		options = append(options, "Keep AWS profile: "+current.Profile)
	}
	if _, err := exec.LookPath("awsp"); err == nil {
		options = append(options,
			"Choose profile and verify/login with awsp",
			"Choose profile and save without login",
		)
	}
	options = append(options, "Enter profile name manually")
	if current != nil {
		options = append(options, "Remove AWS provider")
	}
	options = append(options, "Skip AWS provider")
	selected, err := selectOption("AWS profile", options)
	if err != nil {
		return nil, err
	}
	if current != nil && selected == "Keep AWS profile: "+current.Profile {
		return current, nil
	}
	switch selected {
	case "Choose profile and verify/login with awsp", "Choose profile and save without login":
		profile, err := chooseAWSProfile()
		if err != nil {
			return nil, err
		}
		if profile == "" {
			return current, nil
		}
		if selected == "Choose profile and verify/login with awsp" {
			if err := runAwspUse(profile); err != nil {
				return nil, err
			}
		}
		return &AWSConfig{Profile: profile}, nil
	case "Enter profile name manually":
		profile, err := promptValue(reader, "AWS profile name", "")
		if err != nil {
			return nil, err
		}
		if profile == "" {
			return current, nil
		}
		return &AWSConfig{Profile: profile}, nil
	case "Remove AWS provider":
		return nil, nil
	case "Skip AWS provider":
		return current, nil
	default:
		return current, nil
	}
}

func chooseAWSProfile() (string, error) {
	cmd := exec.Command("awsp", "list")
	profiles, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("awsp list failed: %w; check the AWS CLI and configured profiles, or use the manual profile option", err)
	}
	return selectFromLines("Choose AWS profile", string(profiles))
}

func runAwspUse(profile string) error {
	env := envMap(os.Environ())
	unsetKeys(env,
		"AWS_PROFILE", "AWS_DEFAULT_PROFILE", "AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY",
		"AWS_SESSION_TOKEN", "AWS_SECURITY_TOKEN", "AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_ROLE_ARN",
		"AWS_CONTAINER_CREDENTIALS_RELATIVE_URI", "AWS_CONTAINER_CREDENTIALS_FULL_URI",
		"AWS_CONTAINER_AUTHORIZATION_TOKEN", "AWS_CONTAINER_AUTHORIZATION_TOKEN_FILE",
	)
	cmd := exec.Command("awsp", "--shell-output", "use", profile)
	cmd.Env = envSlice(env)
	cmd.Stdin, cmd.Stdout = os.Stdin, io.Discard
	filtered := &statusLineFilter{target: os.Stderr}
	cmd.Stderr = filtered
	if err := cmd.Run(); err != nil {
		filtered.Flush()
		return fmt.Errorf("awsp could not verify or authenticate profile %q: %w", profile, err)
	}
	filtered.Flush()
	return nil
}

// statusLineFilter removes awsp's low-level success confirmation; ctx reports
// the selected profile in its own setup summary. Other output remains visible.
type statusLineFilter struct {
	target io.Writer
	buf    []byte
}

func (w *statusLineFilter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := strings.IndexByte(string(w.buf), '\n')
		if i < 0 {
			break
		}
		line := w.buf[:i+1]
		w.buf = w.buf[i+1:]
		if !strings.HasPrefix(strings.TrimSpace(string(line)), "Switched to AWS profile:") {
			if _, err := w.target.Write(line); err != nil {
				return len(p), err
			}
		}
	}
	return len(p), nil
}

func (w *statusLineFilter) Flush() {
	if len(w.buf) > 0 && !strings.HasPrefix(strings.TrimSpace(string(w.buf)), "Switched to AWS profile:") {
		_, _ = w.target.Write(w.buf)
	}
	w.buf = nil
}

func configureGitHub(reader *bufio.Reader, current *GitHubConfig) (*GitHubConfig, error) {
	hostDefault := "github.com"
	if current != nil && current.Host != "" {
		hostDefault = current.Host
	}
	host, err := promptValue(reader, "GitHub host", hostDefault)
	if err != nil {
		return nil, err
	}
	options := []string{}
	if current != nil && current.User != "" {
		options = append(options, "Keep GitHub account: "+current.User)
	}
	if _, err := exec.LookPath("ghp"); err == nil {
		options = append(options,
			"Choose a logged-in account with ghp",
			"Log in with ghp, then choose an account (may change gh's active account)",
		)
	}
	options = append(options, "Use this host without selecting an account")
	if current != nil {
		options = append(options, "Remove GitHub provider")
	}
	options = append(options, "Skip GitHub provider")
	selected, err := selectOption("GitHub account", options)
	if err != nil {
		return nil, err
	}
	if current != nil && current.User != "" && selected == "Keep GitHub account: "+current.User {
		return &GitHubConfig{Host: host, User: current.User}, nil
	}
	switch selected {
	case "Choose a logged-in account with ghp", "Log in with ghp, then choose an account (may change gh's active account)":
		if selected == "Log in with ghp, then choose an account (may change gh's active account)" {
			cmd := exec.Command("ghp", "login")
			loginEnv := envMap(os.Environ())
			loginEnv["GH_HOST"] = host
			cmd.Env = envSlice(loginEnv)
			cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				return nil, fmt.Errorf("ghp login failed: %w", err)
			}
		}
		accounts, err := listGitHubAccounts(host)
		if err != nil {
			return nil, err
		}
		user, err := selectFromLines("Choose GitHub account", accounts)
		if err != nil {
			return nil, err
		}
		if user == "" {
			return current, nil
		}
		if _, err := selectGitHub(GitHubConfig{Host: host, User: user}, envMap(os.Environ())); err != nil {
			return nil, err
		}
		return &GitHubConfig{Host: host, User: user}, nil
	case "Use this host without selecting an account":
		return &GitHubConfig{Host: host}, nil
	case "Remove GitHub provider":
		return nil, nil
	case "Skip GitHub provider":
		return current, nil
	default:
		return current, nil
	}
}

func listGitHubAccounts(host string) (string, error) {
	env := envMap(os.Environ())
	env["GH_HOST"] = host
	cmd := exec.Command("ghp", "list")
	cmd.Env = envSlice(env)
	accounts, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("ghp list failed for %s: %w; install ghp or use ghp login first", host, err)
	}
	if strings.TrimSpace(string(accounts)) == "" {
		return "", fmt.Errorf("ghp has no logged-in accounts for %s; choose the login option first", host)
	}
	return string(accounts), nil
}

func configureEnvironment(reader *bufio.Reader, name string, context *Context) error {
	keys := make([]string, 0, len(context.Environment))
	for key := range context.Environment {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	if len(keys) > 0 {
		fmt.Printf("Keeping configured environment variables: %s\n", strings.Join(keys, ", "))
	}
	if context.Environment == nil {
		context.Environment = make(map[string]string)
	}
	for {
		entry, err := promptValue(reader, "Variable (NAME=value)", "")
		if err != nil {
			return err
		}
		if entry == "" {
			return nil
		}
		key, value, ok := strings.Cut(entry, "=")
		if !ok || key == "" {
			fmt.Println("  Please use NAME=value, for example APP_ENV=development.")
			continue
		}
		candidate := *context
		candidate.Environment = map[string]string{key: value}
		if err := validate(name, candidate); err != nil {
			fmt.Println(err)
			continue
		}
		context.Environment[key] = value
	}
}

func configureVPN(reader *bufio.Reader, current *VPNConfig) (*VPNConfig, error) {
	options := []string{}
	if current != nil {
		options = append(options, "Keep current VPN commands")
	}
	options = append(options, "Configure VPN commands")
	if current != nil {
		options = append(options, "Remove VPN provider")
	}
	options = append(options, "Skip VPN provider")
	selected, err := selectOption("VPN connection", options)
	if err != nil {
		return nil, err
	}
	if selected == "Keep current VPN commands" {
		return current, nil
	}
	if selected == "Remove VPN provider" {
		return nil, nil
	}
	if selected == "Skip VPN provider" {
		return current, nil
	}
	connectLine, err := promptValue(reader, "Connect command and arguments (for example: tailscale up)", "")
	if err != nil {
		return nil, err
	}
	connect := strings.Fields(connectLine)
	if len(connect) == 0 {
		return nil, nil
	}
	disconnectLine, err := promptValue(reader, "Disconnect command and arguments (optional)", "")
	if err != nil {
		return nil, err
	}
	return &VPNConfig{Connect: connect, Disconnect: strings.Fields(disconnectLine)}, nil
}

func promptValue(reader *bufio.Reader, label, defaultValue string) (string, error) {
	if terminalOutput() {
		fmt.Printf("\033[1;36m›\033[0m %s", label)
	} else {
		fmt.Printf("› %s", label)
	}
	if defaultValue != "" {
		fmt.Printf(" [%s]", defaultValue)
	}
	fmt.Print(": ")
	line, err := reader.ReadString('\n')
	if err != nil && len(line) == 0 {
		return "", err
	}
	value := strings.TrimSpace(line)
	if value == "" {
		return defaultValue, nil
	}
	return value, nil
}

func selectOption(prompt string, options []string) (string, error) {
	return selectFromLines(prompt, strings.Join(options, "\n"))
}

func selectFromLines(prompt, lines string) (string, error) {
	if _, err := exec.LookPath("fzf"); err != nil {
		return "", errors.New("fzf is required for provider selection and context setup")
	}
	options := strings.FieldsFunc(lines, func(r rune) bool { return r == '\n' || r == '\r' })
	if len(options) == 0 {
		return "", errors.New("no options available")
	}
	cmd := exec.Command("fzf", "--prompt=ctx > ", "--header="+prompt, "--layout=reverse", "--height=~40%", "--border=rounded", "--border-label= ctx ")
	cmd.Stdin = strings.NewReader(strings.Join(options, "\n") + "\n")
	cmd.Stderr = os.Stderr
	selected, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && (exitErr.ExitCode() == 1 || exitErr.ExitCode() == 130) {
			return "", nil
		}
		return "", fmt.Errorf("selection menu failed: %w", err)
	}
	return strings.TrimSuffix(string(selected), "\n"), nil
}

func saveConfiguredContext(name string, context Context) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	cfg := Config{Contexts: map[string]Context{}}
	if _, err := os.Stat(path); err == nil {
		cfg, err = loadConfig()
		if err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	cfg.Contexts[name] = context
	return writeConfigFile(path, cfg)
}

func writeConfigFile(path string, cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".contexts-save-*.json")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(data); err != nil {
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
	return os.Rename(tmpPath, path)
}
