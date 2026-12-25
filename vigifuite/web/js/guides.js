// Mini-fiches pratiques. Les numéros, délais et adresses proviennent des sites
// officiels cités dans chaque fiche (vérifiés en décembre 2026).

const FUITE = 'https://www.cybermalveillance.gouv.fr/tous-nos-contenus/fiches-reflexes/que-faire-en-cas-de-fuite-de-donnees-personnelles';
const CYBER17 = { label: '17Cyber, l’assistance gratuite de l’État, 24 h/24', url: 'https://17cyber.gouv.fr' };

export const GUIDES = [
  {
    id: 'fuite',
    icon: 'megaphone',
    title: 'On m’annonce une fuite de données',
    summary: 'Une entreprise vous écrit, ou VigiFuite vous alerte. Par quoi commencer ?',
    steps: [
      ['Vérifiez que le message est vrai', 'Les escrocs profitent des fuites pour envoyer de fausses alertes. Ne cliquez pas sur le lien reçu : ouvrez vous-même le site de l’entreprise.'],
      ['Regardez quelles données ont fuité', 'Un mot de passe se change, une carte bancaire se bloque. Pour une adresse ou un numéro de téléphone, il faut surtout se méfier des messages à venir.'],
      ['Changez le mot de passe', 'Sur le site touché, puis partout où vous utilisiez le même.'],
      ['Gardez le message d’information', 'Il servira de preuve si vos données sont utilisées contre vous.'],
      ['Faites valoir vos droits', 'L’entreprise doit vous prévenir quand la fuite présente un risque élevé pour vous. Si elle ne répond pas à vos questions, vous pouvez saisir la CNIL.'],
    ],
    links: [
      { label: 'Que faire en cas de fuite de données ? (Cybermalveillance)', url: FUITE },
      { label: 'Vos droits après une fuite (CNIL)', url: 'https://www.cnil.fr/fr/violations-de-donnees-personnelles-cas-indemnite' },
    ],
  },
  {
    id: 'compte-pirate',
    icon: 'person',
    title: 'Mon compte est piraté',
    summary: 'Connexion impossible, messages envoyés sans vous, achats inconnus : reprenez la main.',
    steps: [
      ['Reprenez l’accès', 'Utilisez « Mot de passe oublié » sur le site officiel. Si cela ne marche pas, signalez le piratage au service concerné.'],
      ['Changez le mot de passe', 'Sur ce compte et partout où vous l’utilisiez aussi, en commençant par votre boîte e-mail.'],
      ['Vérifiez l’adresse et le numéro de secours', 'Le pirate a pu ajouter les siens. Faites une capture d’écran, puis supprimez ceux que vous ne connaissez pas.'],
      ['Déconnectez les autres appareils', 'Cherchez « Appareils connectés » ou « Sessions » dans les paramètres du compte.'],
      ['Activez la double authentification', 'Le pirate ne pourra plus revenir avec votre seul mot de passe.'],
      ['Prévenez vos proches, et votre banque si besoin', 'Vos contacts peuvent recevoir de faux messages en votre nom. Contactez votre banque si une carte est enregistrée sur ce compte.'],
      ['Portez plainte s’il y a un préjudice', 'Au commissariat, à la gendarmerie ou en ligne, avec vos captures d’écran.'],
    ],
    links: [
      CYBER17,
      { label: 'Piratage de compte, que faire ? (Cybermalveillance)', url: 'https://www.cybermalveillance.gouv.fr/tous-nos-contenus/fiches-reflexes/piratage-de-compte' },
    ],
  },
  {
    id: 'mots-de-passe',
    icon: 'key',
    title: 'Choisir de bons mots de passe',
    summary: 'Un mot de passe différent par site, sans avoir à tous les retenir.',
    steps: [
      ['Un mot de passe différent pour chaque site', 'C’est la règle la plus importante. Une fuite chez l’un n’ouvrira pas la porte des autres.'],
      ['Long avant tout', 'La CNIL recommande au moins 12 caractères avec majuscules, minuscules, chiffres et signes, ou une phrase d’au moins 7 mots.'],
      ['Laissez un gestionnaire les retenir', 'Celui de votre navigateur ou de votre téléphone convient très bien. Il crée des mots de passe solides et les remplit à votre place.'],
      ['Commencez par votre boîte e-mail', 'Elle permet de réinitialiser tous vos autres comptes. Viennent ensuite la banque, les impôts et les sites où une carte est enregistrée.'],
      ['Ne le changez pas sans raison', 'Un bon mot de passe peut servir longtemps. Changez-le après une fuite, ou au moindre doute.'],
    ],
    tool: true,
    links: [{ label: 'Les conseils de la CNIL pour un bon mot de passe', url: 'https://www.cnil.fr/fr/les-conseils-de-la-cnil-pour-un-bon-mot-de-passe' }],
  },
  {
    id: 'double-authentification',
    icon: 'shield',
    title: 'Activer la double authentification',
    summary: 'Un code en plus du mot de passe. Le pirate qui connaît ce dernier reste dehors.',
    steps: [
      ['Commencez par les comptes importants', 'Boîte e-mail, banque, réseaux sociaux, sites d’achat.'],
      ['Cherchez « Sécurité » dans les paramètres', 'L’option s’appelle aussi « validation en deux étapes » ou « 2FA ». VigiFuite vous donne le lien quand il est connu.'],
      ['Préférez une application ou une clé', 'Une application d’authentification, une clé de sécurité ou une clé d’accès (passkey) protège mieux qu’un SMS. Le SMS reste bien meilleur que rien.'],
      ['Gardez les codes de secours', 'Imprimez-les ou notez-les sur papier. Ils servent si vous perdez votre téléphone.'],
      ['Ne donnez jamais un code', 'Ni par téléphone, ni par message. Votre banque ou un service client ne vous le demandera pas.'],
    ],
    links: [],
  },
  {
    id: 'hameconnage',
    icon: 'mail',
    title: 'Reconnaître un message frauduleux',
    summary: 'Après une fuite, les escrocs connaissent votre nom, votre adresse ou votre opérateur.',
    steps: [
      ['Méfiez-vous de l’urgence', 'Colis bloqué, compte suspendu, amende impayée : on vous presse pour vous empêcher de réfléchir.'],
      ['Ne passez pas par le lien reçu', 'Tapez vous-même l’adresse du site, ou ouvrez son application.'],
      ['Au téléphone, raccrochez et rappelez', 'Composez le numéro inscrit sur votre carte bancaire ou votre contrat. Celui qui s’affiche peut être falsifié.'],
      ['Signalez-le', 'Transférez les SMS au 33700. Signalez les e-mails sur Signal Spam.'],
      ['Vous avez cliqué ou répondu ?', 'Changez le mot de passe communiqué. Si vous avez donné des informations bancaires, appelez votre banque tout de suite.'],
    ],
    links: [
      { label: 'Info Escroqueries : 0 805 805 817 (gratuit, en semaine de 9 h à 18 h 30)', url: 'tel:0805805817' },
      { label: 'Que faire face à l’hameçonnage ? (Cybermalveillance)', url: 'https://www.cybermalveillance.gouv.fr/tous-nos-contenus/fiches-reflexes/hameconnage-phishing' },
    ],
  },
  {
    id: 'banque',
    icon: 'card',
    title: 'Ma carte ou mon IBAN a fuité',
    summary: 'Bloquer la carte, surveiller les prélèvements et se faire rembourser.',
    steps: [
      ['Carte bancaire : faites opposition', 'Dans l’application de votre banque, ou au 0 892 705 705 (24 h/24, 7 j/7, appel surtaxé).'],
      ['IBAN seul : pas de panique', 'Il ne permet pas de vider un compte, mais un escroc peut s’en servir pour un prélèvement. Regardez vos relevés pendant plusieurs mois.'],
      ['Contestez ce que vous n’avez pas autorisé', 'Signalez-le à votre banque dès que possible, au plus tard 13 mois après le débit. Elle doit vous rembourser.'],
      ['Signalez la fraude à la carte', 'Le service en ligne Perceval permet de la déclarer à la gendarmerie si vous avez toujours votre carte.'],
      ['Ne validez rien « pour annuler »', 'Un faux conseiller vous demandera de confirmer une opération pour la bloquer. C’est toujours une arnaque.'],
    ],
    links: [
      { label: 'Serveur interbancaire d’opposition : 0 892 705 705', url: 'tel:0892705705' },
      { label: 'Fraude à la carte bancaire (Service-public)', url: 'https://www.service-public.gouv.fr/particuliers/vosdroits/F35460' },
      { label: 'S’opposer à un prélèvement (DGCCRF)', url: 'https://www.economie.gouv.fr/dgccrf/les-fiches-pratiques/prelevements-bancaires-comment-vous-opposer-des-prelevements-indus' },
    ],
  },
  {
    id: 'identite',
    icon: 'identity',
    title: 'Mes papiers d’identité ont fuité',
    summary: 'Repérer une usurpation d’identité et réagir vite.',
    steps: [
      ['Surveillez les signes', 'Un crédit refusé sans raison, une amende, une facture ou un abonnement que vous ne connaissez pas.'],
      ['Vérifiez les comptes ouverts à votre nom', 'Le fichier Ficoba les recense. Demandez-le depuis la messagerie de votre espace impots.gouv.fr.'],
      ['Vérifiez les incidents de paiement', 'La Banque de France vous dit si vous figurez dans ses fichiers, en ligne ou au 3414.'],
      ['Portez plainte au premier abus', 'Elle est indispensable pour contester les dettes et les amendes. Déposez-en une pour chaque fait.'],
      ['Ajoutez un filigrane à vos copies', 'Avant d’envoyer une pièce d’identité, écrivez dessus le destinataire, la date et l’usage prévu.'],
    ],
    links: [
      { label: 'Usurpation d’identité, que faire ? (Cybermalveillance)', url: 'https://www.cybermalveillance.gouv.fr/tous-nos-contenus/fiches-reflexes/usurpation-identite-que-faire' },
      { label: 'Agir face à l’usurpation d’identité (Banque de France)', url: 'https://www.banque-france.fr/fr/a-votre-service/particuliers/agir-usurpation-identite' },
    ],
  },
  {
    id: 'appareil-infecte',
    icon: 'device',
    title: 'Mon appareil est infecté ou bloqué',
    summary: 'Logiciel espion, virus ou demande de rançon.',
    steps: [
      ['Coupez Internet', 'Débranchez le câble réseau ou désactivez le Wi-Fi, pour stopper l’attaque.'],
      ['Ne payez pas de rançon', 'Rien ne garantit que vous récupérerez vos fichiers, et vous encouragez les pirates.'],
      ['Gardez des preuves', 'Photographiez l’écran et les messages affichés. Portez plainte avant de réinstaller l’appareil.'],
      ['Lancez une analyse antivirus complète', 'Mettez l’antivirus à jour avant de commencer. En cas de doute, faites-vous aider ou réinstallez le système.'],
      ['Changez vos mots de passe ensuite', 'Depuis un autre appareil, ou une fois celui-ci nettoyé. Sinon les nouveaux seront volés aussi.'],
    ],
    links: [
      CYBER17,
      { label: 'Aide aux victimes : 116 006 (gratuit)', url: 'tel:116006' },
      { label: 'Rançongiciel, que faire ? (Cybermalveillance)', url: 'https://www.cybermalveillance.gouv.fr/tous-nos-contenus/fiches-reflexes/rancongiciel-ransomware-particuliers' },
    ],
  },
];

export const guide = (id) => GUIDES.find((g) => g.id === id);
