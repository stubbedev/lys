calendar-date = { $day } { $month } { $year }
calendar-long-date = { $weekday } { $day } { $month } { $year }
calendar-month = { $month } { $year }
calendar-months = { $from } – { $to } { $year }
calendar-months-years = { $from } { $from-year } – { $to } { $year }
calendar-week-number = Semaine { $number }

calendar-view-choose = Affichage
calendar-view-day = Jour
calendar-view-work-week = Semaine de travail
calendar-view-week = Semaine
calendar-view-month = Mois
calendar-view-year = Année
calendar-view-agenda = Agenda
calendar-view-todos = Tâches

calendar-view-show-all = Afficher tous les événements de la journée entière
calendar-view-show-fewer = Afficher moins d’événements de la journée entière
calendar-all-day = Toute la journée
calendar-today = Aujourd’hui
calendar-tomorrow = Demain
calendar-yesterday = Hier
calendar-busy = Occupé
calendar-untitled = Sans titre
calendar-view-tentative = provisoire
calendar-view-declined = refusé
calendar-view-busy = occupé
calendar-view-no-events = Aucun événement
calendar-view-more = { $shown } de plus
calendar-view-events =
    { $count ->
        [one] { $shown } événement
       *[other] { $shown } événements
    }
calendar-new-event = Nouvel événement
calendar-previous-month = Mois précédent
calendar-next-month = Mois suivant

calendar-previous = Précédent
calendar-previous-days = 3 jours précédents
calendar-next = Suivant
calendar-next-days = 3 jours suivants
calendar-go-to-date = Aller à la date
calendar-next-pane = Volet suivant
calendar-sidebar-toggle = Afficher ou masquer la barre latérale
calendar-sidebar-show = Afficher la barre latérale
calendar-sidebar-hide = Masquer la barre latérale
calendar-sidebar-close = Fermer la barre latérale
calendar-sync = Synchroniser maintenant
calendar-undo = Annuler
calendar-redo = Rétablir
calendar-declined-toggle = Afficher ou masquer les événements refusés
calendar-accounts = Comptes…
calendar-settings = Paramètres…
calendar-settings-failed = Les Paramètres n’ont pas pu être ouverts
calendar-shortcuts = Raccourcis clavier
calendar-keys-views = Affichages
calendar-keys-days = Jours
calendar-keys-changes = Modifications
calendar-keys-window = Fenêtre

calendar-calendars = Calendriers
calendar-kind-local = Sur cet ordinateur
calendar-kind-folder = Dossiers
calendar-kind-subscription = Abonnements
calendar-kind-online = En ligne
calendar-kind-contacts = Contacts
calendar-state-offline = Hors ligne
calendar-state-syncing = Synchronisation
calendar-state-sign-in = Connexion requise

calendar-unavailable = Aucun calendrier à afficher
calendar-unavailable-why = Le service de calendrier n’a pas répondu.
calendar-try-again = Réessayer
calendar-cancel = Annuler
calendar-close = Fermer
calendar-read-failed = Certains jours n’ont pas pu être lus.
calendar-offline = Hors ligne. Les modifications seront envoyées une fois la connexion rétablie.
calendar-offline-waiting =
    { $count ->
        [one] Hors ligne. { $count } modification sera envoyée une fois la connexion rétablie.
       *[other] Hors ligne. { $count } modifications seront envoyées une fois la connexion rétablie.
    }
calendar-problems =
    { $count ->
        [one] 1 modification demande votre attention
       *[other] { $count } modifications demandent votre attention
    }
calendar-problems-show = Afficher
calendar-problem-refused = Le serveur n’a pas accepté cette modification.
calendar-problem-not-deleted = Le serveur n’a pas supprimé cet élément.
calendar-problem-unsent = Le message à ce sujet n’a pas pu être envoyé.
calendar-problem-copied = Cet élément a été modifié à deux endroits. Vous avez maintenant les deux.
calendar-problem-revived = Cet élément a été supprimé ailleurs après votre modification. Il est de retour.
calendar-problem-restored = Cet élément a été modifié ailleurs après votre suppression. Il est de retour.
calendar-problem-drop = Annuler ma modification
calendar-problem-do-not-send = Ne pas envoyer
calendar-problem-seen = OK
calendar-problem-dropped = Votre modification a été annulée
calendar-sync-failed = Impossible de synchroniser les calendriers
calendar-change-failed = Impossible d’enregistrer la modification
calendar-undo-changed = L’élément a été modifié depuis et ne peut pas être rétabli
calendar-undo-failed = Impossible d’annuler la modification
calendar-todo-done = Tâche cochée
calendar-todo-reopened = Tâche rouverte

calendar-short-date = { $weekday } { $day } { $month }
calendar-short-date-year = { $weekday } { $day } { $month } { $year }

calendar-event = Événement
calendar-event-title = Titre
calendar-event-when = Quand
calendar-event-where = Où
calendar-event-calendar = Calendrier
calendar-event-people = Personnes
calendar-event-call = Appel
calendar-event-note = Note
calendar-event-reminder = Rappel
calendar-event-repeat = Répétition
calendar-event-link = Lien
calendar-event-busy = Afficher comme occupé
calendar-event-private = Privé
calendar-event-more = Plus…
calendar-starts-on = Commence le
calendar-starts-at = Commence à
calendar-ends-on = Se termine le
calendar-ends-at = Se termine à
calendar-join = Rejoindre
calendar-add = Ajouter
calendar-save = Enregistrer
calendar-delete = Supprimer
calendar-organizer = Organise
calendar-answer-accepted = Participe
calendar-answer-declined = Ne participe pas
calendar-answer-tentative = Peut-être
calendar-answer-none = Pas encore de réponse

calendar-repeat-none = Ne se répète pas
calendar-repeat-workdays = Chaque jour ouvré
calendar-repeat-custom = Répétition particulière
calendar-repeat-days =
    { $count ->
        [one] Chaque jour
       *[other] Tous les { $count } jours
    }
calendar-repeat-weeks =
    { $count ->
        [one] Chaque semaine
       *[other] Toutes les { $count } semaines
    }
calendar-repeat-months =
    { $count ->
        [one] Chaque mois
       *[other] Tous les { $count } mois
    }
calendar-repeat-years =
    { $count ->
        [one] Chaque année
       *[other] Tous les { $count } ans
    }
calendar-repeat-on = { $every } le { $days }
calendar-repeat-until = { $every } jusqu’au { $date }
calendar-repeat-times =
    { $count ->
        [one] { $every }, { $count } fois
       *[other] { $every }, { $count } fois
    }

calendar-remind-none = Aucun rappel
calendar-remind-start = Au début
calendar-remind-custom = À un moment particulier
calendar-remind-minutes =
    { $count ->
        [one] { $count } minute avant
       *[other] { $count } minutes avant
    }
calendar-remind-hours =
    { $count ->
        [one] { $count } heure avant
       *[other] { $count } heures avant
    }
calendar-remind-days =
    { $count ->
        [one] { $count } jour avant
       *[other] { $count } jours avant
    }
calendar-remind-day =
    { $count ->
        [0] Le jour même à { $time }
        [one] La veille à { $time }
       *[other] { $count } jours avant à { $time }
    }

calendar-ask-save = Enregistrer les modifications ?
calendar-ask-change = Lesquels modifier ?
calendar-ask-remove = Supprimer l’événement ?
calendar-ask-delete = Lesquels supprimer ?
calendar-ask-delete-originals = Supprimer aussi l’original ?
calendar-delete-originals-note = { $count ->
    [one] Cette tâche vous a été attribuée dans un document ou une discussion. La supprimer y supprime l’original, qui ne peut pas être rétabli.
   *[other] { $count } de ces tâches vous ont été attribuées dans un document ou une discussion. Les supprimer y supprime les originaux, qui ne peuvent pas être rétablis.
}
calendar-delete-originals = Supprimer là-bas aussi
calendar-ask-move-originals = Déplacer et supprimer l’original ?
calendar-move-originals-note = { $count ->
    [one] Cette tâche vous a été attribuée dans un document ou une discussion. La déplacer vers une autre liste y supprime l’original, qui ne peut pas être rétabli.
   *[other] { $count } de ces tâches vous ont été attribuées dans un document ou une discussion. Les déplacer vers une autre liste y supprime les originaux, qui ne peuvent pas être rétablis.
}
calendar-move-originals = Déplacer et supprimer là-bas
calendar-scope-this = Seulement celui-ci
calendar-scope-later = Celui-ci et les suivants
calendar-scope-all = Tous
calendar-tell-guests = Prévenir les invités
calendar-server-tells-guests = Le serveur du calendrier prévient lui-même les invités.
calendar-server-tells-organizer = Le serveur du calendrier prévient l’organisateur que vous ne viendrez pas.

calendar-no-calendar = Aucun calendrier où ajouter
calendar-read-only = Ce calendrier ne peut pas être modifié
calendar-read-event-failed = Impossible de lire l’événement
calendar-read-todo-failed = Impossible de lire la tâche
calendar-event-gone = L’événement n’existe plus
calendar-todo-gone = La tâche n’existe plus
calendar-event-added = Événement ajouté
calendar-event-changed = Événement modifié
calendar-event-moved = Événement déplacé
calendar-event-deleted = Événement supprimé
calendar-event-kept = Événement non modifié
calendar-event-edit = Modifier

calendar-todo = Tâche
calendar-open-message = Ouvrir le message
calendar-open-note = Ouvrir la note
calendar-open-contact = Ouvrir le contact
calendar-open-event = Ouvrir l’événement
calendar-open-todo = Ouvrir la tâche
calendar-open-day = Ouvrir le jour
calendar-open-link = Ouvrir
calendar-todo-new = Nouvelle tâche
calendar-todo-add = Ajouter une tâche
calendar-todo-day = Jour
calendar-todo-no-day = Aucun jour
calendar-todo-time = Heure
calendar-todo-priority = Priorité
calendar-todo-list = Liste
calendar-todo-added = Tâche ajoutée
calendar-todo-changed = Tâche modifiée
calendar-todo-kept = Tâche non modifiée
calendar-todo-moved = Tâche déplacée
calendar-todo-deleted = Tâche supprimée
calendar-todos-upcoming = À venir
calendar-todos-all = Toutes
calendar-todos-late = En retard
calendar-todos-done = Terminées
calendar-todos-none = Rien à faire
calendar-todos-none-why = Écrivez ci-dessus ce qu’il y a à faire, avec un jour s’il en a un.
calendar-todos-none-today = Tout est fait pour aujourd’hui
calendar-todos-none-today-why = Il ne reste rien. Profitez du reste de la journée.
calendar-todos-none-sifted = Rien ne correspond
calendar-todos-none-sifted-why = Retirez un filtre ci-dessus pour en voir plus.
calendar-todos-all-title = Toutes les tâches
calendar-todos-show = Afficher dans le calendrier
calendar-no-list = Aucune liste où ajouter
calendar-priority-none = Aucune priorité
calendar-priority-high = Priorité haute
calendar-priority-medium = Priorité moyenne
calendar-priority-low = Priorité basse
calendar-keys-chosen = Événement ou tâche choisis
calendar-open = Ouvrir
calendar-todo-check = Cocher
calendar-todo-up = Monter la tâche
calendar-todo-down = Descendre la tâche
calendar-todo-nest = Placer sous la tâche du dessus
calendar-todo-unnest = Sortir de sa tâche
calendar-arrange = Grouper, trier et filtrer
calendar-group = Grouper
calendar-sort = Trier
calendar-sort-placed = Comme dans la liste
calendar-sort-day = Par jour
calendar-sort-priority = Par priorité
calendar-sort-name = Par nom
calendar-todo-tag = Étiquette
calendar-sift-none = Tout afficher
calendar-sift-drop = Ne plus filtrer par { $filter }
calendar-group-nothing = Sans groupes
calendar-group-list = Par liste
calendar-group-day = Par jour
calendar-group-priority = Par priorité
calendar-group-add = Ajouter une tâche à { $group }
calendar-group-said = { $group }, { $count ->
    [one] { $count } tâche
   *[other] { $count } tâches
}
calendar-todos-week = Cette semaine
calendar-todos-later = Plus tard
calendar-todo-parts = { $done } sur { $all } parties faites
calendar-todo-set-day = Choisir le jour
calendar-todo-set-priority = Choisir la priorité
calendar-todo-set-list = Déplacer vers une liste
calendar-todo-choose-day = Choisir un jour…
calendar-next-week = La semaine prochaine
calendar-todo-reopen = Rouvrir
calendar-todo-fold = Replier ou déplier
calendar-todo-layout = Basculer entre liste et tableau
calendar-todos-as-list = Liste
calendar-todos-as-board = Tableau
calendar-todo-carry = Déplacer la tâche vers la colonne suivante
calendar-todo-literal = Garder comme texte
calendar-todo-parts-title = Parties
calendar-todo-part-add = Ajouter une partie

calendar-answer-accept = Accepter
calendar-answer-decline = Refuser
calendar-answered-accepted = Invitation acceptée
calendar-answered-tentative = Réponse : peut-être
calendar-answered-declined = Invitation refusée
calendar-invited-by = { $who } vous invite
calendar-people-suggestions = Personnes trouvées
calendar-people-remove = Retirer { $who }
calendar-people-free = Tout le monde est libre à ce moment
calendar-people-unknown = On ne sait pas quand { $who } est libre.
calendar-people-unread = « { $text } » n’est pas une adresse et n’a pas été invité
calendar-find-time = Trouver un moment
calendar-find-time-none = Aucun moment des deux prochaines semaines ne convient à tous
calendar-find-time-failed = Impossible de chercher un moment
calendar-repeat-choose = Personnalisée…
calendar-repeat-every = Tous les
calendar-repeat-unit = Unité
calendar-repeat-weekdays = Jours de la semaine
calendar-repeat-month-day = Jour du mois
calendar-repeat-ends = Se termine
calendar-repeat-never = Sans fin
calendar-repeat-end-on = Jusqu’au
calendar-repeat-end-after = Nombre de fois
calendar-repeat-count = Nombre de fois
calendar-repeat-last-day = Dernier jour
calendar-repeat-day-number = le { $day }
calendar-people-busy =
    { $count ->
        [one] { $who } n’est pas libre à ce moment.
       *[other] { $who } ne sont pas libres à ce moment.
    }
calendar-unit-days =
    { $count ->
        [one] jour
       *[other] jours
    }
calendar-unit-weeks =
    { $count ->
        [one] semaine
       *[other] semaines
    }
calendar-unit-months =
    { $count ->
        [one] mois
       *[other] mois
    }
calendar-unit-years =
    { $count ->
        [one] an
       *[other] ans
    }
calendar-repeat-nth-weekday =
    { $nth ->
        [first] le premier { $weekday }
        [second] le deuxième { $weekday }
        [third] le troisième { $weekday }
        [fourth] le quatrième { $weekday }
        [fifth] le cinquième { $weekday }
       *[last] le dernier { $weekday }
    }
calendar-repeat-nth-saturday =
    { $nth ->
        [first] le premier { $weekday }
        [second] le deuxième { $weekday }
        [third] le troisième { $weekday }
        [fourth] le quatrième { $weekday }
        [fifth] le cinquième { $weekday }
       *[last] le dernier { $weekday }
    }
calendar-repeat-nth-sunday =
    { $nth ->
        [first] le premier { $weekday }
        [second] le deuxième { $weekday }
        [third] le troisième { $weekday }
        [fourth] le quatrième { $weekday }
        [fifth] le cinquième { $weekday }
       *[last] le dernier { $weekday }
    }
calendar-days = { $from } – { $to }
calendar-more-actions = Plus
calendar-keys-files = Fichiers et impression
calendar-print = Imprimer…
calendar-print-failed = Impossible d’imprimer
calendar-import = Importer…
calendar-import-to = Ajouter « { $name } » à quel agenda ?
calendar-file-failed = Impossible d’ouvrir « { $name } »
calendar-file-unknown = « { $name } » n’est ni un agenda, ni une personne, ni un e-mail
calendar-dropped = L’élément déposé
calendar-received = L’événement est à jour avec le message
calendar-received-unknown = Cet événement n’est dans aucun de vos agendas
calendar-export = Exporter…
calendar-export-which = Quel agenda exporter ?
calendar-export-failed = Impossible d’enregistrer « { $name } »
calendar-exported = « { $name } » enregistré
calendar-subscribe-to = S’abonner à { $address } ?
calendar-subscribe = S’abonner
calendar-subscribed = Abonnement ajouté
calendar-find = Rechercher
calendar-find-what = Événements et tâches
calendar-find-found = Résultats
calendar-find-none = Aucun résultat
calendar-find-failed = Impossible de rechercher
calendar-imported =
    { $count ->
        [one] { $count } événement ajouté
       *[other] { $count } événements ajoutés
    }
calendar-sidebar-width = Largeur de la barre latérale
calendar-pick-day = Jour
calendar-mail-failed = Courrier ne répond pas
