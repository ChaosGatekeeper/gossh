package tui

import (
	"fmt"
	"gossh/internal/sshkeys"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type wizardStep int

const (
	stepName wizardStep = iota
	stepAlgo
	stepComment
	stepPassphrase
	stepConfirm
)

type createWizard struct {
	step            wizardStep
	nameInput       textinput.Model
	algoIdx         int
	commentInput    textinput.Model
	passphraseInput textinput.Model
	errMsg          string
	sshDir          string
}

func newCreateWizard(sshDir string) createWizard {
	nameIn := textinput.New()
	nameIn.Placeholder = "ex: github_work"
	nameIn.CharLimit = 64
	nameIn.Width = 42
	nameIn.Prompt = "› "
	nameIn.Focus()

	defaultComment := defaultKeyComment()
	commentIn := textinput.New()
	commentIn.Placeholder = defaultComment + " (optionnel)"
	commentIn.SetValue(defaultComment)
	commentIn.CharLimit = 128
	commentIn.Width = 42
	commentIn.Prompt = "› "

	passIn := textinput.New()
	passIn.Placeholder = "laisser vide pour aucune passphrase"
	passIn.EchoMode = textinput.EchoPassword
	passIn.EchoCharacter = '•'
	passIn.CharLimit = 128
	passIn.Width = 42
	passIn.Prompt = "› "

	return createWizard{
		step:            stepName,
		nameInput:       nameIn,
		algoIdx:         0,
		commentInput:    commentIn,
		passphraseInput: passIn,
		sshDir:          sshDir,
	}
}

func defaultKeyComment() string {
	u, err := user.Current()
	username := ""
	if err == nil {
		username = u.Username
	}
	host, _ := os.Hostname()
	host = strings.TrimSuffix(host, ".local")
	if username != "" && host != "" {
		return username + "@" + host
	}
	return username
}

func (w *createWizard) options() sshkeys.CreateOptions {
	return sshkeys.CreateOptions{
		Name:       strings.TrimSuffix(strings.TrimSpace(w.nameInput.Value()), ".pub"),
		Algorithm:  sshkeys.Algorithms[w.algoIdx].ID,
		Comment:    strings.TrimSpace(w.commentInput.Value()),
		Passphrase: w.passphraseInput.Value(),
	}
}

func (w *createWizard) focusCurrent() tea.Cmd {
	w.nameInput.Blur()
	w.commentInput.Blur()
	w.passphraseInput.Blur()

	switch w.step {
	case stepName:
		return w.nameInput.Focus()
	case stepComment:
		return w.commentInput.Focus()
	case stepPassphrase:
		return w.passphraseInput.Focus()
	default:
		return nil
	}
}

// update traite les événements clavier du wizard.
// Retourne (cmd, cancelled, submitted).
func (w *createWizard) update(msg tea.Msg) (tea.Cmd, bool, bool) {
	if keyMsg, ok := msg.(tea.KeyMsg); ok {
		switch keyMsg.String() {
		case "esc":
			w.errMsg = ""
			if w.step == stepName {
				return nil, true, false
			}
			w.step--
			return w.focusCurrent(), false, false

		case "shift+tab":
			w.errMsg = ""
			if w.step > stepName {
				w.step--
				return w.focusCurrent(), false, false
			}
			return nil, false, false

		case "enter":
			w.errMsg = ""
			switch w.step {
			case stepName:
				if err := sshkeys.ValidateKeyName(w.nameInput.Value()); err != nil {
					w.errMsg = err.Error()
					return nil, false, false
				}
				w.step = stepAlgo
				return w.focusCurrent(), false, false

			case stepAlgo:
				w.step = stepComment
				return w.focusCurrent(), false, false

			case stepComment:
				w.step = stepPassphrase
				return w.focusCurrent(), false, false

			case stepPassphrase:
				w.step = stepConfirm
				return w.focusCurrent(), false, false

			case stepConfirm:
				return nil, false, true
			}
		}

		if w.step == stepAlgo {
			switch keyMsg.String() {
			case "up", "k":
				if w.algoIdx > 0 {
					w.algoIdx--
				}
				return nil, false, false
			case "down", "j":
				if w.algoIdx < len(sshkeys.Algorithms)-1 {
					w.algoIdx++
				}
				return nil, false, false
			case "1":
				w.algoIdx = 0
				return nil, false, false
			case "2":
				if len(sshkeys.Algorithms) > 1 {
					w.algoIdx = 1
				}
				return nil, false, false
			case "3":
				if len(sshkeys.Algorithms) > 2 {
					w.algoIdx = 2
				}
				return nil, false, false
			}
			return nil, false, false
		}

		if w.step == stepConfirm {
			return nil, false, false
		}
	}

	var cmd tea.Cmd
	switch w.step {
	case stepName:
		w.nameInput, cmd = w.nameInput.Update(msg)
	case stepComment:
		w.commentInput, cmd = w.commentInput.Update(msg)
	case stepPassphrase:
		w.passphraseInput, cmd = w.passphraseInput.Update(msg)
	}
	return cmd, false, false
}

func (w *createWizard) view(maxWidth int) string {
	modalW := 62
	if maxWidth > 0 && maxWidth-6 < modalW {
		modalW = max(44, maxWidth-6)
	}

	steps := []string{"1.Nom", "2.Algo", "3.Comment", "4.Pass", "5.Créer"}
	stepParts := make([]string, len(steps))
	for i, s := range steps {
		switch {
		case wizardStep(i) == w.step:
			stepParts[i] = sectionTitleStyle.Render(s)
		case wizardStep(i) < w.step:
			stepParts[i] = successStyle.Render("✓ " + s)
		default:
			stepParts[i] = mutedStyle.Render(s)
		}
	}
	stepper := strings.Join(stepParts, mutedStyle.Render(" › "))

	var body strings.Builder
	body.WriteString(appTitleStyle.Render(" Nouvelle clé SSH ") + "\n")
	body.WriteString(stepper + "\n\n")

	switch w.step {
	case stepName:
		body.WriteString(lipgloss.NewStyle().Bold(true).Render("Nom de la clé") + "\n")
		body.WriteString(mutedStyle.Render("Sera enregistrée dans "+w.sshDir+"/<nom>") + "\n\n")
		body.WriteString(w.nameInput.View() + "\n")

	case stepAlgo:
		body.WriteString(lipgloss.NewStyle().Bold(true).Render("Choisis l'algorithme") + "\n\n")
		for i, a := range sshkeys.Algorithms {
			cursor := "  "
			lineStyle := normalItemStyle
			if i == w.algoIdx {
				cursor = "▸ "
				lineStyle = selectedItemStyle
			}
			rec := ""
			if a.ID == "ed25519" {
				rec = " " + successStyle.Render("(recommandé)")
			}
			line := fmt.Sprintf("%s%-16s", cursor, a.Label)
			body.WriteString(lineStyle.Render(line) + rec + "\n")
			body.WriteString("    " + mutedStyle.Render(a.Description) + "\n")
		}

	case stepComment:
		body.WriteString(lipgloss.NewStyle().Bold(true).Render("Commentaire de la clé") + "\n")
		body.WriteString(mutedStyle.Render("Aide à identifier la clé (ex: email ou machine). Optionnel.") + "\n\n")
		body.WriteString(w.commentInput.View() + "\n")

	case stepPassphrase:
		body.WriteString(lipgloss.NewStyle().Bold(true).Render("Passphrase") + "\n")
		body.WriteString(mutedStyle.Render("Protège la clé privée (laisser vide pour aucune passphrase).") + "\n\n")
		body.WriteString(w.passphraseInput.View() + "\n")

	case stepConfirm:
		opts := w.options()
		algo := sshkeys.Algorithms[w.algoIdx]
		comment := opts.Comment
		if comment == "" {
			comment = mutedStyle.Render("(aucun)")
		}
		passLabel := mutedStyle.Render("(aucune)")
		if opts.Passphrase != "" {
			passLabel = successStyle.Render("✓ définie")
		}

		body.WriteString(lipgloss.NewStyle().Bold(true).Render("Récapitulatif") + "\n\n")
		body.WriteString(labelStyle.Render("Nom") + hostNameStyle.Render(opts.Name) + "\n")
		body.WriteString(labelStyle.Render("Chemin") + mutedStyle.Render(filepath.Join(w.sshDir, opts.Name)) + "\n")
		body.WriteString(labelStyle.Render("Algorithme") + keyTypeBadgeStyle.Render(algo.Label) + "\n")
		body.WriteString(labelStyle.Render("Commentaire") + comment + "\n")
		body.WriteString(labelStyle.Render("Passphrase") + passLabel + "\n\n")
		body.WriteString(activeButtonStyle.Render("Entrée : Générer la clé"))
	}

	if w.errMsg != "" {
		body.WriteString("\n" + dangerStyle.Render("✗ "+w.errMsg))
	}

	var hint string
	switch w.step {
	case stepName:
		hint = helpPair("Entrée", "suivant") + "  " + helpPair("Esc", "annuler")
	case stepAlgo:
		hint = helpPair("↑/↓", "choisir") + "  " + helpPair("Entrée", "suivant") + "  " + helpPair("Esc", "retour")
	case stepConfirm:
		hint = helpPair("Entrée", "créer") + "  " + helpPair("Esc", "retour")
	default:
		hint = helpPair("Entrée", "suivant") + "  " + helpPair("Esc", "retour")
	}
	body.WriteString("\n\n" + hint)

	return modalStyle.Width(modalW).Render(body.String())
}
