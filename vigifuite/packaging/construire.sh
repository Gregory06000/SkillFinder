#!/usr/bin/env bash
# Construit les fichiers à télécharger, dans dist/.
#
#   packaging/construire.sh 1.0.0
#
# L'application macOS n'est produite que sur un Mac, qui dispose des outils d'Apple.
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1:?indiquez le numéro de version, par exemple 1.0.0}
if [[ ! $version =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$ ]]; then
	echo "numéro de version invalide : $version" >&2
	exit 1
fi
sortie=$PWD/dist
rm -rf "$sortie"
mkdir "$sortie"
travail=$(mktemp -d)
trap 'rm -rf "$travail" rsrc_windows_*.syso' EXIT

# compiler <système> <architecture> <fichier> [options de l'éditeur de liens]
compiler() {
	echo "$1/$2"
	CGO_ENABLED=0 GOOS=$1 GOARCH=$2 go build -trimpath -ldflags "-s -w -X main.version=$version ${4-}" -o "$3" .
}

# Windows : un seul fichier, avec son icône. « windowsgui » évite d'ouvrir une
# fenêtre de commande.
go run github.com/tc-hib/go-winres@v0.3.3 simply --arch amd64,arm64 --manifest gui --icon packaging/icone.png \
	--product-name VigiFuite --file-description VigiFuite --original-filename VigiFuite.exe --copyright "Licence MIT" \
	--product-version "${version%%-*}" --file-version "${version%%-*}"
compiler windows amd64 "$sortie/VigiFuite-Windows.exe" -H=windowsgui
compiler windows arm64 "$sortie/VigiFuite-Windows-ARM.exe" -H=windowsgui

# Linux : une archive avec un script d'installation.
for cible in amd64:x64 arm64:ARM64 arm:ARMv7; do
	dossier=$travail/${cible#*:}/VigiFuite
	mkdir -p "$dossier"
	GOARM=7 compiler linux "${cible%%:*}" "$dossier/vigifuite"
	cp packaging/linux/installer.sh packaging/linux/vigifuite.desktop web/licences.txt "$dossier"
	cp packaging/icone.png "$dossier/vigifuite.png"
	COPYFILE_DISABLE=1 tar -czf "$sortie/VigiFuite-Linux-${cible#*:}.tar.gz" -C "$(dirname "$dossier")" VigiFuite
done

# macOS : une application pour les Mac Intel et Apple. La signature locale (« - »)
# est indispensable au lancement, mais ne remplace pas un certificat d'Apple.
if command -v codesign >/dev/null; then
	app=$travail/VigiFuite.app
	mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
	# Pas « arm64 » : un Mac confondrait ce nom avec le dossier « ARM64 » de Linux.
	compiler darwin arm64 "$travail/mac-arm64"
	compiler darwin amd64 "$travail/mac-amd64"
	lipo -create "$travail/mac-arm64" "$travail/mac-amd64" -output "$app/Contents/MacOS/vigifuite"
	sed "s/@VERSION@/${version%%-*}/" packaging/macos/Info.plist >"$app/Contents/Info.plist"
	cp packaging/macos/icone.icns web/licences.txt "$app/Contents/Resources"
	codesign --force --sign - "$app"
	codesign --verify --strict "$app"
	ditto -c -k --keepParent "$app" "$sortie/VigiFuite-macOS.zip"
else
	echo "macOS ignoré : cette partie demande un Mac"
fi

(cd "$sortie" && shasum -a 256 VigiFuite-* >SHA256SUMS.txt && cat SHA256SUMS.txt)
