### lysctl audio

audio-summary = Die Lautstärke, die Stummschaltung, die Audiogeräte und die Apps, die Ton abspielen
audio-service = der Audiodienst
audio-muted = stumm
audio-unmuted = nicht stumm
audio-none = keines
audio-param-device = Der Name oder die Beschreibung eines Geräts, wie list sie zeigt
audio-param-app = Der Name einer App oder, wenn es mehrere gibt, ihre ID, wie apps sie zeigt
audio-param-input = Der Eingang (Mikrofon) statt des Ausgangs (Lautsprecher)
audio-label-card = Karte
audio-error-no-output = kein Ausgang heißt { $name }
audio-error-several-outputs =
    { $count ->
       *[other] { $count } Ausgänge heißen { $name }; nennen Sie einen davon bei seinem Namen
    }
audio-error-no-input = kein Eingang heißt { $name }
audio-error-several-inputs =
    { $count ->
       *[other] { $count } Eingänge heißen { $name }; nennen Sie einen davon bei seinem Namen
    }
audio-error-no-default-output = es gibt keinen Standardausgang
audio-error-no-default-input = es gibt keinen Standardeingang
audio-error-no-app = keine App heißt { $name }
audio-error-several-apps =
    { $count ->
       *[other] { $count } Apps heißen { $name }; nennen Sie eine davon bei ihrer ID
    }
audio-error-no-card = keine Karte heißt { $name }
audio-error-several-cards =
    { $count ->
       *[other] { $count } Karten heißen { $name }; nennen Sie eine davon bei ihrem Namen
    }
audio-error-device-and-app = nennen Sie ein Gerät oder eine App, nicht beides

## status
audio-status = Das verwendete oder ein anderes Gerät zeigen und wie es eingestellt ist

## volume
audio-volume = Die Lautstärke ausgeben oder einstellen
audio-volume-help = Ohne LEVEL wird die Lautstärke ausgegeben. Eine Stummschaltung bleibt, wie sie ist.
audio-volume-level = Die Stufe von 0 bis 100 oder ein Schritt wie +5 oder -10
audio-volume-example-1 = den Ausgang auf 50 % stellen
audio-volume-example-2 = um 5 Punkte lauter machen
audio-volume-example-3 = das Mikrofon um 10 Punkte leiser machen
audio-volume-example-4 = das, was Firefox abspielt, auf 30 % stellen

## mute
audio-mute = Die Stummschaltung ausgeben oder einstellen
audio-mute-help = Ohne STATE wird die Stummschaltung ausgegeben.
audio-mute-state = Stumm schalten, Ton einschalten oder zwischen beidem wechseln
audio-mute-example-1 = den Ausgang stumm schalten oder den Ton wieder einschalten
audio-mute-example-2 = das Mikrofon stumm schalten

## list
audio-list = Die Geräte auflisten und das verwendete markieren
audio-list-empty = Es gibt keine Geräte.

## use
audio-use = Das zu verwendende Gerät wählen
audio-use-example-1 = über dieses Gerät abspielen

## watch
audio-watch = Das verwendete Gerät und seine Lautstärke ausgeben, jetzt und bei jeder Änderung

## apps
audio-apps = Die Apps auflisten, die abspielen oder aufnehmen
audio-apps-empty = Keine App ist auf einem Gerät.

## move
audio-move = Eine App auf ein anderes Gerät verschieben
audio-move-example-1 = das, was Firefox abspielt, über dieses Gerät ausgeben

## cards
audio-cards = Die Soundkarten und das Profil jeder Karte auflisten
audio-cards-empty = Es gibt keine Soundkarten.

## profile
audio-profile = Das Profil einer Soundkarte ausgeben oder einstellen
audio-profile-help = Ohne PROFILE wird es ausgegeben. Die Profile sind die, die das Angeschlossene zulässt.
audio-profile-card = Der Name oder die Beschreibung einer Karte, wie cards sie zeigt
audio-profile-profile = Das Profil, zu dem gewechselt wird
