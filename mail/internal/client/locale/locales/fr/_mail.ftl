### lys-mail-client

mail-title = Courrier
mail-folders = Dossiers
mail-messages = Messages
mail-unified-inbox = Toutes les boîtes de réception
mail-folder-inbox = Boîte de réception
mail-folder-drafts = Brouillons
mail-folder-sent = Envoyés
mail-folder-archive = Archives
mail-folder-junk = Indésirables
mail-folder-trash = Corbeille
mail-account-offline = Hors ligne
mail-account-syncing = Synchronisation
mail-account-failed = Échec
mail-account-sign-in = Connexion requise
mail-unread-count = { $count ->
    [one] Un non lu
   *[other] { $count } non lus
}
mail-thread-count = { $count ->
    [one] Un message
   *[other] { $count } messages
}
mail-unread = Non lu
mail-has-attachments = Avec pièces jointes
mail-flagged = Suivi
mail-unknown-sender = Expéditeur inconnu
mail-no-subject = (sans objet)
mail-view-threaded = Regrouper les messages par conversation
mail-sync = Relever le courrier
mail-sync-failed = Le courrier n’a pas pu être relevé
mail-loading = Chargement…
mail-folder-syncing = Synchronisation…
mail-folder-syncing-detail = Les messages apparaîtront ici dès que la première synchronisation du compte atteindra ce dossier.
mail-load-failed = Les messages n’ont pas pu être chargés
mail-load-failed-detail = Vérifiez que le compte est en ligne, puis réessayez.
mail-unavailable = Le courrier n’est pas lancé
mail-unavailable-detail = Le service lys-mail est injoignable.
mail-no-accounts = Aucun compte de courrier
mail-no-accounts-detail = Ajoutez un compte sous Comptes dans les Paramètres.
mail-empty-folder = Aucun message
mail-empty-folder-detail = Le courrier qui arrive ici ou que l’on y déplace apparaît dans cette liste.
mail-empty-offline = { $account } est hors ligne, il peut donc y avoir du courrier plus récent. Vérifiez la connexion réseau, puis réessayez.
mail-empty-failed = { $account } ne peut pas recevoir son courrier, il peut donc y en avoir de plus récent. Le panneau latéral dit pourquoi.
mail-empty-sign-in = { $account } ne recevra pas de nouveau courrier avant votre connexion. Connectez-vous dans Comptes, dans les Paramètres.
mail-search-empty = Aucun message ne correspond à « { $terms } »
mail-search-empty-detail = Essayez avec moins de mots, ou d’autres.
mail-no-message = Aucun message sélectionné
mail-message-failed = Le message n’a pas pu être affiché
mail-message-too-large = Le message est trop volumineux pour être affiché
mail-message-gone = Ce message n’existe plus
mail-envelope-from = De : { $who }
mail-envelope-to = À : { $who }
mail-envelope-date = Date : { $when }
mail-envelope-subject = Objet : { $subject }
mail-try-again = Réessayer
mail-open-settings = Ouvrir les Paramètres
mail-settings-failed = Les Paramètres n’ont pas pu être ouverts
mail-open-raw = Ouvrir le message brut
mail-attachments = Pièces jointes
mail-attachment-open = Ouvrir { $name } ({ $size })
mail-attachment-look = Coup d’œil sur { $name }
mail-attachment-failed = { $name } n’a pas pu être ouvert

mail-action-failed = L’action a échoué
mail-undo-failed = L’action n’a pas pu être annulée
mail-marked-read = { $count ->
    [one] Un message marqué comme lu
   *[other] { $count } messages marqués comme lus
}
mail-marked-unread = { $count ->
    [one] Un message marqué comme non lu
   *[other] { $count } messages marqués comme non lus
}
mail-flagged-done = { $count ->
    [one] Un message suivi
   *[other] { $count } messages suivis
}
mail-unflagged-done = { $count ->
    [one] Un message n’est plus suivi
   *[other] { $count } messages ne sont plus suivis
}
mail-archived = { $count ->
    [one] Un message archivé
   *[other] { $count } messages archivés
}
mail-trashed = { $count ->
    [one] Un message mis à la corbeille
   *[other] { $count } messages mis à la corbeille
}
mail-moved = { $count ->
    [one] Un message déplacé
   *[other] { $count } messages déplacés
}
mail-deleted = { $count ->
    [one] Un message supprimé
   *[other] { $count } messages supprimés
}
mail-delete-title = { $count ->
    [one] Supprimer ce message définitivement ?
   *[other] Supprimer { $count } messages définitivement ?
}
mail-delete-body = Ils sont retirés du serveur et ne pourront pas être récupérés.
mail-delete = Supprimer
mail-move-title = Déplacer vers un dossier
mail-cancel = Annuler
mail-undo = Annuler
mail-search = Rechercher dans le courrier
mail-search-title = Recherche : { $terms }
mail-filters-focus = Filtrer les messages
mail-filters-clear = Effacer les filtres
mail-filter = Filtrer
mail-filter-all = Lus et non lus
mail-filter-any-time = Toutes les dates
mail-view-flat-on = Messages un par un
mail-show-message = Ouvrir le message
mail-copy-address = Copier l’adresse
mail-write-to = Nouveau message à { $who }
mail-attachment-copy = Copier { $name }
mail-copy-failed = Impossible de copier dans le presse-papiers
mail-filter-unread = Non lus
mail-filter-read = Lus
mail-filter-flagged = Suivis
mail-filter-attachments = Avec pièces jointes
mail-filter-today = Aujourd’hui
mail-filter-week = 7 derniers jours
mail-filter-older = Plus anciens
mail-filter-empty = Aucun message ne correspond aux filtres
mail-filter-empty-detail = Désactivez un filtre pour en voir davantage.
mail-archive = Archiver
mail-trash = Mettre à la corbeille
mail-toggle-read = Marquer comme lu ou non lu
mail-toggle-flag = Suivre ou ne plus suivre
mail-move = Déplacer vers un dossier…
mail-copy-link = Copier le lien
mail-link-copied = Lien copié
mail-no-link = Ce message a été envoyé sans identifiant, rien ne peut donc y renvoyer
mail-add-to-calendar = Ajouter au calendrier…
mail-make-todo = Créer une tâche…
mail-calendar-failed = Le Calendrier n’a pas pu être ouvert
mail-more = Autres actions
mail-picked = { $count ->
    [one] Un sélectionné
   *[other] { $count } sélectionnés
}
mail-mark-read = Marquer comme lu
mail-mark-unread = Marquer comme non lu
mail-flag = Suivre
mail-unflag = Ne plus suivre
mail-select-all = Sélectionner tous les messages
mail-select-also = Ajouter ou retirer le message du curseur
mail-select-none = Ne sélectionner qu’un message
mail-move-nowhere = Les comptes de ces messages n’ont pas d’autre dossier en commun

mail-compose-new = Nouveau message
mail-compose-title = Nouveau message
mail-compose-text = Texte du message
mail-compose-send = Envoyer
mail-compose-send-tooltip = Envoyer le message
mail-compose-attach = Joindre
mail-compose-attach-tooltip = Joindre des fichiers
mail-compose-remove = Retirer { $name }
mail-compose-show-inline = Afficher { $name } dans le texte
mail-compose-cc-tooltip = Ajouter des destinataires en Cc
mail-compose-bcc-tooltip = Ajouter des destinataires en Cci
mail-compose-suggestions = Adresses pour { $field }
mail-compose-failed = Le message n’a pas pu être ouvert
mail-compose-no-account = Ajoutez un compte de messagerie dans les Paramètres pour écrire un message
mail-compose-attach-failed = Le fichier n’a pas pu être joint
mail-compose-bad-address = Vérifiez les adresses dans { $field }
mail-compose-no-recipient = Ajoutez un destinataire
mail-compose-send-failed = Le message n’a pas pu être envoyé
mail-compose-sent = Message envoyé
mail-compose-sent-incomplete = Message envoyé, mais tout ce qui suit n’a pas abouti
mail-compose-save-failed = Le brouillon n’a pas pu être enregistré
mail-compose-saved = Brouillon enregistré
mail-compose-saving = Enregistrement…
mail-compose-discard-title = Abandonner ce message ?
mail-compose-discard-body = Le message et son brouillon enregistré sont supprimés.
mail-compose-discard = Abandonner
mail-compose-discard-tooltip = Supprimer le message et son brouillon
mail-compose-close-tooltip = Enregistrer le brouillon et le fermer
mail-compose-too-large = Les pièces jointes ne peuvent dépasser { $size } au total
mail-compose-forwarded = Message transféré
mail-compose-forward-attach = Le joindre plutôt comme fichier
mail-compose-forward-remove = Retirer le message transféré
mail-compose-forward-removed = Message transféré retiré
mail-format = Mise en forme
mail-format-bold = Gras
mail-format-italic = Italique
mail-format-underline = Souligné
mail-format-link = Lien
mail-format-heading = Titre
mail-format-bullets = Liste à puces
mail-format-numbered = Liste numérotée
mail-format-quote = Citation
mail-format-picture = Insérer des images
mail-format-picture-attach = Joindre l’image comme fichier
mail-field-from = De
mail-field-to = À
mail-field-cc = Cc
mail-field-bcc = Cci
mail-field-subject = Objet
mail-field-date = Date
mail-forward-header = -------- Message transféré --------
mail-reply-attribution = Le { $date }, { $name } a écrit :
mail-reply = Répondre
mail-reply-all = Répondre à tous
mail-forward = Transférer

mail-delete-forever = Supprimer définitivement
mail-view-toggle = Basculer entre conversations et messages
mail-sidebar-toggle = Afficher ou masquer le panneau latéral
mail-sidebar-show = Afficher le panneau latéral
mail-sidebar-hide = Masquer le panneau latéral
mail-escape = Revenir à un seul message ou fermer le panneau latéral
mail-next-pane = Aller au panneau suivant
mail-open-row = Ouvrir une conversation ou un compte
mail-close-row = Fermer une conversation ou un compte
mail-page-down = Faire défiler le message vers le bas
mail-page-up = Faire défiler le message vers le haut
mail-accounts = Comptes…
mail-shortcuts = Raccourcis clavier
mail-keys-messages = Messages
mail-keys-writing = Rédaction
mail-keys-navigation = Navigation
mail-account-fold = Masquer les dossiers
mail-account-unfold = Afficher les dossiers
mail-header-from = { $name } <{ $addr }>
mail-header-when = { $when } · { $account }
mail-header-cc = Cc : { $who }
mail-header-reading = De { $who }, { $subject }, { $when }
mail-close = Fermer

