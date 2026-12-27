package sshkeys

import (
	"errors"
	"gossh/internal/sshconfig"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCreateListGetFixAndDelete(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SSH_AUTH_SOCK", filepath.Join(home, "no-agent.sock"))

	// Validation noms invalides
	for _, bad := range []string{"", " ", "a/b", `a\b`, "with space", ".", ".."} {
		if err := ValidateKeyName(bad); err == nil {
			t.Errorf("ValidateKeyName(%q) aurait dû échouer", bad)
		}
	}

	// FindAlgorithm
	for _, id := range []string{"ed25519", "rsa", "ecdsa"} {
		if _, ok := FindAlgorithm(id); !ok {
			t.Errorf("FindAlgorithm(%q) attendu true", id)
		}
	}
	if _, ok := FindAlgorithm("unknown"); ok {
		t.Error("FindAlgorithm(unknown) attendu false")
	}
	if _, err := Create(CreateOptions{Name: "bad_algo", Algorithm: "dsa"}); err == nil {
		t.Error("Create aurait dû refuser un algorithme non supporté")
	}

	// Création Ed25519
	created, err := Create(CreateOptions{
		Name:      "test_key",
		Algorithm: "", // défaut ed25519
		Comment:   "ci@gossh",
	})
	if err != nil {
		t.Fatalf("Create a échoué: %v", err)
	}
	if created.Name != "test_key" || created.Type != "ssh-ed25519" || created.Comment != "ci@gossh" {
		t.Fatalf("clé créée inattendue: %+v", created)
	}
	if !strings.HasPrefix(created.Fingerprint, "SHA256:") || !created.HasPrivate || !created.HasPub {
		t.Fatalf("métadonnées inattendues: %+v", created)
	}
	if created.AgentStatus != AgentUnavailable {
		t.Errorf("attendait AgentUnavailable, reçu %v", created.AgentStatus)
	}

	// Création en doublon refusée
	if _, err := Create(CreateOptions{Name: "test_key", Algorithm: "ed25519"}); err == nil {
		t.Error("Create aurait dû refuser un nom existant")
	}
	// Get sur clé inexistante
	if _, err := Get("inexistante"); err == nil {
		t.Error("Get aurait dû échouer pour une clé inexistante")
	}

	// Création ECDSA pour couvrir shortKeyType & ExtractKeyBits(521)
	ecdsaKey, err := Create(CreateOptions{Name: "ecdsa_key", Algorithm: "ecdsa"})
	if err != nil {
		t.Fatalf("Create ecdsa: %v", err)
	}
	if ecdsaKey.ShortType != "ecdsa" || ecdsaKey.KeyBits != 521 {
		t.Errorf("ecdsa inattendu: short=%q bits=%d", ecdsaKey.ShortType, ecdsaKey.KeyBits)
	}

	// FixPermissions déjà conforme -> changed=false
	if changed, err := FixPermissions(*created); err != nil || changed {
		t.Fatalf("FixPermissions déjà conforme: changed=%v err=%v", changed, err)
	}

	// Permissions trop larges -> FixPermissions corrige
	if err := os.Chmod(created.PrivPath, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(created.PubPath, 0o600); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Get("test_key")
	if err != nil {
		t.Fatal(err)
	}
	if !reloaded.PrivInsecure || !reloaded.NeedsPermFix() || reloaded.Audit.Level != HealthRisk {
		t.Fatalf("attendait HealthRisk et NeedsPermFix: %+v", reloaded.Audit)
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

	// Garde de sécurité : refus hors ~/.ssh
	outside := KeyInfo{PubPath: "/tmp/outside.pub", PrivPath: "/tmp/outside", HasPub: true, HasPrivate: true}
	if _, err := FixPermissions(outside); err == nil {
		t.Error("FixPermissions aurait dû refuser un chemin hors ~/.ssh")
	}
	if err := Delete(outside); err == nil {
		t.Error("Delete aurait dû refuser un chemin hors ~/.ssh")
	}
	if _, err := RegeneratePubKey("/tmp/outside"); err == nil {
		t.Error("RegeneratePubKey aurait dû refuser un chemin hors ~/.ssh")
	}

	// Suppression normale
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

func TestPassphraseAuditOrphanAndRSA(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Clé protégée par passphrase
	prot, err := Create(CreateOptions{
		Name:       "protected_key",
		Algorithm:  "ed25519",
		Passphrase: "super-secret-passphrase",
	})
	if err != nil {
		t.Fatalf("Create protected: %v", err)
	}
	if prot.Passphrase != PassphraseProtected || prot.KeyBits != 256 || prot.Audit.Level != HealthGood {
		t.Fatalf("prot inattendu: pass=%v bits=%d audit=%+v", prot.Passphrase, prot.KeyBits, prot.Audit)
	}

	// Clé RSA 2048 générée via ssh-keygen pour tester ExtractKeyBits RSA
	rsaPath := filepath.Join(sshDir, "id_rsa_test")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "rsa", "-b", "2048", "-N", "", "-f", rsaPath).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen rsa: %v (%s)", err, string(out))
	}
	rsaKey, err := Get("id_rsa_test")
	if err != nil {
		t.Fatal(err)
	}
	if rsaKey.ShortType != "rsa" || rsaKey.KeyBits != 2048 {
		t.Errorf("rsa inattendu: short=%q bits=%d", rsaKey.ShortType, rsaKey.KeyBits)
	}

	// Clé orpheline (sans .pub) + fichier ignoré (known_hosts)
	unprot, err := Create(CreateOptions{Name: "orphan_key", Algorithm: "ed25519"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(unprot.PubPath); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(sshDir, "known_hosts"), []byte("github.com ssh-ed25519 AAAA\n"), 0o600)
	_ = os.WriteFile(filepath.Join(sshDir, "notes.txt"), []byte("not a key"), 0o600)

	keys, _, err := ListAll()
	if err != nil {
		t.Fatal(err)
	}
	var foundOrphan *KeyInfo
	for i := range keys {
		if keys[i].Name == "orphan_key" {
			foundOrphan = &keys[i]
		}
	}
	if foundOrphan == nil || foundOrphan.HasPub || !foundOrphan.HasPrivate {
		t.Fatalf("attendait orphan_key sans .pub, reçu %+v", foundOrphan)
	}

	// Régénère le .pub depuis la clé privée
	regen, err := RegeneratePubKey(foundOrphan.PrivPath)
	if err != nil {
		t.Fatalf("RegeneratePubKey a échoué: %v", err)
	}
	if !regen.HasPub || regen.Type != "ssh-ed25519" {
		t.Fatalf("clé régénérée inattendue: %+v", regen)
	}

	// Tests unitaires de detectPassphraseBytes & BuildAudit sur les cas extrêmes
	if detectPassphraseBytes([]byte("-----BEGIN ENCRYPTED PRIVATE KEY-----\nxxx")) != PassphraseProtected {
		t.Error("PKCS#8 chiffré non détecté")
	}
	if detectPassphraseBytes([]byte("-----BEGIN RSA PRIVATE KEY-----\nProc-Type: 4,ENCRYPTED\n")) != PassphraseProtected {
		t.Error("PEM chiffré non détecté")
	}
	if detectPassphraseBytes([]byte("-----BEGIN RSA PRIVATE KEY-----\nMIIE...")) != PassphraseNone {
		t.Error("PEM non chiffré non détecté")
	}
	if detectPassphraseBytes([]byte("not a key")) != PassphraseUnknown {
		t.Error("attendait PassphraseUnknown")
	}
	if DetectPassphrase(filepath.Join(sshDir, "does_not_exist")) != PassphraseUnknown {
		t.Error("attendait PassphraseUnknown pour fichier absent")
	}

	dsaAudit := BuildAudit(&KeyInfo{Type: "ssh-dss", HasPub: true, PubPerm: 0o644})
	if dsaAudit.Level != HealthRisk {
		t.Errorf("attendait HealthRisk pour ssh-dss, reçu %v", dsaAudit.Level)
	}
	weakRSA := BuildAudit(&KeyInfo{Type: "ssh-rsa", KeyBits: 1024, HasPub: true, PubPerm: 0o644})
	if weakRSA.Level != HealthRisk {
		t.Errorf("attendait HealthRisk pour RSA 1024, reçu %v", weakRSA.Level)
	}

	// Couvre les autres variantes de shortKeyType et ExtractKeyBits
	if shortKeyType("sk-ssh-ed25519@openssh.com") != "sk-ed25519" ||
		shortKeyType("sk-ecdsa-sha2-nistp256@openssh.com") != "sk-ecdsa" ||
		shortKeyType("ssh-custom") != "custom" {
		t.Error("shortKeyType inattendu")
	}
	if ExtractKeyBits("ecdsa-sha2-nistp256", nil) != 256 ||
		ExtractKeyBits("ecdsa-sha2-nistp384", nil) != 384 ||
		ExtractKeyBits("ssh-rsa", []byte{0, 0}) != 0 ||
		ExtractKeyBits("unknown", nil) != 0 {
		t.Error("ExtractKeyBits inattendu")
	}
}

func TestSSHCommandsClipboardAndAgent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	// ConcreteHosts : déduplique, sépare multi-alias et ignore les jokers
	k := KeyInfo{
		Name:     "mykey",
		PrivPath: filepath.Join(home, ".ssh", "mykey"),
		PubPath:  filepath.Join(home, ".ssh", "mykey.pub"),
		ConfigUsages: []sshconfig.HostUsage{
			{Host: "alpha beta * !exclude", User: "u", HostName: "h", Port: "22"},
			{Host: "alpha", User: "u", HostName: "h"},
		},
	}
	hosts := k.ConcreteHosts()
	if len(hosts) != 2 || hosts[0].Alias != "alpha" || hosts[1].Alias != "beta" {
		t.Fatalf("ConcreteHosts inattendu: %+v", hosts)
	}

	// Builders de commandes
	if cmd := SSHConnectHostCmd("prod"); len(cmd.Args) != 2 || cmd.Args[1] != "prod" {
		t.Errorf("SSHConnectHostCmd inattendu: %v", cmd.Args)
	}
	if cmd := SSHConnectDirectCmd("/p/k", "u@h", "2222"); !strings.Contains(strings.Join(cmd.Args, " "), "-p 2222") {
		t.Errorf("SSHConnectDirectCmd inattendu: %v", cmd.Args)
	}
	if cmd, err := SSHCopyIDCmd("/p/k.pub", "u@h", "2222"); err != nil || !strings.Contains(strings.Join(cmd.Args, " "), "-p 2222") {
		t.Errorf("SSHCopyIDCmd inattendu: %v err=%v", cmd, err)
	}
	if cmd := SSHTunnelCmd("", "prod", "", "", "5432", "localhost", "5432"); !strings.Contains(strings.Join(cmd.Args, " "), "5432:localhost:5432") {
		t.Errorf("SSHTunnelCmd alias inattendu: %v", cmd.Args)
	}
	if cmd := SSHTunnelCmd("/p/k", "", "u@h", "2222", "8080", "127.0.0.1", "80"); !strings.Contains(strings.Join(cmd.Args, " "), "-p 2222") {
		t.Errorf("SSHTunnelCmd direct inattendu: %v", cmd.Args)
	}
	if cmd := AddToAgentCmd("/p/k"); len(cmd.Args) != 2 {
		t.Errorf("AddToAgentCmd inattendu: %v", cmd.Args)
	}
	if cmd := ChangePassphraseCmd("/p/k"); len(cmd.Args) != 4 {
		t.Errorf("ChangePassphraseCmd inattendu: %v", cmd.Args)
	}

	// Helpers TestConnection
	if !isNoShellAuthSuccess("Hi user! You've successfully authenticated, but GitHub does not provide shell access.") {
		t.Error("isNoShellAuthSuccess GitHub attendu true")
	}
	if !isNoShellAuthSuccess("Welcome to GitLab, @dev!") {
		t.Error("isNoShellAuthSuccess GitLab attendu true")
	}
	for _, msg := range []string{
		"Permission denied (publickey).",
		"Could not resolve hostname foo",
		"Connection refused",
		"Operation timed out",
		"Host key verification failed.",
		"other error",
	} {
		if s := summarizeSSHError(msg, errors.New("exit 255")); s == "" {
			t.Errorf("summarizeSSHError(%q) vide", msg)
		}
	}
	if got := cleanTestOutput("a\n\nb\nc\nd\ne\n"); strings.Count(got, "\n") != 3 {
		t.Errorf("cleanTestOutput devrait tronquer à 4 lignes: %q", got)
	}
	if res := TestConnection(KeyInfo{HasPrivate: false}, "u@h", "", false); res.OK {
		t.Error("TestConnection sans clé privée devrait échouer")
	}

	// CopyToClipboard isolé avec un faux pbcopy dans PATH (ne touche pas au presse-papiers réel)
	fakeBin := t.TempDir()
	clipOut := filepath.Join(fakeBin, "clip.txt")
	script := "#!/bin/sh\ncat > " + clipOut + "\n"
	for _, tool := range []string{"pbcopy", "wl-copy", "xclip"} {
		if err := os.WriteFile(filepath.Join(fakeBin, tool), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	origPath := os.Getenv("PATH")
	t.Setenv("PATH", fakeBin+string(os.PathListSeparator)+origPath)
	if err := CopyToClipboard("ssh-ed25519 AAAA test"); err != nil {
		t.Fatalf("CopyToClipboard a échoué: %v", err)
	}
	gotClip, err := os.ReadFile(clipOut)
	if err != nil || string(gotClip) != "ssh-ed25519 AAAA test" {
		t.Fatalf("contenu clipboard inattendu: %q (err=%v)", string(gotClip), err)
	}

	// Test réel avec un ssh-agent isolé (chemin court sous /tmp pour respecter la limite 104 octets des sockets Unix macOS)
	sockDir, err := os.MkdirTemp("/tmp", "gossh-agent-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sockPath := filepath.Join(sockDir, "a.sock")
	agentCmd := exec.Command("ssh-agent", "-D", "-a", sockPath)
	if err := agentCmd.Start(); err != nil {
		t.Skipf("ssh-agent indisponible: %v", err)
	}
	t.Cleanup(func() {
		_ = agentCmd.Process.Kill()
		_, _ = agentCmd.Process.Wait()
	})

	// Attends brièvement la création du socket
	for i := 0; i < 40; i++ {
		if _, err := os.Stat(sockPath); err == nil {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Setenv("SSH_AUTH_SOCK", sockPath)

	created, err := Create(CreateOptions{Name: "agent_key", Algorithm: "ed25519"})
	if err != nil {
		t.Fatal(err)
	}
	if created.AgentStatus != AgentNotLoaded {
		t.Errorf("attendait AgentNotLoaded, reçu %v", created.AgentStatus)
	}
	if out, err := AddToAgentCmd(created.PrivPath).CombinedOutput(); err != nil {
		t.Fatalf("ssh-add a échoué: %v (%s)", err, string(out))
	}
	loaded, err := Get("agent_key")
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AgentStatus != AgentLoaded {
		t.Errorf("attendait AgentLoaded après ssh-add, reçu %v", loaded.AgentStatus)
	}
	if err := RemoveFromAgent(loaded.PubPath); err != nil {
		t.Fatalf("RemoveFromAgent a échoué: %v", err)
	}
	unloaded, err := Get("agent_key")
	if err != nil {
		t.Fatal(err)
	}
	if unloaded.AgentStatus != AgentNotLoaded {
		t.Errorf("attendait AgentNotLoaded après RemoveFromAgent, reçu %v", unloaded.AgentStatus)
	}
}

func TestPurgeKnownHost(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// Sans known_hosts -> erreur claire
	if _, err := PurgeKnownHost([]string{"10.0.0.42"}, "22"); err == nil {
		t.Fatal("attendait erreur quand known_hosts est absent")
	}

	// Crée un known_hosts avec une entrée standard + une entrée port custom [host]:2222
	kh := filepath.Join(sshDir, "known_hosts")
	content := "10.0.0.42 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMbS/ewk1M3X6bqcgnx/AEH4gVQ8upTHeSxK9PyVxHGV\n" +
		"[10.0.0.42]:2222 ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMbS/ewk1M3X6bqcgnx/AEH4gVQ8upTHeSxK9PyVxHGV\n" +
		"keep.example.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMbS/ewk1M3X6bqcgnx/AEH4gVQ8upTHeSxK9PyVxHGV\n"
	if err := os.WriteFile(kh, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	// Cible vide / wildcard -> erreur
	if _, err := PurgeKnownHost([]string{"*"}, ""); err == nil {
		t.Fatal("attendait erreur pour cible wildcard")
	}

	removed, err := PurgeKnownHost([]string{"ubuntu@10.0.0.42"}, "2222")
	if err != nil {
		t.Fatalf("PurgeKnownHost a échoué: %v", err)
	}
	if removed < 2 {
		t.Fatalf("attendait 2 entrées purgées, reçu %d", removed)
	}

	after, err := os.ReadFile(kh)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(after), "10.0.0.42") || !strings.Contains(string(after), "keep.example.com") {
		t.Fatalf("contenu known_hosts inattendu après purge:\n%s", string(after))
	}

	// Second appel : aucune entrée trouvée -> removed=0, err=nil
	removed, err = PurgeKnownHost([]string{"10.0.0.42"}, "2222")
	if err != nil || removed != 0 {
		t.Fatalf("second PurgeKnownHost attendu (0, nil), reçu (%d, %v)", removed, err)
	}
}
