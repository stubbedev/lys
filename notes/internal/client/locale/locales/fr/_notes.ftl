notes-title = Notes
notes-text = Texte de la note
notes-untitled = Note sans titre
notes-no-more-text = Pas d’autre texte

notes-places = Dossiers et étiquettes
notes-list = Notes
notes-all = Toutes les notes
notes-today = Aujourd’hui
notes-pinned-list = Épinglées
notes-folders = Dossiers
notes-tags = Étiquettes
notes-top-folder = Aucun dossier
notes-found = Résultats
notes-count =
    { $count ->
        [one] { $count } note
       *[other] { $count } notes
    }
notes-where = { $folder } · { $when }
notes-is-pinned = épinglée

notes-new = Nouvelle note
notes-new-from-template = Nouvelle note à partir d’un modèle
notes-make-template = Enregistrer comme modèle
notes-template-made = « { $title } » est maintenant un modèle
notes-small-window = Ouvrir dans une petite fenêtre
notes-pin = Épingler ou détacher
notes-pinned = Note épinglée
notes-unpinned = Note détachée
notes-move = Déplacer vers un dossier…
notes-moved = Déplacée vers « { $folder } »
notes-copy-link = Copier le lien
notes-link-copied = Lien copié
notes-link-not-copied = Le lien n’a pas pu être copié
notes-delete = Supprimer la note
notes-deleted = Note mise à la corbeille
notes-undo = Annuler
notes-redo = Rétablir
notes-undo-gone = Il n’y a plus rien à annuler
notes-undo-failed = La modification n’a pas pu être annulée
notes-more-actions = Plus

notes-copy = Copier
notes-copied = Note copiée
notes-not-copied = La note n’a pas pu être copiée
notes-copy-formatted = Copier comme texte mis en forme
notes-copy-markdown = Copier en Markdown
notes-export = Exporter
notes-exported = Exportée vers « { $name } »
notes-exported-without = Exportée vers « { $name } » sans { $pictures }
notes-export-taken = « { $folder } » contient déjà d’autres images de ces noms
notes-export-failed = La note n’a pas pu être exportée
notes-export-pdf = PDF
notes-export-page = Page web
notes-export-markdown = Markdown

notes-versions = Historique
notes-versions-close = Fermer l’historique
notes-versions-failed = L’historique n’a pas pu être lu
notes-no-versions = Rien n’a encore été gardé de cette note
notes-version-now = Maintenant
notes-version-first = Première version
notes-version-changed =
    { $count ->
        [0] Seule la ponctuation a changé
        [one] { $count } mot changé
       *[other] { $count } mots changés
    }
notes-version-shown = Affichée : { $version }
notes-show-changes = Afficher les changements
notes-restore = Restaurer
notes-restored = Restaurée comme elle était : { $when }
notes-version-gone = Cette version n’existe plus

notes-add-todo = Ajouter au calendrier
notes-show-person = Afficher qui c’est
notes-offer-todo = Ajouter au calendrier : { $when }
notes-todo-added = Ajoutée à vos tâches
notes-mention-days = Jours
notes-mention-people = Personnes
notes-mention-events = Événements
notes-mention-todos = Tâches
notes-mention-notes = Notes
notes-remind-me = Me le rappeler : { $when }
notes-reminder-added = Rappel prévu : { $when }
notes-todo-not-added = La tâche n’a pas pu être ajoutée au calendrier

notes-use-page-title = Utiliser le titre de la page
notes-show-page-card = Afficher en carte avec le titre de la page
notes-linked-from = Liée depuis
notes-open-note = Ouvrir « { $title } »

notes-search = Rechercher dans toutes les notes
notes-find-here = Rechercher dans cette note
notes-find-next = Résultat suivant
notes-find-previous = Résultat précédent
notes-find-close = Fermer la recherche
notes-find-match = { $match } sur { $matches }
notes-find-none = Introuvable
notes-replace-with = Remplacer par
notes-replace = Remplacer
notes-replace-all = Tout remplacer
notes-replaced = { $count ->
    [one] { $count } remplacé
   *[other] { $count } remplacés
}

notes-new-folder = Nouveau dossier
notes-new-folder-in = Nouveau dossier dans « { $folder } »
notes-rename-folder = Renommer le dossier
notes-delete-folder = Supprimer le dossier
notes-create = Créer
notes-rename = Renommer
notes-folder-made = Dossier « { $folder } » créé
notes-folder-renamed = Dossier renommé en « { $folder } »
notes-folder-deleted = Dossier « { $folder } » mis à la corbeille
notes-refused-name = Un dossier ne peut pas porter ce nom
notes-refused-hidden = Un nom commençant par un point cacherait le dossier
notes-refused-long = Le nom est trop long
notes-refused-exists = Il y en a déjà un de ce nom
notes-refused-itself = Un dossier ne peut pas être dans lui-même
notes-refused-gone = Le dossier n’existe plus
notes-refused-picture = Une autre image du même nom est déjà dans ce dossier

notes-none = Aucune note pour l’instant
notes-none-detail = Ce que vous écrivez est conservé ici dans de simples fichiers Markdown.
notes-none-today = Rien d’écrit aujourd’hui
notes-none-today-detail = Les notes modifiées aujourd’hui apparaissent ici.
notes-none-pinned = Aucune note épinglée
notes-none-pinned-detail = Épinglez une note avec { $key } pour la retrouver ici.
notes-none-tagged = Aucune note avec cette étiquette
notes-none-tagged-detail = Écrivez #étiquette n’importe où dans une note.
notes-none-in-folder = Ce dossier est vide
notes-none-in-folder-detail = Déposez des notes sur le dossier pour les y déplacer.
notes-nothing-found = Aucun résultat
notes-nothing-found-detail = Aucune note ne contient tous ces mots.
notes-none-open = Aucune note ouverte
notes-none-open-detail = Choisissez-en une, ou appuyez sur { $key } pour en commencer une.

notes-not-saved = Pas encore enregistrée ; nouvel essai en cours
notes-gone = La note a disparu ; une modification la fait revenir
notes-gone-elsewhere = La note n’existe plus
notes-both-kept = Modifiée ailleurs aussi : les deux sont conservées, et celle-ci est désormais une note à part
notes-picture-not-kept = L’image n’a pas pu être conservée avec la note
notes-no-page-title = Le titre de la page n’a pas pu être lu
notes-link-refused = Les liens de ce type ne s’ouvrent pas depuis une note
notes-file-program = Le fichier est un programme, il n’a donc pas été ouvert
notes-file-outside = Le fichier est hors du dossier des notes, il n’a donc pas été ouvert
notes-file-gone = Le fichier n’est plus là
notes-file-failed = Le fichier n’a pas pu être ouvert
notes-show-in-files = Afficher dans Fichiers
notes-read-failed = Les notes n’ont pas pu être lues
notes-read-failed-detail = Elles sont en sécurité dans leur dossier. Relisez-les dans un instant.
notes-change-failed = La modification n’a pas été faite
notes-try-again = Réessayer
notes-cancel = Annuler
notes-close = Fermer

notes-icon = Icône…
notes-icon-add = Ajouter une icône
notes-icon-change = Changer l’icône
notes-icon-search = Chercher des icônes
notes-icon-emoji = Émoji
notes-icon-symbols = Icônes
notes-icon-remove = Retirer
notes-icon-given = La note a une icône
notes-icon-removed = L’icône est retirée
notes-write-here = Écrivez, ou tapez / pour plus

notes-meeting-note = Note de réunion
notes-meeting = Réunion
notes-meeting-people = Avec :
notes-meeting-agenda = Ordre du jour
notes-meeting-notes = Notes
notes-meeting-todos = À faire

notes-settings = Paramètres…
notes-settings-failed = Les Paramètres n’ont pas pu être ouverts
notes-shortcuts = Raccourcis clavier
notes-keys-notes = Notes
notes-keys-find = Rechercher
notes-keys-folders = Dossiers
notes-keys-window = Fenêtre
notes-sidebar-toggle = Afficher ou masquer la barre latérale
notes-sidebar-show = Afficher la barre latérale
notes-sidebar-hide = Masquer la barre latérale
notes-sidebar-close = Fermer la barre latérale
notes-sidebar-width = Largeur de la barre latérale
notes-alone-toggle = La note seule, ou la liste aussi
notes-list-show = Afficher la liste
notes-list-hide = N’afficher que la note
notes-list-width = Largeur de la liste
notes-back = Retour à la liste
notes-next-pane = Volet suivant
notes-read-again = Relire les notes
