package sshkeys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateListGetAndDelete(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	created, err := Create(CreateOptions{
		Name:      "test_key",
		Algorithm: "ed25519",
		Comment:   "ci@gossh",
	})
	if err != nil {
		t.Fatalf("Create a échoué: %v", err)
	}

	if created.Name != "test_key" {
		t.Errorf("Name = %q, attendu %q", created.Name, "test_key")
	}
	if created.Type != "ssh-ed25519" {
		t.Errorf("Type = %q, attendu ssh-ed25519", created.Type)
	}
	if created.Comment != "ci@gossh" {
		t.Errorf("Comment = %q, attendu ci@gossh", created.Comment)
	}
	if !strings.HasPrefix(created.Fingerprint, "SHA256:") {
		t.Errorf("Fingerprint invalide: %q", created.Fingerprint)
	}
	if !created.HasPrivate {
		t.Error("HasPrivate attendu true")
	}

	// Un second Create avec le même nom doit échouer
	if _, err := Create(CreateOptions{Name: "test_key", Algorithm: "ed25519"}); err == nil {
		t.Error("Create aurait dû refuser un nom existant")
	}

	keys, _, err := ListAll()
	if err != nil {
		t.Fatalf("ListAll a échoué: %v", err)
	}
	if len(keys) != 1 || keys[0].Name != "test_key" {
		t.Fatalf("ListAll inattendu: %+v", keys)
	}

	// Test FixPermissions sur une clé privée trop permissive
	if err := os.Chmod(created.PrivPath, 0o644); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Get("test_key")
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.PrivInsecure || !reloaded.NeedsPermFix() {
		t.Fatal("attendait PrivInsecure=true et NeedsPermFix=true")
	}
	changed, err := FixPermissions(*reloaded)
	if err != nil || !changed {
		t.Fatalf("FixPermissions a échoué: changed=%v err=%v", changed, err)
	}
	fixed, err := Get("test_key")
	if err != nil {
		t.Fatal(err)
	}
	if fixed.PrivPerm != 0o600 || fixed.PubPerm != 0o644 || fixed.NeedsPermFix() {
		t.Fatalf("permissions inattendues après fix: priv=%04o pub=%04o", fixed.PrivPerm, fixed.PubPerm)
	}

	if err := Delete(*created); err != nil {
		t.Fatalf("Delete a échoué: %v", err)
	}

	if _, err := os.Stat(filepath.Join(home, ".ssh", "test_key")); !os.IsNotExist(err) {
		t.Error("la clé privée aurait dû être supprimée")
	}
	if _, err := os.Stat(filepath.Join(home, ".ssh", "test_key.pub")); !os.IsNotExist(err) {
		t.Error("la clé publique aurait dû être supprimée")
	}
}
