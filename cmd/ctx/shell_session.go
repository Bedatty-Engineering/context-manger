package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

var sessionEnvironmentKeys = []string{
	"AWS_PROFILE", "AWS_DEFAULT_PROFILE", "AWS_REGION", "AWS_DEFAULT_REGION",
	"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_SESSION_TOKEN", "AWS_SECURITY_TOKEN",
	"AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_ROLE_ARN", "AWS_CONTAINER_CREDENTIALS_RELATIVE_URI",
	"AWS_CONTAINER_CREDENTIALS_FULL_URI", "AWS_CONTAINER_AUTHORIZATION_TOKEN",
	"AWS_CONTAINER_AUTHORIZATION_TOKEN_FILE", "GH_HOST", "GH_TOKEN", "GH_ENTERPRISE_TOKEN",
	"CTX_CONTEXT", "CTX_MANAGED_VARS",
}

func useContext(name string, shellOutput bool) error {
	if !shellOutput {
		return fmt.Errorf("a binary cannot change its parent shell; source the ctx shell integration and run `%s use %s`", commandName(), name)
	}
	ctx, err := getContext(name)
	if err != nil {
		return err
	}
	oldName := os.Getenv("CTX_CONTEXT")
	env := envMap(os.Environ())
	updates := make(map[string]string)
	oldManaged := managedKeysFromEnvironment(env)
	unsetKeys(env, append(append([]string{}, sessionEnvironmentKeys...), oldManaged...)...)

	if ctx.AWS != nil {
		providerUpdates, err := selectAWS(ctx.AWS.Profile, env)
		if err != nil {
			return err
		}
		for key, value := range providerUpdates {
			env[key] = value
			updates[key] = value
		}
	}
	if ctx.GitHub != nil {
		providerUpdates, err := selectGitHub(*ctx.GitHub, env)
		if err != nil {
			return err
		}
		for key, value := range providerUpdates {
			env[key] = value
			updates[key] = value
		}
	}
	for key, value := range ctx.Environment {
		env[key] = value
		updates[key] = value
	}
	if oldName != "" && oldName != name {
		if err := disconnectVPN(oldName); err != nil {
			return fmt.Errorf("could not leave context %q: %w", oldName, err)
		}
	}
	if ctx.VPN != nil && oldName != name {
		vpnEnv := envMap(envSlice(env))
		unsetKeys(vpnEnv, "GH_TOKEN", "GH_ENTERPRISE_TOKEN")
		if err := runArgv(ctx.VPN.Connect, vpnEnv); err != nil {
			if oldName != "" {
				_ = connectVPN(oldName)
			}
			return fmt.Errorf("VPN connect failed: %w", err)
		}
	}
	env["CTX_CONTEXT"] = name
	managed := contextManagedKeys(ctx)
	env["CTX_MANAGED_VARS"] = strings.Join(managed, " ")
	updates["CTX_CONTEXT"] = name
	updates["CTX_MANAGED_VARS"] = strings.Join(managed, " ")
	emitShellUpdates(unionKeys(sessionEnvironmentKeys, oldManaged), updates, nil)
	printContextCardTo(os.Stderr, "Context activated", name, ctx)
	return nil
}

func clearContext(shellOutput bool) error {
	if !shellOutput {
		return fmt.Errorf("a binary cannot change its parent shell; source the ctx shell integration and run `%s clear`", commandName())
	}
	env := envMap(os.Environ())
	managed := managedKeysFromEnvironment(env)
	if active := env["CTX_CONTEXT"]; active != "" {
		if ctx, err := getContext(active); err == nil {
			managed = unionKeys(managed, contextManagedKeys(ctx))
		}
		if err := disconnectVPN(active); err != nil {
			fmt.Fprintln(os.Stderr, "ctx: VPN disconnect failed:", err)
		}
	}
	emitShellUpdates(unionKeys(sessionEnvironmentKeys, managed), map[string]string{}, nil)
	fmt.Fprintln(os.Stderr, "Context cleared")
	fmt.Fprintln(os.Stderr, "AWS, GitHub, and context-managed environment variables have been removed.")
	return nil
}

func disconnectVPN(name string) error {
	ctx, err := getContext(name)
	if err != nil {
		return err
	}
	if ctx.VPN == nil || len(ctx.VPN.Disconnect) == 0 {
		return nil
	}
	env := envMap(os.Environ())
	unsetKeys(env, "GH_TOKEN", "GH_ENTERPRISE_TOKEN")
	return runArgv(ctx.VPN.Disconnect, env)
}

func connectVPN(name string) error {
	ctx, err := getContext(name)
	if err != nil {
		return err
	}
	if ctx.VPN == nil {
		return nil
	}
	env := envMap(os.Environ())
	unsetKeys(env, "GH_TOKEN", "GH_ENTERPRISE_TOKEN")
	return runArgv(ctx.VPN.Connect, env)
}

func contextManagedKeys(ctx Context) []string {
	keys := append([]string{}, sessionEnvironmentKeys...)
	for key := range ctx.Environment {
		keys = append(keys, key)
	}
	return unionKeys(keys)
}

func managedKeysFromEnvironment(env map[string]string) []string {
	keys := strings.Fields(env["CTX_MANAGED_VARS"])
	valid := keys[:0]
	for _, key := range keys {
		if isShellVariableName(key) {
			valid = append(valid, key)
		}
	}
	return unionKeys(valid)
}

func unionKeys(groups ...[]string) []string {
	set := make(map[string]struct{})
	for _, group := range groups {
		for _, key := range group {
			if isShellVariableName(key) {
				set[key] = struct{}{}
			}
		}
	}
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func isShellVariableName(value string) bool {
	if value == "" {
		return false
	}
	for i, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_' || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

func emitShellUpdates(unset []string, values map[string]string, managed []string) {
	for _, key := range unionKeys(unset) {
		fmt.Printf("unset %s\n", key)
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		if isShellVariableName(key) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		fmt.Printf("export %s=%s\n", key, shellQuote(values[key]))
	}
	if len(managed) > 0 {
		fmt.Printf("export CTX_MANAGED_VARS=%s\n", shellQuote(strings.Join(unionKeys(managed), " ")))
	}
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
