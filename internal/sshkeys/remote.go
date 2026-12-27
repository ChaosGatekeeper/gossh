package sshkeys

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// ConnectTarget représente un hôte concret issu de ~/.ssh/config prêt pour `ssh <Alias>`.
type ConnectTarget struct {
	Alias    string
	User     string
	HostName string
	Port     string
	Source   string
}

// ConcreteHosts retourne les alias SSH concrets (sans jokers * / ? / !) associés à la clé.
func (k KeyInfo) ConcreteHosts() []ConnectTarget {
	seen := make(map[string]bool)
	var targets []ConnectTarget
	for _, u := range k.ConfigUsages {
		for _, alias := range strings.Fields(u.Host) {
			if strings.ContainsAny(alias, "*?!") || seen[alias] {
				continue
			}
			seen[alias] = true
			targets = append(targets, ConnectTarget{
				Alias:    alias,
				User:     u.User,
				HostName: u.HostName,
				Port:     u.Port,
				Source:   u.Source,
			})
		}
	}
	return targets
}

// SSHConnectHostCmd prépare `ssh <alias>` en utilisant ~/.ssh/config.
func SSHConnectHostCmd(alias string) *exec.Cmd {
	return exec.Command("ssh", alias)
}

// SSHConnectDirectCmd prépare `ssh -i <privPath> -o IdentitiesOnly=yes [-p port] <target>`.
func SSHConnectDirectCmd(privPath, target, port string) *exec.Cmd {
	args := []string{"-i", privPath, "-o", "IdentitiesOnly=yes"}
	if p := strings.TrimSpace(port); p != "" && p != "22" {
		args = append(args, "-p", p)
	}
	args = append(args, strings.TrimSpace(target))
	return exec.Command("ssh", args...)
}

// SSHCopyIDCmd prépare `ssh-copy-id -i <pubPath> [-p port] <target>`.
func SSHCopyIDCmd(pubPath, target, port string) (*exec.Cmd, error) {
	if _, err := exec.LookPath("ssh-copy-id"); err != nil {
		return nil, errors.New("ssh-copy-id introuvable dans le PATH")
	}
	args := []string{"-i", pubPath}
	if p := strings.TrimSpace(port); p != "" && p != "22" {
		args = append(args, "-p", p)
	}
	args = append(args, strings.TrimSpace(target))
	return exec.Command("ssh-copy-id", args...), nil
}

// SSHTunnelCmd prépare `ssh -N -o ExitOnForwardFailure=yes -L <localPort>:<remoteHost>:<remotePort> ...`.
func SSHTunnelCmd(privPath, alias, directTarget, sshPort, localPort, remoteHost, remotePort string) *exec.Cmd {
	forwardSpec := fmt.Sprintf("%s:%s:%s",
		strings.TrimSpace(localPort),
		strings.TrimSpace(remoteHost),
		strings.TrimSpace(remotePort))
	args := []string{"-N", "-o", "ExitOnForwardFailure=yes", "-L", forwardSpec}

	if alias != "" {
		args = append(args, strings.TrimSpace(alias))
		return exec.Command("ssh", args...)
	}

	if privPath != "" {
		args = append(args, "-i", privPath, "-o", "IdentitiesOnly=yes")
	}
	if p := strings.TrimSpace(sshPort); p != "" && p != "22" {
		args = append(args, "-p", p)
	}
	args = append(args, strings.TrimSpace(directTarget))
	return exec.Command("ssh", args...)
}

// SSHMultiTunnelCmd prépare une seule session SSH avec 1 ou plusieurs redirections `-L`.
func SSHMultiTunnelCmd(host string, forwardSpecs []string) *exec.Cmd {
	args := []string{"-N", "-o", "ExitOnForwardFailure=yes"}
	for _, spec := range forwardSpecs {
		if s := strings.TrimSpace(spec); s != "" {
			args = append(args, "-L", s)
		}
	}
	args = append(args, strings.TrimSpace(host))
	return exec.Command("ssh", args...)
}

// CopyToClipboard copie du texte dans le presse-papiers du système (macOS, Windows, Linux).
func CopyToClipboard(text string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	case "windows":
		cmd = exec.Command("clip")
	default:
		switch {
		case hasBinary("wl-copy"):
			cmd = exec.Command("wl-copy")
		case hasBinary("xclip"):
			cmd = exec.Command("xclip", "-selection", "clipboard")
		case hasBinary("xsel"):
			cmd = exec.Command("xsel", "--clipboard", "--input")
		default:
			return errors.New("aucun outil de presse-papiers trouvé (pbcopy, clip, wl-copy, xclip, xsel)")
		}
	}

	cmd.Stdin = strings.NewReader(text)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return fmt.Errorf("copie impossible: %s", msg)
		}
		return fmt.Errorf("copie impossible: %w", err)
	}
	return nil
}

func hasBinary(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

// TestResult représente le résultat d'un test rapide de connexion SSH.
type TestResult struct {
	OK            bool
	HostKeyFailed bool
	Duration      time.Duration
	Summary       string
	Details       string
}

// TestConnection effectue un test rapide et non-interactif (BatchMode=yes, timeout 8s).
// Si isAlias est true, target est un alias de ~/.ssh/config ; sinon c'est user@host avec la clé privée.
func TestConnection(k KeyInfo, target, port string, isAlias bool) TestResult {
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	args := []string{
		"-T",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=6",
		"-o", "StrictHostKeyChecking=accept-new",
	}
	if !isAlias {
		if !k.HasPrivate {
			return TestResult{
				OK:      false,
				Summary: "Clé privée absente",
				Details: "Impossible de tester une connexion directe sans la clé privée locale.",
			}
		}
		args = append(args, "-i", k.PrivPath, "-o", "IdentitiesOnly=yes")
		if p := strings.TrimSpace(port); p != "" && p != "22" {
			args = append(args, "-p", p)
		}
	}
	args = append(args, strings.TrimSpace(target))

	cmd := exec.CommandContext(ctx, "ssh", args...)
	cmd.Stdin = strings.NewReader("")
	outBytes, err := cmd.CombinedOutput()
	dur := time.Since(start)
	output := strings.TrimSpace(string(outBytes))

	if ctx.Err() == context.DeadlineExceeded {
		return TestResult{
			OK:       false,
			Duration: dur,
			Summary:  "Délai dépassé (timeout 8s)",
			Details:  output,
		}
	}

	if err == nil || isNoShellAuthSuccess(output) {
		summary := "Connexion SSH réussie"
		if err != nil {
			summary = "Authentification SSH réussie (sans shell)"
		}
		return TestResult{
			OK:       true,
			Duration: dur,
			Summary:  summary,
			Details:  cleanTestOutput(output),
		}
	}

	lowOut := strings.ToLower(output)
	hostKeyErr := strings.Contains(lowOut, "host key verification failed") ||
		strings.Contains(lowOut, "remote host identification has changed")

	return TestResult{
		OK:            false,
		HostKeyFailed: hostKeyErr,
		Duration:      dur,
		Summary:       summarizeSSHError(output, err),
		Details:       cleanTestOutput(output),
	}
}

// PurgeKnownHost supprime les entrées correspondantes dans ~/.ssh/known_hosts via `ssh-keygen -R`.
// Retourne le nombre de cibles effectivement nettoyées.
func PurgeKnownHost(hosts []string, port string) (int, error) {
	sshDir, _, err := SSHDir()
	if err != nil {
		return 0, err
	}
	knownPath := filepath.Join(sshDir, "known_hosts")
	if _, err := os.Stat(knownPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, errors.New("fichier ~/.ssh/known_hosts absent")
		}
		return 0, err
	}

	seen := make(map[string]bool)
	var targets []string
	addTarget := func(t string) {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			return
		}
		seen[t] = true
		targets = append(targets, t)
	}

	cleanPort := strings.TrimSpace(port)
	for _, h := range hosts {
		h = strings.TrimSpace(h)
		if h == "" || strings.ContainsAny(h, "*?! \t") {
			continue
		}
		// Retire éventuel préfixe user@
		if at := strings.LastIndex(h, "@"); at != -1 {
			h = h[at+1:]
		}
		if cleanPort != "" && cleanPort != "22" {
			addTarget(fmt.Sprintf("[%s]:%s", h, cleanPort))
		}
		addTarget(h)
	}

	if len(targets) == 0 {
		return 0, errors.New("aucun nom d'hôte valide à purger")
	}

	removed := 0
	for _, target := range targets {
		cmd := exec.Command("ssh-keygen", "-R", target, "-f", knownPath)
		out, err := cmd.CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg != "" {
				return removed, fmt.Errorf("ssh-keygen -R %s: %s", target, msg)
			}
			return removed, fmt.Errorf("ssh-keygen -R %s: %w", target, err)
		}
		low := strings.ToLower(string(out))
		if strings.Contains(low, "updated") || strings.Contains(low, "found") && !strings.Contains(low, "not found") {
			removed++
		}
	}
	return removed, nil
}

func isNoShellAuthSuccess(output string) bool {
	low := strings.ToLower(output)
	return strings.Contains(low, "successfully authenticated") ||
		strings.Contains(low, "authenticated via ssh key") ||
		strings.Contains(low, "welcome to gitlab") ||
		strings.Contains(low, "you have successfully authenticated")
}

func summarizeSSHError(output string, err error) string {
	low := strings.ToLower(output)
	switch {
	case strings.Contains(low, "permission denied"):
		return "Authentification refusée (clé non autorisée ou passphrase requise dans l'agent)"
	case strings.Contains(low, "could not resolve hostname"):
		return "Hôte introuvable (DNS)"
	case strings.Contains(low, "connection refused"):
		return "Connexion refusée (port fermé)"
	case strings.Contains(low, "connection timed out"), strings.Contains(low, "operation timed out"):
		return "Connexion expirée (serveur injoignable)"
	case strings.Contains(low, "host key verification failed"):
		return "Vérification de la clé hôte échouée (known_hosts)"
	default:
		return "Échec de connexion (" + err.Error() + ")"
	}
}

func cleanTestOutput(output string) string {
	var lines []string
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) > 4 {
		lines = lines[:4]
	}
	return strings.Join(lines, "\n")
}
