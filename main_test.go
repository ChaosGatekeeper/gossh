package main

import (
	"context"
	"testing"
)

func TestCLICommands(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	ctx := context.Background()

	// list sur ~/.ssh vide
	if err := newRootCommand().Run(ctx, []string{"gossh", "list"}); err != nil {
		t.Fatalf("list vide a échoué: %v", err)
	}

	// create
	if err := newRootCommand().Run(ctx, []string{"gossh", "create", "-n", "cli_key", "-t", "ed25519", "-c", "test@cli"}); err != nil {
		t.Fatalf("create a échoué: %v", err)
	}

	// list avec 1 clé
	if err := newRootCommand().Run(ctx, []string{"gossh", "ls"}); err != nil {
		t.Fatalf("ls a échoué: %v", err)
	}

	// view
	if err := newRootCommand().Run(ctx, []string{"gossh", "view", "-n", "cli_key"}); err != nil {
		t.Fatalf("view a échoué: %v", err)
	}

	// view sur clé inexistante -> erreur attendue
	if err := newRootCommand().Run(ctx, []string{"gossh", "view", "-n", "missing"}); err == nil {
		t.Fatal("attendait une erreur sur view missing")
	}
}
