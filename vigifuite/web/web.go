// Package web embarque l'interface dans l'exécutable.
package web

import "embed"

// Files contient l'interface.
//
//go:embed index.html style.css licences.txt js img fonts
var Files embed.FS
