# gossh

CLI & TUI interactif en Go pour gérer ses clés SSH simplement depuis `~/.ssh`.

## Prérequis

- Go 1.21+
- `ssh-keygen` et `ssh-add` (inclus sur macOS / Linux)

## Installation & Build

```sh
# Compiler dans ./bin/gossh
make build

# Ou installer directement dans $GOPATH/bin
make install
```

## Utilisation

### Mode interactif (TUI)

Lance simplement `gossh` sans arguments :

```sh
./bin/gossh
```

Raccourcis disponibles dans l'interface :

- `↑` / `↓` (ou `j` / `k` ou clic / molette souris) : naviguer dans les clés avec détail en direct (`~/.ssh/config` + Agent SSH)
- `J` / `K` (ou `PgUp` / `PgDn` ou molette sur le panneau droit) : scroller dans le panneau de détails
- `Entrée` ou `s` : lancer une session SSH directement (hôte `~/.ssh/config` ou saisie `user@host`)
- `/` : filtrer en direct par nom, type, commentaire ou hôte
- `c` : copier la clé publique dans le presse-papiers (`pbcopy`)
- `a` : charger / décharger la clé dans `ssh-agent`
- `p` : corriger les permissions en 1 touche (`0600` privée / `0644` publique)
- `n` : créer une nouvelle clé (wizard : nom → algorithme → commentaire → passphrase)
- `d` : supprimer la clé sélectionnée (avec confirmation)
- `r` : rafraîchir la liste et l'agent SSH
- `q` : quitter

### Commandes CLI directes

```sh
# Lister toutes les clés SSH présentes dans ~/.ssh
./bin/gossh list
./bin/gossh ls

# Voir une clé en détail (avec ou sans .pub)
./bin/gossh view -n id_ed25519
./bin/gossh cat -n id_ed25519.pub

# Créer une nouvelle clé directement en CLI
./bin/gossh create -n ma_cle -t ed25519 -c "moi@machine"
```

## Structure du projet

```text
.
├── main.go                    # Point d'entrée (TUI par défaut + sous-commandes CLI)
├── internal/
│   ├── sshkeys/keys.go        # Cœur métier (lecture, création ssh-keygen, agent, clipboard, suppression)
│   ├── sshconfig/config.go    # Parsing de ~/.ssh/config et directives Include
│   ├── tui/                   # Interface interactive Bubble Tea + Lip Gloss
│   ├── list/list.go           # Commande CLI list (tableau formaté)
│   ├── view/view.go           # Commande CLI view (fiche détaillée)
│   └── create/create.go       # Commande CLI create
├── Makefile
├── go.mod
└── go.sum
```
