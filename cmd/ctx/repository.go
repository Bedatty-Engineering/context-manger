package main

import (
	"os/exec"
	"strings"
)

// currentOriginRemote returns the canonical origin remote for the working
// directory. A missing Git repository or origin is normal during setup.
func currentOriginRemote() (string, error) {
	output, err := exec.Command("git", "remote", "get-url", "origin").Output()
	if err != nil {
		return "", err
	}
	return normalizeGitRemote(strings.TrimSpace(string(output)))
}
