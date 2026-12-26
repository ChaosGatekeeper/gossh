package sshkeys

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"gossh/internal/sshconfig"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type AgentStatus int

const (
	AgentUnavailable AgentStatus = iota
	AgentNotLoaded
	AgentLoaded
)

type Algorithm struct {
	ID          string
	Label       string
	Description string
	KeygenArgs  []string
}

var Algorithms = []Algorithm{
	{
		ID:          "ed25519",
		Label:       "Ed25519",
		Description: "Moderne, rapide et recommandé",
		KeygenArgs:  []string{"-t", "ed25519"},
	},
	{
		ID:          "rsa",
		Label:       "RSA (4096 bits)",
		Description: "Compatible avec les anciens serveurs",
		KeygenArgs:  []string{"-t", "rsa", "-b", "4096"},
	},
	{
		ID:          "ecdsa",
		Label:       "ECDSA (521 bits)",
		Description: "Courbe elliptique NIST P-521",
		KeygenArgs:  []string{"-t", "ecdsa", "-b", "521"},
	},
}

type KeyInfo struct {
	Name         string
	PubPath      string
	PrivPath     string
	Type         string
	ShortType    string
	KeyBlob      string
	Fingerprint  string
	Comment      string
	RawPub       string
	PubPerm      os.FileMode
	ModTime      time.Time
	HasPrivate   bool
	PrivPerm     os.FileMode
	PrivInsecure bool
	AgentStatus  AgentStatus
	ConfigUsages []sshconfig.HostUsage
	ConfigExists bool
}

type CreateOptions struct {
	Name       string
	Algorithm  string
	Comment    string
	Passphrase string
}

// SSHDir retourne le chemin de ~/.ssh ainsi que le répertoire home.
func SSHDir() (string, string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", fmt.Errorf("impossible de trouver le home: %w", err)
	}
	return filepath.Join(home, ".ssh"), home, nil
}

// ListAll charge toutes les clés publiques de ~/.ssh avec leur statut agent et config.
func ListAll() ([]KeyInfo, string, error) {
	sshDir, home, err := SSHDir()
	if err != nil {
		return nil, "", err
	}

	pubs, err := filepath.Glob(filepath.Join(sshDir, "*.pub"))
	if err != nil {
		return nil, sshDir, err
	}

	agentBlobs, agentOK := loadAgentBlobs()
	keys := make([]KeyInfo, 0, len(pubs))
	for _, pubPath := range pubs {
		k, err := loadKey(pubPath, sshDir, home, agentBlobs, agentOK)
		if err != nil {
			return nil, sshDir, err
		}
		keys = append(keys, *k)
	}

	return keys, sshDir, nil
}

// Get charge une clé spécifique par son nom (avec ou sans .pub).
func Get(name string) (*KeyInfo, error) {
	sshDir, home, err := SSHDir()
	if err != nil {
		return nil, err
	}

	filename := strings.TrimSpace(name)
	if !strings.HasSuffix(filename, ".pub") {
		filename += ".pub"
	}

	pubPath := filepath.Join(sshDir, filename)
	if _, err := os.Stat(pubPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("clé %q introuvable dans %s", filename, sshDir)
		}
		return nil, fmt.Errorf("accès à %s: %w", pubPath, err)
	}

	agentBlobs, agentOK := loadAgentBlobs()
	return loadKey(pubPath, sshDir, home, agentBlobs, agentOK)
}

func loadKey(pubPath, sshDir, home string, agentBlobs map[string]bool, agentOK bool) (*KeyInfo, error) {
	info, err := os.Stat(pubPath)
	if err != nil {
		return nil, fmt.Errorf("accès à %s: %w", pubPath, err)
	}

	data, err := os.ReadFile(pubPath)
	if err != nil {
		return nil, fmt.Errorf("lecture de %s: %w", pubPath, err)
	}

	rawPub := strings.TrimSpace(string(data))
	fields := strings.Fields(rawPub)
	keyType := "?"
	keyBlob := ""
	fingerprint := "?"
	comment := ""

	if len(fields) > 0 {
		keyType = fields[0]
	}
	if len(fields) > 1 {
		keyBlob = fields[1]
		if keyBytes, err := base64.StdEncoding.DecodeString(keyBlob); err == nil {
			sum := sha256.Sum256(keyBytes)
			fingerprint = "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
		}
	}
	if len(fields) > 2 {
		comment = strings.Join(fields[2:], " ")
	}

	privPath := strings.TrimSuffix(pubPath, ".pub")
	hasPrivate := false
	var privPerm os.FileMode
	privInsecure := false
	if privInfo, err := os.Stat(privPath); err == nil {
		hasPrivate = true
		privPerm = privInfo.Mode().Perm()
		privInsecure = privPerm&0o077 != 0
	}

	status := AgentUnavailable
	if agentOK {
		if keyBlob != "" && agentBlobs[keyBlob] {
			status = AgentLoaded
		} else {
			status = AgentNotLoaded
		}
	}

	usages, configExists, _ := sshconfig.FindKeyUsages(sshDir, home, pubPath)

	return &KeyInfo{
		Name:         strings.TrimSuffix(filepath.Base(pubPath), ".pub"),
		PubPath:      pubPath,
		PrivPath:     privPath,
		Type:         keyType,
		ShortType:    shortKeyType(keyType),
		KeyBlob:      keyBlob,
		Fingerprint:  fingerprint,
		Comment:      comment,
		RawPub:       rawPub,
		PubPerm:      info.Mode().Perm(),
		ModTime:      info.ModTime(),
		HasPrivate:   hasPrivate,
		PrivPerm:     privPerm,
		PrivInsecure: privInsecure,
		AgentStatus:  status,
		ConfigUsages: usages,
		ConfigExists: configExists,
	}, nil
}

func shortKeyType(t string) string {
	switch {
	case t == "ssh-ed25519":
		return "ed25519"
	case t == "ssh-rsa":
		return "rsa"
	case strings.HasPrefix(t, "ecdsa-sha2-"):
		return "ecdsa"
	case strings.HasPrefix(t, "sk-ssh-ed25519"):
		return "sk-ed25519"
	case strings.HasPrefix(t, "sk-ecdsa"):
		return "sk-ecdsa"
	default:
		return strings.TrimPrefix(t, "ssh-")
	}
}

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

// ValidateKeyName vérifie que le nom de clé est sûr et n'existe pas déjà dans ~/.ssh.
func ValidateKeyName(name string) error {
	name = strings.TrimSpace(name)
	name = strings.TrimSuffix(name, ".pub")
	if name == "" {
		return errors.New("le nom de la clé est requis")
	}
	if strings.ContainsAny(name, `/\ `) || name == "." || name == ".." {
		return errors.New("le nom ne doit pas contenir d'espaces ni de séparateurs de chemin")
	}

	sshDir, _, err := SSHDir()
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(sshDir, name)); err == nil {
		return fmt.Errorf("une clé %q existe déjà dans %s", name, sshDir)
	}
	if _, err := os.Stat(filepath.Join(sshDir, name+".pub")); err == nil {
		return fmt.Errorf("une clé %q existe déjà dans %s", name+".pub", sshDir)
	}
	return nil
}

// FindAlgorithm retourne la configuration d'algorithme par identifiant (ed25519, rsa, ecdsa).
func FindAlgorithm(id string) (Algorithm, bool) {
	id = strings.ToLower(strings.TrimSpace(id))
	for _, a := range Algorithms {
		if a.ID == id {
			return a, true
		}
	}
	return Algorithm{}, false
}

// Create génère une nouvelle paire de clés SSH via ssh-keygen.
func Create(opts CreateOptions) (*KeyInfo, error) {
	name := strings.TrimSuffix(strings.TrimSpace(opts.Name), ".pub")
	if err := ValidateKeyName(name); err != nil {
		return nil, err
	}

	algoID := opts.Algorithm
	if algoID == "" {
		algoID = "ed25519"
	}
	algo, ok := FindAlgorithm(algoID)
	if !ok {
		return nil, fmt.Errorf("algorithme %q non supporté (choix : ed25519, rsa, ecdsa)", algoID)
	}

	sshDir, _, err := SSHDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		return nil, fmt.Errorf("création de %s: %w", sshDir, err)
	}

	targetPath := filepath.Join(sshDir, name)
	args := append([]string{"-q"}, algo.KeygenArgs...)
	args = append(args, "-f", targetPath, "-N", opts.Passphrase)
	if comment := strings.TrimSpace(opts.Comment); comment != "" {
		args = append(args, "-C", comment)
	}

	cmd := exec.Command("ssh-keygen", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return nil, fmt.Errorf("ssh-keygen: %s", msg)
		}
		return nil, fmt.Errorf("ssh-keygen: %w", err)
	}

	return Get(name)
}

// CopyToClipboard copie du texte dans le presse-papiers du système.
func CopyToClipboard(text string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("pbcopy")
	default:
		if _, err := exec.LookPath("wl-copy"); err == nil {
			cmd = exec.Command("wl-copy")
		} else if _, err := exec.LookPath("xclip"); err == nil {
			cmd = exec.Command("xclip", "-selection", "clipboard")
		} else if _, err := exec.LookPath("xsel"); err == nil {
			cmd = exec.Command("xsel", "--clipboard", "--input")
		} else {
			return errors.New("aucun outil de presse-papiers trouvé (pbcopy, wl-copy, xclip, xsel)")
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

// AddToAgentCmd retourne la commande ssh-add prête à être exécutée (y compris interactivement via Bubble Tea).
func AddToAgentCmd(privPath string) *exec.Cmd {
	return exec.Command("ssh-add", privPath)
}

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

// NeedsPermFix indique si la clé privée (!= 0600) ou publique (!= 0644) nécessite un chmod.
func (k KeyInfo) NeedsPermFix() bool {
	if k.HasPrivate && k.PrivPerm != 0o600 {
		return true
	}
	return k.PubPerm != 0o644
}

// FixPermissions applique 0600 sur la clé privée (si présente) et 0644 sur la clé publique.
// Retourne true si au moins un fichier a été modifié.
func FixPermissions(k KeyInfo) (bool, error) {
	sshDir, _, err := SSHDir()
	if err != nil {
		return false, err
	}
	cleanDir := filepath.Clean(sshDir) + string(os.PathSeparator)

	chmodSafe := func(p string, current, want os.FileMode) (bool, error) {
		clean := filepath.Clean(p)
		if !strings.HasPrefix(clean, cleanDir) {
			return false, fmt.Errorf("refus de chmod hors de %s : %s", sshDir, p)
		}
		if current == want {
			return false, nil
		}
		if err := os.Chmod(clean, want); err != nil {
			return false, err
		}
		return true, nil
	}

	changed := false
	if k.HasPrivate {
		c, err := chmodSafe(k.PrivPath, k.PrivPerm, 0o600)
		if err != nil {
			return changed, fmt.Errorf("chmod %s: %w", k.PrivPath, err)
		}
		changed = changed || c
	}

	c, err := chmodSafe(k.PubPath, k.PubPerm, 0o644)
	if err != nil {
		return changed, fmt.Errorf("chmod %s: %w", k.PubPath, err)
	}
	changed = changed || c

	return changed, nil
}

// Delete supprime la clé publique et (si présente) la clé privée associée,
// en vérifiant que les fichiers sont bien dans ~/.ssh.
func Delete(k KeyInfo) error {
	sshDir, _, err := SSHDir()
	if err != nil {
		return err
	}
	cleanDir := filepath.Clean(sshDir) + string(os.PathSeparator)

	// Si chargée dans l'agent, on tente de la décharger proprement avant suppression.
	if k.AgentStatus == AgentLoaded {
		_ = RemoveFromAgent(k.PubPath)
	}

	removeSafe := func(p string) error {
		clean := filepath.Clean(p)
		if !strings.HasPrefix(clean, cleanDir) {
			return fmt.Errorf("refus de suppression hors de %s : %s", sshDir, p)
		}
		if err := os.Remove(clean); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}

	if err := removeSafe(k.PubPath); err != nil {
		return fmt.Errorf("suppression de %s: %w", k.PubPath, err)
	}
	if k.HasPrivate {
		if err := removeSafe(k.PrivPath); err != nil {
			return fmt.Errorf("suppression de %s: %w", k.PrivPath, err)
		}
	}
	return nil
}
