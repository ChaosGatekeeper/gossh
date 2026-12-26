# gossh

CLI en Go pour gérer ses clés SSH simplement depuis `~/.ssh`.

## Prérequis

- Go 1.21+

## Installation & Build

```sh
# Compiler dans ./bin/gossh
make build

# Ou installer directement dans $GOPATH/bin
make install
```

## Utilisation

```sh
# Lister toutes les clés SSH présentes dans ~/.ssh
./bin/gossh list
./bin/gossh ls

# Voir une clé en détail (avec ou sans .pub)
./bin/gossh view -n id_ed25519
./bin/gossh cat -n id_ed25519.pub

# Créer une nouvelle clé (WIP)
./bin/gossh create -n ma_cle
```

## Structure du projet

```text
.
├── main.go              # Point d'entrée et définition des commandes CLI
├── internal/
│   ├── list/list.go     # Affichage des clés SSH sous forme de tableau
│   └── view/view.go     # Inspection détaillée d'une clé SSH
├── Makefile
├── go.mod
└── go.sum
```
