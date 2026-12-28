#!/usr/bin/env bash
# Assemble les captures d'écran Android en une seule image, pour les relire d'un coup d'œil.
# Usage : scripts/planche.sh sortie.png hauteur nom [nom ...]
set -euo pipefail
cd "$(dirname "$0")/.."
sortie=$(pwd)/$1 hauteur=$2; [[ $1 = /* || $1 = ?:* ]] && sortie=$1; shift 2
dossier=$(mktemp -d)
{ echo '<body style="margin:0;background:#777;white-space:nowrap">'; for n in "$@"; do echo "<img src=\"file:///$(cygpath -m "$PWD" 2>/dev/null || pwd)/android/app/build/screens/$n.png\" style=\"height:${hauteur}px;margin:4px\">"; done; } > "$dossier/p.html"
nav=$(command -v msedge || command -v google-chrome || echo "/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe")
p() { cygpath -w "$1" 2>/dev/null || echo "$1"; }
timeout 60 "$nav" --headless=new --disable-gpu --allow-file-access-from-files --hide-scrollbars --user-data-dir="$(p "$dossier/profil")" --window-size=$(( $# * (hauteur * 392 / 850 + 12) )),$((hauteur + 8)) --screenshot="$(p "$sortie")" "$(p "$dossier/p.html")" >/dev/null 2>&1
