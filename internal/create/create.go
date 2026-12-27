package create

import (
	"fmt"
	"gossh/internal/sshkeys"
	"gossh/internal/termfmt"
	"gossh/internal/view"
)

func CreateKey(opts sshkeys.CreateOptions) error {
	k, err := sshkeys.Create(opts)
	if err != nil {
		return err
	}
	fmt.Printf("%s%s✓ Clé %s créée avec succès !%s\n", termfmt.Bold, termfmt.Green, k.Name, termfmt.Reset)
	return view.ViewKey(k.Name)
}
