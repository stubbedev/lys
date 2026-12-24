### lysctl secret

secret-summary = Les mots de passe et les clés du trousseau
secret-service = le trousseau
secret-locked = verrouillé
secret-unlocked = déverrouillé
secret-kept = enregistré
secret-deleted = supprimé
secret-label-label = Libellé
secret-label-attributes = Attributs
secret-label-secrets = Secrets
secret-param-item = Le libellé ou le chemin d’un secret, tels que list les affiche
secret-error-no-collection = aucune collection ne s’appelle { $name }
secret-error-no-secret = aucun secret ne s’appelle { $name }
secret-error-several-secrets =
    { $count ->
       *[other] { $count } secrets s’appellent { $name } ; désignez-en un par son chemin
    }
secret-error-not-text = le secret n’est pas du texte, et JSON ne peut contenir que du texte
secret-error-not-attribute = { $name } n’est pas de la forme NAME=VALUE
secret-error-not-path = { $name } n’est pas un chemin du trousseau
secret-error-empty-label = le libellé est vide

## list
secret-list = Lister les secrets, sans leur contenu
secret-list-help = Des secrets d’une collection verrouillée, seul le chemin apparaît.
secret-list-query = Seulement ceux dont le libellé, le chemin ou les attributs contiennent ceci
secret-list-collection = Seulement ceux d’une collection, désignée par son libellé ou son chemin
secret-list-empty = Aucun secret n’a été trouvé dans les collections déverrouillées.

## get
secret-get = Afficher le contenu d’un secret
secret-get-help = Un trousseau verrouillé est d’abord déverrouillé, ce qui demande son mot de passe.

## set
secret-set = Enregistrer un secret dans le trousseau
secret-set-help = Un secret aux mêmes attributs est remplacé. Sans attribut, c’est le libellé qui distingue les secrets.
secret-set-label = Le nom à donner au secret
secret-set-value = Ce qu’il contient
secret-set-attribute = Un NAME=VALUE permettant de le retrouver, autant de fois que nécessaire
secret-set-example-1 = demander le mot de passe et l’enregistrer
secret-set-example-2 = l’enregistrer là où les programmes cherchent cet attribut

## remove
secret-remove = Supprimer un secret du trousseau
secret-remove-confirm = Supprimer définitivement le secret { $name } ?

## collections
secret-collections = Lister les collections qui contiennent les secrets
secret-collections-empty = Il n’y a aucune collection.
