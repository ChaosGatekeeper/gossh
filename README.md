# gossh

CLI & TUI interactif en Go (thème Mistral AI) pour gérer ses clés SSH, ses hôtes `~/.ssh/config`, ses tunnels et son audit sécurité.

## Prérequis

- Go 1.21+
- OpenSSH (`ssh`, `ssh-keygen`, `ssh-add` — inclus nativement sur macOS, Linux et Windows 10/11 ; `ssh-copy-id` optionnel pour le déploiement)

## Installation globale (automatique)

**macOS / Linux :**

```sh
# Installe gossh dans $(go env GOPATH)/bin et configure automatiquement ton PATH (zsh / bash / fish)
make install

# Recharge ton shell (ou ouvre un nouveau terminal) puis vérifie :
gossh --version
```

**Windows (PowerShell) :**

```powershell
.\scripts\install.ps1
gossh --version
```

Pour compiler localement ou générer les binaires multi-plateformes (macOS, Linux, Windows) :

```sh
make build       # binaire local dans ./bin/gossh
make build-all   # 6 binaires (darwin/linux/windows × amd64/arm64) dans ./dist/
```

## Mise à jour & Désinstallation

Pour mettre à jour `gossh` en une seule commande (`git pull` + réinstallation globale, sans doublon dans le `PATH`) :

```sh
make update
```

Pour désinstaller le binaire global :

```sh
make uninstall
```

## Utilisation

### Mode interactif (TUI)

Lance simplement `gossh` sans arguments :

```sh
gossh
```

Raccourcis principaux :

- `Tab` / `Shift+Tab` : basculer entre **Vue Clés**, **Vue Hôtes (`~/.ssh/config`)** et **Vue Serveurs (lanceur SSH + multi-tunnels & historique `~/.ssh/gossh.toml`)** (ou clic sur les onglets)
- `↑` / `↓` (ou `j` / `k` ou clic / molette souris) : naviguer avec panneau de détails scrollable
- `Entrée` (ou `Espace`) : ouvrir la **palette d'actions contextuelle** :
  - **Connexion & Serveurs** : Session SSH (`s`), Tunnel Port Forwarding `-L` (`f`), Test rapide (`t`), Déploiement `ssh-copy-id` (`u`), Associer/Éditer un hôte (`h` / `e`), Purger `known_hosts` (`x`)
  - **Clé & Sécurité** : Copier `.pub` (`c`), Régénérer `.pub` orpheline (`g`), Agent SSH (`a`), Changer passphrase (`m`), Corriger permissions `0600/0644` (`p`)
  - **Zone Danger** : Supprimer clé / hôte (`d`) avec confirmation
- `n` : créer une nouvelle clé (wizard complet + option `h` pour l'associer à un hôte) ou ajouter un hôte
- `/` : filtrer en direct
- `?` : afficher l'aide complète
- `q` : quitter

### Commandes CLI directes

```sh
# Lister toutes les clés SSH présentes dans ~/.ssh
gossh list
gossh ls

# Voir une clé en détail (avec passphrase, agent SSH et ~/.ssh/config)
gossh view -n id_ed25519
gossh cat -n id_ed25519.pub

# Créer une nouvelle clé directement en CLI
gossh create -n ma_cle -t ed25519 -c "moi@machine"

# Afficher la version
gossh --version
```

## Structure du projet

```text
.
├── main.go                    # Point d'entrée (TUI par défaut, --version et sous-commandes CLI)
├── internal/
│   ├── sshkeys/
│   │   ├── keys.go            # Découverte, création, permissions et suppression de clés SSH
│   │   ├── agent.go           # Intégration ssh-agent (lecture, ajout, retrait)
│   │   ├── remote.go          # SSH, ssh-copy-id, tunnels (-L), tests de connexion, presse-papiers
│   │   └── audit.go           # Audit sécurité (passphrase, taille en bits, orphelines, regen .pub)
│   ├── sshconfig/
│   │   ├── parse.go           # Parseur unifié ~/.ssh/config et directives Include
│   │   └── write.go           # Validation, ajout, édition et suppression de blocs Host
│   ├── tunnelstore/store.go   # Persistance & historique des multi-tunnels dans ~/.ssh/gossh.toml
│   ├── termfmt/table.go       # Formatage CLI partagé (ANSI, bordures Unicode, alignement)
│   ├── tui/                   # Interface Bubble Tea + Lip Gloss (tui, update, views, modals, styles)
│   ├── list/list.go           # Commande CLI list
│   ├── view/view.go           # Commande CLI view
│   └── create/create.go       # Commande CLI create
├── scripts/
│   ├── install.sh             # Installation globale & configuration automatique du PATH (macOS / Linux)
│   └── install.ps1            # Installation globale & configuration automatique du PATH (Windows)
├── Makefile
├── go.mod
└── go.sum
```
