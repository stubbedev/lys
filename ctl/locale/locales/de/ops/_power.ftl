### lysctl power

power-summary = Das Energieprofil, der Akku, der Energieverbrauch, der Ruhezustand und die Energieverwaltung der Geräte
power-service = der Energiedienst
power-off = aus
power-charge-summary = { $limit }, { $why }
power-charge-summary-full-by = { $limit }, { $why }, voll bis { $time }
power-health-capacity = { $percent }, { $full } von { $design } { $unit }
power-health-cycles = { $count ->
    [one] { $count } Ladezyklus
   *[other] { $count } Ladezyklen
}
power-health-both = { $capacity }, { $cycles }
power-sleep-summary = { $asleep }, { $depth }
power-label-charge = Laden
power-label-next-unplug = Nächstes Abstecken
power-label-health = Akkuzustand
power-label-energy = Energie
power-label-paused = Pausiert
power-label-last-sleep = Letzter Ruhezustand
power-label-limit = Grenze
power-label-resumes-under = Lädt wieder unter
power-label-full-by = Voll bis
power-label-dock = Dock
power-label-power = Leistung
power-label-cpu = CPU
power-label-gpu = GPU
power-label-wakeups = Aufwachen/s
power-label-impact = Anteil
power-label-unit = Unit
power-label-scope = Bereich
power-label-error = Fehler
power-label-slept = Eingeschlafen
power-label-for = Dauer
power-label-depth = Tiefe
power-label-deepest = Tiefster Zustand
power-label-drain = Verbrauch
power-label-woken-by = Geweckt von
power-label-kept-shallow-by = Flach gehalten von
power-label-hibernated = Im Ruhezustand auf Platte
power-label-policy = Richtlinie
power-label-left-to = Überlassen an
power-label-setting = Einstellung
power-label-value = Wert
power-label-why = Grund
power-label-usb-policy = USB-Richtlinie
power-label-product = Produkt
power-label-wakes-from = Weckt aus
power-label-stands-for = Steht für
power-error-without = es läuft auf diesem Rechner ohne { $part }
power-error-measure = { $time } lang messen

## status
power-status = Das Profil, den Akku, die aufgenommene Leistung, das Pausierte und den letzten Ruhezustand anzeigen
power-status-help = Ein Teil, ohne den lys-power läuft, etwa auf einem Rechner ohne die Hardware, ist aus. Das nächste Abstecken ist das, was die zu dieser Zeit der Woche aufgezeichneten Abstecker für heute vorhersagen.

## profile
power-profile = Das Energieprofil ausgeben oder wechseln
power-profile-help = Ohne PROFILE wird das aktive ausgegeben.
power-profile-profile = Das Profil, zu dem gewechselt wird
power-profile-example-1 = zum nächsten wechseln, vom sparsamsten bis zum schnellsten

## limit
power-limit = Den Ladestand ausgeben oder festlegen, bei dem der Akku aufhört zu laden
power-limit-help = Ohne PERCENT wird die Grenze ausgegeben, mit dem Grund, warum der Akku sie hält oder voll lädt. Eine Grenze von 100 hält nichts zurück.
power-limit-percent = Der Ladestand, bei dem aufgehört wird, in Prozent

## full
power-full = Bis zum nächsten Abstecken auf 100 % laden

## energy
power-energy = Die Energie anzeigen, die jede App verbraucht, die hungrigste zuerst
power-energy-help = Im Akkubetrieb misst lys-power ständig und antwortet sofort. Sonst beginnt es zu messen, und die Antwort wartet, bis die verlangte Zeit abgedeckt ist.
power-energy-for = Die Mindestdauer der Messung, bis zu { $longest }
power-energy-empty = Keine App war beschäftigt.
power-error-measure-time = { $time } ist keine Messdauer; sie beträgt höchstens { $longest }

## paused
power-paused = Die Hintergrund-Units auflisten, die im Akkubetrieb pausiert werden sollen, und welche pausiert sind
power-paused-empty = Keine Units sind zum Pausieren ausgewählt.

## resume
power-resume = Die pausierten Units bis zum nächsten Abstecken fortsetzen

## sleeps
power-sleeps = Anzeigen, wie die letzten Ruhezustände verliefen, den neuesten zuerst
power-sleeps-help = Jeweils, wie tief er war, was er dem Akku entnahm, was ihn flach hielt und was ihn weckte.
power-sleeps-empty = Es wurde noch kein Ruhezustand gemessen.

## devices
power-devices = Die Einstellung anzeigen, die jedes untätige Gerät abschaltet, und warum sie verwaltet oder in Ruhe gelassen wird
power-devices-help = Ein Wert, den lys-power noch setzen muss, wird mit dem angezeigt, zu dem er wechselt. Solange eine andere Energieverwaltung läuft, bleibt ihr jede Einstellung überlassen.
power-devices-empty = Kein Gerät hat eine Energieeinstellung.

## wakers
power-wakers = Die Geräte auflisten, die den Rechner wecken dürfen
power-wakers-help = Unter der USB-Richtlinie battery verlieren Wechsel-USB-Geräte das im Akkubetrieb; unter keep behält es jedes Gerät.
power-wakers-empty = Kein Gerät darf den Rechner wecken.
