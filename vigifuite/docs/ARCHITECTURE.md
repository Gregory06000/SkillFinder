# Architecture

Ce document s'adresse aux personnes qui veulent comprendre ou modifier VigiFuite. Pour lancer le projet, lisez d'abord [Contribuer](../CONTRIBUTING.md).

## Pourquoi ces choix

| Choix | Raison |
| --- | --- |
| Un seul exécutable en **Go** | Rien d'autre à installer. Le même code produit les versions Windows, macOS, Linux et Raspberry Pi |
| Une interface **dans le navigateur** | Elle est identique partout, et accessible depuis un autre appareil si on le souhaite. L'exécutable pèse moins de 10 Mo, contre une centaine pour une application Electron |
| **Aucune dépendance**, ni en Go ni en JavaScript | Rien à mettre à jour en urgence, et tout le code se relit. Les bibliothèques standard suffisent |
| **Docker** en complément | Utile sur un serveur, mais trop exigeant pour être le mode d'installation principal du grand public |
| Un **fichier chiffré** plutôt qu'une base de données | Les données tiennent en mémoire. Chaque modification réécrit le fichier d'un bloc |

## Vue d'ensemble

```mermaid
flowchart LR
    subgraph appareil["Votre appareil"]
        ui["Interface web<br>web/"] <--> server["API locale<br>server"]
        server <--> store["État<br>store"]
        store <--> vault[("Coffre chiffré<br>vault")]
        monitor["Moteur<br>monitor"] <--> store
        sources["Sources<br>sources"] --> monitor
        catalog["Catalogue de liens<br>catalog"] --> server
        monitor --> notify["Notifications<br>notify"]
    end
    public["Bases, observatoires<br>et presse"] -- listes complètes --> sources
    notify -- si activé --> canaux["Discord, Slack,<br>Telegram, e-mail"]
```

`main.go` assemble ces éléments. Chaque dossier de `internal/` a un rôle unique :

| Dossier | Rôle |
| --- | --- |
| `model` | Données de l'application et règles de validation |
| `vault`, `store` | Coffre chiffré ; état en mémoire, enregistré à chaque modification |
| `fetch` | Toutes les requêtes vers les sources et les messageries : délais, limites, taille maximale |
| `sources` | Lecture des sources, cache, attente après un échec |
| `match` | Rapprochement entre une fuite et un service. Les listes de mots sont dans `words.go` |
| `risk` | Types de données, y compris dans un texte (`detect.go`), gravité, étapes à suivre |
| `alerts` | Création, regroupement et suivi des alertes |
| `monitor` | Planification des vérifications et envoi des notifications |
| `hibp` | Recherche d'adresses e-mail et test d'un mot de passe |
| `notify` | Rédaction et envoi des messages, canal par canal |
| `catalog`, `links` | Catalogue de liens embarqué ; choix et vérification des liens |
| `transfer`, `domain`, `text` | Export de la liste ; noms de domaine ; textes |
| `server` | API locale, protections de l'interface, accès depuis un téléphone |
| `lan`, `qr` | Écoute du réseau local ; dessin du code à scanner |
| `config`, `desktop`, `logs` | Options ; intégration au système ; journal |

L'interface, dans `web/`, est écrite en modules JavaScript sans étape de construction. `web/js/dom.js` met la page à jour, et chaque écran a son fichier dans `web/js/views/`.

## Une vérification, pas à pas

1. `monitor` se réveille à l'heure prévue, à la demande, ou au retour de veille.
2. `sources` interroge chaque source, sauf si elle l'a été trop récemment. Une réponse inchangée ne coûte presque rien.
3. `match` cherche les fuites qui touchent les services de l'utilisateur.
4. `alerts` crée les alertes, ou complète celles qui existent. Cette étape peut être relancée à volonté : sans information nouvelle, elle ne change rien.
5. `monitor` met en file un message par canal pour l'ensemble des nouveautés, puis l'envoie.

### Les sources et leurs conditions

Relevé de décembre 2026. Relisez ces conditions avant d'ajouter une source, ou pour un usage commercial.

| Source | Ce qu'elle publie | Ce qu'elle permet |
| --- | --- | --- |
| [Have I Been Pwned](https://haveibeenpwned.com/API/v3) | Toutes les fuites de sa base, depuis 2007 | Réutilisation libre (CC BY 4.0), avec un lien visible |
| [XposedOrNot](https://xposedornot.com) | Toutes les fuites de sa base | API publique et documentée. Pas de licence publiée |
| [Bonjour la fuite](https://bonjourlafuite.eu.org) | Les 10 dernières fuites françaises, soit environ deux jours | Flux RSS public. Pas de conditions publiées : VigiFuite se limite à ce flux, sans lire le reste du site |
| [ZATAZ](https://www.zataz.com/mentions-legales/) | Ses articles, par pages de 10 | Flux RSS public. Reproduire un article est interdit : VigiFuite n'en montre que le titre et un court extrait, avec le lien |
| [BleepingComputer](https://www.bleepingcomputer.com/terms-of-use/) | Les 15 derniers articles, soit environ deux jours | Flux RSS public, pour un usage personnel et non commercial |
| [DataBreaches.net](https://databreaches.net) | Ses articles, par pages de 10 | Flux RSS public. Pas de conditions trouvées |

**Fuites Infos** n'est pas utilisé : [ses conditions](https://fuitesinfos.fr/conditions-utilisation/) interdisent d'en tirer une veille automatique, même par son flux RSS, sans accord écrit.

Un flux ne contient que les dernières entrées. VigiFuite garde donc pendant 400 jours celles qu'il a lues. Quand il ne retrouve dans un flux aucune entrée connue, par exemple après une longue absence, il relit les pages précédentes si le site en propose (`Pages` dans `sources.go`). S'il n'arrive toujours pas à faire le raccord, l'interface indique la période manquée, au lieu d'écrire « Rien à signaler » sans réserve.

### Respect des sites interrogés

| Règle | Valeur |
| --- | --- |
| Fréquence choisie par l'utilisateur | De 30 minutes à 24 heures, 1 heure d'origine, plus 10 % de hasard au maximum |
| Délai minimal par source | 30 minutes, 12 heures pour XposedOrNot |
| Vérification manuelle | Toutes les 5 minutes au plus par source, 1 heure pour XposedOrNot |
| Deux requêtes vers un même site | 2 secondes d'écart |
| Requêtes économes | `ETag`, `Last-Modified`, et `/latestbreach` pour Have I Been Pwned |
| Échec | Nouvel essai après 5, 10, 20, 40 minutes… jusqu'à 6 heures |
| `Retry-After` | Respecté, jusqu'à 24 heures |

### Rapprocher une fuite et un service

Le domaine est l'indice le plus sûr : `compte.exemple.fr` et `exemple.fr` désignent le même service, mais `monsite.free.fr` ne concerne pas Free. À défaut, le nom est cherché :

- **dans une base**, le titre est le nom de la victime : il doit être identique ;
- **dans un observatoire**, chaque titre annonce une fuite : le nom doit y figurer ;
- **dans la presse**, le titre doit aussi parler d'une fuite, et non de ses suites judiciaires.

Quelques garde-fous évitent les confusions :

- les noms qui sont aussi des mots courants, comme « Orange » ou « Free », ne comptent que si la phrase les désigne comme victimes ;
- un homonyme est écarté quand son site le montre : `sephora.com.au` ne concerne pas `sephora.fr`, ni `lapostemobile.fr` le service `laposte.fr` ;
- une filiale étrangère aussi : « KFC Japan » ne concerne pas les clients français de KFC ;
- un nom trop général, comme « Banque », n'est jamais cherché. L'interface demande alors de préciser le site, plutôt que de laisser croire que le service est surveillé.

En cas de doute, la fuite est gardée : mieux vaut une alerte à écarter qu'une fuite ignorée.

### Éviter les doublons et les alertes inutiles

- Plusieurs sources annoncent souvent la même fuite. Elles sont réunies dans une seule alerte si leurs dates concordent : 45 jours entre deux dates de fuite, 21 jours entre deux articles.
- Une alerte n'est notifiée qu'une fois, puis seulement si sa gravité augmente.
- Une fuite publiée plus de 30 jours avant l'ajout du service est « passée ». Toutes celles d'un service sont réunies dans une alerte, affichée mais jamais notifiée ni critique.
- Avec une clé Have I Been Pwned, une fuite passée où l'adresse ne figure pas est écartée automatiquement.

### Gravité

Les bases donnent la liste des données touchées. Pour un article ou un observatoire, `internal/risk/detect.go` la retrouve dans le texte, en français et en anglais. Il écarte les conseils (« changez votre mot de passe »), les négations (« aucun mot de passe n'est concerné ») et les faux amis : une carte de fidélité n'est pas une carte bancaire.

La gravité d'une fuite est celle de sa donnée la plus sensible (`internal/risk/classes.go`). Nom, date de naissance et adresse réunis comptent comme une gravité élevée, car ils suffisent à usurper une identité. Des données inconnues comptent comme une gravité modérée : il faut vérifier, sans s'alarmer.

### Envoi des notifications

Les messages sont enregistrés avant d'être envoyés : un arrêt de l'ordinateur n'en perd aucun. En cas d'échec, ils sont renvoyés après 1, 5 et 15 minutes, puis 1, 3, 6 et 12 heures.

## Le catalogue de liens

`tools/gencatalog` réunit quatre bases en un fichier embarqué, `internal/catalog/data/catalog.json.gz` : JustDeleteMe pour la suppression de compte, 2FA Directory pour la double authentification, Apple Password Manager Resources pour les mots de passe, et un complément pour les services français (`tools/gencatalog/complement_fr.json`). Ce complément ne contient que des pages officielles, contrôlées chaque lundi sur GitHub par `tools/checklinks`.

Pour chaque action, l'interface propose le premier lien disponible :

1. celui choisi par l'utilisateur ;
2. celui du catalogue ;
3. pour un mot de passe, l'adresse normalisée [`/.well-known/change-password`](https://w3c.github.io/webappsec-change-password-url/), si une vérification a montré que le site la prend en charge ;
4. l'accueil du site.

Quand une double authentification manque dans les bases, l'interface écrit « non recensée », et non « indisponible » : l'absence d'information n'est pas une information.

## L'accès depuis un téléphone

L'interface habituelle n'écoute que `127.0.0.1` et ne demande pas de mot de passe. Le téléphone passe par une seconde entrée (`door`, dans `internal/server/guard.go`), avec son propre port, son mot de passe et des droits réduits. Ouvrir ou fermer l'une ne change donc rien pour l'autre.

- `lan` n'accepte que les connexions d'un réseau local, en IPv4. Une adresse IPv6 est souvent joignable depuis Internet.
- Le nom demandé par le navigateur doit être l'adresse à laquelle il est arrivé. Un site malveillant qui ferait pointer son propre nom vers l'ordinateur est refusé.
- Le port est enregistré : l'adresse ajoutée à l'écran d'accueil du téléphone reste valable après un redémarrage. Les appareils connectés le sont aussi, sous forme d'empreintes.
- Le code à scanner est dessiné par `qr`, écrit pour le projet afin de ne dépendre d'aucune bibliothèque. Ses tests le comparent au résultat d'un générateur de référence.

Cette entrée n'existe pas dans un conteneur, ni quand `VIGIFUITE_PASSWORD` est défini : c'est alors l'interface elle-même qui s'ouvre au réseau (`Config.PhoneAccess`).

## Format des données

`coffre.json` est une enveloppe JSON : la méthode de protection de la clé, un nombre à usage unique et le contenu chiffré. Une fois déchiffré, le contenu est le type `State` de `internal/model`. Chaque écriture passe par un fichier temporaire, puis remplace l'ancien, gardé sous le nom `coffre.json.bak`.

Les routes de l'API locale sont listées dans `internal/server/server.go`. Elle est réservée à l'interface et peut changer d'une version à l'autre.
