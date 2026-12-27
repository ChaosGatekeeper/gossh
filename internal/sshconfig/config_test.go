package sshconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindKeyUsages(t *testing.T) {
	home := t.TempDir()
	sshDir := filepath.Join(home, ".ssh")
	confD := filepath.Join(sshDir, "config.d")
	if err := os.MkdirAll(confD, 0o700); err != nil {
		t.Fatal(err)
	}

	// Avant création du config : exists=false
	usages, exists, err := FindKeyUsages(sshDir, home, filepath.Join(sshDir, "id_work.pub"))
	if err != nil || exists || len(usages) != 0 {
		t.Fatalf("attendait config absent: usages=%v exists=%v err=%v", usages, exists, err)
	}
	if ok, err := HostExists(sshDir, "any"); err != nil || ok {
		t.Fatalf("HostExists sur config absent: ok=%v err=%v", ok, err)
	}

	mainConfig := `
# Config globale
Include config.d/*.conf "config.d/missing.conf"

Host github-work
    HostName github.com
    User git
    IdentityFile ~/.ssh/id_work

Host prod-api
    HostName = 10.0.12.4
    User=ubuntu
    Port 2222
    IdentityFile "~/.ssh/id_work.pub"

Match host *.internal
    User internal

Host perso
    HostName gitlab.com
    User git
    IdentityFile ~/.ssh/id_perso
`
	if err := os.WriteFile(filepath.Join(sshDir, "config"), []byte(mainConfig), 0o600); err != nil {
		t.Fatal(err)
	}

	// Inclut aussi un Include circulaire pour tester la protection contre les boucles
	extraConfig := `
Include config

Host staging
    HostName staging.example.com
    User deploy
    ProxyJump bastion
    ForwardAgent yes
    IdentitiesOnly yes
    IdentityFile id_work
`
	if err := os.WriteFile(filepath.Join(confD, "work.conf"), []byte(extraConfig), 0o600); err != nil {
		t.Fatal(err)
	}

	pubPath := filepath.Join(sshDir, "id_work.pub")
	usages, exists, err = FindKeyUsages(sshDir, home, pubPath)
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

	// ListAllHosts doit récupérer ProxyJump, ForwardAgent, IdentitiesOnly et ne pas boucler
	all, exists, err := ListAllHosts(sshDir, home)
	if err != nil || !exists || len(all) != 4 {
		t.Fatalf("ListAllHosts inattendu: len=%d exists=%v err=%v", len(all), exists, err)
	}
	if all[0].ProxyJump != "bastion" || all[0].ForwardAgent != "yes" || all[0].IdentitiesOnly != "yes" || all[0].InMainConfig {
		t.Errorf("staging HostEntry inattendu: %+v", all[0])
	}
	if !all[1].InMainConfig || all[1].FirstAlias() != "github-work" {
		t.Errorf("github-work HostEntry inattendu: %+v", all[1])
	}
}

func TestAddHostValidationAndDelete(t *testing.T) {
	invalidCases := []NewHostEntry{
		{Host: "", HostName: "example.com", IdentityFile: "~/.ssh/k"},
		{Host: "bad host", HostName: "example.com", IdentityFile: "~/.ssh/k"},
		{Host: "ok", HostName: "", IdentityFile: "~/.ssh/k"},
		{Host: "ok", HostName: "bad host", IdentityFile: "~/.ssh/k"},
		{Host: "ok", HostName: "example.com", User: "bad user", IdentityFile: "~/.ssh/k"},
		{Host: "ok", HostName: "example.com", Port: "abc", IdentityFile: "~/.ssh/k"},
		{Host: "ok", HostName: "example.com", Port: "70000", IdentityFile: "~/.ssh/k"},
		{Host: "ok", HostName: "example.com", IdentityFile: ""},
	}
	for i, tc := range invalidCases {
		if err := tc.Validate(); err == nil {
			t.Errorf("cas %d aurait dû échouer: %+v", i, tc)
		}
	}

	// FormatBlock avec espace dans IdentityFile et port 22 par défaut (omis)
	block := NewHostEntry{
		Host:         "space-host",
		HostName:     "10.0.0.1",
		Port:         "22",
		IdentityFile: "~/.ssh/my key",
	}.FormatBlock()
	if !strings.Contains(block, `IdentityFile "~/.ssh/my key"`) || strings.Contains(block, "Port 22") {
		t.Fatalf("FormatBlock inattendu:\n%s", block)
	}

	// FirstAlias sur Host vide
	if got := (HostEntry{Host: ""}).FirstAlias(); got != "" {
		t.Errorf("FirstAlias vide = %q", got)
	}

	home := t.TempDir()
	sshDir := filepath.Join(home, ".ssh")

	// ListAllHosts sur config absent
	if _, exists, err := ListAllHosts(sshDir, home); err != nil || exists {
		t.Fatalf("ListAllHosts config absent: exists=%v err=%v", exists, err)
	}

	if err := AddHost(sshDir, NewHostEntry{
		Host:         "prod-web",
		HostName:     "10.0.0.10",
		User:         "ubuntu",
		Port:         "2222",
		IdentityFile: "~/.ssh/id_prod",
	}); err != nil {
		t.Fatalf("AddHost a échoué: %v", err)
	}

	// Doublon refusé
	if err := AddHost(sshDir, NewHostEntry{
		Host:         "prod-web",
		HostName:     "10.0.0.11",
		IdentityFile: "~/.ssh/id_prod",
	}); err == nil {
		t.Fatal("AddHost aurait dû refuser un alias déjà existant")
	}

	if err := AddHost(sshDir, NewHostEntry{
		Host:         "db-staging",
		HostName:     "10.0.0.20",
		User:         "deploy",
		IdentityFile: "~/.ssh/id_prod",
	}); err != nil {
		t.Fatal(err)
	}

	// DeleteHost sur hôte inexistant -> erreur
	if err := DeleteHost(sshDir, "inexistant"); err == nil {
		t.Fatal("DeleteHost aurait dû échouer pour un hôte inexistant")
	}

	if err := DeleteHost(sshDir, "prod-web"); err != nil {
		t.Fatalf("DeleteHost a échoué: %v", err)
	}
	after, _, err := ListAllHosts(sshDir, home)
	if err != nil || len(after) != 1 || after[0].Host != "db-staging" {
		t.Fatalf("après DeleteHost attendu uniquement db-staging, reçu %+v (err=%v)", after, err)
	}

	// Test UpdateHost (sur place + renommage + ProxyJump)
	if err := UpdateHost(sshDir, "db-staging", NewHostEntry{
		Host:         "db-prod",
		HostName:     "10.0.0.99",
		User:         "postgres",
		Port:         "2222",
		ProxyJump:    "bastion",
		IdentityFile: "~/.ssh/id_prod",
	}); err != nil {
		t.Fatalf("UpdateHost a échoué: %v", err)
	}
	updatedHosts, _, err := ListAllHosts(sshDir, home)
	if err != nil || len(updatedHosts) != 1 {
		t.Fatalf("ListAllHosts après UpdateHost inattendu: %+v (err=%v)", updatedHosts, err)
	}
	u := updatedHosts[0]
	if u.Host != "db-prod" || u.HostName != "10.0.0.99" || u.User != "postgres" || u.Port != "2222" || u.ProxyJump != "bastion" {
		t.Fatalf("hôte mis à jour inattendu: %+v", u)
	}
	// UpdateHost sur bloc introuvable -> erreur
	if err := UpdateHost(sshDir, "inconnu", NewHostEntry{Host: "x", HostName: "1.2.3.4"}); err == nil {
		t.Fatal("UpdateHost aurait dû échouer sur bloc introuvable")
	}

	// Teste expandPath avec "~" seul et unquote avec guillemets simples
	if got := expandPath("~", sshDir, home); got != filepath.Clean(home) {
		t.Errorf("expandPath(~) = %q, attendu %q", got, home)
	}
	if got := unquote("'hello'"); got != "hello" {
		t.Errorf("unquote('hello') = %q", got)
	}
	if _, _, ok := splitDirective("InvalidLineWithoutValue"); ok {
		t.Error("splitDirective aurait dû retourner false")
	}
}
