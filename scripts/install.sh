#!/bin/sh
# install.sh — installiert gewerk aus einem Release (ADR 0029).
#
# Aufruf:
#   curl -fsSL https://github.com/meander-ai/gewerk/releases/latest/download/install.sh | sh
#   sh install.sh [--version <tag>] [--dir <pfad>]
#
# Das Skript erkennt OS und Architektur, lädt das passende Tarball und
# checksums.txt, verifiziert die sha256 und installiert nach
# $GEWERK_INSTALL_DIR (Standard: ~/.local/bin). Es ist idempotent: Derselbe
# Aufruf aktualisiert eine vorhandene Installation. --version pinnt eine
# bestimmte Fassung und ist damit der Rollback-Weg.
#
# GEWERK_BASE_URL überschreibt die Basis (Standard: das GitHub-Repo), damit
# Tests gegen einen lokalen Server laufen.
set -eu

BASE=${GEWERK_BASE_URL:-https://github.com/meander-ai/gewerk}
DIR=${GEWERK_INSTALL_DIR:-"$HOME/.local/bin"}
VERSION=""

usage() {
	echo "Aufruf: sh install.sh [--version <tag>] [--dir <pfad>]"
	echo "  --version <tag>   eine bestimmte Fassung installieren (Standard: neuestes Release)"
	echo "  --dir <pfad>      Zielverzeichnis (Standard: \$GEWERK_INSTALL_DIR oder ~/.local/bin)"
}

while [ $# -gt 0 ]; do
	case "$1" in
	--version)
		VERSION=$2; shift 2 ;;
	--version=*)
		VERSION=${1#*=}; shift ;;
	--dir)
		DIR=$2; shift 2 ;;
	--dir=*)
		DIR=${1#*=}; shift ;;
	--help|-h)
		usage; exit 0 ;;
	*)
		echo "install.sh: unbekanntes Argument: $1" >&2
		usage >&2
		exit 2 ;;
	esac
done

# OS und Architektur. Was es nicht als Release gibt, sagt das Skript, statt
# es zu versuchen.
case "$(uname -s)" in
Linux) os=linux ;;
Darwin) os=darwin ;;
*)
	echo "install.sh: kein Release für $(uname -s)." >&2
	echo "  Aus dem Quelltext bauen: go build -o gewerk ./cmd/gewerk" >&2
	exit 1 ;;
esac
case "$(uname -m)" in
x86_64|amd64) arch=amd64 ;;
arm64|aarch64) arch=arm64 ;;
*)
	echo "install.sh: kein Release für $(uname -m)." >&2
	echo "  Aus dem Quelltext bauen: go build -o gewerk ./cmd/gewerk" >&2
	exit 1 ;;
esac

# Den neuesten Tag verrät die Weiterleitung von releases/latest — so bleibt
# das Skript ohne JSON-Parser aus.
if [ -z "$VERSION" ]; then
	url=$(curl -fsSL -o /dev/null -w '%{url_effective}' "$BASE/releases/latest")
	VERSION=${url##*/}
fi
case "$VERSION" in
v*) tag=$VERSION ;;
*) tag="v$VERSION" ;;
esac
version=${tag#v}
asset="gewerk_${version}_${os}_${arch}.tar.gz"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Lade $asset (Release $tag) …"
curl -fsSL -o "$tmp/$asset" "$BASE/releases/download/$tag/$asset"
curl -fsSL -o "$tmp/checksums.txt" "$BASE/releases/download/$tag/checksums.txt"

# Prüfsumme verifizieren, bevor irgendetwas installiert wird.
expected=$(awk -v name="$asset" '$2 == name || $2 == "*" name { print $1; exit }' "$tmp/checksums.txt")
if [ -z "$expected" ]; then
	echo "install.sh: checksums.txt enthält keinen Eintrag für $asset — nichts installiert." >&2
	exit 1
fi
if command -v sha256sum >/dev/null 2>&1; then
	actual=$(sha256sum "$tmp/$asset" | awk '{ print $1 }')
elif command -v shasum >/dev/null 2>&1; then
	actual=$(shasum -a 256 "$tmp/$asset" | awk '{ print $1 }')
else
	echo "install.sh: weder sha256sum noch shasum gefunden — Prüfsumme nicht prüfbar, nichts installiert." >&2
	exit 1
fi
if [ "$actual" != "$expected" ]; then
	echo "install.sh: Die Prüfsumme von $asset passt nicht zu checksums.txt — nichts installiert." >&2
	exit 1
fi

tar -xzf "$tmp/$asset" -C "$tmp"
mkdir -p "$DIR"
cp "$tmp/gewerk" "$DIR/gewerk"
chmod 755 "$DIR/gewerk"

case ":$PATH:" in
*":$DIR:"*) ;;
*)
	echo "Hinweis: $DIR liegt nicht im PATH."
	echo "  Ergänze es in deiner Shell-Konfiguration oder rufe gewerk über den vollen Pfad auf."
	;;
esac

echo "Installiert: $("$DIR/gewerk" --version)"
