dropdown-battery-title = Accu

dropdown-battery-on-battery = Op accu
dropdown-battery-charging = Aan het opladen
dropdown-battery-plugged-in = Aangesloten
dropdown-battery-not-charging = Aangesloten, laadt niet op
dropdown-battery-critical = Kritiek

dropdown-battery-duration-hm = { $hours }u { $minutes }m
dropdown-battery-duration-m = { $minutes }m
dropdown-battery-time-remaining = Nog { $duration }
dropdown-battery-time-until-full = { $duration } tot vol

dropdown-battery-draw = Verbruik
dropdown-battery-input = Invoer
dropdown-battery-input-watts = { $watts } invoer
dropdown-battery-capacity = Capaciteit
dropdown-battery-charged = Opgeladen
dropdown-battery-health = Conditie

dropdown-battery-charge-limit = Laadlimiet
dropdown-battery-limit-to = Beperken tot { $threshold }%
dropdown-battery-charge-limit-not-supported = Laadlimiet wordt op dit apparaat niet ondersteund
dropdown-battery-health-cycles = Conditie, { $cycles ->
    [one] { $cycles } cyclus
   *[other] { $cycles } cycli
}
dropdown-battery-hold = Blijft op { $limit }% om de batterij te sparen
dropdown-battery-hold-until = Blijft op { $limit }% om de batterij te sparen; vol om { $time }
dropdown-battery-hold-off = Laadt tot 100%: geen laadlimiet ingesteld
dropdown-battery-full-requested = Laadt tot 100% tot je de stekker eruit haalt
dropdown-battery-full-unplug = Laadt tot 100% voor wanneer je meestal loskoppelt, vol om { $time }
dropdown-battery-full-event = Laadt tot 100% voor je afspraak om { $time }
dropdown-battery-charge-full = Nu volledig opladen
dropdown-battery-charge-full-failed = Kan volledig opladen niet starten

dropdown-battery-power-profile = Energieprofiel
dropdown-battery-profile-saver = Besparing
dropdown-battery-profile-balanced = Gebalanceerd
dropdown-battery-profile-performance = Prestaties
dropdown-battery-power-profile-not-available = De energieprofielendienst moet actief zijn

dropdown-battery-no-battery-title = Geen accu gedetecteerd
dropdown-battery-no-battery-description = Werkt op netstroom

dropdown-battery-devices = Apparaten

dropdown-battery-energy = Gebruiken veel energie
dropdown-battery-energy-none = Geen apps gebruiken veel energie
dropdown-battery-energy-measuring = Meten…
dropdown-battery-energy-cpu = { $percent }% van een CPU
dropdown-battery-energy-watts = { $watts }, { $percent }% van een CPU
dropdown-battery-energy-show = Tonen
dropdown-battery-energy-quit = Stoppen
dropdown-battery-energy-quit-failed = Kan { $app } niet stoppen
dropdown-battery-energy-show-failed = Kan { $app } niet tonen
dropdown-battery-paused = Gepauzeerd op batterij
dropdown-battery-paused-now = Gepauzeerd tot je de stroom aansluit
dropdown-battery-paused-failed = Kon niet pauzeren
dropdown-battery-paused-resume-failed = Kon niet verdergaan

battery-alert-low = Accu bijna leeg
battery-alert-critical = Accu kritiek laag
battery-alert-remaining = Nog { $percent }%
battery-alert-charged = Accu opgeladen
battery-alert-charged-body = Opgeladen tot { $percent }%, je kunt de lader loskoppelen
battery-alert-device-low = Accu van { $device } bijna leeg
battery-alert-device-critical = Accu van { $device } kritiek laag
battery-offer-low-power = Energiebesparing inschakelen?
battery-offer-low-power-body = Nog { $percent }%. Energiebesparing verlaagt de verversingssnelheid, dimt het scherm iets en vraagt minder vaak gegevens op tot je de lader aansluit.
battery-offer-low-power-action = Inschakelen
battery-sleep-drained = De laatste slaap kostte meer accu dan zou moeten
battery-sleep-drained-body = Hij verbruikte { $watts } W gedurende { $hours } u slaap, waarvan maar { $percent }% in de diepste slaapstand.
battery-sleep-blocked = Uit de diepe slaap gehouden door { $sources }
battery-sleep-blocked-more = Uit de diepe slaap gehouden door { $sources } en { $count ->
    [one] nog één
   *[other] nog { $count }
}; lysctl power sleeps toont ze allemaal
battery-sleep-hibernated = Daarna stond hij { $hours } u in winterslaap.
battery-sleep-never-deep-body = Hij verbruikte { $watts } W gedurende { $hours } u slaap zonder ooit de diepste slaapstand te bereiken.
battery-sleep-no-idle-body = Hij verbruikte { $watts } W gedurende { $hours } u slaap en kon niet dieper: de CPU's hebben geen slaapstand onder hlt, dus de processor bereikt pas een diepe stand als een kernel met een idle-stuurprogramma start.
battery-sleep-woken = Gewekt door { $sources }
battery-sleep-woken-unaccounted = Werd wakker zonder een getelde bron die het verklaart
battery-paused = Gepauzeerd op batterij
battery-paused-body = Gepauzeerd tot je de stroom aansluit: { $units }
battery-paused-resume = Hervatten voor deze sessie
battery-paused-keep = Laten doorlopen op batterij

battery-device-generic = Apparaat
battery-device-mouse = Muis
battery-device-touchpad = Touchpad
battery-device-keyboard = Toetsenbord
battery-device-controller = Controller
battery-device-pen = Pen
