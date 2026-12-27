package tui

import (
	"errors"
	"gossh/internal/sshconfig"
	"gossh/internal/sshkeys"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestConnectDeployTestAndTunnelModals(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")

	k, err := sshkeys.Create(sshkeys.CreateOptions{Name: "app_key", Algorithm: "ed25519"})
	if err != nil {
		t.Fatal(err)
	}
	k.ConfigUsages = []sshconfig.HostUsage{
		{Host: "srv-a", HostName: "10.0.0.1", User: "admin", Port: "22"},
		{Host: "srv-b", HostName: "10.0.0.2", User: "deploy", Port: "2222"},
	}

	// --- connectModal ---
	cm := newConnectModal(*k)
	if !strings.Contains(cm.view(100), "srv-a") {
		t.Fatal("connectModal view pick host incomplet")
	}
	cm.update(tea.KeyMsg{Type: tea.KeyDown})
	cm.update(tea.KeyMsg{Type: tea.KeyUp})
	_, cancelled, launch := cm.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cancelled || launch == nil || launch.label != "srv-a" {
		t.Fatalf("connectModal launch srv-a inattendu: %+v", launch)
	}
	// Sélectionne "+ Autre serveur" (index 2)
	cm.update(tea.KeyMsg{Type: tea.KeyDown})
	cm.update(tea.KeyMsg{Type: tea.KeyDown})
	cm.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cm.step != connectDirectInput {
		t.Fatal("attendait connectDirectInput")
	}
	// Validation vide -> erreur
	cm.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cm.errMsg == "" {
		t.Fatal("attendait une erreur sur cible vide")
	}
	// Saisie cible avec espace -> erreur
	for _, r := range "bad target" {
		cm.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	cm.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cm.errMsg == "" {
		t.Fatal("attendait une erreur sur espace dans cible")
	}
	cm.targetInput.SetValue("ubuntu@10.0.0.9")
	cm.update(tea.KeyMsg{Type: tea.KeyTab}) // focus port
	cm.portInput.SetValue("99999")
	cm.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cm.errMsg == "" {
		t.Fatal("attendait erreur port invalide")
	}
	cm.portInput.SetValue("2222")
	_ = cm.view(100)
	_, _, launch = cm.update(tea.KeyMsg{Type: tea.KeyEnter})
	if launch == nil || launch.label != "ubuntu@10.0.0.9:2222" {
		t.Fatalf("connectModal direct launch inattendu: %+v", launch)
	}
	// Esc retourne au picker, second Esc annule
	cm.update(tea.KeyMsg{Type: tea.KeyEsc})
	if cm.step != connectPickHost {
		t.Fatal("Esc aurait dû revenir au picker")
	}
	_, cancelled, _ = cm.update(tea.KeyMsg{Type: tea.KeyEsc})
	if !cancelled {
		t.Fatal("second Esc aurait dû annuler")
	}
	// Cas sans clé privée et sans hôtes
	noPriv := sshkeys.KeyInfo{Name: "nopriv", HasPrivate: false}
	cmNoPriv := newConnectModal(noPriv)
	if !strings.Contains(cmNoPriv.view(100), "Clé privée absente") {
		t.Fatal("attendait message clé privée absente dans connectModal")
	}

	// --- deployModal ---
	dm := newDeployModal(*k)
	_ = dm.view(100)
	dm.update(tea.KeyMsg{Type: tea.KeyDown})
	dm.update(tea.KeyMsg{Type: tea.KeyUp})
	_, _, dLaunch := dm.update(tea.KeyMsg{Type: tea.KeyEnter})
	if dLaunch == nil || dLaunch.label != "srv-a" {
		t.Fatalf("deployModal launch srv-a inattendu: %+v", dLaunch)
	}
	// Passe en saisie directe
	dm.update(tea.KeyMsg{Type: tea.KeyDown})
	dm.update(tea.KeyMsg{Type: tea.KeyDown})
	dm.update(tea.KeyMsg{Type: tea.KeyEnter})
	dm.update(tea.KeyMsg{Type: tea.KeyEnter}) // vide -> err
	if dm.errMsg == "" {
		t.Fatal("attendait erreur deploy cible vide")
	}
	dm.targetInput.SetValue("root@10.0.0.8")
	dm.update(tea.KeyMsg{Type: tea.KeyTab})
	dm.portInput.SetValue("bad")
	dm.update(tea.KeyMsg{Type: tea.KeyEnter})
	if dm.errMsg == "" {
		t.Fatal("attendait erreur deploy port invalide")
	}
	dm.portInput.SetValue("2200")
	_ = dm.view(100)
	_, _, dLaunch = dm.update(tea.KeyMsg{Type: tea.KeyEnter})
	if dLaunch == nil || dLaunch.label != "root@10.0.0.8:2200" {
		t.Fatalf("deployModal direct launch inattendu: %+v", dLaunch)
	}
	dm.update(tea.KeyMsg{Type: tea.KeyEsc})
	_, cancelled, _ = dm.update(tea.KeyMsg{Type: tea.KeyEsc})
	if !cancelled {
		t.Fatal("Esc aurait dû annuler deployModal")
	}

	// --- testModal ---
	tm := newTestModal(*k)
	_ = tm.view(100)
	tm.update(tea.KeyMsg{Type: tea.KeyDown})
	tm.update(tea.KeyMsg{Type: tea.KeyDown})
	tm.update(tea.KeyMsg{Type: tea.KeyEnter}) // direct input
	if tm.step != testDirectInput {
		t.Fatal("attendait testDirectInput")
	}
	tm.update(tea.KeyMsg{Type: tea.KeyEnter}) // cible vide -> err
	tm.targetInput.SetValue("git@github.com")
	tm.update(tea.KeyMsg{Type: tea.KeyTab})
	tm.portInput.SetValue("99999")
	tm.update(tea.KeyMsg{Type: tea.KeyEnter}) // port invalide -> err
	tm.portInput.SetValue("")
	_ = tm.view(100)
	cmd, _ := tm.update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || tm.step != testRunning {
		t.Fatal("attendait testRunning + cmd")
	}
	_ = tm.view(100)
	// Simule résultat OK puis échec
	tm.setResult(sshkeys.TestResult{OK: true, Duration: 120 * time.Millisecond, Summary: "OK", Details: "Hi dev!"})
	if !strings.Contains(tm.view(100), "Hi dev!") {
		t.Fatal("vue résultat OK incomplète")
	}
	tm.setResult(sshkeys.TestResult{OK: false, Duration: 50 * time.Millisecond, Summary: "Refusé", Details: "Permission denied"})
	if !strings.Contains(tm.view(100), "Permission denied") {
		t.Fatal("vue résultat KO incomplète")
	}
	tm.update(tea.KeyMsg{Type: tea.KeyEsc}) // retour picker
	_, cancelled = tm.update(tea.KeyMsg{Type: tea.KeyEsc})
	if !cancelled {
		t.Fatal("Esc aurait dû annuler testModal")
	}
	tmNoPriv := newTestModal(noPriv)
	if !strings.Contains(tmNoPriv.view(100), "Clé privée absente") {
		t.Fatal("attendait message clé privée absente dans testModal")
	}

	// --- tunnelModal ---
	tun := newTunnelModalForKey(*k)
	_ = tun.view(100)
	tun.update(tea.KeyMsg{Type: tea.KeyDown})
	tun.update(tea.KeyMsg{Type: tea.KeyUp})
	tun.update(tea.KeyMsg{Type: tea.KeyEnter}) // choisit srv-a -> tunnelForm
	if tun.step != tunnelForm || tun.alias != "srv-a" {
		t.Fatalf("attendait tunnelForm sur srv-a, reçu step=%v alias=%q", tun.step, tun.alias)
	}
	tun.localPortIn.SetValue("5432")
	tun.update(tea.KeyMsg{Type: tea.KeyTab})
	tun.update(tea.KeyMsg{Type: tea.KeyTab})
	_ = tun.view(100)
	_, _, tLaunch := tun.update(tea.KeyMsg{Type: tea.KeyEnter})
	if tLaunch == nil || !strings.Contains(tLaunch.label, "5432") {
		t.Fatalf("tunnel alias launch inattendu: %+v", tLaunch)
	}
	// Mode direct
	tun.update(tea.KeyMsg{Type: tea.KeyEsc}) // retour picker
	tun.update(tea.KeyMsg{Type: tea.KeyDown})
	tun.update(tea.KeyMsg{Type: tea.KeyDown})
	tun.update(tea.KeyMsg{Type: tea.KeyEnter}) // + Autre serveur
	tun.targetIn.SetValue("ubuntu@10.0.0.5")
	tun.sshPortIn.SetValue("2222")
	tun.localPortIn.SetValue("8080")
	tun.remoteHostIn.SetValue("127.0.0.1")
	tun.remotePortIn.SetValue("80")
	tun.focus = 4
	_ = tun.view(100)
	_, _, tLaunch = tun.update(tea.KeyMsg{Type: tea.KeyEnter})
	if tLaunch == nil || !strings.Contains(tLaunch.label, "8080") {
		t.Fatalf("tunnel direct launch inattendu: %+v", tLaunch)
	}
	// Port invalide
	tun.localPortIn.SetValue("abc")
	if _, err := tun.buildLaunch(); err == nil {
		t.Fatal("buildLaunch aurait dû rejeter port local invalide")
	}
	tunNoPriv := newTunnelModalForKey(noPriv)
	if !strings.Contains(tunNoPriv.view(100), "Clé privée absente") {
		t.Fatal("attendait message clé privée absente dans tunnelModal")
	}

	// --- hostModal générique (5 champs) ---
	hm := newHostModalGeneric("app_key", sshDir)
	_ = hm.view(100)
	hm.update(tea.KeyMsg{Type: tea.KeyEnter}) // Host vide -> err
	if hm.errMsg == "" {
		t.Fatal("attendait erreur Host vide")
	}
	hm.inputs[0].SetValue("mybox")
	hm.update(tea.KeyMsg{Type: tea.KeyTab})
	hm.update(tea.KeyMsg{Type: tea.KeyEnter}) // HostName vide -> err
	hm.inputs[1].SetValue("10.0.0.99")
	hm.update(tea.KeyMsg{Type: tea.KeyShiftTab})
	hm.update(tea.KeyMsg{Type: tea.KeyTab})
	hm.focus = 4
	_, _, entry := hm.update(tea.KeyMsg{Type: tea.KeyEnter})
	if entry == nil || entry.Host != "mybox" || entry.IdentityFile != "~/.ssh/app_key" {
		t.Fatalf("hostModal generic entry inattendu: %+v", entry)
	}
	_, cancelled, _ = hm.update(tea.KeyMsg{Type: tea.KeyEsc})
	if !cancelled {
		t.Fatal("Esc aurait dû annuler hostModal")
	}
}

func TestWizardNavigationAndTUIMessages(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")

	// Wizard : couverture des vues, validations, retours arrière et sélecteur d'algorithme
	w := newCreateWizard(sshDir)
	_ = w.view(100)
	_, act := w.update(tea.KeyMsg{Type: tea.KeyEnter}) // nom vide -> err
	if act != wizardNone || w.errMsg == "" {
		t.Fatal("attendait erreur nom vide")
	}
	for _, r := range "wiz_key" {
		w.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	w.update(tea.KeyMsg{Type: tea.KeyEnter}) // -> stepAlgo
	_ = w.view(100)
	w.update(tea.KeyMsg{Type: tea.KeyDown})
	w.update(tea.KeyMsg{Type: tea.KeyUp})
	w.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	w.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	w.update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'1'}})
	w.update(tea.KeyMsg{Type: tea.KeyEnter}) // -> stepComment
	_ = w.view(100)
	w.update(tea.KeyMsg{Type: tea.KeyEnter}) // -> stepPassphrase
	_ = w.view(100)
	w.update(tea.KeyMsg{Type: tea.KeyEnter}) // -> stepConfirm
	_ = w.view(100)
	// Shift+Tab recule d'une étape, Esc aussi
	w.update(tea.KeyMsg{Type: tea.KeyShiftTab})
	if w.step != stepPassphrase {
		t.Fatal("Shift+Tab aurait dû revenir à stepPassphrase")
	}
	w.update(tea.KeyMsg{Type: tea.KeyEsc})
	w.update(tea.KeyMsg{Type: tea.KeyEsc})
	w.update(tea.KeyMsg{Type: tea.KeyEsc})
	_, act = w.update(tea.KeyMsg{Type: tea.KeyEsc})
	if act != wizardCancel {
		t.Fatalf("Esc depuis stepName attendu wizardCancel, reçu %v", act)
	}

	// --- TUI : état vide, layout étroit, filtre, souris, orpheline, messages ---
	var m tea.Model = initialModel()
	_ = m.Init()
	if m.View() != "Chargement..." {
		t.Fatal("attendait Chargement... avant WindowSizeMsg")
	}

	// Layout étroit (< 82 cols) sur ~/.ssh vide
	m, _ = m.Update(tea.WindowSizeMsg{Width: 68, Height: 26})
	m, _ = m.Update(loadDataCmd("", "")())
	if !strings.Contains(m.View(), "Aucune clé") {
		t.Fatalf("vue vide attendue:\n%s", m.View())
	}
	// Vue Hôtes vide -> Tab vers Serveurs vide -> Tab retour Clés
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if !strings.Contains(m.View(), "Aucun hôte") {
		t.Fatalf("vue hôtes vide attendue:\n%s", m.View())
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if m.(model).tab != tabServers || !strings.Contains(m.View(), "Aucun serveur ni tunnel") {
		t.Fatalf("vue serveurs vide attendue:\n%s", m.View())
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})

	// Crée une clé normale + une clé orpheline (sans .pub) + un hôte wildcard et un hôte normal
	k1, err := sshkeys.Create(sshkeys.CreateOptions{Name: "alpha", Algorithm: "ed25519", Comment: "a@box"})
	if err != nil {
		t.Fatal(err)
	}
	k2, err := sshkeys.Create(sshkeys.CreateOptions{Name: "orphan", Algorithm: "ed25519"})
	if err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(k2.PubPath)
	_ = os.WriteFile(filepath.Join(sshDir, "config"), []byte("Host *\n  AddKeysToAgent yes\n\nHost web\n  HostName 10.0.0.1\n  User www\n  IdentityFile ~/.ssh/alpha\n"), 0o600)

	m, _ = m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m, _ = m.Update(loadDataCmd("", "")())

	// Teste le filtre '/' + validation Entrée + effacement Esc
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	m = typeText(m, "zzz_nomatch")
	if !strings.Contains(m.View(), "Aucun résultat") {
		t.Fatal("attendait Aucun résultat")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if len(m.(model).filteredKeys) != 2 {
		t.Fatalf("attendait 2 clés après reset filtre, reçu %d", len(m.(model).filteredKeys))
	}

	// Sélectionne orphan et teste palette orpheline + régénération .pub ('g')
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(m.View(), "Régénérer le fichier .pub") {
		t.Fatalf("attendait option régénérer .pub:\n%s", m.View())
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'g'}})
	m, _ = m.Update(loadDataCmd("orphan", "")())
	if _, err := os.Stat(k2.PubPath); err != nil {
		t.Fatalf("orphan.pub aurait dû être régénéré: %v", err)
	}

	// Teste clic souris dans l'en-tête pour basculer vers Hôtes, Serveurs, puis retour Clés
	m, _ = m.Update(tea.MouseMsg{X: 26, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.(model).tab != tabHosts {
		t.Fatal("clic sur onglet Hôtes aurait dû basculer vers tabHosts")
	}
	m, _ = m.Update(tea.MouseMsg{X: 40, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.(model).tab != tabServers {
		t.Fatal("clic sur onglet Serveurs aurait dû basculer vers tabServers")
	}
	m, _ = m.Update(tea.MouseMsg{X: 5, Y: 6, Button: tea.MouseButtonWheelDown})
	m, _ = m.Update(tea.MouseMsg{X: 5, Y: 6, Button: tea.MouseButtonWheelUp})
	m, _ = m.Update(tea.MouseMsg{X: 80, Y: 10, Button: tea.MouseButtonWheelDown})
	m, _ = m.Update(tea.MouseMsg{X: 80, Y: 10, Button: tea.MouseButtonWheelUp})
	// Clic retour onglet Clés
	m, _ = m.Update(tea.MouseMsg{X: 14, Y: 0, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if m.(model).tab != tabKeys {
		t.Fatal("clic sur onglet Clés aurait dû revenir sur tabKeys")
	}

	// Teste navigation clavier diverse (home, end, pgdown, pgup, r)
	for _, kt := range []tea.KeyType{tea.KeyEnd, tea.KeyHome, tea.KeyPgDown, tea.KeyPgUp} {
		m, _ = m.Update(tea.KeyMsg{Type: kt})
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'r'}})

	// Teste les handlers de messages asynchrones & toasts
	msgs := []tea.Msg{
		agentAddFinishedMsg{keyName: k1.Name, err: nil},
		agentAddFinishedMsg{keyName: k1.Name, err: errors.New("fail")},
		passphraseFinishedMsg{keyName: k1.Name, err: nil},
		passphraseFinishedMsg{keyName: k1.Name, err: errors.New("cancel")},
		sshSessionFinishedMsg{keyName: k1.Name, label: "web", err: nil},
		sshSessionFinishedMsg{keyName: k1.Name, label: "web", err: errors.New("exit 1")},
		tunnelFinishedMsg{label: "web", err: nil},
		tunnelFinishedMsg{label: "web", err: errors.New("exit 255")},
		deployFinishedMsg{keyName: k1.Name, label: "web", err: nil},
		deployFinishedMsg{keyName: k1.Name, label: "web", err: errors.New("denied")},
		dataLoadedMsg{err: errors.New("boom")},
		keyCreatedMsg{err: errors.New("exists")},
	}
	for _, msg := range msgs {
		m, _ = m.Update(msg)
		_ = m.View()
	}
	m, _ = m.Update(clearToastMsg{id: m.(model).toastID})
	if m.(model).toast != "" {
		t.Fatal("clearToastMsg aurait dû effacer le toast")
	}

	// Teste le modal suppression clé (affichage + toggle + annuler)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if !strings.Contains(m.View(), "Supprimer la clé SSH") {
		t.Fatal("modal suppression clé incomplet")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // Annuler sélectionné
	if m.(model).mode != modeBrowse {
		t.Fatal("Entrée sur Annuler aurait dû fermer le modal")
	}

	// Teste le modal suppression hôte (affichage + annuler)
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyTab})
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown}) // web
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if !strings.Contains(m.View(), "Supprimer cet hôte") {
		t.Fatal("modal suppression hôte incomplet")
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if m.(model).mode != modeBrowse {
		t.Fatal("'n' aurait dû annuler suppression hôte")
	}

	// Test helper wrapAllText / truncate edge cases
	if truncate("abcdef", 1) != "abcdef" || wrapAllText("abc", 0) != "abc" {
		t.Error("helpers truncate/wrapAllText edge cases inattendus")
	}
}
