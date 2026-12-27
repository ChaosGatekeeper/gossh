package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func TestSplashScreen(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	var m tea.Model = initialModelWithSplash()
	if m.(model).mode != modeSplash {
		t.Fatal("attendait modeSplash")
	}
	if cmd := m.Init(); cmd == nil {
		t.Fatal("attendait Init batch cmd en modeSplash")
	}

	// Taille large, compacte et étroite
	for _, sz := range []tea.WindowSizeMsg{
		{Width: 120, Height: 36},
		{Width: 90, Height: 22},
		{Width: 50, Height: 24},
	} {
		m, _ = m.Update(sz)
		out := m.View()
		if !strings.Contains(out, "C H A O S G A T E K E E P E R") {
			t.Fatalf("splash incomplet pour %dx%d:\n%s", sz.Width, sz.Height, out)
		}
	}

	// Avance jusqu'à la fin des 2 secondes -> bascule automatiquement vers modeBrowse
	for i := 0; i < splashMaxFrames; i++ {
		m, _ = m.Update(splashTickMsg{})
	}
	if m.(model).mode != modeBrowse {
		t.Fatalf("attendait modeBrowse après %d ticks, reçu %v", splashMaxFrames, m.(model).mode)
	}

	// Un tick tardif en modeBrowse est ignoré proprement
	m, _ = m.Update(splashTickMsg{})
	if m.(model).mode != modeBrowse {
		t.Fatal("tick tardif ne doit pas changer le mode")
	}

	// Skip instantané par touche clavier
	var mSkip tea.Model = initialModelWithSplash()
	mSkip, _ = mSkip.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	mSkip, _ = mSkip.Update(tea.KeyMsg{Type: tea.KeySpace})
	if mSkip.(model).mode != modeBrowse {
		t.Fatal("appui touche aurait dû passer le splash")
	}

	// Vérifie que toutes les lignes des sprites pixel art ont exactement la même largeur
	for fIdx, frame := range cgkIconFrames {
		if len(frame) == 0 {
			t.Fatalf("frame %d vide", fIdx)
		}
		w := len(frame[0])
		for rIdx, row := range frame {
			if len(row) != w {
				t.Fatalf("frame %d ligne %d largeur %d != %d", fIdx, rIdx, len(row), w)
			}
		}
	}

	// Skip par clic souris
	var mClick tea.Model = initialModelWithSplash()
	mClick, _ = mClick.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	mClick, _ = mClick.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	if mClick.(model).mode != modeBrowse {
		t.Fatal("clic souris aurait dû passer le splash")
	}
}
