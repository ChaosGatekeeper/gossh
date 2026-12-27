package view

import (
	"bytes"
	"gossh/internal/sshkeys"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	runErr := fn()
	_ = w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String(), runErr
}

func TestViewKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")

	// Clé inexistante -> erreur
	if err := ViewKey("missing"); err == nil {
		t.Fatal("attendait une erreur sur clé inexistante")
	}

	// Clé protégée par passphrase, sans ~/.ssh/config
	k1, err := sshkeys.Create(sshkeys.CreateOptions{
		Name:       "secure_key",
		Algorithm:  "ed25519",
		Passphrase: "secret",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Retire le commentaire par défaut pour tester "(aucun)"
	parts := strings.Fields(k1.RawPub)
	_ = os.WriteFile(k1.PubPath, []byte(parts[0]+" "+parts[1]+"\n"), 0o644)
	out, err := captureStdout(t, func() error { return ViewKey(k1.Name) })
	if err != nil {
		t.Fatalf("ViewKey(secure_key): %v", err)
	}
	for _, want := range []string{"secure_key", "SHA256:", "protégée", "fichier absent", "(aucun)"} {
		if !strings.Contains(out, want) {
			t.Errorf("sortie ViewKey ne contient pas %q:\n%s", want, out)
		}
	}

	// Ajoute un ~/.ssh/config + Include et teste avec 2 hôtes + permissions trop larges
	confD := filepath.Join(sshDir, "config.d")
	if err := os.MkdirAll(confD, 0o700); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(sshDir, "config"), []byte("Include config.d/*.conf\n\nHost prod\n  HostName 10.0.0.1\n  User ubuntu\n  Port 2222\n  IdentityFile ~/.ssh/secure_key\n"), 0o600)
	_ = os.WriteFile(filepath.Join(confD, "extra.conf"), []byte("Host extra\n  IdentityFile ~/.ssh/secure_key\n"), 0o600)
	_ = os.Chmod(k1.PrivPath, 0o644)

	out, err = captureStdout(t, func() error { return ViewKey("secure_key.pub") })
	if err != nil {
		t.Fatalf("ViewKey avec config: %v", err)
	}
	for _, want := range []string{"2 hôtes", "prod", "extra", "SOURCE", "recommandé : 0600"} {
		if !strings.Contains(out, want) {
			t.Errorf("sortie ViewKey avec config ne contient pas %q:\n%s", want, out)
		}
	}

	// Clé sans passphrase et sans hôte configuré dans ~/.ssh/config
	k2, err := sshkeys.Create(sshkeys.CreateOptions{Name: "plain_key", Algorithm: "ed25519", Comment: "me@box"})
	if err != nil {
		t.Fatal(err)
	}
	out, err = captureStdout(t, func() error { return ViewKey(k2.Name) })
	if err != nil {
		t.Fatalf("ViewKey(plain_key): %v", err)
	}
	for _, want := range []string{"aucune passphrase", "aucun hôte configuré", "me@box"} {
		if !strings.Contains(out, want) {
			t.Errorf("sortie ViewKey(plain_key) ne contient pas %q:\n%s", want, out)
		}
	}
}
