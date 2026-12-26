package tui

import (
	"gossh/internal/sshkeys"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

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

	// Rend la clé privée volontairement trop permissive pour tester 'p'
	if err := os.Chmod(workKey.PrivPath, 0o644); err != nil {
		t.Fatal(err)
	}

	// Ajoute un ~/.ssh/config référençant work_key pour tester le lanceur SSH
	cfg := "Host prod-api\n  HostName 10.0.0.42\n  User ubuntu\n  Port 2222\n  IdentityFile ~/.ssh/work_key\n"
	if err := os.WriteFile(filepath.Join(home, ".ssh", "config"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}

	m := initialModel()
	var updated tea.Model = m
	var cmd tea.Cmd

	// Charge les clés + taille terminal
	updated, _ = updated.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	updated, _ = updated.Update(loadKeysCmd("")())

	viewStr := updated.View()
	if !strings.Contains(viewStr, "work_key") || !strings.Contains(viewStr, "SHA256:") || !strings.Contains(viewStr, "prod-api") {
		t.Fatalf("vue principale incomplète:\n%s", viewStr)
	}

	// Teste le fix de permissions en 1 touche ('p')
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}})
	updated, _ = updated.Update(loadKeysCmd("work_key")())
	fixedKey, err := sshkeys.Get("work_key")
	if err != nil || fixedKey.PrivPerm != 0o600 {
		t.Fatalf("attendait permissions 0600 après 'p', reçu %04o (err=%v)", fixedKey.PrivPerm, err)
	}

	// Teste l'ouverture du modal SSH ('s') avec l'hôte du config
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'s'}})
	if updated.(model).mode != modeConnect {
		t.Fatal("attendait modeConnect")
	}
	connectView := updated.View()
	if !strings.Contains(connectView, "prod-api") || !strings.Contains(connectView, "ssh prod-api") {
		t.Fatalf("modal SSH incomplet:\n%s", connectView)
	}
	// Annule le modal SSH avec Esc
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if updated.(model).mode != modeBrowse {
		t.Fatal("attendait retour en modeBrowse après Esc")
	}

	// Ouvre le wizard de création avec 'n'
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if updated.(model).mode != modeCreate {
		t.Fatal("attendait modeCreate")
	}

	// Étape 1 : nom
	for _, r := range "perso_key" {
		updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	// Étape 2 : algo (ed25519)
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	// Étape 3 : commentaire
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	// Étape 4 : passphrase vide
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	// Étape 5 : confirmation -> lance createKeyCmd
	updated, cmd = updated.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("attendait une commande de création")
	}
	updated, _ = updated.Update(cmd())
	if updated.(model).mode != modeBrowse {
		t.Fatalf("attendait retour en modeBrowse, reçu %v", updated.(model).mode)
	}

	// Recharge après création (ordre alphabétique : perso_key [0], work_key [1])
	updated, _ = updated.Update(loadKeysCmd("perso_key")())
	cur, ok := updated.(model).selectedKey()
	if !ok || cur.Name != "perso_key" {
		t.Fatalf("attendait perso_key sélectionné, reçu %+v", cur)
	}

	// Teste le clic souris sur la 2e ligne de la liste (work_key)
	g := updated.(model).computeLayout()
	updated, _ = updated.Update(tea.MouseMsg{
		X:      4,
		Y:      g.listStartY + 1,
		Action: tea.MouseActionPress,
		Button: tea.MouseButtonLeft,
	})
	cur, _ = updated.(model).selectedKey()
	if cur.Name != "work_key" {
		t.Fatalf("clic souris attendait work_key, reçu %q", cur.Name)
	}

	// Retourne sur perso_key et teste la suppression
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyUp})
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if updated.(model).mode != modeDelete {
		t.Fatal("attendait modeDelete")
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	updated, _ = updated.Update(loadKeysCmd("")())
	if len(updated.(model).keys) != 1 {
		t.Fatalf("attendait 1 clé restante après suppression, reçu %d", len(updated.(model).keys))
	}
}
