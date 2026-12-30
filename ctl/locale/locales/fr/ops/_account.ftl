### lysctl account

account-summary = Les comptes du courrier, des calendriers et des contacts
account-service = le service des comptes
account-label-provider = Fournisseur
account-label-services = Utilisé pour
account-label-imap = Serveur entrant
account-label-smtp = Serveur sortant
account-label-caldav = Calendriers
account-label-carddav = Contacts
account-label-synced = Dernière synchronisation
account-label-client = Identifiant client
account-label-guide = Guide
account-param-service = Le service
account-param-password = Le mot de passe du compte
account-empty = Aucun compte n’est configuré.

## list
account-list = Lister les comptes et l’état de leurs services

## show
account-show = Afficher un compte avec ses serveurs

## add
account-add = Ajouter un compte à partir de son adresse
account-add-help = Ses serveurs sont recherchés, et seuls ceux qui ne sont pas trouvés doivent être indiqués. Un compte Google ou Microsoft 365 n’a pas besoin de mot de passe : connectez-vous ensuite avec sign-in.
account-add-example = configurer le courrier et les calendriers et demander le mot de passe
account-add-address = L’adresse de courrier
account-add-name = Comment appeler le compte, son adresse si rien n’est indiqué
account-add-person = Votre nom, tel que vos destinataires le voient
account-add-service = À quoi sert le compte, autant de fois que nécessaire ; le courrier si rien n’est indiqué
account-add-mail-server = Le serveur { $protocol }, sous la forme HÔTE ou HÔTE:PORT ; le port de STARTTLS le choisit
account-add-dav-server = L’adresse https du serveur { $protocol }
account-add-username = Le nom d’utilisateur sur les serveurs, l’adresse si rien n’est indiqué
account-added = ajouté
account-added-sign-in = ajouté ; sign-in s’y connecte
account-error-no-server = aucun serveur { $protocol } n’a été trouvé pour { $address } ; indiquez-le avec { $flag }
account-error-no-password = ce compte a besoin de son mot de passe : { $flag }
account-error-bad-server = { $value } n’est ni HÔTE ni HÔTE:PORT
account-error-bad-name = { $name } n’a ni lettre de a à z ni chiffre
account-error-taken = il y a déjà un compte dont l’identifiant est { $name }

## remove
account-remove = Oublier un compte avec ses mots de passe et sa connexion
account-remove-confirm = Oublier le compte { $name } avec ses mots de passe ?
account-removed = oublié

## use
account-use = Activer ou désactiver un service d’un compte
account-use-help = Un serveur qui manque pour cela est recherché. Si la connexion n’autorise pas encore le service, le prochain sign-in le demande.
account-use-state = Si le compte sert à cela

## password
account-password = Changer le mot de passe d’un compte
account-password-service = Seulement pour ce service, qui a alors son propre mot de passe
account-password-kept = mot de passe enregistré

## sign-in
account-sign-in = Commencer à se connecter à un compte dans un navigateur
account-sign-in-help = La commande affiche l’adresse de la page où se connecter. Les services du compte se connectent une fois cela fait là-bas ; list affiche leur état.

## sync
account-sync = Synchroniser un compte maintenant
account-sync-help = La commande rend la main dès que les services du compte ont commencé à chercher, pas une fois qu’ils ont fini ; list affiche leur état.
account-syncing = recherche des changements

## clients
account-clients = Lister les clients OAuth par lesquels les comptes se connectent
account-clients-empty = Aucun fournisseur ne se connecte ainsi.

## set-client
account-set-client = Définir le client OAuth d’un fournisseur
account-set-client-help = lys n’a pas de client à lui. clients affiche le guide pour en obtenir un.
account-set-client-provider = Le fournisseur, tel que clients l’affiche
account-set-client-id = L’identifiant client
account-set-client-secret = Le secret client, si le fournisseur en donne un

## watch
account-watch = Afficher les comptes et leur état, maintenant et quand cela change
