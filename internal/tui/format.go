package tui

import (
	"fmt"
	"strconv"
	"strings"
)

func helpPair(key, desc string) string {
	return helpKeyStyle.Render("["+key+"]") + " " + helpDescStyle.Render(desc)
}

func formatTarget(user, hostName, port string) string {
	target := hostName
	if target == "" {
		target = "-"
	}
	if user != "" {
		target = user + "@" + target
	}
	if port != "" && port != "22" {
		target += ":" + port
	}
	return target
}

func truncate(s string, maxLen int) string {
	if maxLen <= 1 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen-1]) + "…"
}

func wrapAllText(s string, width int) string {
	if width <= 0 {
		return s
	}
	runes := []rune(s)
	var lines []string
	for len(runes) > 0 {
		n := min(width, len(runes))
		lines = append(lines, string(runes[:n]))
		runes = runes[n:]
	}
	return strings.Join(lines, "\n")
}

func validatePort(s string, allowEmpty bool) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		if allowEmpty {
			return "", nil
		}
		return "", fmt.Errorf("port requis")
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 1 || n > 65535 {
		return "", fmt.Errorf("port invalide : %q (1-65535)", s)
	}
	return s, nil
}
