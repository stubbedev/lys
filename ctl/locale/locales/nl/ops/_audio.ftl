### lysctl audio

audio-summary = Het volume, het dempen, de geluidsapparaten en de apps die afspelen
audio-service = de audiodienst
audio-muted = gedempt
audio-unmuted = niet gedempt
audio-none = geen
audio-param-device = De naam of de beschrijving van een apparaat, zoals list ze toont
audio-param-app = De naam van een app, of de ID zoals apps die toont als er meerdere zijn
audio-param-input = De ingang (microfoon) in plaats van de uitgang (luidsprekers)
audio-label-card = Kaart
audio-error-no-output = geen uitgang heet { $name }
audio-error-several-outputs =
    { $count ->
       *[other] { $count } uitgangen heten { $name }; noem er een bij de naam
    }
audio-error-no-input = geen ingang heet { $name }
audio-error-several-inputs =
    { $count ->
       *[other] { $count } ingangen heten { $name }; noem er een bij de naam
    }
audio-error-no-default-output = er is geen standaarduitgang
audio-error-no-default-input = er is geen standaardingang
audio-error-no-app = geen app heet { $name }
audio-error-several-apps =
    { $count ->
       *[other] { $count } apps heten { $name }; noem er een bij de ID
    }
audio-error-no-card = geen kaart heet { $name }
audio-error-several-cards =
    { $count ->
       *[other] { $count } kaarten heten { $name }; noem er een bij de naam
    }
audio-error-device-and-app = noem een apparaat of een app, niet allebei

## status
audio-status = Het gebruikte apparaat, of een ander, tonen en hoe het is ingesteld

## volume
audio-volume = Het volume tonen of instellen
audio-volume-help = Zonder LEVEL wordt het volume getoond. Dempen blijft zoals het is.
audio-volume-level = Het niveau van 0 tot 100, of een stap zoals +5 of -10
audio-volume-example-1 = de uitgang op 50% zetten
audio-volume-example-2 = het 5 punten harder zetten
audio-volume-example-3 = de microfoon 10 punten zachter zetten
audio-volume-example-4 = wat Firefox afspeelt op 30% zetten

## mute
audio-mute = Het dempen tonen of instellen
audio-mute-help = Zonder STATE wordt het dempen getoond.
audio-mute-state = Dempen, het geluid weer aanzetten, of tussen beide wisselen
audio-mute-example-1 = de uitgang dempen, of het geluid weer aanzetten
audio-mute-example-2 = de microfoon dempen

## list
audio-list = De apparaten opsommen en het gebruikte markeren
audio-list-empty = Er zijn geen apparaten.

## use
audio-use = Het te gebruiken apparaat kiezen
audio-use-example-1 = via dat apparaat afspelen

## watch
audio-watch = Het gebruikte apparaat en het volume tonen, nu en wanneer ze veranderen

## apps
audio-apps = De apps opsommen die afspelen of opnemen
audio-apps-empty = Geen enkele app gebruikt een apparaat.

## move
audio-move = Een app naar een ander apparaat verplaatsen
audio-move-example-1 = wat Firefox afspeelt via dat apparaat laten horen

## cards
audio-cards = De geluidskaarten en het profiel van elk opsommen
audio-cards-empty = Er zijn geen geluidskaarten.

## profile
audio-profile = Het profiel van een geluidskaart tonen of instellen
audio-profile-help = Zonder PROFILE wordt het getoond. De profielen zijn die welke toegestaan zijn door wat er is aangesloten.
audio-profile-card = De naam of de beschrijving van een kaart, zoals cards ze toont
audio-profile-profile = Het profiel om naar over te schakelen
