package termfmt

import "testing"

func TestPadRightAndCenter(t *testing.T) {
	PrintBorder("╭", "┬", "╮", []int{4, 6})
	if got := PadRight("ab", 5); got != "ab   " {
		t.Errorf("PadRight = %q", got)
	}
	if got := PadRight("abcdef", 3); got != "abcdef" {
		t.Errorf("PadRight overflow = %q", got)
	}
	if got := Center("✓", 5); got != "  ✓  " {
		t.Errorf("Center = %q", got)
	}
	if got := Center("abcdef", 3); got != "abcdef" {
		t.Errorf("Center overflow = %q", got)
	}
}
