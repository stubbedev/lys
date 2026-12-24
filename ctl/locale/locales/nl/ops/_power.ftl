### lysctl power

power-summary = Het energieprofiel, de batterij, het energieverbruik, de slaapstand en het energiebeheer van apparaten
power-service = de energiedienst
power-off = uit
power-charge-summary = { $limit }, { $why }
power-charge-summary-full-by = { $limit }, { $why }, vol om { $time }
power-health-capacity = { $percent }, { $full } van { $design } { $unit }
power-health-cycles = { $count ->
    [one] { $count } laadcyclus
   *[other] { $count } laadcycli
}
power-health-both = { $capacity }, { $cycles }
power-sleep-summary = { $asleep }, { $depth }
power-label-charge = Opladen
power-label-next-unplug = Volgende keer loskoppelen
power-label-health = Batterijconditie
power-label-energy = Energie
power-label-paused = Gepauzeerd
power-label-last-sleep = Laatste slaap
power-label-limit = Grens
power-label-resumes-under = Laadt weer onder
power-label-full-by = Vol om
power-label-dock = Dock
power-label-power = Vermogen
power-label-cpu = CPU
power-label-gpu = GPU
power-label-wakeups = Wekmomenten/s
power-label-impact = Impact
power-label-unit = Unit
power-label-scope = Bereik
power-label-error = Fout
power-label-slept = Geslapen
power-label-for = Duur
power-label-depth = Diepte
power-label-deepest = Diepste toestand
power-label-drain = Verbruik
power-label-woken-by = Gewekt door
power-label-kept-shallow-by = Licht gehouden door
power-label-hibernated = In sluimerstand
power-label-policy = Beleid
power-label-left-to = Overgelaten aan
power-label-setting = Instelling
power-label-value = Waarde
power-label-why = Reden
power-label-usb-policy = USB-beleid
power-label-product = Product
power-label-wakes-from = Wekt uit
power-label-stands-for = Staat voor
power-error-without = het draait op deze computer zonder { $part }
power-error-measure = { $time } meten

## status
power-status = Het profiel, de batterij, het opgenomen vermogen, wat gepauzeerd is en de laatste slaap tonen
power-status-help = Een onderdeel waar lys-power zonder draait, zoals op een computer zonder die hardware, staat uit. De volgende keer loskoppelen is wat de op dit moment van de week vastgelegde keren loskoppelen voor vandaag voorspellen.

## profile
power-profile = Het energieprofiel tonen of wisselen
power-profile-help = Zonder PROFILE wordt het actieve getoond.
power-profile-profile = Het profiel om naar te wisselen
power-profile-example-1 = naar het volgende gaan, van het zuinigste naar het snelste

## limit
power-limit = De lading tonen of instellen waarbij de batterij stopt
power-limit-help = Zonder PERCENT wordt de grens getoond, met de reden waarom de batterij inhoudt of vol laadt. Een grens van 100 houdt niets in.
power-limit-percent = De lading waarbij gestopt wordt, in procent

## full
power-full = Tot de volgende keer loskoppelen tot 100% laden

## energy
power-energy = De energie tonen die elke app gebruikt, de hongerigste eerst
power-energy-help = Op batterij meet lys-power voortdurend en antwoordt het meteen. Anders begint het te meten, en wacht het antwoord tot de gevraagde tijd gedekt is.
power-energy-for = De minste tijd om over te meten, tot { $longest }
power-energy-empty = Geen app was bezig.
power-error-measure-time = { $time } is geen meettijd; die is hoogstens { $longest }

## paused
power-paused = De achtergrondunits tonen die op batterij gepauzeerd worden, en welke gepauzeerd zijn
power-paused-empty = Er zijn geen units gekozen om te pauzeren.

## resume
power-resume = De gepauzeerde units hervatten tot de volgende keer loskoppelen

## sleeps
power-sleeps = Tonen hoe de laatste slaapperiodes verliepen, de nieuwste eerst
power-sleeps-help = Elk met hoe diep ze was, wat ze uit de batterij haalde, wat haar licht hield en wat haar wekte.
power-sleeps-empty = Er is nog geen slaap gemeten.

## devices
power-devices = De instelling tonen die elk inactief apparaat uitschakelt, en waarom ze beheerd of met rust gelaten wordt
power-devices-help = Een waarde die lys-power nog moet instellen, wordt getoond met de waarde waarnaar ze gaat. Zolang een ander energiebeheer draait, wordt elke instelling daaraan overgelaten.
power-devices-empty = Geen apparaat heeft een energie-instelling.

## wakers
power-wakers = De apparaten tonen die de computer mogen wekken
power-wakers-help = Onder het USB-beleid battery verliezen verwisselbare USB-apparaten dat op batterij; onder keep houdt elk apparaat het.
power-wakers-empty = Geen apparaat mag de computer wekken.
