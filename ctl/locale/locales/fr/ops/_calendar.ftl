### lysctl calendar

calendar-summary = Les événements des agendas, et leurs appels
calendar-service = le service d’agenda
calendar-param-event = Le nom ou l’uid d’un événement
calendar-label-calendar = Agenda
calendar-label-when = Quand
calendar-label-event = Événement
calendar-label-location = Lieu
calendar-label-call = Appel
calendar-label-link = Lien
calendar-label-attendees = Participants
calendar-nothing = rien dans les { $days } prochains jours
calendar-error-no-calendar = aucun agenda ne s’appelle { $name }
calendar-error-several-calendars =
    { $count ->
       *[other] { $count } agendas s’appellent { $name } ; désignez-en un par son id
    }
calendar-error-no-event = aucun événement des { $days } prochains jours ne s’appelle { $name }
calendar-error-no-call = aucun événement des { $days } prochains jours n’a d’appel
calendar-error-no-call-called = aucun événement avec un appel des { $days } prochains jours ne s’appelle { $name }
calendar-error-not-time = { $value } n’est pas une date comme 2026-03-04, today ou 2026-03-04T15:30
calendar-param-calendar = Le nom ou l’id d’un agenda
calendar-label-from = Conservé dans
calendar-error-no-usual = il n’y a pas d’agenda pour un nouvel élément ; désignez-en un
calendar-error-one-place = un agenda est à un seul endroit : donnez un dossier, une adresse ou un compte
calendar-param-times = Quelles occurrences d’un événement récurrent : celle-ci, celle-ci et les suivantes, ou toutes

## list
calendar-list = Lister les agendas
calendar-list-help = Un agenda est conservé par lys-calendar seul, dans un dossier de fichiers .ics, à une adresse sur le web ou sur le serveur d’un compte.
calendar-list-empty = Aucun agenda n’est configuré.

## events
calendar-events = Lister les événements de la semaine à venir, ou d’autres jours
calendar-events-help = Une date est un jour comme 2026-03-04, today, tomorrow ou yesterday, ou une minute comme 2026-03-04T15:30. Chaque occurrence d’un événement récurrent est listée.
calendar-events-example-1 = lister les événements d’aujourd’hui
calendar-events-example-2 = lister un mois d’un agenda
calendar-events-from = Quand commencer, maintenant si rien n’est donné
calendar-events-until = Quand s’arrêter, après la journée entière s’il s’agit d’un jour ; une semaine après le début si rien n’est donné
calendar-events-calendar = Le nom du seul agenda à lister
calendar-events-empty = Il n’y a aucun événement.

## show
calendar-show = Afficher en entier un événement des { $days } prochains jours
calendar-show-help = D’un événement récurrent, il affiche la première occurrence qui n’est pas passée.

## next
calendar-next = Afficher l’événement qui commence ensuite
calendar-next-help = Les événements qui durent des journées entières sont omis.

## join
calendar-join = Ouvrir l’appel de l’événement en cours ou du suivant
calendar-join-help = Il trouve les liens Google Meet, Microsoft Teams, Zoom et Jitsi Meet dans un événement.
calendar-join-event = Le nom ou l’uid d’un événement avec un appel

## watch
calendar-watch = Afficher l’événement qui commence ensuite, maintenant et quand c’en est un autre

## search
calendar-search = Trouver des événements par leurs mots
calendar-search-help = Les mots sont trouvés par leur début. D’un événement récurrent, la prochaine occurrence est affichée.
calendar-search-words = Les mots à chercher
calendar-search-empty = Aucun événement ne contient ces mots.

## add
calendar-add = Ajouter un agenda
calendar-add-help = Sans dossier, adresse ni compte, l’agenda est conservé sur cet ordinateur seulement.
calendar-add-example-1 = afficher un dossier de fichiers .ics, et y écrire
calendar-add-example-2 = afficher un agenda du web
calendar-add-name = Le nom à donner à l’agenda
calendar-add-folder = Le dossier de fichiers .ics à afficher
calendar-add-url = L’adresse sur le web où lire l’agenda
calendar-add-account = Le compte où créer l’agenda, par son id

## remove
calendar-remove = Retirer un agenda
calendar-remove-help = Un agenda conservé sur cet ordinateur est supprimé avec ses événements, et celui d’un compte l’est aussi sur son serveur. Un dossier et une adresse restent tels quels.
calendar-remove-confirm = Retirer l’agenda { $name } ?
calendar-remove-originals = Supprimer aussi les originaux des tâches qui vous ont été attribuées dans un document ou une discussion, qui ne peuvent pas être rétablis
calendar-remove-originals-confirm = Retirer l’agenda { $name } et supprimer les originaux, dans les documents et discussions, des tâches qui vous ont été attribuées ? Ils ne peuvent pas être rétablis.
calendar-removed = Retiré

## sync
calendar-sync = Synchroniser les agendas maintenant

## new
calendar-create = Ajouter un événement avec des mots
calendar-create-help = Un jour, une heure, un lieu et la répétition sont compris. Personne n’est invité.
calendar-create-example = ajouter un déjeuner vendredi
calendar-create-words = Quoi, quand et où
calendar-create-calendar = L’agenda où l’ajouter, l’habituel si rien n’est donné

## edit
calendar-edit = Modifier un événement des { $days } prochains jours
calendar-edit-help = Seul ce qui est donné change. Les mots sont lus comme ceux d’un nouvel événement : un jour, une heure, un lieu et la répétition changent ceux-ci, et le reste est son nouveau nom. Un autre jour, il garde son heure, et il dure autant qu’avant. D’un événement récurrent, seule la prochaine occurrence change, sauf indication contraire.
calendar-edit-example-1 = passer un déjeuner et les suivants à vendredi treize heures
calendar-edit-example-2 = laisser un événement sans lieu, dans un autre agenda
calendar-edit-words = Ce qui doit changer : un nouveau nom, un jour, une heure, un lieu
calendar-edit-calendar = L’agenda où le déplacer, avec toutes ses occurrences
calendar-edit-tell = À qui dire le changement ; pas à personne là où le serveur du calendrier prévient lui-même les invités
calendar-error-one-time = la répétition ne se change pas pour une seule occurrence : donnez { $flag } later ou all

## answer
calendar-answer = Répondre à une invitation
calendar-answer-help = L’organisateur est prévenu par courriel.
calendar-answer-reply = Que répondre
calendar-answer-comment = Que dire à l’organisateur

## delete
calendar-delete = Supprimer un événement des { $days } prochains jours
calendar-delete-help = D’un événement récurrent, seule la prochaine occurrence est supprimée, sauf indication contraire.
calendar-delete-tell = À qui dire que l’événement est annulé ; pas à personne là où le serveur du calendrier prévient lui-même les invités
calendar-delete-confirm = Supprimer { $name } ?

## problems
calendar-label-problem = Problème
calendar-label-reason = Raison
calendar-problems = Lister les modifications qui n’ont pas abouti
calendar-problems-help = Un serveur peut refuser une modification, et un message aux invités peut échouer. Les événements et les tâches sont listés.
calendar-problems-empty = Toutes les modifications ont abouti.
calendar-problem-refused = Le serveur n’a pas accepté cette modification.
calendar-problem-unsent = Le message à ce sujet n’a pas pu être envoyé.
calendar-problem-copied = Cet élément a été modifié à deux endroits, et les deux sont conservés.
calendar-problem-revived = Cet élément a été supprimé ailleurs après avoir été modifié ici, et il est de retour.
calendar-problem-restored = Cet élément a été modifié ailleurs après avoir été supprimé ici, et il est de retour.

## settle
calendar-settle = Régler une modification qui n’a pas abouti
calendar-settle-help = L’événement ou la tâche est tel que sur le serveur une fois sa modification abandonnée, et un message n’est pas envoyé.
calendar-settle-problem = Le nom de l’événement ou de la tâche, ou l’identifiant du problème
calendar-settle-how = Que faire : renvoyer ou abandonner
calendar-error-no-problem = aucune modification de { $name } n’attend d’être réglée
calendar-error-several-problems =
    { $count ->
       *[other] { $count } modifications de { $name } n’ont pas abouti ; désignez-en une par son identifiant
    }
calendar-error-no-retry = il n’y a rien à renvoyer pour { $name } ; abandonnez-le
