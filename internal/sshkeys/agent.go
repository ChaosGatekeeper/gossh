package sshkeys

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

type AgentStatus int

const (
	AgentUnavailable AgentStatus = iota
	AgentNotLoaded
	AgentLoaded
)

func loadAgentBlobs() (map[string]bool, bool) {
	blobs := make(map[string]bool)
	out, err := exec.Command("ssh-add", "-L").Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return blobs, true
		}
		return blobs, false
	}

	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 1 {
			blobs[fields[1]] = true
		}
	}
	return blobs, true
}

// AddToAgentCmd retourne la commande ssh-add prête à être exécutée (y compris interactivement via Bubble Tea).
func AddToAgentCmd(privPath string) *exec.Cmd {
	return exec.Command("ssh-add", privPath)
}

// RemoveFromAgent décharge une clé de ssh-agent.
func RemoveFromAgent(pubPath string) error {
	cmd := exec.Command("ssh-add", "-d", pubPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("ssh-add -d: %s", msg)
		}
		return fmt.Errorf("ssh-add -d: %w", err)
	}
	return nil
}
