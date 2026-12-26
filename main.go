package main

import (
	"context"
	"fmt"
	"gossh/internal/list"
	"gossh/internal/view"
	"os"

	"github.com/urfave/cli/v3"
)

func main() {
	cmd := &cli.Command{
		Name:  "gossh",
		Usage: "gérer ses clés SSH simplement",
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
				Usage:   "voir une clef SSH",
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
				Usage: "créer une nouvelle clé",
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
					fmt.Printf("TODO: créer la clé %q\n", name)
					return nil
				},
			},
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
