# Sécurité et confidentialité

Ce document explique ce que VigiFuite enregistre, ce qui sort de votre appareil, et ce dont il ne vous protège pas. Pour un résumé, lisez [Votre vie privée](../README.md#votre-vie-privée).

## Ce qui est enregistré

Tout se trouve dans un seul dossier, sur votre appareil ([où le trouver](../README.md#mettre-à-jour-déplacer-désinstaller)).

| Fichier | Contenu | Chiffré |
| --- | --- | --- |
| `coffre.json`, `coffre.json.bak` | Services, adresses e-mail, clés, réglages, alertes et appareils connectés, puis leur copie de secours | Oui |
| `coffre.cle` | La clé du coffre | Sous Windows seulement |
| `cache/` | Les listes publiques de fuites | Non, elles sont publiques |
| `journal.txt`, `journal.txt.ancien` | L'activité de VigiFuite, sans e-mail, ni clé, ni nom de service | Non |
| `adresse.txt`, `verrou` | L'adresse locale de l'interface, et un repère de fonctionnement | Non |

**Effacer toutes mes données**, dans les réglages, vide aussi les copies de secours.

## Comment le coffre est protégé

Le coffre est chiffré avec AES-256-GCM, qui détecte aussi toute modification du fichier. Sa clé vient, au choix :

- **d'un fichier de clé**, créé au hasard au premier lancement. Sous Windows, il est lié à votre compte (DPAPI) : copié ailleurs, il est inutilisable. Sous macOS et Linux, seul votre compte peut le lire (droits `0600`) ;
- **d'une phrase secrète**, définie avec `VIGIFUITE_PASSPHRASE`. La clé en est tirée par PBKDF2-SHA256, avec 600 000 itérations, et n'est écrite nulle part. Ajoutée à un coffre existant, la phrase le rechiffre et supprime l'ancien fichier de clé.

Pour revenir de la phrase secrète au fichier de clé, exportez votre liste, supprimez le dossier de données et réimportez-la.

Les secrets fournis par une variable d'environnement ne sont jamais recopiés dans le coffre. L'interface n'affiche jamais une clé enregistrée.

## Ce qui sort de votre appareil

- **La surveillance ne révèle rien.** VigiFuite télécharge des listes complètes, les mêmes pour tout le monde, puis les compare à la vôtre sur place. Il se présente comme `VigiFuite/<version>`, sans rien qui vous identifie.
- **Un mot de passe testé** reste dans la page. Votre navigateur calcule son empreinte (SHA-1) et n'en transmet que 5 caractères sur 40. Pwned Passwords renvoie toutes les empreintes qui commencent ainsi, et la comparaison se fait chez vous. C'est le *k-anonymat*.
- **Une adresse e-mail** n'est recherchée que si vous fournissez une clé. Avec une offre qui le permet, seuls 6 caractères de son empreinte sont envoyés. Sinon, l'adresse complète n'est envoyée à Have I Been Pwned **qu'avec votre accord explicite**, demandé dans les réglages.
- **Une notification** contient le nom du service, la date, les données touchées et la gravité, jamais votre adresse e-mail. Les messages discrets ne nomment pas le service. Discord, Slack et Telegram peuvent lire ce qui passe par eux.
- **La vérification des liens** ouvre les pages du service concerné, uniquement quand vous cliquez.

Toutes les connexions sont en HTTPS avec vérification du certificat, et l'e-mail n'est jamais envoyé sans chiffrement.

L'import d'un export de gestionnaire de mots de passe est lu dans votre navigateur. Les mots de passe sont écartés avant tout envoi à VigiFuite, et ne sont donc jamais enregistrés.

## Comment l'interface est protégée

- Elle n'écoute que votre appareil (`127.0.0.1`), sauf si vous en décidez autrement. Dans ce cas, un mot de passe d'accès est obligatoire.
- Un site web malveillant ouvert dans le même navigateur ne peut pas la piloter : les requêtes venues d'un autre site sont refusées, de même que tout nom d'hôte non autorisé (protection contre le *DNS rebinding*).
- Une politique de contenu stricte (CSP) interdit tout script extérieur. L'interface ne charge rien sur Internet.
- Après cinq mots de passe d'accès erronés, l'attente entre deux essais augmente, jusqu'à 15 minutes.

### L'accès depuis un téléphone

Il est fermé tant que vous ne l'ouvrez pas dans les réglages. Il a son propre port : l'interface habituelle reste réservée à l'ordinateur.

- **Un mot de passe est toujours demandé.** VigiFuite n'en garde qu'une empreinte, dans le coffre (PBKDF2-SHA256, 600 000 itérations).
- **Internet n'y entre pas.** Seules les adresses d'un réseau local peuvent s'y connecter, même si votre box redirige ce port.
- **Le code à scanner ne contient que l'adresse**, jamais le mot de passe. Il est dessiné sur votre ordinateur, sans service extérieur.
- **Vous pouvez déconnecter tous les appareils** en changeant le mot de passe ou en fermant l'accès. Sinon, chacun reste connecté 30 jours.
- **Ses droits sont réduits.** Depuis le téléphone, on ne peut ni changer ce mot de passe, ni effacer toutes les données, ni arrêter VigiFuite.

## Ce dont VigiFuite ne vous protège pas

- **Un logiciel malveillant ou une personne qui utilise votre session** peut lire vos données, comme celles de tout programme que vous lancez.
- **Les autres comptes d'un ordinateur partagé** peuvent ouvrir `http://127.0.0.1:8787` pendant que VigiFuite fonctionne. Si d'autres personnes y ont une session ouverte en même temps que vous, définissez `VIGIFUITE_PASSWORD`.
- **Sous macOS et Linux, une copie complète du dossier de données** contient la clé à côté du coffre. Si vous le sauvegardez en ligne, utilisez une phrase secrète ou excluez `coffre.cle`. Le chiffrement du disque (FileVault, LUKS) protège en cas de vol de l'ordinateur.
- **Un export** n'est pas chiffré. Conservez-le comme un document privé.
- **Sur un réseau local, la connexion n'est pas chiffrée** (HTTP), depuis un téléphone comme vers un serveur domestique. Quelqu'un qui surveille ce réseau pourrait lire vos données et le mot de passe d'accès. Choisissez-en un qui ne sert nulle part ailleurs, et n'ouvrez jamais cet accès sur un Wi-Fi public. Sur un serveur, passez par un serveur mandataire en HTTPS si vous n'avez pas confiance dans tous les utilisateurs du réseau.
- **Les fuites inconnues.** VigiFuite ne signale que ce que ses sources publient. Une source peut aussi se tromper : la fiabilité de chaque alerte est indiquée.

## Signaler une faille

Ne la décrivez pas dans un ticket public. Dans [l'onglet Security du projet](https://github.com/Gregory06000/SkillFinder/security), cliquez sur **Report a vulnerability** pour écrire en privé aux responsables. Si ce bouton n'apparaît pas, ouvrez un ticket qui demande seulement un moyen de contact.

Précisez la version (en bas des réglages), le système et les étapes pour reproduire le problème.
