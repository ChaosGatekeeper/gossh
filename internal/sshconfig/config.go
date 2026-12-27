package sshconfig

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// NewHostEntry décrit un nouveau bloc Host à ajouter dans ~/.ssh/config.
type NewHostEntry struct {
	Host         string
	HostName     string
	User         string
	Port         string
	IdentityFile string
}

// Validate vérifie les champs d'un NewHostEntry.
func (e NewHostEntry) Validate() error {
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
	if strings.TrimSpace(e.IdentityFile) == "" {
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
	idFile := strings.TrimSpace(e.IdentityFile)
	if strings.ContainsAny(idFile, " \t") {
		idFile = `"` + idFile + `"`
	}
	fmt.Fprintf(&b, "    IdentityFile %s\n", idFile)
	b.WriteString("    IdentitiesOnly yes\n")
	return b.String()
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
	if err := parseAllHostsFile(configPath, sshDir, home, absMain, visited, &entries); err != nil {
		return nil, true, err
	}
	return entries, true, nil
}

func parseAllHostsFile(path, sshDir, home, absMain string, visited map[string]bool, entries *[]HostEntry) error {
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
					_ = parseAllHostsFile(m, sshDir, home, absMain, visited, entries)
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

	// Nettoie les lignes vides consécutives excessives laissées par la suppression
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
