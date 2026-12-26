package tui

import (
	"gossh/internal/sshkeys"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestTUIWorkflow(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	if _, err := sshkeys.Create(sshkeys.CreateOptions{
		Name:      "work_key",
		Algorithm: "ed25519",
		Comment:   "work@test",
	}); err != nil {
		t.Fatal(err)
	}

	m := initialModel()
	var updated tea.Model = m
	var cmd tea.Cmd

	// Charge les clés + taille terminal
	updated, _ = updated.Update(tea.WindowSizeMsg{Width: 120, Height: 34})
	updated, _ = updated.Update(loadKeysCmd("")())

	viewStr := updated.View()
	if !strings.Contains(viewStr, "work_key") || !strings.Contains(viewStr, "SHA256:") {
		t.Fatalf("vue principale incomplète:\n%s", viewStr)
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

	// Étape 2 : algo (ed25519 par défaut)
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
	updated, cmd = updated.Update(cmd())
	if updated.(model).mode != modeBrowse {
		t.Fatalf("attendait retour en modeBrowse, reçu %v", updated.(model).mode)
	}

	// Recharge après création
	updated, _ = updated.Update(loadKeysCmd("perso_key")())
	cur, ok := updated.(model).selectedKey()
	if !ok || cur.Name != "perso_key" {
		t.Fatalf("attendait perso_key sélectionné, reçu %+v", cur)
	}

	// Ouvre le modal de suppression et confirme avec 'y'
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if updated.(model).mode != modeDelete {
		t.Fatal("attendait modeDelete")
	}
	deleteView := updated.View()
	if !strings.Contains(deleteView, "perso_key") {
		t.Fatalf("modal suppression incomplet:\n%s", deleteView)
	}
	updated, _ = updated.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	updated, _ = updated.Update(loadKeysCmd("")())
	if len(updated.(model).keys) != 1 {
		t.Fatalf("attendait 1 clé restante après suppression, reçu %d", len(updated.(model).keys))
	}
}
