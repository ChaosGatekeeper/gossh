package create

import (
	"fmt"
	"gossh/internal/sshkeys"
	"gossh/internal/view"
)

const (
	reset = "\033[0m"
	green = "\033[32m"
	bold  = "\033[1m"
)

func CreateKey(opts sshkeys.CreateOptions) error {
	k, err := sshkeys.Create(opts)
	if err != nil {
		return err
	}
	fmt.Printf("%s%s✓ Clé %s créée avec succès !%s\n", bold, green, k.Name, reset)
	return view.ViewKey(k.Name)
}
