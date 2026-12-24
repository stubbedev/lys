### lysctl audio

audio-summary = Il volume, il muto, i dispositivi audio e le app che riproducono
audio-service = il servizio audio
audio-muted = muto
audio-unmuted = audio attivo
audio-none = nessuno
audio-param-device = Il nome o la descrizione di un dispositivo, come li mostra list
audio-param-app = Il nome di un’app, o il suo ID come lo mostra apps quando ce ne sono diverse
audio-param-input = L’ingresso (microfono) invece dell’uscita (altoparlanti)
audio-label-card = Scheda
audio-error-no-output = nessuna uscita si chiama { $name }
audio-error-several-outputs =
    { $count ->
       *[other] { $count } uscite si chiamano { $name }; indicane una con il suo nome
    }
audio-error-no-input = nessun ingresso si chiama { $name }
audio-error-several-inputs =
    { $count ->
       *[other] { $count } ingressi si chiamano { $name }; indicane uno con il suo nome
    }
audio-error-no-default-output = non c’è un’uscita predefinita
audio-error-no-default-input = non c’è un ingresso predefinito
audio-error-no-app = nessuna app si chiama { $name }
audio-error-several-apps =
    { $count ->
       *[other] { $count } app si chiamano { $name }; indicane una con il suo ID
    }
audio-error-no-card = nessuna scheda si chiama { $name }
audio-error-several-cards =
    { $count ->
       *[other] { $count } schede si chiamano { $name }; indicane una con il suo nome
    }
audio-error-device-and-app = indica un dispositivo o un’app, non entrambi

## status
audio-status = Mostra il dispositivo in uso, o un altro, e come è impostato

## volume
audio-volume = Stampa o imposta il volume
audio-volume-help = Senza LEVEL viene stampato il volume. Il muto resta com’è.
audio-volume-level = Il livello da 0 a 100, o un passo come +5 o -10
audio-volume-example-1 = imposta l’uscita al 50%
audio-volume-example-2 = alzalo di 5 punti
audio-volume-example-3 = abbassa il microfono di 10 punti
audio-volume-example-4 = imposta ciò che riproduce Firefox al 30%

## mute
audio-mute = Stampa o imposta il muto
audio-mute-help = Senza STATE viene stampato il muto.
audio-mute-state = Silenzia, riattiva l’audio o alterna tra i due
audio-mute-example-1 = silenzia l’uscita, o riattivala
audio-mute-example-2 = silenzia il microfono

## list
audio-list = Elenca i dispositivi e segna quello in uso
audio-list-empty = Non ci sono dispositivi.

## use
audio-use = Scegli il dispositivo da usare
audio-use-example-1 = riproduci tramite quel dispositivo

## watch
audio-watch = Stampa il dispositivo in uso e il suo volume, ora e quando cambiano

## apps
audio-apps = Elenca le app che riproducono o registrano
audio-apps-empty = Nessuna app è su un dispositivo.

## move
audio-move = Sposta un’app su un altro dispositivo
audio-move-example-1 = riproduci ciò che riproduce Firefox tramite quel dispositivo

## cards
audio-cards = Elenca le schede audio e il profilo di ciascuna
audio-cards-empty = Non ci sono schede audio.

## profile
audio-profile = Stampa o imposta il profilo di una scheda audio
audio-profile-help = Senza PROFILE viene stampato. I profili sono quelli che ciò che è collegato consente.
audio-profile-card = Il nome o la descrizione di una scheda, come li mostra cards
audio-profile-profile = Il profilo a cui passare
