// Package domain valide et normalise les noms de domaine saisis ou importés.
package domain

import (
	"errors"
	"net/netip"
	"net/url"
	"strings"
	"unicode"
)

// Erreurs affichées telles quelles à l'utilisateur.
var (
	ErrInvalid = errors.New("ce nom de domaine n'est pas valide (exemple attendu : netflix.com)")
	ErrLocal   = errors.New("cette adresse désigne un appareil local, pas un site public")
)

// Normalize extrait le domaine d'une saisie libre : « https://www.Netflix.com/fr »
// devient « netflix.com ». Une saisie vide renvoie une chaîne vide.
func Normalize(input string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(input))
	if s == "" {
		return "", nil
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil {
		return "", ErrInvalid
	}
	host := strings.TrimSuffix(u.Hostname(), ".")
	if _, err := netip.ParseAddr(host); err == nil || host == "localhost" ||
		strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".internal") {
		return "", ErrLocal
	}
	host = strings.TrimPrefix(host, "www.")
	if !valid(host) {
		return "", ErrInvalid
	}
	return host, nil
}

func valid(host string) bool {
	if len(host) > 253 {
		return false
	}
	labels := strings.Split(host, ".")
	if len(labels) < 2 {
		return false
	}
	for _, l := range labels {
		if l == "" || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, r := range l {
			if r != '-' && !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				return false
			}
		}
	}
	last := labels[len(labels)-1]
	return strings.IndexFunc(last, unicode.IsLetter) >= 0
}

// Covers indique si le domaine d'une fuite concerne le domaine d'un service :
// ils sont identiques, ou l'un est un sous-domaine de l'autre.
func Covers(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return a == b || strings.HasSuffix(a, "."+b) || strings.HasSuffix(b, "."+a)
}

// WebLink vérifie qu'un lien fourni par l'utilisateur est une page web : les
// schémas comme « javascript: » ou « file: » sont refusés.
func WebLink(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || len(raw) > 2000 {
		return "", errors.New("ce lien n'est pas valide (il doit commencer par https://)")
	}
	return u.String(), nil
}
