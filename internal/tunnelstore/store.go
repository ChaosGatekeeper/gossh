package tunnelstore

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const fileName = "gossh.toml"

// ForwardRule représente une redirection locale SSH (-L LocalPort:RemoteHost:RemotePort).
type ForwardRule struct {
	LocalPort  string
	RemoteHost string
	RemotePort string
}

// Spec retourne la chaîne au format OpenSSH `LocalPort:RemoteHost:RemotePort`.
func (f ForwardRule) Spec() string {
	host := strings.TrimSpace(f.RemoteHost)
	if host == "" {
		host = "localhost"
	}
	rp := strings.TrimSpace(f.RemotePort)
	if rp == "" {
		rp = strings.TrimSpace(f.LocalPort)
	}
	return fmt.Sprintf("%s:%s:%s", strings.TrimSpace(f.LocalPort), host, rp)
}

// ParseForwardSpec parse une chaîne `LocalPort:RemoteHost:RemotePort`.
func ParseForwardSpec(spec string) (ForwardRule, error) {
	parts := strings.Split(strings.TrimSpace(spec), ":")
	if len(parts) != 3 {
		return ForwardRule{}, fmt.Errorf("redirection invalide %q (format attendu local:host:distant)", spec)
	}
	if _, err := validatePortNumber(parts[0]); err != nil {
		return ForwardRule{}, fmt.Errorf("port local invalide dans %q", spec)
	}
	if strings.TrimSpace(parts[1]) == "" {
		return ForwardRule{}, fmt.Errorf("hôte distant vide dans %q", spec)
	}
	if _, err := validatePortNumber(parts[2]); err != nil {
		return ForwardRule{}, fmt.Errorf("port distant invalide dans %q", spec)
	}
	return ForwardRule{
		LocalPort:  strings.TrimSpace(parts[0]),
		RemoteHost: strings.TrimSpace(parts[1]),
		RemotePort: strings.TrimSpace(parts[2]),
	}, nil
}

func validatePortNumber(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > 65535 {
		return 0, errors.New("port hors plage 1-65535")
	}
	return n, nil
}

// TunnelProfile représente un tunnel simple ou multi-ports sauvegardé dans ~/.ssh/gossh.toml.
type TunnelProfile struct {
	Name     string
	Host     string
	Forwards []ForwardRule
	LastUsed time.Time
	UseCount int
}

// Specs retourne la liste des chaînes `-L` pour ce profil.
func (p TunnelProfile) Specs() []string {
	out := make([]string, 0, len(p.Forwards))
	for _, f := range p.Forwards {
		out = append(out, f.Spec())
	}
	return out
}

// AutoName génère un nom lisible si l'utilisateur n'en a pas fourni.
func (p TunnelProfile) AutoName() string {
	if strings.TrimSpace(p.Name) != "" {
		return strings.TrimSpace(p.Name)
	}
	ports := make([]string, 0, len(p.Forwards))
	for _, f := range p.Forwards {
		ports = append(ports, f.LocalPort)
	}
	return fmt.Sprintf("%s (%s)", strings.TrimSpace(p.Host), strings.Join(ports, ", "))
}

// FilePath retourne le chemin complet de ~/.ssh/gossh.toml.
func FilePath(sshDir string) string {
	return filepath.Join(sshDir, fileName)
}

// Load lit tous les profils de tunnels depuis ~/.ssh/gossh.toml, triés du plus récent au plus ancien.
func Load(sshDir string) ([]TunnelProfile, error) {
	p := FilePath(sshDir)
	f, err := os.Open(p)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	var profiles []TunnelProfile
	var cur *TunnelProfile
	inForwards := false

	flush := func() {
		if cur != nil && cur.Host != "" && len(cur.Forwards) > 0 {
			if cur.Name == "" {
				cur.Name = cur.AutoName()
			}
			profiles = append(profiles, *cur)
		}
		cur = nil
		inForwards = false
	}

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if line == "[[tunnel]]" {
			flush()
			cur = &TunnelProfile{}
			continue
		}
		if cur == nil {
			continue
		}

		if inForwards {
			if strings.HasPrefix(line, "]") {
				inForwards = false
				continue
			}
			for _, raw := range extractQuotedStrings(line) {
				if rule, err := ParseForwardSpec(raw); err == nil {
					cur.Forwards = append(cur.Forwards, rule)
				}
			}
			if strings.Contains(line, "]") {
				inForwards = false
			}
			continue
		}

		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:eq])
		val := strings.TrimSpace(line[eq+1:])

		switch key {
		case "name":
			cur.Name = unquoteTOML(val)
		case "host":
			cur.Host = unquoteTOML(val)
		case "last_used":
			if ts, err := time.Parse(time.RFC3339, unquoteTOML(val)); err == nil {
				cur.LastUsed = ts
			}
		case "use_count":
			if n, err := strconv.Atoi(strings.TrimSpace(val)); err == nil {
				cur.UseCount = n
			}
		case "forwards":
			for _, raw := range extractQuotedStrings(val) {
				if rule, err := ParseForwardSpec(raw); err == nil {
					cur.Forwards = append(cur.Forwards, rule)
				}
			}
			if strings.Contains(val, "[") && !strings.Contains(val, "]") {
				inForwards = true
			}
		}
	}
	flush()

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	sortProfiles(profiles)
	return profiles, nil
}

// Save écrit les profils de tunnels au format TOML propre dans ~/.ssh/gossh.toml (0600).
func Save(sshDir string, profiles []TunnelProfile) error {
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		return err
	}

	sortProfiles(profiles)

	var b strings.Builder
	b.WriteString("# Tunnels SSH et historique gérés par gossh\n")
	for _, p := range profiles {
		b.WriteString("\n[[tunnel]]\n")
		fmt.Fprintf(&b, "name = %s\n", strconv.Quote(p.AutoName()))
		fmt.Fprintf(&b, "host = %s\n", strconv.Quote(strings.TrimSpace(p.Host)))
		b.WriteString("forwards = [\n")
		for _, r := range p.Forwards {
			fmt.Fprintf(&b, "  %s,\n", strconv.Quote(r.Spec()))
		}
		b.WriteString("]\n")
		if !p.LastUsed.IsZero() {
			fmt.Fprintf(&b, "last_used = %s\n", strconv.Quote(p.LastUsed.UTC().Format(time.RFC3339)))
		}
		fmt.Fprintf(&b, "use_count = %d\n", p.UseCount)
	}

	return os.WriteFile(FilePath(sshDir), []byte(b.String()), 0o600)
}

// RecordUsage enregistre ou met à jour un profil (par nom ou par combinaison host+forwards),
// incrémente use_count et met à jour last_used dans ~/.ssh/gossh.toml.
func RecordUsage(sshDir string, profile TunnelProfile) error {
	if strings.TrimSpace(profile.Host) == "" || len(profile.Forwards) == 0 {
		return errors.New("hôte et au moins une redirection requis")
	}
	profile.Name = profile.AutoName()
	now := time.Now().UTC()

	profiles, err := Load(sshDir)
	if err != nil {
		return err
	}

	newSpecs := strings.Join(profile.Specs(), ",")
	matched := false
	for i := range profiles {
		sameName := strings.EqualFold(profiles[i].Name, profile.Name)
		sameSpec := profiles[i].Host == profile.Host && strings.Join(profiles[i].Specs(), ",") == newSpecs
		if sameName || sameSpec {
			profiles[i].Name = profile.Name
			profiles[i].Host = profile.Host
			profiles[i].Forwards = profile.Forwards
			profiles[i].LastUsed = now
			profiles[i].UseCount++
			matched = true
			break
		}
	}

	if !matched {
		profile.LastUsed = now
		if profile.UseCount < 1 {
			profile.UseCount = 1
		}
		profiles = append(profiles, profile)
	}

	return Save(sshDir, profiles)
}

// Upsert met à jour un profil existant (identifié par oldName) ou l'ajoute sans modifier use_count.
func Upsert(sshDir, oldName string, profile TunnelProfile) error {
	if strings.TrimSpace(profile.Host) == "" || len(profile.Forwards) == 0 {
		return errors.New("hôte et au moins une redirection requis")
	}
	profile.Name = profile.AutoName()

	profiles, err := Load(sshDir)
	if err != nil {
		return err
	}

	updated := false
	for i := range profiles {
		if oldName != "" && profiles[i].Name == oldName {
			profile.LastUsed = profiles[i].LastUsed
			profile.UseCount = profiles[i].UseCount
			profiles[i] = profile
			updated = true
			break
		}
	}
	if !updated {
		if profile.LastUsed.IsZero() {
			profile.LastUsed = time.Now().UTC()
		}
		profiles = append(profiles, profile)
	}
	return Save(sshDir, profiles)
}

// Delete supprime un profil par son nom exact dans ~/.ssh/gossh.toml.
func Delete(sshDir, name string) error {
	profiles, err := Load(sshDir)
	if err != nil {
		return err
	}
	kept := make([]TunnelProfile, 0, len(profiles))
	found := false
	for _, p := range profiles {
		if !found && p.Name == name {
			found = true
			continue
		}
		kept = append(kept, p)
	}
	if !found {
		return fmt.Errorf("tunnel %q introuvable", name)
	}
	return Save(sshDir, kept)
}

func sortProfiles(profiles []TunnelProfile) {
	sort.Slice(profiles, func(i, j int) bool {
		if !profiles[i].LastUsed.Equal(profiles[j].LastUsed) {
			return profiles[i].LastUsed.After(profiles[j].LastUsed)
		}
		if profiles[i].UseCount != profiles[j].UseCount {
			return profiles[i].UseCount > profiles[j].UseCount
		}
		return profiles[i].Name < profiles[j].Name
	})
}

func unquoteTOML(s string) string {
	s = strings.TrimSpace(s)
	if unq, err := strconv.Unquote(s); err == nil {
		return unq
	}
	return strings.Trim(s, `"'`)
}

func extractQuotedStrings(line string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	escaped := false
	for _, r := range line {
		if inQuote {
			if escaped {
				cur.WriteRune(r)
				escaped = false
				continue
			}
			if r == '\\' {
				escaped = true
				continue
			}
			if r == '"' {
				out = append(out, cur.String())
				cur.Reset()
				inQuote = false
				continue
			}
			cur.WriteRune(r)
		} else if r == '"' {
			inQuote = true
		}
	}
	return out
}
