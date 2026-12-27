package sshconfig

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// NewHostEntry décrit un bloc Host à ajouter ou mettre à jour dans ~/.ssh/config.
type NewHostEntry struct {
	Host         string
	HostName     string
	User         string
	Port         string
	IdentityFile string
	ProxyJump    string
}

// Validate vérifie les champs d'un NewHostEntry (IdentityFile requis pour un ajout).
func (e NewHostEntry) Validate() error {
	return e.validate(true)
}

func (e NewHostEntry) validate(requireIdentity bool) error {
	host := strings.TrimSpace(e.Host)
	if host == "" {
		return errors.New("l'alias Host est requis (ex: prod-api)")
	}
	if strings.ContainsAny(host, " \t\r\n") {
		return errors.New("l'alias Host ne doit pas contenir d'espaces")
	}
	hostName := strings.TrimSpace(e.HostName)
	if hostName == "" {
		return errors.New("le HostName est requis (ex: github.com ou 10.0.0.5)")
	}
	if strings.ContainsAny(hostName, " \t\r\n") {
		return errors.New("le HostName ne doit pas contenir d'espaces")
	}
	if u := strings.TrimSpace(e.User); strings.ContainsAny(u, " \t\r\n") {
		return errors.New("le User ne doit pas contenir d'espaces")
	}
	if p := strings.TrimSpace(e.Port); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return errors.New("port invalide (1-65535)")
		}
	}
	if pj := strings.TrimSpace(e.ProxyJump); strings.ContainsAny(pj, " \t\r\n") {
		return errors.New("ProxyJump ne doit pas contenir d'espaces")
	}
	if requireIdentity && strings.TrimSpace(e.IdentityFile) == "" {
		return errors.New("IdentityFile est requis")
	}
	return nil
}

// FormatBlock génère le bloc ~/.ssh/config formaté proprement.
func (e NewHostEntry) FormatBlock() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Host %s\n", strings.TrimSpace(e.Host))
	fmt.Fprintf(&b, "    HostName %s\n", strings.TrimSpace(e.HostName))
	if u := strings.TrimSpace(e.User); u != "" {
		fmt.Fprintf(&b, "    User %s\n", u)
	}
	if p := strings.TrimSpace(e.Port); p != "" && p != "22" {
		fmt.Fprintf(&b, "    Port %s\n", p)
	}
	if pj := strings.TrimSpace(e.ProxyJump); pj != "" {
		fmt.Fprintf(&b, "    ProxyJump %s\n", pj)
	}
	if idFile := strings.TrimSpace(e.IdentityFile); idFile != "" {
		if strings.ContainsAny(idFile, " \t") {
			idFile = `"` + idFile + `"`
		}
		fmt.Fprintf(&b, "    IdentityFile %s\n", idFile)
		b.WriteString("    IdentitiesOnly yes\n")
	}
	return b.String()
}

// AddHost ajoute proprement un bloc Host à la fin de ~/.ssh/config (créé avec 0600 si absent).
func AddHost(sshDir string, entry NewHostEntry) error {
	if err := entry.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		return fmt.Errorf("création de %s: %w", sshDir, err)
	}

	exists, err := HostExists(sshDir, entry.Host)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("l'hôte %q existe déjà dans ~/.ssh/config", strings.TrimSpace(entry.Host))
	}

	configPath := filepath.Join(sshDir, "config")
	existing, err := os.ReadFile(configPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	var out strings.Builder
	if len(existing) > 0 {
		out.Write(existing)
		if !strings.HasSuffix(string(existing), "\n") {
			out.WriteString("\n")
		}
		if !strings.HasSuffix(string(existing), "\n\n") {
			out.WriteString("\n")
		}
	}
	out.WriteString(entry.FormatBlock())

	return os.WriteFile(configPath, []byte(out.String()), 0o600)
}

// DeleteHost supprime un bloc Host exact dans le fichier principal ~/.ssh/config.
func DeleteHost(sshDir, hostPattern string) error {
	configPath := filepath.Join(sshDir, "config")
	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}

	target := strings.TrimSpace(hostPattern)
	lines := strings.Split(string(data), "\n")
	var kept []string
	skipping := false
	removed := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			if key, val, ok := splitDirective(trimmed); ok {
				low := strings.ToLower(key)
				if low == "host" {
					if !removed && strings.TrimSpace(val) == target {
						skipping = true
						removed = true
						continue
					}
					skipping = false
				} else if low == "match" {
					skipping = false
				}
			}
		}
		if skipping {
			continue
		}
		kept = append(kept, line)
	}

	if !removed {
		return fmt.Errorf("bloc Host %q introuvable dans ~/.ssh/config", target)
	}

	var cleaned []string
	for _, line := range kept {
		if strings.TrimSpace(line) == "" && len(cleaned) > 0 && strings.TrimSpace(cleaned[len(cleaned)-1]) == "" {
			continue
		}
		cleaned = append(cleaned, line)
	}
	res := strings.TrimLeft(strings.Join(cleaned, "\n"), "\n")
	if res != "" && !strings.HasSuffix(res, "\n") {
		res += "\n"
	}

	return os.WriteFile(configPath, []byte(res), 0o600)
}

// UpdateHost remplace sur place un bloc Host existant dans ~/.ssh/config en préservant l'ordre du fichier.
func UpdateHost(sshDir, oldHostPattern string, updated NewHostEntry) error {
	if err := updated.validate(false); err != nil {
		return err
	}

	oldTarget := strings.TrimSpace(oldHostPattern)
	newTarget := strings.TrimSpace(updated.Host)
	if newTarget != oldTarget {
		exists, err := HostExists(sshDir, newTarget)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("l'hôte %q existe déjà dans ~/.ssh/config", newTarget)
		}
	}

	configPath := filepath.Join(sshDir, "config")
	data, err := os.ReadFile(configPath)
	if err != nil {
		return err
	}

	lines := strings.Split(string(data), "\n")
	newBlockLines := strings.Split(strings.TrimRight(updated.FormatBlock(), "\n"), "\n")

	var out []string
	skipping := false
	replaced := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			if key, val, ok := splitDirective(trimmed); ok {
				low := strings.ToLower(key)
				if low == "host" {
					if !replaced && strings.TrimSpace(val) == oldTarget {
						skipping = true
						replaced = true
						out = append(out, newBlockLines...)
						out = append(out, "")
						continue
					}
					skipping = false
				} else if low == "match" {
					skipping = false
				}
			}
		}
		if skipping {
			continue
		}
		out = append(out, line)
	}

	if !replaced {
		return fmt.Errorf("bloc Host %q introuvable dans ~/.ssh/config", oldTarget)
	}

	var cleaned []string
	for _, line := range out {
		if strings.TrimSpace(line) == "" && len(cleaned) > 0 && strings.TrimSpace(cleaned[len(cleaned)-1]) == "" {
			continue
		}
		cleaned = append(cleaned, line)
	}
	res := strings.TrimLeft(strings.Join(cleaned, "\n"), "\n")
	if res != "" && !strings.HasSuffix(res, "\n") {
		res += "\n"
	}

	return os.WriteFile(configPath, []byte(res), 0o600)
}
