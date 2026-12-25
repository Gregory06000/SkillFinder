# Contribuer à VigiFuite

Merci de votre aide ! Un lien mort, un service français oublié ou une phrase peu claire sont aussi utiles qu'une nouvelle fonction. Pour signaler un problème, [ouvrez un ticket](https://github.com/Gregory06000/SkillFinder/issues). Pour une faille, suivez [Signaler une faille](docs/SECURITE.md#signaler-une-faille).

- [Lancer le projet](#lancer-le-projet)
- [Tester](#tester)
- [Corriger ou ajouter un lien](#corriger-ou-ajouter-un-lien)
- [Ajouter une source de fuites](#ajouter-une-source-de-fuites)
- [Construire les téléchargements](#construire-les-téléchargements)
- [Publier une version](#publier-une-version)
- [Règles du projet](#règles-du-projet)

## Lancer le projet

Il faut seulement [Go](https://go.dev/dl/) 1.25 ou plus récent. Il n'y a aucune dépendance à installer.

```sh
git clone https://github.com/Gregory06000/SkillFinder.git
cd SkillFinder/vigifuite
go run . --data data
```

L'option `--data data` range vos données d'essai à part, dans un dossier ignoré par Git.

Pour modifier l'interface sans recompiler, faites lire ses fichiers directement sur le disque, puis rechargez la page à chaque changement :

```sh
VIGIFUITE_WEB=web go run . --data data
```

Le document [Architecture](docs/ARCHITECTURE.md) décrit le rôle de chaque dossier.

## Tester

```sh
gofmt -l .                          # ne doit rien afficher
go vet ./...
go test ./...
node --test web/test/*.test.mjs     # interface ; demande Node.js 20 ou plus récent
```

Les tests n'utilisent pas Internet. Deux commandes, elles, interrogent les vrais sites :

```sh
go run . sources              # chaque source répond-elle dans le format attendu ?
go run ./tools/checklinks     # les sites et les liens français existent-ils toujours ?
```

Sur GitHub, les tests s'exécutent sous Windows, macOS et Linux à chaque modification. Les deux dernières commandes sont lancées chaque lundi. GitHub suspend cette tâche après 60 jours sans activité dans le dépôt : il propose alors de la réactiver.

## Corriger ou ajouter un lien

La plupart des liens viennent de projets ouverts à tous. **Corrigez-les à la source** : tous leurs utilisateurs en profiteront.

- suppression de compte : [JustDeleteMe](https://github.com/jdm-contrib/jdm) ;
- double authentification : [2FA Directory](https://github.com/2factorauth/twofactorauth) ;
- changement de mot de passe : [Apple Password Manager Resources](https://github.com/apple/password-manager-resources).

Les services français absents de ces bases, ou à qui il y manque un lien, se trouvent dans `tools/gencatalog/complement_fr.json`, à raison d'une ligne par service :

```json
{"n": "Exemple", "d": ["exemple.fr"], "a": ["Ancien nom"], "p": "https://www.exemple.fr/mot-de-passe", "t": {"m": ["totp", "sms"], "u": "https://www.exemple.fr/2fa"}}
```

| Champ | Contenu |
| --- | --- |
| `n`, `d` | Nom et domaines, le principal en premier |
| `a` | Autres noms, facultatif |
| `p` | Page pour changer le mot de passe, facultative |
| `t` | Double authentification, facultative : méthodes (`m`) et page (`u`). Méthodes possibles : `sms`, `call`, `email`, `totp`, `u2f`, `custom-software`, `custom-hardware` |
| `x` | Suppression du compte, facultative : page (`u`), difficulté (`f` : `easy`, `medium`, `hard`, `limited` ou `impossible`), précision en une phrase (`t`) et adresse où la demander (`e`) |

N'ajoutez que des pages **du site officiel**, ouvertes et vérifiées par vous-même. Lancez ensuite `go run ./tools/checklinks`, puis reconstruisez le catalogue :

```sh
git clone --depth 1 https://github.com/jdm-contrib/jdm /tmp/jdm
git clone --depth 1 https://github.com/2factorauth/twofactorauth /tmp/2fa
git clone --depth 1 https://github.com/apple/password-manager-resources /tmp/apple
go run ./tools/gencatalog -jdm /tmp/jdm -tfa /tmp/2fa -apple /tmp/apple
```

Cette même commande met à jour les autres liens. Lancez-la avant chaque version.

## Ajouter une source de fuites

Une source doit être **légale, publique et fiable**. Elle doit publier une liste complète : n'ajoutez jamais une source qu'il faudrait interroger service par service, car elle apprendrait ce que l'utilisateur surveille.

**Lisez d'abord ses conditions d'utilisation.** Un flux RSS public n'est pas toujours libre : certains sites interdisent d'en tirer des alertes automatiques. Sans autorisation claire, écrivez à l'auteur. Notez ensuite ce que la source permet dans [le tableau des sources](docs/ARCHITECTURE.md#les-sources-et-leurs-conditions).

1. Pour un flux RSS ou Atom, ajoutez une entrée à la liste de `internal/sources/sources.go`, avec `load: loadFeed`. Si le site donne accès à ses pages précédentes (`?paged=2`, comme WordPress), indiquez dans `Pages` combien en relire après une absence.
2. Pour une API, inspirez-vous de `internal/sources/xon.go`.
3. Ajoutez un exemple de réponse aux tests, dans `internal/sources/sources_test.go`.
4. Vérifiez le résultat avec `go run . sources`.

La valeur `Kind` indique comment lire les titres : `KindDatabase` pour une base structurée, `KindTracker` pour un observatoire dont chaque article annonce une fuite, `KindPress` pour un site d'actualité.

## Construire les téléchargements

```sh
packaging/construire.sh 1.0.0
```

Les fichiers sont créés dans `dist/`. Il faut Bash : sous Windows, utilisez [Git Bash](https://gitforwindows.org) ou WSL. L'application macOS n'est produite que sur un Mac, car elle demande les outils d'Apple.

Pour un simple exécutable destiné à votre propre ordinateur, `go build` suffit.

## Publier une version

Réservé aux responsables du projet :

1. Mettez à jour le [catalogue de liens](#corriger-ou-ajouter-un-lien), puis vérifiez que les tests et les sources passent sur GitHub.
2. Envoyez une étiquette au format `vigifuite-v1.0.0` :

   ```sh
   git tag vigifuite-v1.0.0
   git push origin vigifuite-v1.0.0
   ```

3. GitHub construit les fichiers et l'image Docker, puis publie la version. Relisez les notes de version, créées automatiquement. Faute de Mac disponible, GitHub annule parfois le travail au bout d'un quart d'heure : relancez-le avec **Re-run failed jobs**.
4. La première fois, l'image Docker est privée. Dans les paramètres du paquet `vigifuite`, ouvrez **Change visibility** et choisissez **Public** ([aide de GitHub](https://docs.github.com/fr/packages/learn-github-packages/configuring-a-packages-access-control-and-visibility)). Ce choix est définitif.

Une étiquette comme `vigifuite-v1.1.0-rc1` publie une version d'essai, que les liens du README ignorent.

Les liens de téléchargement mènent à la dernière version publiée **dans le dépôt**. Si d'autres projets du dépôt publient aussi des versions, installez VigiFuite dans un dépôt à part. Il suffit d'y copier le contenu de ce dossier et les workflows `.github/workflows/vigifuite-*.yml`, puis d'adapter les adresses et les chemins.

## Règles du projet

- **Rien de personnel ne quitte l'appareil** sans accord explicite. En cas de doute, ne l'envoyez pas.
- **Aucune dépendance** en Go ou en JavaScript sans raison très forte.
- **Ne jamais rassurer à tort.** « Non recensé » n'est pas « inexistant », et « aucune fuite connue » n'est pas « aucun risque ».
- **Une langue simple.** Les textes de l'interface s'adressent à une personne qui n'a jamais entendu parler de « 2FA ».
- **Une interface pour tous.** Elle s'utilise au clavier, avec un lecteur d'écran, sur un téléphone, et la couleur n'est jamais la seule indication.
- **Un test** accompagne chaque correction. Les commentaires, en français, expliquent pourquoi plutôt que comment.
- **Aucune donnée réelle** dans les tests et les captures : ni vraie adresse e-mail, ni entreprise accusée à tort.
