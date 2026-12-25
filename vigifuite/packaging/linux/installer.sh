#!/bin/sh
# Installe VigiFuite pour l'utilisateur actuel, sans droits d'administrateur.
#
#   ./installer.sh             installe ou met à jour l'application
#   ./installer.sh --retirer   la retire, sans effacer vos données
set -eu

source=$(cd "$(dirname "$0")" && pwd)
partage=${XDG_DATA_HOME:-$HOME/.local/share}
reglages=${XDG_CONFIG_HOME:-$HOME/.config}
programme=$HOME/.local/bin/vigifuite
raccourci=$partage/applications/vigifuite.desktop
icone=$partage/icons/hicolor/512x512/apps/vigifuite.png

case ${1-} in
--retirer)
	rm -f "$programme" "$raccourci" "$icone" "$reglages/autostart/vigifuite.desktop"
	echo "VigiFuite est retiré. Vos données restent dans $reglages/VigiFuite :"
	echo "supprimez ce dossier si vous n'en avez plus besoin."
	;;
'')
	mkdir -p "$(dirname "$programme")" "$(dirname "$raccourci")" "$(dirname "$icone")"
	install -m 755 "$source/vigifuite" "$programme"
	install -m 644 "$source/vigifuite.png" "$icone"
	sed "s|@PROGRAMME@|\"$programme\"|" "$source/vigifuite.desktop" >"$raccourci"
	echo "VigiFuite est installé. Ouvrez-le depuis le menu de vos applications,"
	echo "ou avec cette commande : $programme"
	echo "S'il était déjà ouvert, arrêtez-le depuis ses réglages puis relancez-le."
	;;
*)
	echo "Utilisation : $0 [--retirer]" >&2
	exit 1
	;;
esac
