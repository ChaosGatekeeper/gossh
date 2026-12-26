package sshconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFindKeyUsages(t *testing.T) {
	home := t.TempDir()
	sshDir := filepath.Join(home, ".ssh")
	confD := filepath.Join(sshDir, "config.d")
	if err := os.MkdirAll(confD, 0o700); err != nil {
		t.Fatal(err)
	}

	mainConfig := `
# Config globale
Include config.d/*.conf

Host github-work
    HostName github.com
    User git
    IdentityFile ~/.ssh/id_work

Host prod-api
    HostName = 10.0.12.4
    User=ubuntu
    Port 2222
    IdentityFile "~/.ssh/id_work.pub"

Host perso
    HostName gitlab.com
    User git
    IdentityFile ~/.ssh/id_perso
`
	if err := os.WriteFile(filepath.Join(sshDir, "config"), []byte(mainConfig), 0o600); err != nil {
		t.Fatal(err)
	}

	extraConfig := `
Host staging
    HostName staging.example.com
    User deploy
    IdentityFile id_work
`
	if err := os.WriteFile(filepath.Join(confD, "work.conf"), []byte(extraConfig), 0o600); err != nil {
		t.Fatal(err)
	}

	pubPath := filepath.Join(sshDir, "id_work.pub")
	usages, exists, err := FindKeyUsages(sshDir, home, pubPath)
	if err != nil {
		t.Fatalf("erreur inattendue: %v", err)
	}
	if !exists {
		t.Fatal("attendait exists=true")
	}
	if len(usages) != 3 {
		t.Fatalf("attendait 3 usages, reçu %d: %+v", len(usages), usages)
	}

	if usages[0].Host != "staging" || usages[0].HostName != "staging.example.com" || usages[0].User != "deploy" {
		t.Errorf("usage[0] inattendu: %+v", usages[0])
	}
	if usages[1].Host != "github-work" || usages[1].HostName != "github.com" || usages[1].User != "git" {
		t.Errorf("usage[1] inattendu: %+v", usages[1])
	}
	if usages[2].Host != "prod-api" || usages[2].HostName != "10.0.12.4" || usages[2].User != "ubuntu" || usages[2].Port != "2222" {
		t.Errorf("usage[2] inattendu: %+v", usages[2])
	}
}
