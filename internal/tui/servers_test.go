package tui

import (
	"gossh/internal/sshkeys"
	"gossh/internal/tunnelstore"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestServersTabAndMultiTunnel(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")

	if _, err := sshkeys.Create(sshkeys.CreateOptions{Name: "srv_key", Algorithm: "ed25519"}); err != nil {
		t.Fatal(err)
	}
	cfg := "Host prod-api\n  HostName 10.0.1.50\n  User ubuntu\n  IdentityFile ~/.ssh/srv_key\n"
	if err := os.WriteFile(filepath.Join(sshDir, "config"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}

	// Teste le builder multiTunnelModal directement (ajout de 2 ports, doublon refusé, ctrl+x, build)
	mt := newMultiTunnelModal("prod-api")
	_ = mt.view(100)
	mt.inputs[0].SetValue("Stack Prod")
	mt.inputs[2].SetValue("5432")
	mt.update(tea.KeyMsg{Type: tea.KeyEnter}) // ajoute 5432:localhost:5432
	if len(mt.forwards) != 1 {
		t.Fatalf("attendait 1 forward, reçu %d", len(mt.forwards))
	}
	// Port local en doublon refusé
	mt.inputs[2].SetValue("5432")
	mt.update(tea.KeyMsg{Type: tea.KeyEnter})
	if mt.errMsg == "" {
		t.Fatal("attendait erreur sur port local dupliqué")
	}
	// Ajoute un 2e port (6379) puis un 3e (9999) qu'on retire avec ctrl+x
	mt.inputs[2].SetValue("6379")
	mt.update(tea.KeyMsg{Type: tea.KeyEnter})
	mt.inputs[2].SetValue("9999")
	mt.update(tea.KeyMsg{Type: tea.KeyEnter})
	mt.update(tea.KeyMsg{Type: tea.KeyCtrlX})
	if len(mt.forwards) != 2 {
		t.Fatalf("attendait 2 forwards après ctrl+x, reçu %d", len(mt.forwards))
	}
	if !strings.Contains(mt.view(100), "5432") || !strings.Contains(mt.view(100), "6379") {
		t.Fatalf("vue multiTunnelModal incomplète:\n%s", mt.view(100))
	}
	// Entrée avec port local vide -> buildResult
	_, cancelled, res := mt.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cancelled || res == nil || !res.launch || len(res.profile.Forwards) != 2 || res.profile.Name != "Stack Prod" {
		t.Fatalf("multiTunnelResult inattendu: %+v", res)
	}

	// Enregistre dans ~/.ssh/gossh.toml et teste la Vue Serveurs complète
	if err := tunnelstore.RecordUsage(sshDir, res.profile); err != nil {
		t.Fatal(err)
	}

	var m tea.Model = initialModel()
	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 38})
	m, _ = m.Update(loadDataCmd("", "")())

	// Bascule sur Serveurs (Shift+Tab depuis Clés va directement sur Serveurs !)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyShiftTab})
	if m.(model).tab != tabServers {
		t.Fatalf("Shift+Tab depuis tabKeys attendu tabServers, reçu %v", m.(model).tab)
	}

	sv := m.View()
	if !strings.Contains(sv, "Stack Prod") || !strings.Contains(sv, "prod-api") || !strings.Contains(sv, "gossh.toml") {
		t.Fatalf("vue Serveurs incomplète:\n%s", sv)
	}

	// Édite le tunnel sauvegardé avec 'e' puis sauvegarde avec Ctrl+S
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	if m.(model).mode != modeMultiTunnel || !m.(model).multiTunnel.editOnly {
		t.Fatalf("attendait modeMultiTunnel en édition, reçu mode=%v", m.(model).mode)
	}
	_ = m.View()
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlS})
	if m.(model).mode != modeBrowse {
		t.Fatalf("Ctrl+S aurait dû enregistrer et revenir en modeBrowse, reçu %v", m.(model).mode)
	}
	m, _ = m.Update(loadDataCmd("", "")())

	// Descend sur le serveur prod-api et vérifie son panneau de détail + raccourci 'f' (nouveau multi-tunnel)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	srvDetail := m.View()
	if !strings.Contains(srvDetail, "Tunnels enregistrés") || !strings.Contains(srvDetail, "Stack Prod") {
		t.Fatalf("détail serveur devrait lister Stack Prod:\n%s", srvDetail)
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'f'}})
	if m.(model).mode != modeMultiTunnel {
		t.Fatal("attendait modeMultiTunnel sur 'f'")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})

	// Test rapide 't' sur prod-api -> reçoit le résultat -> appuie sur Esc (régression anti-panic !)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'t'}})
	if m.(model).mode != modeTest {
		t.Fatal("attendait modeTest sur 't'")
	}
	m, _ = m.Update(testConnFinishedMsg{
		targetLabel: "prod-api",
		result:      sshkeys.TestResult{OK: true, Summary: "Connexion SSH réussie", Details: "Linux test"},
	})
	if !strings.Contains(m.View(), "Connexion SSH réussie") || !strings.Contains(m.View(), "fermer") {
		t.Fatalf("vue résultat test direct incomplète:\n%s", m.View())
	}
	// Esc depuis le résultat doit fermer proprement SANS panic !
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if m.(model).mode != modeBrowse {
		t.Fatalf("Esc depuis résultat test hôte aurait dû revenir en modeBrowse, reçu %v", m.(model).mode)
	}

	// Test clic souris sur un élément de la liste Serveurs
	g := m.(model).computeLayout()
	m, _ = m.Update(tea.MouseMsg{X: 5, Y: g.listStartY + 1, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.(model).serverCursor != 0 {
		t.Fatalf("clic souris sur 1er tunnel attendu cursor=0, reçu %d", m.(model).serverCursor)
	}

	// Remonte sur Stack Prod et teste la suppression ('d' -> 'y')
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if m.(model).mode != modeDeleteTunnel || !strings.Contains(m.View(), "Supprimer ce tunnel") {
		t.Fatalf("modal suppression tunnel attendu:\n%s", m.View())
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	m, _ = m.Update(loadDataCmd("", "")())
	if len(m.(model).tunnels) != 0 {
		t.Fatalf("attendait 0 tunnels après suppression, reçu %d", len(m.(model).tunnels))
	}
}
