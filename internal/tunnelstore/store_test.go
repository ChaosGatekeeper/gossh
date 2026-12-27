package tunnelstore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreCRUDAndTOML(t *testing.T) {
	sshDir := filepath.Join(t.TempDir(), ".ssh")

	// Fichier absent -> liste vide sans erreur
	list, err := Load(sshDir)
	if err != nil || len(list) != 0 {
		t.Fatalf("Load vide inattendu: %v (err=%v)", list, err)
	}

	// Enregistre un multi-tunnel
	p1 := TunnelProfile{
		Name: "Stack Prod",
		Host: "prod-api",
		Forwards: []ForwardRule{
			{LocalPort: "5432", RemoteHost: "localhost", RemotePort: "5432"},
			{LocalPort: "6379", RemoteHost: "127.0.0.1", RemotePort: "6379"},
		},
	}
	if err := RecordUsage(sshDir, p1); err != nil {
		t.Fatalf("RecordUsage p1: %v", err)
	}

	// Relance le même tunnel -> use_count doit passer à 2 sans doublon
	if err := RecordUsage(sshDir, p1); err != nil {
		t.Fatalf("RecordUsage p1 (2e fois): %v", err)
	}

	// Ajoute un second tunnel sans nom (AutoName)
	p2 := TunnelProfile{
		Host: "staging",
		Forwards: []ForwardRule{
			{LocalPort: "8080", RemoteHost: "localhost", RemotePort: "3000"},
		},
	}
	if err := RecordUsage(sshDir, p2); err != nil {
		t.Fatalf("RecordUsage p2: %v", err)
	}

	// Vérifie le fichier TOML généré
	raw, err := os.ReadFile(FilePath(sshDir))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "[[tunnel]]") || !strings.Contains(string(raw), "5432:localhost:5432") || !strings.Contains(string(raw), "6379:127.0.0.1:6379") {
		t.Fatalf("TOML généré inattendu:\n%s", string(raw))
	}

	loaded, err := Load(sshDir)
	if err != nil || len(loaded) != 2 {
		t.Fatalf("Load attendu 2 profils, reçu %d (err=%v)", len(loaded), err)
	}
	// p2 utilisé le plus récemment doit être en premier ou vérif des champs
	foundProd := false
	for _, p := range loaded {
		if p.Name == "Stack Prod" {
			foundProd = true
			if p.UseCount != 2 || len(p.Forwards) != 2 {
				t.Fatalf("Stack Prod inattendu: %+v", p)
			}
		}
	}
	if !foundProd {
		t.Fatalf("Stack Prod non retrouvé: %+v", loaded)
	}

	// Upsert (édition)
	p1Edited := TunnelProfile{
		Name: "Stack Prod v2",
		Host: "prod-api",
		Forwards: []ForwardRule{
			{LocalPort: "5432", RemoteHost: "localhost", RemotePort: "5432"},
		},
	}
	if err := Upsert(sshDir, "Stack Prod", p1Edited); err != nil {
		t.Fatalf("Upsert: %v", err)
	}

	// Delete
	if err := Delete(sshDir, "Stack Prod v2"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := Delete(sshDir, "inexistant"); err == nil {
		t.Fatal("Delete aurait dû échouer pour tunnel inexistant")
	}
	after, _ := Load(sshDir)
	if len(after) != 1 {
		t.Fatalf("attendait 1 profil après Delete, reçu %d", len(after))
	}

	// Cas d'erreurs ParseForwardSpec / RecordUsage
	if _, err := ParseForwardSpec("invalid"); err == nil {
		t.Error("ParseForwardSpec aurait dû échouer")
	}
	if _, err := ParseForwardSpec("99999:localhost:80"); err == nil {
		t.Error("ParseForwardSpec port local invalide")
	}
	if _, err := ParseForwardSpec("8080::80"); err == nil {
		t.Error("ParseForwardSpec host vide")
	}
	if _, err := ParseForwardSpec("8080:localhost:abc"); err == nil {
		t.Error("ParseForwardSpec port distant invalide")
	}
	if err := RecordUsage(sshDir, TunnelProfile{}); err == nil {
		t.Error("RecordUsage profil vide aurait dû échouer")
	}
}
