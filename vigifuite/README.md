# VigiFuite

**Soyez prévenu quand un site que vous utilisez se fait pirater, et sachez quoi faire.**

Indiquez à VigiFuite les sites et services que vous utilisez. Il surveille les fuites de données publiées dans le monde, vous prévient si l'un d'eux est touché et vous guide étape par étape. Tout se passe sur votre ordinateur : votre liste n'est envoyée à personne.

Gratuit, sans compte à créer, sans clé à acheter. Logiciel libre sous licence [MIT](LICENSE).

![Le tableau de bord : une fuite critique, une fuite modérée et les étapes à faire](docs/images/tableau-de-bord.png)

*Les services de ces captures sont inventés.*

- [Ce que fait VigiFuite](#ce-que-fait-vigifuite)
- [Installer](#installer) : [Windows](#windows), [macOS](#macos), [Linux](#linux), [Docker](#docker)
- [Premiers pas](#premiers-pas)
- [Être prévenu](#être-prévenu)
- [Sur votre téléphone](#sur-votre-téléphone)
- [Importer, sauvegarder ou partager votre liste](#importer-sauvegarder-ou-partager-votre-liste)
- [Rechercher vos adresses e-mail](#rechercher-vos-adresses-e-mail-facultatif) (facultatif)
- [Votre vie privée](#votre-vie-privée)
- [Serveur domestique ou NAS](#serveur-domestique-ou-nas)
- [Réglages avancés](#réglages-avancés)
- [Mettre à jour, déplacer, désinstaller](#mettre-à-jour-déplacer-désinstaller)
- [Dépannage](#dépannage)
- [Partager VigiFuite](#partager-vigifuite)

## Ce que fait VigiFuite

- **Il surveille en continu.** Il consulte six sources publiques, toutes les heures pour la plupart : [Have I Been Pwned](https://haveibeenpwned.com), [XposedOrNot](https://xposedornot.com), [Bonjour la fuite](https://bonjourlafuite.eu.org), [ZATAZ](https://www.zataz.com), [BleepingComputer](https://www.bleepingcomputer.com) et [DataBreaches.net](https://databreaches.net).
- **Il vous prévient une seule fois par fuite**, par une notification de l'ordinateur, Discord, Slack, Telegram ou e-mail. Vous voyez la date, les données touchées, la gravité et la fiabilité de l'information.
- **Il vous dit quoi faire**, avec une liste d'étapes à cocher adaptée aux données volées : changer le mot de passe, activer la double authentification, faire opposition sur une carte…
- **Il ouvre la bonne page.** Pour plus de 4 000 services, il connaît au moins un lien direct : changer le mot de passe, activer la double authentification ou supprimer le compte. À défaut, il ouvre l'accueil du site.
- **Il s'ouvre aussi sur votre téléphone**, quand vous êtes chez vous : il suffit de scanner un code.
- **Il explique**, avec des fiches courtes et sans jargon : que faire après une fuite, un compte piraté, un message suspect, une usurpation d'identité…

![Le détail d'une alerte : les étapes à gauche, ce que l'on sait à droite](docs/images/alerte.png)

La gravité suit les couleurs de la vigilance météo :

| Couleur | Gravité | Exemples de données touchées |
| --- | --- | --- |
| 🟢 Verte | Aucune alerte | Aucune fuite connue ne réclame votre attention |
| 🟡 Jaune | Modérée | Nom, e-mail, téléphone, adresse, ou nature encore inconnue |
| 🟠 Orange | Élevée | IBAN, santé, vie privée, ou fuite ancienne de mots de passe |
| 🔴 Rouge | Critique | Mots de passe, carte bancaire ou papiers d'identité, dans une fuite récente |

**Ce qu'il ne peut pas faire.**

- VigiFuite ne connaît que les fuites rendues publiques, parfois des mois après l'attaque. « Rien à signaler » signifie « aucune fuite connue », pas « aucun risque ».
- Au premier lancement, il connaît les grandes fuites mondiales depuis 2007, mais seulement les plus récentes des fuites françaises. Il retient ensuite toutes celles qu'il voit passer.
- Il ne surveille pas quand l'appareil est éteint. Au-delà de deux jours, des fuites françaises peuvent lui échapper : il vous le signale au retour. Un [appareil toujours allumé](#serveur-domestique-ou-nas) évite ce problème.

## Installer

| Votre appareil | À télécharger |
| --- | --- |
| Windows 10 ou 11 | [VigiFuite-Windows.exe](https://github.com/Gregory06000/SkillFinder/releases/latest/download/VigiFuite-Windows.exe) |
| Windows sur processeur ARM | [VigiFuite-Windows-ARM.exe](https://github.com/Gregory06000/SkillFinder/releases/latest/download/VigiFuite-Windows-ARM.exe) |
| Mac, avec macOS 13 ou plus récent | [VigiFuite-macOS.zip](https://github.com/Gregory06000/SkillFinder/releases/latest/download/VigiFuite-macOS.zip) |
| Linux sur PC | [VigiFuite-Linux-x64.tar.gz](https://github.com/Gregory06000/SkillFinder/releases/latest/download/VigiFuite-Linux-x64.tar.gz) |
| Linux sur Raspberry Pi ou autre ARM | [64 bits](https://github.com/Gregory06000/SkillFinder/releases/latest/download/VigiFuite-Linux-ARM64.tar.gz) ou [32 bits](https://github.com/Gregory06000/SkillFinder/releases/latest/download/VigiFuite-Linux-ARMv7.tar.gz) |
| Serveur, NAS ou tout appareil avec Docker | [Suivez la partie Docker](#docker) |

> **Un lien ne fonctionne pas ?** Ces fichiers n'existent qu'à partir de la première version [publiée](https://github.com/Gregory06000/SkillFinder/releases). En attendant, utilisez [Docker](#docker) ou [construisez-les vous-même](CONTRIBUTING.md#construire-les-téléchargements).

### Windows

1. Téléchargez le fichier et rangez-le dans un dossier où il restera, par exemple `Documents\VigiFuite`.
2. Double-cliquez dessus. Windows affiche « Windows a protégé votre ordinateur », car VigiFuite n'a pas de certificat payant.
3. Cliquez sur **Informations complémentaires**, puis sur **Exécuter quand même**.

L'interface s'ouvre dans votre navigateur. Pour la rouvrir plus tard, double-cliquez de nouveau sur le fichier.

### macOS

1. Téléchargez le fichier et ouvrez-le : l'application VigiFuite apparaît à côté.
2. Glissez-la dans votre dossier **Applications**, puis ouvrez-la. macOS refuse, car VigiFuite n'a pas de certificat payant.
3. Dans **Réglages Système**, ouvrez **Confidentialité et sécurité**, descendez et cliquez sur **Ouvrir quand même**. Apple détaille cette étape [sur son site](https://support.apple.com/fr-fr/102445).

L'interface s'ouvre dans votre navigateur. VigiFuite n'a pas d'icône dans le Dock : pour rouvrir l'interface, ouvrez de nouveau l'application.

### Linux

Ouvrez un terminal dans le dossier du téléchargement :

```sh
tar -xzf VigiFuite-Linux-x64.tar.gz
./VigiFuite/installer.sh
```

VigiFuite apparaît dans le menu de vos applications. L'installation se fait dans votre dossier personnel, sans droits d'administrateur.

### Docker

Il vous faut [Docker](https://docs.docker.com/get-started/get-docker/) et Git.

```sh
git clone https://github.com/Gregory06000/SkillFinder.git
cd SkillFinder/vigifuite
docker compose up -d --build
```

Ouvrez ensuite <http://localhost:8787>. Vos données sont conservées dans un volume Docker, même après une mise à jour.

Un conteneur ne peut pas afficher de notification sur votre ordinateur. Activez plutôt celles du navigateur, de Discord, de Slack, de Telegram ou l'e-mail.

<details>
<summary>Utiliser l'image déjà construite</summary>

Une image est publiée avec chaque version, pour PC, Mac, NAS et Raspberry Pi :

```sh
docker run -d --name vigifuite --restart unless-stopped \
  -p 127.0.0.1:8787:8787 -v vigifuite:/data -e TZ=Europe/Paris \
  --read-only --cap-drop ALL --security-opt no-new-privileges \
  ghcr.io/gregory06000/vigifuite:latest
```

</details>

<details>
<summary>Vérifier qu'un fichier téléchargé est authentique</summary>

Chaque version contient un fichier `SHA256SUMS.txt`. Dans le dossier des téléchargements :

```sh
sha256sum --ignore-missing -c SHA256SUMS.txt      # Linux
shasum -a 256 --ignore-missing -c SHA256SUMS.txt  # macOS
certutil -hashfile VigiFuite-Windows.exe SHA256   # Windows : comparez avec le fichier
```

GitHub atteste aussi que chaque fichier a été construit à partir de ce code :

```sh
gh attestation verify VigiFuite-Windows.exe --repo Gregory06000/SkillFinder
```

</details>

## Premiers pas

1. **Choisissez vos services** parmi les plus courants, ou tapez le nom d'un autre. Vous avez une longue liste ? [Importez-la](#importer-sauvegarder-ou-partager-votre-liste).
2. Cliquez sur **Commencer la surveillance**. Les fuites déjà connues s'affichent aussitôt : elles sont souvent anciennes, vérifiez surtout que vous avez changé votre mot de passe depuis.
3. Dans **Réglages**, partie **Application**, activez **Lancer VigiFuite au démarrage de l'ordinateur**. La surveillance ne fonctionne que si VigiFuite est lancé, même sans fenêtre ouverte.
4. Dans **Réglages**, partie **Notifications**, choisissez comment être prévenu et cliquez sur **Envoyer un essai**.

Quand une alerte apparaît, ouvrez-la et suivez les étapes dans l'ordre. Elle se classe toute seule quand tout est coché. Si elle ne vous concerne pas, cliquez sur **Je ne suis pas concerné**.

Sur la page d'un service, vous pouvez aussi :

- ajouter votre adresse e-mail, qui est chiffrée et reste sur votre appareil ;
- vérifier que les liens fonctionnent toujours, avec **Vérifier ces liens** ;
- remplacer un lien par le vôtre, dans **Corriger les liens d'action**.

![La page Services : l'état de chaque service et ses trois liens d'action](docs/images/services.png)

## Être prévenu

Toute nouvelle fuite apparaît dans VigiFuite. Vous pouvez en plus activer un ou plusieurs canaux, dans **Réglages**, partie **Notifications** :

| Canal | Ce qu'il faut faire |
| --- | --- |
| Notification de l'ordinateur | Rien : elle est active d'origine |
| Discord | Dans les paramètres d'un salon, ouvrez **Intégrations**, **Webhooks**, **Nouveau webhook**, puis copiez son adresse |
| Slack | Créez un [webhook entrant](https://api.slack.com/messaging/webhooks) et copiez son adresse |
| Telegram | Créez un bot avec [@BotFather](https://t.me/BotFather), collez son jeton, envoyez-lui un message, puis cliquez sur **Trouver ma conversation** |
| E-mail | Indiquez votre adresse et le serveur d'envoi de votre fournisseur. Gmail, iCloud et Yahoo exigent un « mot de passe d'application », à créer dans les paramètres de sécurité de votre compte |

Vous pouvez aussi :

- n'être prévenu qu'à partir d'une certaine **gravité** ;
- **ignorer les fuites non confirmées**, annoncées par des pirates sans être vérifiées ;
- activer les **messages discrets**, qui annoncent une fuite sans nommer le service.

Les messages ne contiennent jamais votre adresse e-mail ni aucun mot de passe. Si un envoi échoue, VigiFuite réessaie pendant environ une journée.

## Sur votre téléphone

Il n'y a pas d'application à installer : VigiFuite reste sur votre ordinateur, et votre téléphone s'y connecte.

**Pour recevoir les alertes, où que vous soyez**, activez Telegram, Discord, Slack ou l'e-mail, comme indiqué [plus haut](#être-prévenu).

**Pour ouvrir VigiFuite, chez vous** :

1. Sur l'ordinateur, dans **Réglages**, partie **Téléphone**, choisissez un mot de passe et cliquez sur **Ouvrir sur mon téléphone**. Si l'ordinateur demande d'autoriser VigiFuite à communiquer sur le réseau, acceptez.
2. Connectez le téléphone au Wi-Fi de la même box, scannez le code avec son appareil photo et saisissez le mot de passe.
3. Pour retrouver VigiFuite facilement, ajoutez la page à l'écran d'accueil : bouton **Partager** sur iPhone, menu **⋮** de Chrome sur Android.

![Le code à scanner dans les réglages, et le tableau de bord sur le téléphone](docs/images/telephone.png)

L'ordinateur doit être allumé, avec VigiFuite lancé. Le téléphone reste connecté 30 jours, puis redemande le mot de passe. Pour le déconnecter plus tôt, changez le mot de passe ou cliquez sur **Fermer cet accès**.

Cet accès n'est joignable que depuis votre réseau. Hors de chez vous, passez par le VPN de votre box. La connexion entre les deux appareils n'est pas chiffrée : n'ouvrez pas cet accès sur un Wi-Fi public.

Avec Docker ou sur un NAS, suivez plutôt la partie [Serveur domestique ou NAS](#serveur-domestique-ou-nas).

## Importer, sauvegarder ou partager votre liste

Tout se trouve en haut de la page **Services**.

**Importer.** VigiFuite lit ses propres exports, un tableau CSV ou JSON, et les exports des navigateurs et des gestionnaires de mots de passe (Chrome, Edge, Firefox, Bitwarden…). C'est le moyen le plus rapide de n'oublier aucun service :

- **Chrome** : menu ⋮, **Mots de passe et saisie automatique**, **Gestionnaire de mots de passe de Google**, **Paramètres**, puis **Télécharger le fichier** ([aide de Google](https://support.google.com/chrome/answer/13068232?hl=fr&co=GENIE.Platform%3DDesktop)).
- **Firefox** : ouvrez la page `about:logins`, menu **⋯**, puis **Exporter les mots de passe…** ([aide de Mozilla](https://support.mozilla.org/fr/kb/exportation-donnees-connexion-firefox)).

> ⚠️ Le fichier exporté par un navigateur contient tous vos mots de passe en clair. VigiFuite ne les lit pas, mais **supprimez ce fichier dès l'import terminé** et videz la corbeille.

**Exporter.** Choisissez le format JSON pour réimporter la liste dans VigiFuite, ou CSV pour l'ouvrir dans un tableur. Vos adresses e-mail n'y figurent que si vous le demandez : vous pouvez donc envoyer ce fichier à un proche, qui l'importera chez lui.

Un tableau fait main convient aussi. Seule une des deux premières colonnes est nécessaire :

```csv
nom,domaine,email
Netflix,netflix.com,alice@exemple.fr
Impôts,impots.gouv.fr,
```

## Rechercher vos adresses e-mail (facultatif)

Sans clé, VigiFuite sait quels sites ont fuité. Avec une clé de Have I Been Pwned, il sait aussi **si votre adresse figure dans ces fuites**. Il écarte alors les alertes anciennes qui ne vous concernent pas et signale les sites que vous aviez oubliés.

Cette clé est payante, à partir de moins de 5 $ par mois (décembre 2026) :

1. Achetez une clé sur [haveibeenpwned.com/API/Key](https://haveibeenpwned.com/API/Key).
2. Collez-la dans **Réglages**, partie **Rechercher mes adresses e-mail**.
3. Lisez ce que permet votre offre :
   - les premières offres exigent l'envoi de l'adresse complète. VigiFuite ne le fait **que si vous l'autorisez** ;
   - les offres professionnelles permettent la recherche anonyme : seul le début d'une empreinte est envoyé.

## Votre vie privée

VigiFuite télécharge la liste complète des fuites et la compare à la vôtre **sur votre appareil**. Aucun site ne sait quels services vous utilisez.

| Quand | Vers qui | Ce qui est envoyé |
| --- | --- | --- |
| Surveillance | Les six sources | Une demande de liste complète, la même pour tout le monde |
| Notification, si vous activez un canal | Discord, Slack, Telegram ou votre serveur e-mail | Le nom du service touché, sauf avec les messages discrets |
| Test d'un mot de passe | Pwned Passwords | Les 5 premiers caractères de son empreinte, sur 40 |
| Recherche d'une adresse e-mail, avec votre clé | Have I Been Pwned | Le début de son empreinte, ou l'adresse complète si vous l'autorisez |
| **Vérifier ces liens**, quand vous cliquez | Le site concerné | Une simple visite de ses pages |

Comme pour toute visite d'un site, ceux-ci voient votre adresse IP. Il n'y a ni statistiques, ni traceur, ni compte.

Votre liste, vos adresses, vos clés et vos réglages sont chiffrés (AES-256) dans un fichier de votre appareil. Le document [Sécurité et confidentialité](docs/SECURITE.md) explique en détail ce qui est protégé, et ce qui ne l'est pas.

## Serveur domestique ou NAS

Sur un appareil toujours allumé, VigiFuite surveille même quand votre ordinateur est éteint. Pour l'ouvrir depuis vos autres appareils :

1. Installez-le avec [Docker](#docker).
2. Dans le dossier `vigifuite`, copiez `.env.example` sous le nom `.env`, puis renseignez ces deux lignes. La première est un mot de passe d'accès d'au moins 8 caractères. La seconde contient le nom ou l'adresse IP du serveur, tels que vous les tapez dans le navigateur :

   ```sh
   VIGIFUITE_PASSWORD=une longue phrase de passe
   VIGIFUITE_ALLOWED_HOSTS=nas.local,192.168.1.20
   ```

3. Dans `docker-compose.yml`, remplacez `"127.0.0.1:8787:8787"` par `"8787:8787"`.
4. Lancez `docker compose up -d`, puis ouvrez `http://nas.local:8787` depuis un autre appareil. Une fois l'interface ouverte à cette adresse, la partie **Téléphone** des réglages affiche un code à scanner.

N'exposez pas VigiFuite directement sur Internet : la connexion n'est pas chiffrée. Pour un accès à distance, passez par le VPN de votre box, ou par un serveur mandataire (« reverse proxy ») en HTTPS.

## Réglages avancés

Presque tout se règle dans l'interface. Les options ci-dessous servent surtout avec Docker ou sur un serveur. Une valeur définie ici l'emporte sur l'interface.

| Variable | Rôle |
| --- | --- |
| `VIGIFUITE_PASSWORD` | Mot de passe d'accès à l'interface, 8 caractères au moins |
| `VIGIFUITE_ALLOWED_HOSTS` | Autres noms ou adresses sous lesquels ouvrir l'interface, séparés par des virgules |
| `VIGIFUITE_PASSPHRASE` | Phrase secrète qui chiffre vos données à la place du fichier de clé. **Si vous la perdez, vos données sont irrécupérables** |
| `VIGIFUITE_HIBP_KEY` | Clé Have I Been Pwned |
| `VIGIFUITE_DISCORD_WEBHOOK`, `VIGIFUITE_SLACK_WEBHOOK` | Adresse du webhook |
| `VIGIFUITE_TELEGRAM_TOKEN`, `VIGIFUITE_TELEGRAM_CHAT_ID` | Jeton du bot et identifiant de la conversation |
| `VIGIFUITE_SMTP_HOST`, `_PORT`, `_USER`, `_PASSWORD`, `_FROM`, `_TO` | Envoi par e-mail |
| `VIGIFUITE_DATA` ou `--data` | Dossier de données |
| `VIGIFUITE_PORT` ou `--port` | Port de l'interface, 8787 d'origine |
| `VIGIFUITE_HOST` ou `--host` | Adresse d'écoute, `127.0.0.1` d'origine. Toute autre exige un mot de passe d'accès |
| `VIGIFUITE_KEY_FILE` | Emplacement du fichier de clé, par exemple sur une clé USB |
| `VIGIFUITE_NO_BROWSER` ou `--no-browser` | `1` pour ne pas ouvrir le navigateur au lancement |
| `VIGIFUITE_VERBOSE` ou `--verbose` | `1` pour un journal détaillé |

Les secrets peuvent aussi être lus dans un fichier, comme les « secrets » de Docker : ajoutez `_FILE` au nom de la variable, par exemple `VIGIFUITE_HIBP_KEY_FILE=/run/secrets/hibp`.

## Mettre à jour, déplacer, désinstaller

**Mettre à jour.** VigiFuite ne se met pas à jour seul. Pour être averti d'une nouvelle version, cliquez sur **Watch**, **Custom**, puis **Releases** en haut de [la page du projet](https://github.com/Gregory06000/SkillFinder). Vos données sont conservées.

- Windows et macOS : dans **Réglages**, partie **Application**, cliquez sur **Arrêter VigiFuite**, remplacez l'ancien fichier par le nouveau et ouvrez-le.
- Linux : arrêtez VigiFuite de la même façon, puis relancez `installer.sh` depuis la nouvelle archive.
- Docker : `git pull`, puis `docker compose up -d --build`.

**Changer d'ordinateur.** Exportez votre liste au format JSON avec vos adresses e-mail, puis importez-la sur le nouvel appareil. Supprimez ensuite ce fichier, qui n'est pas chiffré. Ne copiez pas le dossier de données : sous Windows, il est illisible sur un autre ordinateur.

**Désinstaller.**

1. Dans **Réglages**, partie **Application**, désactivez le lancement au démarrage, puis arrêtez VigiFuite.
2. Supprimez le programme. Sous Linux, lancez `installer.sh --retirer`. Avec Docker, `docker compose down --volumes` efface aussi vos données.
3. Supprimez le dossier de données :
   - Windows : `%AppData%\VigiFuite`
   - macOS : `~/Library/Application Support/VigiFuite`
   - Linux : `~/.config/VigiFuite`

## Dépannage

<details>
<summary><strong>Windows bloque VigiFuite sans proposer de continuer</strong></summary>

Sur certains PC sous Windows 11, la protection « Smart App Control » refuse tout programme sans certificat, et Microsoft [ne prévoit pas d'exception](https://support.microsoft.com/fr-fr/windows/security/threat-malware-protection/smart-app-control-frequently-asked-questions). Ne la désactivez pas pour VigiFuite : utilisez plutôt [Docker](#docker).

</details>

<details>
<summary><strong>Je ne reçois pas de notification sur mon ordinateur</strong></summary>

- Dans **Réglages**, partie **Notifications**, cliquez sur **Envoyer un essai**.
- Windows : elles s'affichent au nom de « Windows PowerShell ». Vérifiez que ses notifications sont autorisées et que le mode « Ne pas déranger » est désactivé.
- macOS : elles s'affichent au nom de « Éditeur de script ». Autorisez-les dans **Réglages Système**, **Notifications**.
- Linux : il faut la commande `notify-send`, fournie par le paquet `libnotify-bin` sous Debian et Ubuntu.
- Docker : seules les notifications du navigateur sont possibles, tant que la page reste ouverte. Préférez Telegram, Discord, Slack ou l'e-mail.

</details>

<details>
<summary><strong>La page ne s'ouvre pas sur mon téléphone</strong></summary>

- Le téléphone doit utiliser le Wi-Fi de la même box que l'ordinateur, et non ses données mobiles ou un réseau « invité ». Coupez les VPN des deux appareils.
- L'ordinateur doit être allumé et sorti de veille, avec VigiFuite lancé.
- Si le navigateur du téléphone demande l'accès au réseau local, acceptez.
- Si la page s'ouvrait avant, l'adresse de l'ordinateur a pu changer : scannez de nouveau le code dans **Réglages**, partie **Téléphone**. Pour l'éviter, attribuez une adresse fixe à l'ordinateur dans les réglages de votre box (« bail DHCP statique »).

Si rien n'y fait, le pare-feu de l'ordinateur bloque sans doute la connexion :

- Windows : dans **Sécurité Windows**, ouvrez **Pare-feu et protection du réseau**, puis **Autoriser une application via le pare-feu**, et cochez VigiFuite ([aide de Microsoft](https://support.microsoft.com/fr-FR/Windows/Security/Firewall/risks-of-allowing-apps-through-windows-firewall)). Dans **Paramètres**, **Réseau et Internet**, votre réseau doit être de type **Réseau privé** ([aide de Microsoft](https://support.microsoft.com/fr-fr/windows/experience/connectivity-networking/essential-network-settings-and-tasks-in-windows)).
- macOS : dans **Réglages Système**, ouvrez **Réseau**, puis **Coupe-feu**. S'il est activé, cliquez sur **Options** et autorisez les connexions vers VigiFuite.
- Linux : autorisez le port affiché dans l'adresse, par exemple avec `sudo ufw allow from 192.168.0.0/16 to any port 8800 proto tcp`.

</details>

<details>
<summary><strong>« Aucune nouvelle des sources »</strong></summary>

Aucune source n'a répondu depuis plus de 24 heures. Vérifiez votre connexion, puis regardez la cause affichée sous chaque source, dans **Réglages**. Si une seule source est en panne, les autres prennent le relais et VigiFuite réessaie de lui-même.

Pour un diagnostic complet, lancez `vigifuite sources` dans un terminal, ou `docker compose exec vigifuite /vigifuite sources` avec Docker. Si une source « ne contient aucune entrée reconnue », son format a changé : signalez-le dans [les tickets du projet](https://github.com/Gregory06000/SkillFinder/issues).

</details>

<details>
<summary><strong>« VigiFuite n'a pas pu suivre… »</strong></summary>

Certaines sources ne publient que leurs dernières fuites. Après une longue absence, celles du milieu ont pu disparaître avant d'être lues. Ouvrez le lien proposé pour parcourir la liste vous-même. Pour l'éviter, lancez VigiFuite au démarrage de l'ordinateur, ou installez-le sur un [appareil toujours allumé](#serveur-domestique-ou-nas).

</details>

<details>
<summary><strong>« Accès refusé : ce nom d'hôte n'est pas autorisé »</strong></summary>

Vous ouvrez depuis un autre appareil un VigiFuite installé avec Docker ou sur un serveur. Suivez la partie [Serveur domestique ou NAS](#serveur-domestique-ou-nas) et vérifiez que `VIGIFUITE_ALLOWED_HOSTS` contient exactement le nom tapé dans le navigateur.

</details>

<details>
<summary><strong>Le port 8787 est déjà pris</strong></summary>

VigiFuite essaie de lui-même les neuf ports suivants. Pour en imposer un autre, lancez-le avec `--port 9000`. Avec Docker, remplacez `127.0.0.1:8787:8787` par `127.0.0.1:9000:8787` dans `docker-compose.yml`.

</details>

<details>
<summary><strong>« Le coffre ne peut pas être déchiffré »</strong></summary>

Le fichier `coffre.cle` a été perdu ou remplacé, ou la phrase secrète n'est pas la bonne. Sans eux, vos données ne peuvent pas être lues, même par les auteurs de VigiFuite. Remettez l'ancien fichier en place, ou supprimez le dossier de données pour repartir de zéro et réimportez votre dernier export.

</details>

<details>
<summary><strong>Une alerte me semble fausse</strong></summary>

VigiFuite rapproche les fuites de vos services par leur site ou, à défaut, par leur nom. Deux entreprises du même nom peuvent être confondues. Ouvrez la source depuis l'alerte pour vérifier, puis cliquez sur **Je ne suis pas concerné**. Ajouter le site du service, dans sa page, limite ces erreurs.

</details>

Le journal de VigiFuite se télécharge dans **Réglages**, partie **Application**. Il ne contient ni vos adresses e-mail, ni vos clés, ni le nom de vos services : vous pouvez le joindre à un signalement.

## Partager VigiFuite

- **À un proche** : envoyez-lui le lien vers cette page. Sous Windows, le programme tient dans un seul fichier de moins de 10 Mo, qui fonctionne aussi depuis une clé USB.
- **Avec votre liste** : joignez [un export](#importer-sauvegarder-ou-partager-votre-liste) sans adresses e-mail.
- **Votre propre version** : copiez ce projet (« fork »), modifiez-le et publiez-le. La licence MIT le permet, même pour un usage commercial, à condition de conserver son texte. Certaines sources réservent toutefois leurs articles à un usage personnel : vérifiez [leurs conditions](docs/ARCHITECTURE.md#les-sources-et-leurs-conditions). Le guide [Contribuer](CONTRIBUTING.md) explique comment lancer le projet, ajouter une source et publier une version.

## Remerciements et licences

VigiFuite existe grâce au travail de ces projets :

- les fuites viennent de [Have I Been Pwned](https://haveibeenpwned.com) (licence [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/deed.fr)), [XposedOrNot](https://xposedornot.com) et des sites cités plus haut ;
- les liens d'action viennent de [JustDeleteMe](https://github.com/jdm-contrib/jdm), [2FA Directory](https://github.com/2factorauth/twofactorauth) et [Apple Password Manager Resources](https://github.com/apple/password-manager-resources) (licence MIT), complétés par les pages d'aide officielles de services français ;
- la police [Atkinson Hyperlegible Next](https://www.brailleinstitute.org/freefont/) est conçue par le Braille Institute pour les personnes malvoyantes (licence OFL).

VigiFuite est indépendant de ces projets et des services qu'il surveille. Les textes complets figurent dans [web/licences.txt](web/licences.txt).
