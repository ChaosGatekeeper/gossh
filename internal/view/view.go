package view

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func ViewKey(name string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("impossible de trouver le home: %w", err)
	}

	filename := name
	if !strings.HasSuffix(filename, ".pub") {
		filename += ".pub"
	}

	sshDir := filepath.Join(home, ".ssh")
	pubPath := filepath.Join(sshDir, filename)

	info, err := os.Stat(pubPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("clé %q introuvable dans %s", filename, sshDir)
		}
		return fmt.Errorf("accès à %s: %w", pubPath, err)
	}

	data, err := os.ReadFile(pubPath)
	if err != nil {
		return fmt.Errorf("lecture de %s: %w", pubPath, err)
	}

	rawKey := strings.TrimSpace(string(data))
	// Format d'une ligne .pub : <type> <clé base64> <commentaire>
	fields := strings.Fields(rawKey)
	keyType := "?"
	fingerprint := "?"
	comment := "(aucun)"

	if len(fields) > 0 {
		keyType = fields[0]
	}
	if len(fields) > 1 {
		if keyBytes, err := base64.StdEncoding.DecodeString(fields[1]); err == nil {
			sum := sha256.Sum256(keyBytes)
			fingerprint = "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:])
		}
	}
	if len(fields) > 2 {
		comment = strings.Join(fields[2:], " ")
	}

	privPath := strings.TrimSuffix(pubPath, ".pub")
	privStatus := "absente"
	if privInfo, err := os.Stat(privPath); err == nil {
		privStatus = fmt.Sprintf("%s (permissions %04o)", privPath, privInfo.Mode().Perm())
	}

	fmt.Printf("Nom           : %s\n", filepath.Base(pubPath))
	fmt.Printf("Chemin        : %s\n", pubPath)
	fmt.Printf("Type          : %s\n", keyType)
	fmt.Printf("Commentaire   : %s\n", comment)
	fmt.Printf("Empreinte     : %s\n", fingerprint)
	fmt.Printf("Permissions   : %04o\n", info.Mode().Perm())
	fmt.Printf("Modifiée le   : %s\n", info.ModTime().Format("2006-01-02 15:04:05"))
	fmt.Printf("Clé privée    : %s\n", privStatus)
	fmt.Printf("\nClé publique :\n%s\n", rawKey)

	return nil
}
