package list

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

func TestListKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SSH_AUTH_SOCK", filepath.Join(home, "no-agent.sock"))

	// Cas vide
	out, err := captureStdout(t, ListKey)
	if err != nil {
		t.Fatalf("ListKey vide: %v", err)
	}
	if !strings.Contains(out, "Aucune clé SSH trouvée") {
		t.Fatalf("sortie vide inattendue: %s", out)
	}

	// Crée plusieurs clés (1 normale, 1 sans clé privée, 1 avec permissions trop larges, 1 sans commentaire)
	k1, err := sshkeys.Create(sshkeys.CreateOptions{Name: "alpha", Algorithm: "ed25519", Comment: "a@test"})
	if err != nil {
		t.Fatal(err)
	}
	k2, err := sshkeys.Create(sshkeys.CreateOptions{Name: "beta", Algorithm: "ed25519"})
	if err != nil {
		t.Fatal(err)
	}
	// Retire le commentaire par défaut généré par ssh-keygen pour tester "(aucun)"
	parts := strings.Fields(k2.RawPub)
	_ = os.WriteFile(k2.PubPath, []byte(parts[0]+" "+parts[1]+"\n"), 0o644)
	_ = os.Remove(k2.PrivPath)
	k3, err := sshkeys.Create(sshkeys.CreateOptions{Name: "gamma", Algorithm: "ed25519", Comment: "g@test"})
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(k3.PrivPath, 0o644)
	_ = k1

	out, err = captureStdout(t, ListKey)
	if err != nil {
		t.Fatalf("ListKey: %v", err)
	}
	for _, want := range []string{"alpha", "beta", "gamma", "ssh-ed25519", "(aucun)", "3 clés"} {
		if !strings.Contains(out, want) {
			t.Errorf("sortie ListKey ne contient pas %q:\n%s", want, out)
		}
	}
}
