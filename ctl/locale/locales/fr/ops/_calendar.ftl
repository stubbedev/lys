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
       *[other] { $count } agendas s’appellent { $name } ; désignez-en un par son dossier
    }
calendar-error-no-event = aucun événement des { $days } prochains jours ne s’appelle { $name }
calendar-error-no-call = aucun événement des { $days } prochains jours n’a d’appel
calendar-error-no-call-called = aucun événement avec un appel des { $days } prochains jours ne s’appelle { $name }
calendar-error-not-time = { $value } n’est pas une date comme 2026-03-04, today ou 2026-03-04T15:30

## list
calendar-list = Lister les agendas
calendar-list-help = Les agendas sont des dossiers de fichiers .ics, que vdirsyncer et d’autres remplissent. Les réglages de l’horloge disent lesquels le bureau affiche.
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
