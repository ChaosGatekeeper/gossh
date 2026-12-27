package sshkeys

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type PassphraseStatus int

const (
	PassphraseUnknown PassphraseStatus = iota
	PassphraseNone
	PassphraseProtected
)

type HealthLevel int

const (
	HealthGood HealthLevel = iota
	HealthWarn
	HealthRisk
)

type AuditIssue struct {
	Level   HealthLevel
	Message string
}

type AuditReport struct {
	Level  HealthLevel
	Issues []AuditIssue
}

// DetectPassphrase inspecte uniquement l'en-tête de la clé privée (OpenSSH ou PEM)
// pour déterminer si elle est protégée par une passphrase, sans jamais la déchiffrer.
func DetectPassphrase(privPath string) PassphraseStatus {
	data, err := os.ReadFile(privPath)
	if err != nil {
		return PassphraseUnknown
	}
	return detectPassphraseBytes(data)
}

func detectPassphraseBytes(data []byte) PassphraseStatus {
	content := string(data)

	// Format OpenSSH moderne (-----BEGIN OPENSSH PRIVATE KEY-----)
	const beginOpenSSH = "-----BEGIN OPENSSH PRIVATE KEY-----"
	const endOpenSSH = "-----END OPENSSH PRIVATE KEY-----"
	if start := strings.Index(content, beginOpenSSH); start != -1 {
		rest := content[start+len(beginOpenSSH):]
		end := strings.Index(rest, endOpenSSH)
		if end == -1 {
			return PassphraseUnknown
		}
		b64 := strings.Map(func(r rune) rune {
			if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, rest[:end])
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil {
			return PassphraseUnknown
		}
		magic := []byte("openssh-key-v1\x00")
		if !bytes.HasPrefix(raw, magic) {
			return PassphraseUnknown
		}
		buf := raw[len(magic):]
		cipherName, buf, ok := readSSHString(buf)
		if !ok {
			return PassphraseUnknown
		}
		kdfName, _, ok := readSSHString(buf)
		if !ok {
			return PassphraseUnknown
		}
		if cipherName == "none" && kdfName == "none" {
			return PassphraseNone
		}
		return PassphraseProtected
	}

	// Format PKCS#8 chiffré
	if strings.Contains(content, "-----BEGIN ENCRYPTED PRIVATE KEY-----") {
		return PassphraseProtected
	}

	// Format PEM historique (RSA / EC / DSA)
	if strings.Contains(content, "PRIVATE KEY-----") {
		if strings.Contains(content, "ENCRYPTED") || strings.Contains(content, "DEK-Info:") {
			return PassphraseProtected
		}
		return PassphraseNone
	}

	return PassphraseUnknown
}

func readSSHString(b []byte) (string, []byte, bool) {
	if len(b) < 4 {
		return "", nil, false
	}
	n := binary.BigEndian.Uint32(b[:4])
	b = b[4:]
	if uint64(len(b)) < uint64(n) {
		return "", nil, false
	}
	return string(b[:n]), b[n:], true
}

func readSSHBytes(b []byte) ([]byte, []byte, bool) {
	if len(b) < 4 {
		return nil, nil, false
	}
	n := binary.BigEndian.Uint32(b[:4])
	b = b[4:]
	if uint64(len(b)) < uint64(n) {
		return nil, nil, false
	}
	return b[:n], b[n:], true
}

// ExtractKeyBits calcule la taille en bits d'une clé publique OpenSSH à partir de son blob binaire.
func ExtractKeyBits(keyType string, keyBytes []byte) int {
	switch {
	case keyType == "ssh-ed25519" || strings.HasPrefix(keyType, "sk-ssh-ed25519"):
		return 256
	case strings.Contains(keyType, "nistp256"):
		return 256
	case strings.Contains(keyType, "nistp384"):
		return 384
	case strings.Contains(keyType, "nistp521"):
		return 521
	case keyType == "ssh-rsa":
		// Format OpenSSH RSA : string("ssh-rsa") + mpint(e) + mpint(n)
		_, rest, ok := readSSHBytes(keyBytes)
		if !ok {
			return 0
		}
		_, rest, ok = readSSHBytes(rest) // e
		if !ok {
			return 0
		}
		modulus, _, ok := readSSHBytes(rest) // n
		if !ok {
			return 0
		}
		for len(modulus) > 0 && modulus[0] == 0 {
			modulus = modulus[1:]
		}
		if len(modulus) == 0 {
			return 0
		}
		return (len(modulus)-1)*8 + bits.Len8(modulus[0])
	}
	return 0
}

// isPrivateKeyFile vérifie rapidement si un fichier ressemble à une clé privée SSH.
func isPrivateKeyFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() || info.Size() == 0 || info.Size() > 64*1024 {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	head := make([]byte, 128)
	n, _ := f.Read(head)
	s := string(head[:n])
	return strings.Contains(s, "-----BEGIN ") && strings.Contains(s, "PRIVATE KEY-----")
}

// BuildAudit analyse la santé de sécurité d'une clé SSH.
func BuildAudit(k *KeyInfo) AuditReport {
	var issues []AuditIssue
	add := func(lvl HealthLevel, msg string) {
		issues = append(issues, AuditIssue{Level: lvl, Message: msg})
	}

	if k.HasPrivate && k.PrivInsecure {
		add(HealthRisk, fmt.Sprintf("Permissions clé privée trop larges (%04o, recommandé 0600)", k.PrivPerm))
	}
	if k.Type == "ssh-dss" {
		add(HealthRisk, "Algorithme DSA obsolète et non sécurisé (migrer vers Ed25519)")
	}
	if k.Type == "ssh-rsa" && k.KeyBits > 0 && k.KeyBits < 2048 {
		add(HealthRisk, fmt.Sprintf("Clé RSA trop faible (%d bits, minimum recommandé 2048)", k.KeyBits))
	}

	if !k.HasPub && k.HasPrivate {
		add(HealthWarn, "Clé privée orpheline : fichier .pub manquant (régénérable)")
	}
	if k.HasPrivate && k.Passphrase == PassphraseNone {
		add(HealthWarn, "Aucune passphrase sur la clé privée")
	}
	if !k.HasPrivate && k.HasPub {
		add(HealthWarn, "Clé privée locale absente (clé publique seule)")
	}
	if k.HasPub && k.PubPerm != 0o644 {
		add(HealthWarn, fmt.Sprintf("Permissions .pub non standard (%04o, recommandé 0644)", k.PubPerm))
	}

	level := HealthGood
	for _, iss := range issues {
		if iss.Level > level {
			level = iss.Level
		}
	}
	return AuditReport{Level: level, Issues: issues}
}

// ChangePassphraseCmd prépare `ssh-keygen -p -f <privPath>` pour changer la passphrase interactivement.
func ChangePassphraseCmd(privPath string) *exec.Cmd {
	return exec.Command("ssh-keygen", "-p", "-f", privPath)
}

// RegeneratePubKey régénère <privPath>.pub depuis une clé privée non protégée (ou retourne une erreur si passphrase requise).
func RegeneratePubKey(privPath string) (*KeyInfo, error) {
	sshDir, _, err := SSHDir()
	if err != nil {
		return nil, err
	}
	cleanDir := filepath.Clean(sshDir) + string(os.PathSeparator)
	cleanPriv := filepath.Clean(privPath)
	if !strings.HasPrefix(cleanPriv, cleanDir) {
		return nil, fmt.Errorf("refus hors de %s : %s", sshDir, privPath)
	}

	cmd := exec.Command("ssh-keygen", "-y", "-P", "", "-f", cleanPriv)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return nil, errors.New(msg)
		}
		return nil, err
	}

	pubContent := strings.TrimSpace(string(out)) + "\n"
	pubPath := cleanPriv + ".pub"
	if err := os.WriteFile(pubPath, []byte(pubContent), 0o644); err != nil {
		return nil, fmt.Errorf("écriture de %s: %w", pubPath, err)
	}
	return Get(filepath.Base(cleanPriv))
}

// SSHTunnelCmd prépare `ssh -N -o ExitOnForwardFailure=yes -L <localPort>:<remoteHost>:<remotePort> ...`.
func SSHTunnelCmd(privPath, alias, directTarget, sshPort, localPort, remoteHost, remotePort string) *exec.Cmd {
	forwardSpec := fmt.Sprintf("%s:%s:%s", strings.TrimSpace(localPort), strings.TrimSpace(remoteHost), strings.TrimSpace(remotePort))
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
