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

func TestAddHost(t *testing.T) {
	home := t.TempDir()
	sshDir := filepath.Join(home, ".ssh")

	err := AddHost(sshDir, NewHostEntry{
		Host:         "prod-web",
		HostName:     "10.0.0.10",
		User:         "ubuntu",
		Port:         "2222",
		IdentityFile: "~/.ssh/id_prod",
	})
	if err != nil {
		t.Fatalf("AddHost a échoué: %v", err)
	}

	// Un second ajout avec le même alias doit échouer
	if err := AddHost(sshDir, NewHostEntry{
		Host:         "prod-web",
		HostName:     "10.0.0.11",
		IdentityFile: "~/.ssh/id_prod",
	}); err == nil {
		t.Fatal("AddHost aurait dû refuser un alias déjà existant")
	}

	usages, exists, err := FindKeyUsages(sshDir, home, filepath.Join(sshDir, "id_prod.pub"))
	if err != nil || !exists {
		t.Fatalf("FindKeyUsages: exists=%v err=%v", exists, err)
	}
	if len(usages) != 1 || usages[0].Host != "prod-web" || usages[0].Port != "2222" || usages[0].User != "ubuntu" {
		t.Fatalf("usages inattendus après AddHost: %+v", usages)
	}

	// Test ListAllHosts et DeleteHost
	if err := AddHost(sshDir, NewHostEntry{
		Host:         "db-staging",
		HostName:     "10.0.0.20",
		User:         "deploy",
		IdentityFile: "~/.ssh/id_prod",
	}); err != nil {
		t.Fatal(err)
	}

	all, exists, err := ListAllHosts(sshDir, home)
	if err != nil || !exists || len(all) != 2 {
		t.Fatalf("ListAllHosts inattendu: len=%d exists=%v err=%v", len(all), exists, err)
	}
	if all[0].PrimaryKeyName != "id_prod" || !all[0].InMainConfig {
		t.Fatalf("HostEntry[0] inattendu: %+v", all[0])
	}

	if err := DeleteHost(sshDir, "prod-web"); err != nil {
		t.Fatalf("DeleteHost a échoué: %v", err)
	}
	after, _, err := ListAllHosts(sshDir, home)
	if err != nil || len(after) != 1 || after[0].Host != "db-staging" {
		t.Fatalf("après DeleteHost attendu uniquement db-staging, reçu %+v (err=%v)", after, err)
	}
}
