#!/usr/bin/env sh
set -eu

BINARY="gossh"
VERSION="${1:-0.2.0}"
COMMIT="${2:-local}"
LDFLAGS="-s -w -X main.version=${VERSION} -X main.commit=${COMMIT}"

GOBIN="$(go env GOBIN)"
if [ -z "$GOBIN" ]; then
	GOBIN="$(go env GOPATH)/bin"
fi

mkdir -p "$GOBIN"
go install -ldflags "$LDFLAGS" .
echo "✓ ${BINARY} installé dans ${GOBIN}/${BINARY}"

# Déjà présent dans le PATH courant ?
case ":${PATH}:" in
	*":${GOBIN}:"*)
		echo "✓ ${GOBIN} est déjà dans ton PATH — lance simplement '${BINARY}' !"
		exit 0
		;;
esac

SHELL_NAME="$(basename "${SHELL:-zsh}")"
RC_FILE=""
EXPORT_LINE=""

case "$SHELL_NAME" in
	zsh)
		RC_FILE="${HOME}/.zshrc"
		EXPORT_LINE="export PATH=\"\$PATH:${GOBIN}\""
		;;
	bash)
		if [ "$(uname -s)" = "Darwin" ] && [ -f "${HOME}/.bash_profile" ] && [ ! -f "${HOME}/.bashrc" ]; then
			RC_FILE="${HOME}/.bash_profile"
		else
			RC_FILE="${HOME}/.bashrc"
		fi
		EXPORT_LINE="export PATH=\"\$PATH:${GOBIN}\""
		;;
	fish)
		RC_FILE="${HOME}/.config/fish/config.fish"
		mkdir -p "$(dirname "$RC_FILE")"
		EXPORT_LINE="fish_add_path \"${GOBIN}\""
		;;
	*)
		RC_FILE="${HOME}/.profile"
		EXPORT_LINE="export PATH=\"\$PATH:${GOBIN}\""
		;;
esac

touch "$RC_FILE"

if grep -Fq "$GOBIN" "$RC_FILE" 2>/dev/null; then
	echo "✓ ${GOBIN} est déjà configuré dans ${RC_FILE}"
else
	printf '\n# Go binaries (ajouté par gossh)\n%s\n' "$EXPORT_LINE" >> "$RC_FILE"
	echo "✓ PATH mis à jour automatiquement dans ${RC_FILE}"
fi

echo "→ Ouvre un nouveau terminal ou lance : source ${RC_FILE}"
echo "→ Puis tape simplement : ${BINARY}"
