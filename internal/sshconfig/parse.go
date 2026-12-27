package sshconfig

import (
	"bufio"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// HostUsage représente un bloc Host de ~/.ssh/config (ou d'un fichier Include)
// qui référence une clé SSH donnée via IdentityFile.
type HostUsage struct {
	Host     string
	HostName string
	User     string
	Port     string
	Source   string
}

// HostEntry représente un bloc Host complet lu depuis ~/.ssh/config (ou Include).
type HostEntry struct {
	Host           string
	IsWildcard     bool
	HostName       string
	User           string
	Port           string
	IdentityFiles  []string
	PrimaryKeyName string
	IdentitiesOnly string
	ProxyJump      string
	ForwardAgent   string
	Source         string
	InMainConfig   bool
}

// FirstAlias retourne le premier alias concret du bloc Host (ou Host tel quel).
func (h HostEntry) FirstAlias() string {
	fields := strings.Fields(h.Host)
	if len(fields) == 0 {
		return h.Host
	}
	return fields[0]
}

// FindKeyUsages recherche dans ~/.ssh/config (et ses directives Include)
// tous les blocs Host utilisant la clé indiquée (pubPath ou chemin privé).
// Le booléen retourné vaut true si ~/.ssh/config existe.
func FindKeyUsages(sshDir, home, pubPath string) ([]HostUsage, bool, error) {
	allHosts, exists, err := ListAllHosts(sshDir, home)
	if err != nil || !exists {
		return nil, exists, err
	}

	targetBase := normalizeKeyPath(pubPath, sshDir, home)
	var usages []HostUsage
	for _, h := range allHosts {
		for _, id := range h.IdentityFiles {
			if normalizeKeyPath(id, sshDir, home) == targetBase {
				usages = append(usages, HostUsage{
					Host:     h.Host,
					HostName: h.HostName,
					User:     h.User,
					Port:     h.Port,
					Source:   h.Source,
				})
				break
			}
		}
	}
	return usages, true, nil
}

// ListAllHosts retourne tous les blocs Host définis dans ~/.ssh/config et ses Include.
func ListAllHosts(sshDir, home string) ([]HostEntry, bool, error) {
	configPath := filepath.Join(sshDir, "config")
	if _, err := os.Stat(configPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}

	absMain, err := filepath.Abs(configPath)
	if err != nil {
		absMain = filepath.Clean(configPath)
	}

	visited := make(map[string]bool)
	var entries []HostEntry
	if err := parseHostsFile(configPath, sshDir, home, absMain, visited, &entries); err != nil {
		return nil, true, err
	}
	return entries, true, nil
}

// HostExists vérifie si un alias Host exact existe déjà dans ~/.ssh/config.
func HostExists(sshDir, alias string) (bool, error) {
	configPath := filepath.Join(sshDir, "config")
	f, err := os.Open(configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	defer f.Close()

	target := strings.TrimSpace(alias)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := splitDirective(line)
		if !ok || !strings.EqualFold(key, "host") {
			continue
		}
		for _, pattern := range strings.Fields(val) {
			if pattern == target {
				return true, nil
			}
		}
	}
	return false, scanner.Err()
}

func parseHostsFile(path, sshDir, home, absMain string, visited map[string]bool, entries *[]HostEntry) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		absPath = filepath.Clean(path)
	}
	if visited[absPath] {
		return nil
	}
	visited[absPath] = true

	f, err := os.Open(absPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	defer f.Close()

	cleanSSHDir := filepath.Clean(sshDir) + string(os.PathSeparator)

	var cur *HostEntry
	flush := func() {
		if cur == nil {
			return
		}
		if len(cur.IdentityFiles) > 0 {
			norm := normalizeKeyPath(cur.IdentityFiles[0], sshDir, home)
			if strings.HasPrefix(norm, cleanSSHDir) {
				cur.PrimaryKeyName = filepath.Base(norm)
			}
		}
		*entries = append(*entries, *cur)
		cur = nil
	}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := splitDirective(line)
		if !ok {
			continue
		}

		switch strings.ToLower(key) {
		case "include":
			for _, pattern := range splitArgs(val) {
				expanded := expandPath(pattern, sshDir, home)
				matches, err := filepath.Glob(expanded)
				if err != nil {
					continue
				}
				for _, m := range matches {
					info, err := os.Stat(m)
					if err != nil || info.IsDir() {
						continue
					}
					_ = parseHostsFile(m, sshDir, home, absMain, visited, entries)
				}
			}
		case "host":
			flush()
			cur = &HostEntry{
				Host:         val,
				IsWildcard:   strings.ContainsAny(val, "*?!"),
				Source:       absPath,
				InMainConfig: absPath == absMain,
			}
		case "match":
			flush()
		case "hostname":
			if cur != nil && cur.HostName == "" {
				cur.HostName = unquote(val)
			}
		case "user":
			if cur != nil && cur.User == "" {
				cur.User = unquote(val)
			}
		case "port":
			if cur != nil && cur.Port == "" {
				cur.Port = unquote(val)
			}
		case "identityfile":
			if cur != nil {
				cur.IdentityFiles = append(cur.IdentityFiles, unquote(val))
			}
		case "identitiesonly":
			if cur != nil && cur.IdentitiesOnly == "" {
				cur.IdentitiesOnly = unquote(val)
			}
		case "proxyjump":
			if cur != nil && cur.ProxyJump == "" {
				cur.ProxyJump = unquote(val)
			}
		case "forwardagent":
			if cur != nil && cur.ForwardAgent == "" {
				cur.ForwardAgent = unquote(val)
			}
		}
	}
	flush()
	return scanner.Err()
}

// splitDirective sépare une ligne SSH config en (clé, valeur).
// Supporte les séparateurs espaces/tabs ainsi que "Clé=Valeur" ou "Clé = Valeur".
func splitDirective(line string) (string, string, bool) {
	idx := strings.IndexAny(line, " \t=")
	if idx <= 0 {
		return "", "", false
	}

	key := line[:idx]
	rest := strings.TrimSpace(line[idx:])
	if strings.HasPrefix(rest, "=") {
		rest = strings.TrimSpace(rest[1:])
	}
	if rest == "" {
		return "", "", false
	}
	return key, rest, true
}

// splitArgs découpe des arguments potentiellement entre guillemets.
func splitArgs(s string) []string {
	var args []string
	var cur strings.Builder
	var quote rune

	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote = r
		case r == ' ' || r == '\t':
			if cur.Len() > 0 {
				args = append(args, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		args = append(args, cur.String())
	}
	return args
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func expandPath(p, sshDir, home string) string {
	p = unquote(p)
	switch {
	case p == "~":
		p = home
	case strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`):
		p = filepath.Join(home, p[2:])
	case !filepath.IsAbs(p):
		p = filepath.Join(sshDir, p)
	}
	return filepath.Clean(p)
}

func normalizeKeyPath(p, sshDir, home string) string {
	return strings.TrimSuffix(expandPath(p, sshDir, home), ".pub")
}
