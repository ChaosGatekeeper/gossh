package create

import (
	"gossh/internal/sshkeys"
	"testing"
)

func TestCreateKey(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	if err := CreateKey(sshkeys.CreateOptions{
		Name:      "created_key",
		Algorithm: "ed25519",
		Comment:   "dev@test",
	}); err != nil {
		t.Fatalf("CreateKey a échoué: %v", err)
	}

	// Doublon doit retourner une erreur
	if err := CreateKey(sshkeys.CreateOptions{
		Name:      "created_key",
		Algorithm: "ed25519",
	}); err == nil {
		t.Fatal("CreateKey aurait dû échouer sur doublon")
	}
}
