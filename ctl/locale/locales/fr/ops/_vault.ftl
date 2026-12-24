### lysctl vault

vault-summary = Le coffre Bitwarden
vault-service = le coffre
vault-now = maintenant
vault-the-vault = Le coffre
vault-locked = verrouillé
vault-label-items = Éléments
vault-label-synced = Synchronisé
vault-label-syncing = Synchronisation
vault-label-error = Erreur
vault-label-username = Nom d’utilisateur
vault-label-fields = Champs
vault-error-no-field = { $name } n’a aucun champ à afficher
vault-error-no-item = aucun élément ne s’appelle { $name }
vault-error-several-items =
    { $count ->
       *[other] { $count } éléments s’appellent { $name } ; désignez-en un par son ID
    }
vault-error-reprompt = donnez le mot de passe principal

## status
vault-status = Indiquer si le coffre est ouvert, et pour quel compte

## list
vault-list = Lister les éléments du coffre, sans leur contenu
vault-list-query = Seulement ceux qui ont ces mots dans le nom, le nom d’utilisateur, le dossier ou les adresses
vault-list-empty = Aucun élément trouvé.

## get
vault-get = Afficher un champ d’un élément
vault-get-help = Sans FIELD, c’est le premier champ de l’élément, le mot de passe pour un identifiant.
vault-get-item = Le nom ou l’ID d’un élément, tels que list les affiche
vault-get-field = Ce qu’il faut en afficher
vault-get-password = Le mot de passe principal, pour un élément qui le demande
vault-get-example-1 = afficher le code de cet instant
vault-get-example-2 = demander le mot de passe principal, dont un élément protégé a besoin

## lock
vault-lock = Verrouiller le coffre

## sync
vault-sync = Récupérer à nouveau le coffre ouvert depuis son serveur
