//go:build !windows

package vault

import "errors"

// Hors Windows, la clé repose sur les droits du fichier (0600).
const keyProtection = "brute"

func protectKey([]byte) ([]byte, error) { return nil, nil }

func unprotectKey(string, []byte) ([]byte, error) {
	return nil, errors.New("cette clé a été créée sous Windows")
}
