package tui

import (
	"gossh/internal/sshkeys"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func typeText(m tea.Model, s string) tea.Model {
	for _, r := range s {
		m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return m
}

func TestTUIWorkflow(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	workKey, err := sshkeys.Create(sshkeys.CreateOptions{
		Name:      "work_key",
		Algorithm: "ed25519",
		Comment:   "work@test",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Rend la clé privée volontairement trop permissive pour tester l'audit + 'p'
	if err := os.Chmod(workKey.PrivPath, 0o644); err != nil {
		t.Fatal(err)
	}

	// Ajoute un ~/.ssh/config référençant work_key
	cfg := "Host prod-api\n  HostName 10.0.0.42\n  User ubuntu\n  Port 2222\n  IdentityFile ~/.ssh/work_key\n"
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}

	m := initialModel()
	var updated tea.Model = m
	var cmd tea.Cmd

	// Charge les clés + hôtes + taille terminal
	updated, _ = updated.Update(tea.WindowSizeMsg{Width: 120, Height: 38})
	updated, _ = updated.Update(loadDataCmd("", "")())

	viewStr := updated.View()
	if !strings.Contains(viewStr, "work_key") || !strings.Contains(viewStr, "SHA256:") || !strings.Contains(viewStr, "prod-api") {
		t.Fatalf("vue principale incomplète:\n%s", viewStr)
	}
	if !strings.Contains(viewStr, "Audit sécurité") || !strings.Contains(viewStr, "Passphrase") {
		t.Fatalf("section audit/passphrase manquante:\n%s", viewStr)
	}

	// Teste la palette d'actions sur Entrée + raccourci 'f' -> modal Tunnel SSH
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if updated.(model).mode != modeActions {
		t.Fatalf("attendait modeActions sur Entrée, reçu %v", updated.(model).mode)
	}
	if !strings.Contains(updated.View(), "CONNEXION & SERVEURS") || !strings.Contains(updated.View(), "Ouvrir un tunnel SSH") {
		t.Fatalf("palette d'actions incomplète:\n%s", updated.View())
	}
	if !strings.Contains(updated.View(), "Corriger les permissions") || !strings.Contains(updated.View(), "1 hôte lié") {
		t.Fatalf("attendait 'Corriger les permissions' et '1 hôte lié' dans la palette:\n%s", updated.View())
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	if updated.(model).mode != modeTunnel {
		t.Fatalf("attendait modeTunnel depuis la palette, reçu %v", updated.(model).mode)
	}
	if !strings.Contains(updated.View(), "prod-api") {
		t.Fatalf("modal tunnel incomplet:\n%s", updated.View())
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// Teste la bascule vers la Vue Hôtes avec Tab
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyTab})
	if updated.(model).tab != tabHosts {
		t.Fatal("attendait tabHosts après Tab")
	}
	hostsView := updated.View()
	if !strings.Contains(hostsView, "prod-api") || !strings.Contains(hostsView, "10.0.0.42") {
		t.Fatalf("vue Hôtes incomplète:\n%s", hostsView)
	}

	// Ouvre la palette d'actions sur l'hôte -> tunnel direct 'f'
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if updated.(model).mode != modeActions || !strings.Contains(updated.View(), "Voir la clé associée") {
		t.Fatalf("palette hôte incomplète:\n%s", updated.View())
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	if updated.(model).mode != modeTunnel || !strings.Contains(updated.View(), "Port local") {
		t.Fatalf("formulaire tunnel hôte incomplet:\n%s", updated.View())
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// Saute directement vers la clé associée avec 'g'
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	if updated.(model).tab != tabKeys {
		t.Fatal("attendait retour sur tabKeys après 'g'")
	}

	// Teste l'overlay d'aide '?'
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'?'}})
	if updated.(model).mode != modeHelp {
		t.Fatal("attendait modeHelp sur '?'")
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// Fix permissions en 1 touche ('p') -> 'Corriger les permissions' ne doit plus apparaître dans la palette
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	updated, _ = updated.Update(loadDataCmd("work_key", "")())
	fixedKey, err := sshkeys.Get("work_key")
	if err != nil || fixedKey.PrivPerm != 0o600 {
		t.Fatalf("attendait permissions 0600 après 'p', reçu %04o (err=%v)", fixedKey.PrivPerm, err)
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if strings.Contains(updated.View(), "Corriger les permissions") {
		t.Fatalf("ne devait plus afficher 'Corriger les permissions' une fois conforme:\n%s", updated.View())
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// Ouvre le wizard de création ('n') -> crée perso_key -> 'h' pour ajouter github-perso
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	updated = typeText(updated, "perso_key")
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated, cmd = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated, _ = updated.Update(cmd())
	if updated.(model).wizard.step != stepDone {
		t.Fatalf("attendait stepDone, reçu %v", updated.(model).wizard.step)
	}

	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'h'}})
	updated = typeText(updated, "github-perso")
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated = typeText(updated, "github.com")
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated = typeText(updated, "git")
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})

	updated, _ = updated.Update(loadDataCmd("perso_key", "github-perso")())
	if len(updated.(model).hosts) != 2 {
		t.Fatalf("attendait 2 hôtes dans ~/.ssh/config, reçu %d", len(updated.(model).hosts))
	}

	// Bascule sur Vue Hôtes, édite github-perso ('e'), purge known_hosts ('x'), puis supprime ('d' -> 'y')
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyTab})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if updated.(model).mode != modeAddHost || !updated.(model).addHost.isEditing() {
		t.Fatalf("attendait modeAddHost en édition, reçu mode=%v", updated.(model).mode)
	}
	if !strings.Contains(updated.View(), "Éditer ~/.ssh/config") {
		t.Fatalf("titre édition attendu:\n%s", updated.View())
	}
	// Modifie le ProxyJump (champ 5) et valide
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter}) // Host
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter}) // HostName
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter}) // User
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter}) // Port
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter}) // IdentityFile
	updated = typeText(updated, "bastion-eu")
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter}) // Enregistre
	updated, _ = updated.Update(loadDataCmd("", "github-perso")())
	curHost, ok := updated.(model).selectedHost()
	if !ok || curHost.ProxyJump != "bastion-eu" {
		t.Fatalf("attendait ProxyJump=bastion-eu après édition, reçu %+v", curHost)
	}

	// Teste la purge known_hosts ('x') sur github.com
	khPath := filepath.Join(home, ".ssh", "known_hosts")
	_ = os.WriteFile(khPath, []byte("github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMbS/ewk1M3X6bqcgnx/AEH4gVQ8upTHeSxK9PyVxHGV\n"), 0o600)
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if !strings.Contains(updated.(model).toast, "purgé") {
		t.Fatalf("attendait toast de purge known_hosts, reçu %q", updated.(model).toast)
	}

	// Teste aussi le bouton [x] dans testModal quand HostKeyFailed=true
	tm := testModal{
		key:         sshkeys.KeyInfo{Name: "github-perso"},
		step:        testResultView,
		lastTarget:  "github-perso",
		lastHost:    "github.com",
		lastIsAlias: true,
		lastLabel:   "github-perso",
		result:      sshkeys.TestResult{OK: false, HostKeyFailed: true, Summary: "Host key failed"},
	}
	if !strings.Contains(tm.view(100), "purger & retester") {
		t.Fatalf("attendait suggestion purge dans testModal:\n%s", tm.view(100))
	}
	_ = os.WriteFile(khPath, []byte("github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMbS/ewk1M3X6bqcgnx/AEH4gVQ8upTHeSxK9PyVxHGV\n"), 0o600)
	retestCmd, _ := tm.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if retestCmd == nil || tm.step != testRunning {
		t.Fatal("attendait relance du test après purge [x] dans testModal")
	}

	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if updated.(model).mode != modeDeleteHost {
		t.Fatalf("attendait modeDeleteHost, reçu %v", updated.(model).mode)
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	updated, _ = updated.Update(loadDataCmd("", "")())
	if len(updated.(model).hosts) != 1 {
		t.Fatalf("attendait 1 hôte restant après suppression, reçu %d", len(updated.(model).hosts))
	}
}
