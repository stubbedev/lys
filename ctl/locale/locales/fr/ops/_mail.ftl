### lysctl mail

mail-summary = Le courrier des comptes : le lire, le classer et l’envoyer
mail-service = le service de courrier
mail-client-service = le client de courrier
mail-param-account = Le nom, l’adresse ou l’identifiant d’un compte
mail-param-any-account = { mail-param-account } ; tous les comptes s’il n’est pas indiqué
mail-param-message = Le numéro d’un message, tel que list et search l’affichent
mail-param-messages = Les numéros des messages, tels que list et search les affichent
mail-param-unread = Seulement les messages non lus
mail-param-flagged = Seulement les messages suivis
mail-param-attachments = Seulement les messages avec pièces jointes
mail-param-before = Seulement les messages plus anciens que celui-ci, pour reprendre là où une liste s’est arrêtée
mail-param-limit = Combien de messages lister au plus, jusqu’à 500
mail-param-part = La partie d’une pièce jointe, telle que show l’affiche
mail-param-any-part = { mail-param-part } ; toutes les pièces jointes si elle n’est pas indiquée
mail-param-address = Une adresse, seule ou comme dans « Ann <ann@example.org> »
mail-param-attach = Un fichier à joindre, autant de fois que nécessaire
mail-param-text = Ce qu’il faut écrire
mail-param-html = La même chose en page web, pour qui lit le courrier ainsi ; le texte brut reste nécessaire
mail-param-subject = L’objet
mail-param-cc = Une adresse qui reçoit une copie, autant de fois que nécessaire
mail-param-bcc = Une adresse qui reçoit une copie sans que les autres le voient, autant de fois que nécessaire
mail-param-from-identities = L’adresse d’envoi ; la première de identities si elle n’est pas indiquée
mail-param-from-original = L’adresse d’envoi ; celle à laquelle le message est arrivé si elle n’est pas indiquée
mail-param-reply = Le message auquel celui-ci répond, et dont il rejoint la conversation
mail-param-replaces = Le brouillon que celui-ci remplace, supprimé avec ses pièces jointes
mail-param-all = Répondre à tous les destinataires du message
mail-label-id = Identifiant
mail-label-error = Erreur
mail-label-unread = Non lus
mail-label-role = Rôle
mail-label-message = Message
mail-label-from = De
mail-label-to = À
mail-label-cc = Cc
mail-label-bcc = Cci
mail-label-subject = Objet
mail-label-part = Partie
mail-label-attachment = Pièce jointe
mail-no-account = Aucun compte de courrier n’est configuré.
mail-looking = recherche du nouveau courrier
mail-unread = non lu
mail-flagged = suivi
mail-attachments = pièces jointes
mail-saved = enregistré
mail-sent = envoyé
mail-opened = ouvert dans le client de courrier
mail-error-no-account = aucun compte ne s’appelle { $name }
mail-error-several-accounts = { $count ->
   *[other] { $count } comptes s’appellent { $name } ; désignez-en un par son identifiant
}
mail-error-no-account-set-up = aucun compte de courrier n’est configuré
mail-error-which-account = { $count ->
   *[other] il y a { $count } comptes ; désignez celui qui est visé
}
mail-error-no-folder = le compte { $account } n’a pas de dossier nommé { $name }
mail-error-find-message = trouver le message { $message }
mail-error-follow = suivre { $name }
mail-error-no-attachment = le message { $message } n’a pas de pièce jointe { $part }
mail-error-no-attachments = le message { $message } n’a pas de pièces jointes
mail-error-find-folder = trouver le dossier de destination
mail-error-save = enregistrer une pièce jointe
mail-error-save-file = enregistrer la pièce jointe { $file }
mail-error-not-one-address = { $value } n’est pas une seule adresse
mail-error-html-without-text = un message en page web a aussi besoin du texte brut, pour qui lit le courrier ainsi
mail-error-no-identity = aucun compte n’envoie depuis { $address }

## accounts
mail-accounts = Lister les comptes et leur état de connexion

## folders
mail-folders = Lister les dossiers et le nombre de messages non lus de chacun
mail-folders-empty = Il n’y a aucun dossier.

## identities
mail-identities = Lister les adresses depuis lesquelles le courrier est envoyé
mail-identities-empty = Aucun compte n’envoie de courrier.

## sync
mail-sync = Chercher du nouveau courrier maintenant
mail-sync-help = La commande rend la main dès que les comptes ont commencé à chercher, pas une fois le courrier arrivé.

## sign-in
mail-sign-in = Commencer à se connecter à un compte dans un navigateur
mail-sign-in-help = La commande affiche l’adresse de la page où se connecter. Le compte se connecte une fois cela fait là-bas ; accounts affiche son état.

## watch
mail-watch = Afficher chaque message qui arrive
mail-watch-example-1 = afficher un objet JSON par ligne pour chacun

## watch-unread
mail-watch-unread = Afficher le nombre de messages non lus d’un dossier, chaque fois qu’il change
mail-watch-unread-help = folders affiche combien chacun en contient maintenant.

## list
mail-list = Lister les messages les plus récents des boîtes de réception, ou d’un dossier
mail-list-folder = Le nom d’un dossier, ou son rôle, comme archive ou sent
mail-list-empty = Il n’y a aucun message.
mail-list-example-1 = lister les messages non lus de toutes les boîtes de réception
mail-list-example-2 = lister les 50 messages les plus récents des archives d’un compte
mail-list-example-3 = lister les messages qui suivent le dernier d’une liste

## search
mail-search = Lister les messages qui contiennent certains mots, du plus récent au plus ancien
mail-search-help = Chaque mot doit figurer en entier dans le message.
mail-search-words = Ce qu’il faut chercher
mail-search-empty = Aucun message ne contient cela.

## thread
mail-thread = Lister les messages de la conversation à laquelle appartient un message
mail-thread-help = Les { $limit } premiers sont listés.

## show
mail-show = Afficher un message
mail-show-help = Il est affiché en texte, même s’il a été envoyé en page web. Un message non lu reste non lu.

## envelope
mail-envelope = Afficher qui a envoyé un message, à qui, quand et à quel sujet

## display
mail-display = Afficher un message comme le client de courrier le montre, en-têtes compris
mail-display-help = Les scripts en sont retirés. Les images venant du web sont omises sauf si elles sont demandées, ce qui indique à l’expéditeur que le message a été lu.
mail-display-remote = Télécharger les images venant du web

## raw
mail-raw = Afficher un message tel qu’il a été envoyé, en-têtes compris
mail-raw-help = { ctl-content-help }
mail-raw-example-1 = garder un message dans un fichier

## attachment
mail-attachment = Afficher le contenu d’une pièce jointe
mail-attachment-help = { ctl-content-help }
mail-attachment-example-1 = garder une pièce jointe dans un fichier

## save
mail-save = Enregistrer les pièces jointes d’un message dans des fichiers
mail-save-help = Un fichier déjà présent est conservé, et la pièce jointe reçoit un numéro après son nom.
mail-save-into = Le dossier de destination ; le dossier courant s’il n’est pas indiqué
mail-save-empty = Rien n’a été enregistré.
mail-save-example-1 = y enregistrer toutes les pièces jointes
mail-save-example-2 = enregistrer une pièce jointe ici

## mark
mail-mark = Marquer des messages comme lus, non lus, suivis ou non suivis
mail-mark-mark = Comment les marquer
mail-mark-example-1 = marquer deux messages comme lus
mail-marked-read = { $count ->
    [one] { $count } message marqué comme lu
   *[other] { $count } messages marqués comme lus
}
mail-marked-unread = { $count ->
    [one] { $count } message marqué comme non lu
   *[other] { $count } messages marqués comme non lus
}
mail-marked-flagged = { $count ->
    [one] { $count } message marqué comme suivi
   *[other] { $count } messages marqués comme suivis
}
mail-marked-unflagged = { $count ->
    [one] { $count } message n’est plus suivi
   *[other] { $count } messages ne sont plus suivis
}

## archive, trash, junk, move
mail-archive = Déplacer des messages vers les archives
mail-trash = Déplacer des messages vers la corbeille
mail-junk = Déplacer des messages vers le dossier des indésirables
mail-move = Déplacer des messages vers un dossier de leur compte
mail-move-folder = Le nom du dossier, tel que folders l’affiche
mail-move-example-1 = remettre un message dans la boîte de réception
mail-moved = { $count ->
    [one] { $count } message déplacé { $folder ->
        [archive] vers les archives
        [trash] vers la corbeille
        [junk] vers les indésirables
       *[other] vers { $folder }
    }
   *[other] { $count } messages déplacés { $folder ->
        [archive] vers les archives
        [trash] vers la corbeille
        [junk] vers les indésirables
       *[other] vers { $folder }
    }
}

## delete
mail-delete = Supprimer des messages définitivement, sans passer par la corbeille
mail-delete-confirm = { $count ->
    [one] Supprimer définitivement { $count } message ?
   *[other] Supprimer définitivement { $count } messages ?
}
mail-deleted = { $count ->
    [one] { $count } message supprimé
   *[other] { $count } messages supprimés
}

## send
mail-send = Envoyer un message
mail-send-help = Il est envoyé tel quel, sans fenêtre pour le relire ; compose en ouvre une.
mail-send-example-1 = envoyer un fichier
mail-send-example-2 = envoyer le contenu d’un fichier
mail-send-confirm = Envoyer { $subject } à { $to } ?

## send-reply
mail-send-reply = Envoyer une réponse à un message
mail-send-reply-help = Le message est cité sous le texte. La réponse est envoyée telle quelle, sans fenêtre pour la relire ; reply en ouvre une.
mail-send-reply-example-1 = répondre à tous les destinataires du message
mail-send-reply-confirm = Envoyer une réponse au message { $message } ?
mail-send-reply-confirm-all = Envoyer une réponse à tous les destinataires du message { $message } ?

## send-forward
mail-send-forward = Transférer un message avec ses pièces jointes
mail-send-forward-help = Le message figure sous le texte. Il est envoyé tel quel, sans fenêtre pour le relire ; forward en ouvre une.
mail-send-forward-example-1 = faire suivre un message
mail-send-forward-confirm = Transférer le message { $message } à { $to } ?

## drafts
mail-drafts = Lister les brouillons, du plus récent au plus ancien
mail-drafts-empty = Il n’y a aucun brouillon.

## draft
mail-draft = Afficher un brouillon
mail-draft-help = open l’ouvre dans le client de courrier, pour le poursuivre.
mail-draft-message = Le numéro d’un brouillon, tel que drafts l’affiche

## save-draft
mail-save-draft = Garder un message comme brouillon, sans l’envoyer
mail-save-draft-example-1 = commencer un message à poursuivre plus tard
mail-save-draft-example-2 = réécrire un brouillon

## compose
mail-compose = Ouvrir un nouveau message dans le client de courrier
mail-compose-text = Ce par quoi le message commence
mail-compose-example-1 = commencer un message avec un fichier

## open
mail-open = Ouvrir un message dans le client de courrier
mail-open-help = Un brouillon s’ouvre pour être poursuivi.

## reply
mail-reply = Commencer une réponse dans le client de courrier

## forward
mail-forward = Commencer à transférer un message dans le client de courrier
