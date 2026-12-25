package risk

import "vigifuite/internal/model"

// Family regroupe les types de données qui appellent les mêmes réactions.
type Family string

// Familles de données.
const (
	Credentials Family = "identifiants" // permet de se connecter à la place de l'utilisateur
	Card        Family = "carte"
	Bank        Family = "banque"
	Identity    Family = "identite"
	Intimate    Family = "intime"
	Contact     Family = "contact"
	Technical   Family = "technique"
	Profile     Family = "profil"
)

// Class est un type de données compromis.
type Class struct {
	ID     string // nom anglais utilisé par Have I Been Pwned
	Label  string // libellé affiché
	Family Family
	Level  model.Level
}

const (
	yellow = model.LevelModerate
	orange = model.LevelHigh
	red    = model.LevelCritical
)

// classes reprend les types de données publiés par Have I Been Pwned, plus
// quelques types propres aux fuites françaises.
var classes = []Class{
	{"Passwords", "Mots de passe", Credentials, red},
	{"Historical passwords", "Anciens mots de passe", Credentials, red},
	{"Security questions and answers", "Questions et réponses de sécurité", Credentials, red},
	{"PINs", "Codes PIN", Credentials, red},
	{"Auth tokens", "Jetons de connexion", Credentials, red},
	{"Encrypted keys", "Clés de chiffrement", Credentials, red},
	{"Mnemonic phrases", "Phrases de récupération de portefeuilles crypto", Credentials, red},
	{"Password hints", "Indices de mot de passe", Credentials, orange},
	{"Password strengths", "Robustesse des mots de passe", Technical, yellow},

	{"Credit cards", "Cartes bancaires", Card, red},
	{"Credit card CVV", "Cryptogrammes de cartes bancaires", Card, red},
	{"Partial credit card data", "Numéros partiels de cartes bancaires", Card, orange},

	{"Bank account numbers", "Coordonnées bancaires (IBAN)", Bank, orange},
	{"Account balances", "Soldes de comptes", Bank, orange},
	{"Financial transactions", "Opérations financières", Bank, orange},
	{"Financial investments", "Placements financiers", Bank, orange},
	{"Credit scores", "Notes de crédit", Bank, orange},
	{"Credit status information", "Situation de crédit", Bank, orange},
	{"Loan information", "Informations sur des prêts", Bank, orange},
	{"Home loan information", "Informations sur un prêt immobilier", Bank, orange},
	{"Cryptocurrency wallet addresses", "Adresses de portefeuilles crypto", Bank, orange},
	{"Cryptocurrency wallet hashes", "Empreintes de portefeuilles crypto", Bank, orange},
	{"Payment histories", "Historique des paiements", Bank, orange},
	{"Payment methods", "Moyens de paiement utilisés", Bank, yellow},
	{"Net worths", "Patrimoine", Bank, orange},

	{"Government issued IDs", "Pièces d'identité", Identity, red},
	{"Social security numbers", "Numéros de sécurité sociale", Identity, red},
	{"Passport numbers", "Numéros de passeport", Identity, red},
	{"Driver's licenses", "Permis de conduire", Identity, red},
	{"Biometric data", "Données biométriques", Identity, red},
	{"Partial government issued IDs", "Numéros partiels de pièces d'identité", Identity, orange},
	{"Taxation records", "Données fiscales", Identity, orange},
	{"Mothers maiden names", "Nom de jeune fille de la mère", Identity, orange},
	{"Signatures", "Signatures", Identity, orange},

	{"Personal health data", "Données de santé", Intimate, orange},
	{"Health insurance information", "Assurance maladie ou mutuelle", Intimate, orange},
	{"HIV statuses", "Statut sérologique", Intimate, orange},
	{"Disabilities", "Handicaps", Intimate, orange},
	{"Sexual orientations", "Orientation sexuelle", Intimate, orange},
	{"Sexual fetishes", "Préférences sexuelles", Intimate, orange},
	{"Religions", "Religion", Intimate, orange},
	{"Political views", "Opinions politiques", Intimate, orange},
	{"Political donations", "Dons politiques", Intimate, orange},
	{"Criminal records", "Casier judiciaire", Intimate, orange},
	{"Ethnicities", "Origine ethnique", Intimate, orange},
	{"Races", "Origine ethnique", Intimate, orange},
	{"Private messages", "Messages privés", Intimate, orange},
	{"Chat logs", "Conversations", Intimate, orange},
	{"Email messages", "Contenu d'e-mails", Intimate, orange},
	{"SMS messages", "Contenu de SMS", Intimate, orange},
	{"AI prompts", "Échanges avec une IA", Intimate, orange},
	{"Audio recordings", "Enregistrements audio", Intimate, orange},
	{"Browsing histories", "Historique de navigation", Intimate, orange},
	{"Latitude and longitude pairs", "Positions GPS", Intimate, orange},
	{"Drug habits", "Consommation de drogues", Intimate, orange},
	{"Drinking habits", "Consommation d'alcool", Intimate, yellow},
	{"Smoking habits", "Consommation de tabac", Intimate, yellow},
	{"Photos", "Photos", Intimate, yellow},

	{"Contact details", "Coordonnées", Contact, yellow},
	{"Email addresses", "Adresses e-mail", Contact, yellow},
	{"Recovery email addresses", "Adresses e-mail de secours", Contact, yellow},
	{"Names", "Noms", Contact, yellow},
	{"Phone numbers", "Numéros de téléphone", Contact, yellow},
	{"Partial phone numbers", "Numéros de téléphone partiels", Contact, yellow},
	{"Physical addresses", "Adresses postales", Contact, yellow},
	{"Dates of birth", "Dates de naissance", Contact, yellow},
	{"Partial dates of birth", "Dates de naissance partielles", Contact, yellow},
	{"Years of birth", "Années de naissance", Contact, yellow},
	{"Places of birth", "Lieux de naissance", Contact, yellow},
	{"Address book contacts", "Carnets d'adresses", Contact, yellow},
	{"Instant messenger identities", "Identifiants de messagerie instantanée", Contact, yellow},
	{"Social media profiles", "Profils de réseaux sociaux", Contact, yellow},
	{"Social connections", "Relations", Contact, yellow},
	{"Usernames", "Noms d'utilisateur", Contact, yellow},
	{"Display names", "Noms affichés", Contact, yellow},
	{"Nicknames", "Pseudonymes", Contact, yellow},
	{"Salutations", "Civilité", Contact, yellow},
	{"Customer numbers", "Numéros de client", Contact, yellow},
	{"Contracts", "Contrats et factures", Contact, yellow},

	{"IP addresses", "Adresses IP", Technical, yellow},
	{"Browser user agent details", "Informations sur le navigateur", Technical, yellow},
	{"Device information", "Informations sur l'appareil", Technical, yellow},
	{"Device serial numbers", "Numéros de série d'appareils", Technical, yellow},
	{"Device usage tracking data", "Usage de l'appareil", Technical, yellow},
	{"IMEI numbers", "Numéros d'identification du téléphone (IMEI)", Technical, yellow},
	{"IMSI numbers", "Identifiants de carte SIM", Technical, yellow},
	{"MAC addresses", "Adresses MAC", Technical, yellow},
	{"Apps installed on devices", "Applications installées", Technical, yellow},
	{"Cellular network names", "Opérateur mobile", Technical, yellow},
	{"Telecommunications carriers", "Opérateur téléphonique", Technical, yellow},
	{"Login histories", "Historique des connexions", Technical, yellow},
	{"Website activity", "Activité sur le site", Technical, yellow},
	{"Homepage URLs", "Adresses de sites personnels", Technical, yellow},
	{"User website URLs", "Adresses de sites personnels", Technical, yellow},
	{"User statuses", "Statut du compte", Technical, yellow},
	{"Time zones", "Fuseaux horaires", Technical, yellow},
	{"Language preferences", "Langue choisie", Technical, yellow},

	{"Academic records", "Dossiers scolaires ou universitaires", Profile, yellow},
	{"School grades (class levels)", "Niveau scolaire", Profile, yellow},
	{"Education levels", "Niveau d'études", Profile, yellow},
	{"Age groups", "Tranches d'âge", Profile, yellow},
	{"Ages", "Âge", Profile, yellow},
	{"Appointments", "Rendez-vous", Profile, yellow},
	{"Astrological signs", "Signe astrologique", Profile, yellow},
	{"Avatars", "Images de profil", Profile, yellow},
	{"Profile photos", "Photos de profil", Profile, yellow},
	{"Beauty ratings", "Notes d'apparence", Profile, yellow},
	{"Bios", "Biographies", Profile, yellow},
	{"Personal descriptions", "Descriptions personnelles", Profile, yellow},
	{"Personal interests", "Centres d'intérêt", Profile, yellow},
	{"Buying preferences", "Préférences d'achat", Profile, yellow},
	{"Purchasing habits", "Habitudes d'achat", Profile, yellow},
	{"Purchases", "Achats et commandes", Profile, yellow},
	{"Shipment tracking numbers", "Numéros de suivi de colis", Profile, yellow},
	{"Delivery instructions", "Consignes de livraison", Profile, yellow},
	{"Warranty claims", "Demandes de garantie", Profile, yellow},
	{"Loyalty program details", "Cartes de fidélité", Profile, yellow},
	{"Reward program balances", "Points de fidélité", Profile, yellow},
	{"Customer feedback", "Avis de clients", Profile, yellow},
	{"Customer interactions", "Échanges avec le service client", Profile, yellow},
	{"Customer service comments", "Notes du service client", Profile, yellow},
	{"Support tickets", "Demandes d'assistance", Profile, yellow},
	{"Survey results", "Réponses à des sondages", Profile, yellow},
	{"Comments", "Commentaires", Profile, yellow},
	{"Forum posts", "Messages de forum", Profile, yellow},
	{"Car ownership statuses", "Possession d'un véhicule", Profile, yellow},
	{"Vehicle details", "Informations sur le véhicule", Profile, yellow},
	{"Vehicle identification numbers (VINs)", "Numéros de châssis", Profile, yellow},
	{"Vehicle registration plates", "Plaques d'immatriculation", Profile, yellow},
	{"License plates", "Plaques d'immatriculation", Profile, yellow},
	{"Career levels", "Niveau de carrière", Profile, yellow},
	{"Company names", "Noms d'entreprises", Profile, yellow},
	{"Employers", "Employeurs", Profile, yellow},
	{"Employment statuses", "Situation professionnelle", Profile, yellow},
	{"Job applications", "Candidatures et CV", Profile, yellow},
	{"Job titles", "Intitulés de poste", Profile, yellow},
	{"Occupations", "Professions", Profile, yellow},
	{"Professional skills", "Compétences professionnelles", Profile, yellow},
	{"Years of professional experience", "Années d'expérience", Profile, yellow},
	{"Work habits", "Habitudes de travail", Profile, yellow},
	{"Military service", "Service militaire", Profile, yellow},
	{"Earnings", "Revenus", Profile, yellow},
	{"Income levels", "Niveau de revenus", Profile, yellow},
	{"Living costs", "Dépenses courantes", Profile, yellow},
	{"Socioeconomic levels", "Catégorie socio-professionnelle", Profile, yellow},
	{"Charitable donations", "Dons à des associations", Profile, yellow},
	{"Utility bills", "Factures d'énergie", Profile, yellow},
	{"Citizenship statuses", "Citoyenneté", Profile, yellow},
	{"Nationalities", "Nationalité", Profile, yellow},
	{"Spoken languages", "Langues parlées", Profile, yellow},
	{"Clothing sizes", "Tailles de vêtements", Profile, yellow},
	{"Physical attributes", "Caractéristiques physiques", Profile, yellow},
	{"Tattoo status", "Tatouages", Profile, yellow},
	{"Fitness levels", "Condition physique", Profile, yellow},
	{"Eating habits", "Habitudes alimentaires", Profile, yellow},
	{"IQ levels", "Résultats de tests de QI", Profile, yellow},
	{"Deceased date", "Date de décès", Profile, yellow},
	{"Deceased statuses", "Décès", Profile, yellow},
	{"Family members' names", "Noms de proches", Profile, yellow},
	{"Spouses names", "Nom du conjoint", Profile, yellow},
	{"Family plans", "Projets familiaux", Profile, yellow},
	{"Family structure", "Composition du foyer", Profile, yellow},
	{"Parenting plans", "Projets d'enfants", Profile, yellow},
	{"Marital statuses", "Situation matrimoniale", Profile, yellow},
	{"Relationship statuses", "Situation amoureuse", Profile, yellow},
	{"Genders", "Genre", Profile, yellow},
	{"Geographic locations", "Localisation", Profile, yellow},
	{"Home ownership statuses", "Propriétaire ou locataire", Profile, yellow},
	{"Flights taken", "Vols effectués", Profile, yellow},
	{"Travel habits", "Habitudes de voyage", Profile, yellow},
	{"Travel plans", "Projets de voyage", Profile, yellow},
	{"Profile statistics", "Statistiques du profil", Profile, yellow},
	{"VIP statuses", "Statut VIP", Profile, yellow},
}
