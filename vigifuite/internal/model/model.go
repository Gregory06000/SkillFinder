// Package model décrit les données manipulées par l'application et les règles
// qui s'appliquent à la liste de services de l'utilisateur.
package model

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// Level mesure la gravité d'une fuite, sur l'échelle de couleurs de la
// vigilance météo : vert, jaune, orange, rouge.
type Level int

// Niveaux de gravité.
const (
	LevelNone     Level = iota // aucune alerte
	LevelModerate              // coordonnées, ou nature des données encore inconnue
	LevelHigh                  // IBAN, santé, vie privée
	LevelCritical              // mots de passe, cartes bancaires, papiers d'identité
)

// Label renvoie le nom du niveau en français.
func (l Level) Label() string {
	switch l {
	case LevelModerate:
		return "modérée"
	case LevelHigh:
		return "élevée"
	case LevelCritical:
		return "critique"
	}
	return "aucune"
}

// Trust mesure la fiabilité d'un signalement.
type Trust int

// Degrés de fiabilité, du plus faible au plus fort.
const (
	TrustClaimed   Trust = iota + 1 // revendiquée par des pirates, non confirmée
	TrustReported                   // évoquée par la presse spécialisée
	TrustListed                     // recensée par un observatoire des fuites
	TrustConfirmed                  // reconnue par la victime, ou données authentifiées
)

// Label renvoie le degré de fiabilité en français.
func (t Trust) Label() string {
	switch t {
	case TrustClaimed:
		return "revendiquée, non confirmée"
	case TrustReported:
		return "signalée par la presse"
	case TrustListed:
		return "recensée"
	case TrustConfirmed:
		return "confirmée"
	}
	return "inconnue"
}

// Kind est la nature d'une source, qui détermine comment lire ses publications.
type Kind string

// Natures de sources.
const (
	KindDatabase Kind = "database" // base structurée, qui précise le site touché
	KindTracker  Kind = "tracker"  // observatoire : chaque entrée est une fuite, titrée du nom de la victime
	KindPress    Kind = "press"    // presse : articles de toute nature
)

// Incident est une fuite publiée par une source, avant tout rapprochement avec
// les services de l'utilisateur. Il ne contient que des informations publiques.
type Incident struct {
	Source    string    `json:"source"`
	Kind      Kind      `json:"kind"`
	Lang      string    `json:"lang,omitempty"`     // langue du titre : fr ou en
	Ref       string    `json:"ref"`                // identifiant stable dans la source
	Title     string    `json:"title"`              // nom de la victime, ou titre de l'article
	Domain    string    `json:"domain,omitempty"`   // site touché, si la source le précise
	Date      time.Time `json:"date,omitzero"`      // date de la fuite, si elle est connue
	Published time.Time `json:"published,omitzero"` // date à laquelle la source l'a rendue publique
	Data      []string  `json:"data,omitempty"`     // types de données (voir le paquet risk)
	Records   int64     `json:"records,omitempty"`  // nombre de comptes touchés
	Summary   string    `json:"summary,omitempty"`  // texte court, jamais du HTML
	URL       string    `json:"url,omitempty"`      // page publique qui décrit la fuite
	Trust     Trust     `json:"trust"`
	Sensitive bool      `json:"sensitive,omitempty"` // la source ne dira pas si une adresse y figure
	Stealer   bool      `json:"stealer,omitempty"`   // journal d'un logiciel espion, pas la fuite d'un site
	Spam      bool      `json:"spam,omitempty"`      // simple liste d'adresses pour du spam
	// Absent est la dernière vérification où la source ne publiait pas encore
	// cette fuite. Certaines sources antidatent leurs publications.
	Absent time.Time `json:"absent,omitzero"`
}

// NewSince indique si la fuite a été rendue publique après une date donnée.
func (i Incident) NewSince(t time.Time) bool {
	return i.Published.After(t) || !i.Absent.IsZero() && !i.Absent.Before(t)
}

// When renvoie la meilleure date connue de l'incident.
func (i Incident) When() time.Time {
	if !i.Date.IsZero() {
		return i.Date
	}
	return i.Published
}

// Service est un site ou un service que l'utilisateur a choisi de surveiller.
type Service struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Domain string    `json:"domain,omitempty"`
	Email  string    `json:"email,omitempty"`
	Links  Links     `json:"links,omitzero"` // liens choisis par l'utilisateur, prioritaires sur le catalogue
	Since  time.Time `json:"since"`          // début de la surveillance
	// Checks contient le résultat de la dernière vérification des liens, par
	// type de lien (password, twofa, deletion).
	Checks map[string]LinkCheck `json:"checks,omitempty"`
}

// LinkCheck est le résultat de la vérification d'un lien.
type LinkCheck struct {
	URL    string    `json:"url"`
	Status string    `json:"status"` // ok, dead ou unsure
	At     time.Time `json:"at"`
}

// Links contient des adresses de pages d'action.
type Links struct {
	Password string `json:"password,omitempty"`
	TwoFA    string `json:"twofa,omitempty"`
	Deletion string `json:"deletion,omitempty"`
}

// Status est l'état de traitement d'une alerte.
type Status string

// États d'une alerte.
const (
	StatusOpen     Status = "open"     // à traiter
	StatusResolved Status = "resolved" // toutes les étapes utiles sont faites
	StatusIgnored  Status = "ignored"  // l'utilisateur n'est pas concerné
)

// Exposure indique si l'adresse e-mail de l'utilisateur figure dans une fuite.
type Exposure string

// Résultats possibles d'une recherche d'adresse.
const (
	ExposureUnknown Exposure = ""
	ExposureFound   Exposure = "found"
	ExposureAbsent  Exposure = "absent"
)

// Report est le signalement d'une source au sein d'une alerte.
type Report struct {
	Incident
	Exposure Exposure `json:"exposure,omitempty"`
}

// Alert regroupe les signalements d'une même fuite pour un service.
type Alert struct {
	ID         string               `json:"id"`
	ServiceID  string               `json:"serviceId,omitempty"` // vide : trouvée grâce à l'adresse e-mail, sur un service non surveillé
	Subject    string               `json:"subject"`             // nom du service au moment de l'alerte
	Email      string               `json:"email,omitempty"`     // adresse concernée, pour une alerte sans service
	Past       bool                 `json:"past,omitempty"`      // fuites déjà connues quand la surveillance a commencé
	Reports    []Report             `json:"reports"`
	Status     Status               `json:"status"`
	Auto       bool                 `json:"auto,omitempty"` // classée par l'application, pas par l'utilisateur
	Kept       bool                 `json:"kept,omitempty"` // rouverte par l'utilisateur : ne plus la classer d'office
	Done       map[string]time.Time `json:"done,omitempty"` // étapes cochées
	DetectedAt time.Time            `json:"detectedAt"`
	ClosedAt   time.Time            `json:"closedAt,omitzero"`
	Notified   Level                `json:"notified,omitempty"` // gravité lors de la dernière notification
}

// Trust renvoie la fiabilité du signalement le plus sûr.
func (a *Alert) Trust() Trust {
	var best Trust
	for _, r := range a.Reports {
		best = max(best, r.Trust)
	}
	return best
}

// EmailCheck mémorise la dernière recherche d'une adresse e-mail.
type EmailCheck struct {
	CheckedAt time.Time `json:"checkedAt"`
	Catalog   string    `json:"catalog"`         // version du catalogue de fuites utilisée
	Breaches  []string  `json:"breaches"`        // fuites où figure l'adresse
	Error     string    `json:"error,omitempty"` // dernière erreur, à afficher
}

// Message est le contenu d'une notification, indépendant du canal.
type Message struct {
	Title string        `json:"title"`
	Level Level         `json:"level,omitempty"`
	Items []MessageItem `json:"items,omitempty"`
	Text  string        `json:"text,omitempty"` // phrase finale
}

// MessageItem décrit une alerte dans un message.
type MessageItem struct {
	Name  string   `json:"name"`
	Level Level    `json:"level"`
	Lines []string `json:"lines"`
	Link  string   `json:"link,omitempty"` // page de changement de mot de passe
}

// Delivery est une notification en attente d'envoi.
type Delivery struct {
	ID       string    `json:"id"`
	Channel  string    `json:"channel"`
	Message  Message   `json:"message"`
	Created  time.Time `json:"created"`
	NextTry  time.Time `json:"nextTry"`
	Attempts int       `json:"attempts,omitempty"`
}

// State est l'ensemble des données de l'utilisateur, conservées dans le coffre.
type State struct {
	Version  int                   `json:"version"`
	Services []Service             `json:"services"`
	Alerts   []Alert               `json:"alerts"`
	Settings Settings              `json:"settings"`
	Emails   map[string]EmailCheck `json:"emails,omitempty"` // par adresse
	Account  Account               `json:"account,omitzero"`
	Outbox   []Delivery            `json:"outbox,omitempty"`
	Channels map[string]Channel    `json:"channels,omitempty"`
	Phone    Phone                 `json:"phone,omitzero"`
	Sessions map[string]time.Time  `json:"sessions,omitempty"` // appareils connectés : empreinte du jeton → expiration
}

// Phone décrit l'accès depuis un téléphone du réseau local. Il est ouvert quand un
// mot de passe est défini ; seule son empreinte est enregistrée.
type Phone struct {
	Port int    `json:"port,omitempty"` // toujours le même, pour que le téléphone retrouve l'adresse
	Salt []byte `json:"salt,omitempty"`
	Hash []byte `json:"hash,omitempty"`
}

// Account décrit l'abonnement Have I Been Pwned de l'utilisateur.
type Account struct {
	Plan      string    `json:"plan,omitempty"`
	RPM       int       `json:"rpm,omitempty"`
	Anonymous bool      `json:"anonymous,omitempty"` // recherche par k-anonymat possible
	CheckedAt time.Time `json:"checkedAt,omitzero"`
	Error     string    `json:"error,omitempty"`
}

// Channel mémorise le résultat du dernier envoi sur un canal.
type Channel struct {
	SentAt time.Time `json:"sentAt,omitzero"`
	Error  string    `json:"error,omitempty"`
}

// StateVersion est la version actuelle du format de State.
const StateVersion = 1

// NewState renvoie l'état d'une première installation.
func NewState() *State {
	return &State{Version: StateVersion, Settings: DefaultSettings()}
}

// Alert renvoie l'alerte demandée, ou nil.
func (s *State) Alert(id string) *Alert {
	for i := range s.Alerts {
		if s.Alerts[i].ID == id {
			return &s.Alerts[i]
		}
	}
	return nil
}

// Service renvoie le service demandé, ou nil.
func (s *State) Service(id string) *Service {
	for i := range s.Services {
		if s.Services[i].ID == id {
			return &s.Services[i]
		}
	}
	return nil
}

// NewID renvoie un identifiant aléatoire.
func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
