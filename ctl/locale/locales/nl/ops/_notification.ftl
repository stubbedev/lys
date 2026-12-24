### lysctl notification

notification-summary = De meldingen, en niet storen
notification-service = de meldingsdienst
notification-param-id = Het ID van een melding, zoals list het toont
notification-param-summary = De titel, op één regel
notification-param-body = Wat er onder de titel staat
notification-param-app = De naam van de app waar hij vandaan komt, in plaats van het programma dat hem verstuurt
notification-param-icon = De naam van een pictogram, of het pad van een afbeelding
notification-param-urgency = Hoe belangrijk hij is
notification-label-arrived = Binnengekomen
notification-label-summary = Titel
notification-label-body = Tekst
notification-label-actions = Acties
notification-label-notifications = Meldingen
notification-label-on-screen = Op het scherm
notification-label-dnd = Niet storen
notification-label-because = Omdat
notification-label-until = Tot
notification-until = tot
notification-error-no-notification = er is geen melding { $id }
notification-error-until-state = een eindtijd zet niet storen aan, en dat past bij geen andere stand dan { $on }
notification-error-action = verwacht KEY=LABEL, of een label
notification-error-timeout = de tijd { $timeout } is niet langer dan niets
notification-error-no-action = er is een actie nodig, een knop om op te drukken
notification-error-unanswered = niemand heeft op een knop van de melding gedrukt

## list
notification-list = De binnengekomen meldingen tonen, nieuwste eerst
notification-list-help = Een melding die een app als tijdelijk verstuurt, verschijnt één keer en wordt niet bewaard.
notification-list-limit = Hoeveel meldingen te tonen
notification-list-match = Alleen die met deze tekst in de app, de titel of de tekst tonen, ongeacht hoofdletters
notification-list-empty = Er zijn geen meldingen.
notification-list-example-1 = de laatste vijf tonen die een factuur noemen

## show
notification-show = Een melding volledig tonen, met de acties

## status
notification-status = Tonen hoeveel meldingen er zijn, en niet storen

## create
notification-create = Een melding versturen en het ID ervan tonen
notification-create-help = Een kritieke melding blijft staan tot hij wordt gesloten, en komt door niet storen heen tenzij de instellingen hem tegenhouden.
notification-create-timeout = Hoelang hij blijft staan, in plaats van zolang de instellingen zeggen
notification-create-example-1 = laten weten dat een back-up klaar is
notification-create-example-2 = waarschuwen voor een volle schijf

## ask
notification-ask = Een melding met knoppen versturen en de sleutel tonen van de knop die wordt ingedrukt
notification-ask-help = Wordt de melding in plaats daarvan gesloten of niet op tijd beantwoord, dan eindigt de opdracht met status { $status }. { $default } is de sleutel van een klik op de melding zelf.
notification-ask-timeout = Hoelang op een antwoord te wachten, in plaats van tot er een is
notification-ask-action = Een knop, als KEY=LABEL of alleen een label
notification-ask-example-1 = yes of no tonen
notification-ask-example-2 = een minuut op een druk wachten

## invoke
notification-invoke = Een actie van een melding kiezen, zoals een druk op de knop doet
notification-invoke-help = De app die hem verstuurde moet nog draaien. { $default } is een klik op de melding zelf.
notification-invoke-action = De sleutel van de actie, zoals show hem toont
notification-invoke-example-1 = openen waar melding 12 over gaat

## dismiss
notification-dismiss = Meldingen sluiten en vergeten

## clear
notification-clear = Alle meldingen sluiten en vergeten
notification-clear-confirm = Alle meldingen voorgoed vergeten?

## dnd
notification-dnd = Niet storen tonen, instellen of omschakelen
notification-dnd-help = Zolang het aan staat, worden meldingen bewaard zonder ze te tonen.
notification-dnd-state = Of je met rust gelaten wilt worden, in plaats van het te tonen
notification-dnd-until = Aanzetten tot een tijdstip zoals 17:30, of voor een tijdje zoals 1h
notification-dnd-example-1 = aanzetten, of uit als het aan staat
notification-dnd-example-2 = aanzetten tot half zes
notification-dnd-example-3 = aanzetten voor 45 minuten

## watch
notification-watch = Tonen wat status nu laat zien, en telkens als dat verandert

## incoming
notification-incoming = Elke melding tonen die binnenkomt
notification-incoming-help = Een melding die een andere vervangt, wordt ook getoond, onder hetzelfde ID, maar geen die een app als tijdelijk verstuurt.
