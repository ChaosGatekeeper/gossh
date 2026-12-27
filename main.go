package main

import (
	"context"
	"fmt"
	"gossh/internal/create"
	"gossh/internal/list"
	"gossh/internal/sshkeys"
	"gossh/internal/tui"
	"gossh/internal/view"
	"os"

	"github.com/urfave/cli/v3"
)

var (
	version = "0.2.0"
	commit  = "local"
)

func newRootCommand() *cli.Command {
	return &cli.Command{
		Name:    "gossh",
		Usage:   "gérer ses clés SSH simplement",
		Version: fmt.Sprintf("%s (%s)", version, commit),
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return tui.Run()
		},
		Commands: []*cli.Command{
			{
				Name:    "list",
				Aliases: []string{"ls"},
				Usage:   "lister les clés SSH",
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return list.ListKey()
				},
			},
			{
				Name:    "view",
				Aliases: []string{"cat"},
				Usage:   "voir une clé SSH en détail",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:     "name",
						Aliases:  []string{"n"},
						Usage:    "nom de la clé",
						Required: true,
					},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					name := cmd.String("name")
					return view.ViewKey(name)
				},
			},
			{
				Name:  "create",
				Usage: "créer une nouvelle clé SSH",
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:     "name",
						Aliases:  []string{"n"},
						Usage:    "nom de la clé",
						Required: true,
					},
					&cli.StringFlag{
						Name:    "type",
						Aliases: []string{"t"},
						Usage:   "algorithme (ed25519, rsa, ecdsa)",
						Value:   "ed25519",
					},
					&cli.StringFlag{
						Name:    "comment",
						Aliases: []string{"c"},
						Usage:   "commentaire de la clé",
					},
					&cli.StringFlag{
						Name:    "passphrase",
						Aliases: []string{"p"},
						Usage:   "passphrase de la clé (vide par défaut)",
					},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					return create.CreateKey(sshkeys.CreateOptions{
						Name:       cmd.String("name"),
						Algorithm:  cmd.String("type"),
						Comment:    cmd.String("comment"),
						Passphrase: cmd.String("passphrase"),
					})
				},
			},
		},
	}
}

func main() {
	if err := newRootCommand().Run(context.Background(), os.Args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
