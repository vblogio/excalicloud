#!/bin/sh
# Copie du module Go vBlogLib livrée dans le dépôt, au format GOPROXY (goproxy/).
#
# vBlogLib est un dépôt privé : le build Docker n'a pas les accès git de la machine. Il lit donc le module dans
# goproxy/ (GOPROXY=file://...), go.sum restant vérifié. Seul vBlogLib y figure, à la version exacte de go.mod.
#
#   scripts/goproxy-vbloglib.sh           met goproxy/ à jour d'après go.mod (machine qui a accès à vBlogLib)
#   scripts/goproxy-vbloglib.sh --check   vérifie goproxy/, go.mod et frontend/package.json (lancé par le Dockerfile)
#
# Monter de version : go get gitea.vlab.bzh/vLab-BZH/vBlogLib@vX.Y.Z, npm install @vbloglib/ui@X.Y.Z --save-exact
# (dans frontend/), puis ce script, et committer go.mod, go.sum, frontend/package*.json et goproxy/.
set -eu

MOD=gitea.vlab.bzh/vLab-BZH/vBlogLib
ROOT=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
# Chemin du module encodé comme dans un proxy Go : majuscule -> « ! » + minuscule.
DIR="$ROOT/goproxy/$(printf '%s' "$MOD" | sed 's/[A-Z]/!&/g' | tr 'A-Z' 'a-z')/@v"

die() { printf 'ERREUR vBlogLib : %s\n' "$*" >&2; exit 1; }

# Version de vBlogLib dans go.mod (require sur une ligne ou en bloc).
V=$(awk -v m="$MOD" '{ for (i = 1; i < NF; i++) if ($i == m) { print $(i + 1); exit } }' "$ROOT/go.mod")
[ -n "$V" ] || die "$MOD absent de go.mod"

check() {
	[ -d "$DIR" ] || die "goproxy/ ne contient pas $MOD : lancer scripts/goproxy-vbloglib.sh puis committer goproxy/"
	for ext in info mod zip; do
		[ -f "$DIR/$V.$ext" ] || {
			have=$(ls "$DIR" 2>/dev/null | sed -n 's/\.zip$//p' | tr '\n' ' ' | sed 's/ $//')
			die "go.mod demande $V, mais goproxy/ contient : ${have:-rien}. Lancer scripts/goproxy-vbloglib.sh puis committer goproxy/"
		}
	done
	extra=$(ls "$DIR" | grep -v -x -e "$V.info" -e "$V.mod" -e "$V.zip" || true)
	[ -z "$extra" ] || die "goproxy/ contient d'autres fichiers que $V ($(echo $extra)) : lancer scripts/goproxy-vbloglib.sh"
	pkg="$ROOT/frontend/package.json"
	if [ -f "$pkg" ]; then
		ui=$(sed -n 's/^ *"@vbloglib\/ui": *"\([^"]*\)".*/\1/p' "$pkg" | head -n 1)
		[ "$ui" = "${V#v}" ] || die "go.mod demande $V mais frontend/package.json épingle @vbloglib/ui ${ui:-(absent)} : mêmes versions exactes attendues"
	fi
	echo "vBlogLib $V : goproxy/, go.mod et @vbloglib/ui concordent"
}

if [ "${1:-}" = "--check" ]; then
	check
	exit 0
fi

# Téléchargement par la machine (accès git à Gitea), sans proxy public ni base de sommes pour ce module.
command -v go >/dev/null || die "go introuvable"
json=$(cd "$ROOT" && GOPRIVATE="gitea.vlab.bzh/*" GOFLAGS=-mod=mod go mod download -json "$MOD@$V")
field() { printf '%s\n' "$json" | sed -n "s/^[[:space:]]*\"$1\": \"\(.*\)\",\{0,1\}$/\1/p" | head -n 1; }
err=$(field Error)
[ -z "$err" ] || die "go mod download : $err"
info=$(field Info); gomod=$(field GoMod); zip=$(field Zip)
[ -f "$info" ] && [ -f "$gomod" ] && [ -f "$zip" ] || die "fichiers du module introuvables dans le cache Go"

rm -rf "$ROOT/goproxy"
mkdir -p "$DIR"
cp "$info" "$DIR/$V.info"
cp "$gomod" "$DIR/$V.mod"
cp "$zip" "$DIR/$V.zip"
chmod 644 "$DIR/$V.info" "$DIR/$V.mod" "$DIR/$V.zip"
echo "goproxy/ : $MOD $V"
check
