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

// FindKeyUsages recherche dans ~/.ssh/config (et ses directives Include)
// tous les blocs Host utilisant la clé indiquée (pubPath ou chemin privé).
// Le booléen retourné vaut true si ~/.ssh/config existe.
func FindKeyUsages(sshDir, home, pubPath string) ([]HostUsage, bool, error) {
	configPath := filepath.Join(sshDir, "config")
	if _, err := os.Stat(configPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}

	targetBase := normalizeKeyPath(pubPath, sshDir, home)
	visited := make(map[string]bool)
	var usages []HostUsage

	if err := parseFile(configPath, sshDir, home, targetBase, visited, &usages); err != nil {
		return nil, true, err
	}

	return usages, true, nil
}

type hostBlock struct {
	host          string
	hostName      string
	user          string
	port          string
	identityFiles []string
}

func parseFile(path, sshDir, home, targetBase string, visited map[string]bool, usages *[]HostUsage) error {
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

	var current *hostBlock
	flush := func() {
		if current == nil {
			return
		}
		for _, id := range current.identityFiles {
			if normalizeKeyPath(id, sshDir, home) == targetBase {
				*usages = append(*usages, HostUsage{
					Host:     current.host,
					HostName: current.hostName,
					User:     current.user,
					Port:     current.port,
					Source:   absPath,
				})
				break
			}
		}
		current = nil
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
			// Les directives Include peuvent contenir plusieurs motifs séparés par des espaces.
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
					_ = parseFile(m, sshDir, home, targetBase, visited, usages)
				}
			}
		case "host":
			flush()
			current = &hostBlock{host: val}
		case "match":
			flush()
		case "hostname":
			if current != nil && current.hostName == "" {
				current.hostName = unquote(val)
			}
		case "user":
			if current != nil && current.user == "" {
				current.user = unquote(val)
			}
		case "port":
			if current != nil && current.port == "" {
				current.port = unquote(val)
			}
		case "identityfile":
			if current != nil {
				current.identityFiles = append(current.identityFiles, unquote(val))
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
	if p == "~" {
		p = home
	} else if strings.HasPrefix(p, "~/") {
		p = filepath.Join(home, p[2:])
	} else if !filepath.IsAbs(p) {
		p = filepath.Join(sshDir, p)
	}
	return filepath.Clean(p)
}

func normalizeKeyPath(p, sshDir, home string) string {
	expanded := expandPath(p, sshDir, home)
	return strings.TrimSuffix(expanded, ".pub")
}
