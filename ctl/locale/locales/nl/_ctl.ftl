### lysctl en lys-mcp: wat elke opdracht zegt

ctl-summary = Het lys-bureaublad besturen

## Help
ctl-title-usage = Gebruik:
ctl-title-arguments = Argumenten
ctl-title-options = Opties
ctl-title-commands = Opdrachten
ctl-title-examples = Voorbeelden
ctl-title-more = Meer
ctl-title-exit-status = Afsluitstatus
ctl-area-shell = Shell
ctl-area-compositor = Compositor
ctl-area-media = Media en opname
ctl-area-system = Systeem
ctl-area-apps = Apps
ctl-option-json = Het resultaat als JSON tonen, een volgopdracht als één regel per waarde
ctl-option-help = Tonen hoe je de opdracht gebruikt
ctl-option-version = De versie tonen
ctl-option-yes = Het doen zonder te vragen
ctl-command-help = Tonen hoe je een opdracht gebruikt
ctl-command-completion = De aanvullingen voor een shell tonen
ctl-command-man = De handleidingpagina tonen
ctl-param-values = { $help } ({ $values })
ctl-param-default = { $help } ({ $default } als je het weglaat)
ctl-param-secret = { $help } ({ $stdin } vraagt erom, of leest de standaardinvoer)
ctl-param-stdin = { $help } ({ $stdin } leest de standaardinvoer)
ctl-exit-done = klaar
ctl-exit-failed = mislukt
ctl-exit-misused = de opdrachtregel klopt niet
ctl-exit-not-running = de dienst draait niet
ctl-exit-refused = geweigerd of geannuleerd
ctl-exit-other-version = de dienst spreekt een andere versie van zijn protocol
ctl-run-help = Voer '{ $command }' uit om te zien hoe je het gebruikt.
ctl-version = { $program } versie { $version }
ctl-man-section = Gebruikersopdrachten
ctl-man-name = Naam
ctl-man-synopsis = Overzicht
ctl-effect-read = Het verandert niets.
ctl-effect-write = Het verandert wat terug te draaien is.
ctl-effect-destructive = Wat het doet, kan niet ongedaan worden gemaakt.
ctl-effect-undoes = De getoonde opdracht draait het terug.
ctl-effect-undoes-sometimes = Wat het doet, kan niet ongedaan worden gemaakt, tenzij het de opdracht toont die het terugdraait.
ctl-effect-confirms = Het kan eerst vragen; { $flag } antwoordt ja.
ctl-content-help = Het wordt byte voor byte getoond. In JSON is het tekst, of base64-gegevens als het geen UTF-8-tekst is.

## Questions
ctl-confirm-choices = [j/N]
ctl-confirm-yes-short = j
ctl-confirm-yes = ja
ctl-enter-secret = { $what }:
ctl-secret-value = de waarde

## Results
ctl-yes = ja
ctl-no = nee

## Errors
ctl-cause = { $what }: { $detail }
ctl-error-operation = { $operation }: { $failure }
ctl-error-not-running = { $service } draait niet
ctl-error-not-running-provided = { $service } draait niet ({ $provider } levert het)
ctl-error-timeout = { $service } antwoordde niet op tijd
ctl-error-missing = { $name } ontbreekt
ctl-error-no-parameter = er is geen parameter { $name }
ctl-error-not-one-of = { $value } is niet een van { $values }
ctl-error-not-duration = { $value } is geen duur zoals 30s of 5m
ctl-error-not-utf8 = het is geen UTF-8-tekst
ctl-error-not-boolean = { $value } is true noch false
ctl-error-not-number = { $value } is geen getal
ctl-error-not-natural = { $value } is geen geheel getal van 0 tot { $largest }
ctl-error-not-integer = { $value } is geen geheel getal
ctl-error-not-array = { $name }: { $value } is geen array
ctl-error-not-json-type = { $name }: { $value } is geen JSON-waarde van het type { $type }
ctl-error-not-level = { $value } is geen niveau van 0 tot 100 en geen stap zoals +5 of -10
ctl-error-empty = het is leeg
ctl-error-no-path = "" is geen pad
ctl-error-find-file = het bestand { $value } vinden
ctl-error-unknown-account = onbekend account: { $name }
ctl-error-unknown-folder = onbekende map: { $name }
ctl-error-unknown-app = onbekende app: { $name }
ctl-error-unknown-path = onbekend pad: { $name }
ctl-error-unknown-launcher-row = onbekende regel van de starter: { $name }
ctl-error-write-json = het resultaat als JSON schrijven
ctl-error-write-result = het resultaat schrijven
ctl-error-nobody-to-ask = { $question } Er is niemand om het aan te vragen; { $flag } zegt ja
ctl-error-read-answer = het antwoord lezen
ctl-error-cancelled = geannuleerd
ctl-error-secret-on-command-line = { $name }: een geheim hoort niet op de opdrachtregel; geef { $stdin } om ernaar gevraagd te worden, of om het van de standaardinvoer te lezen
ctl-error-stdin-taken = { $name }: de standaardinvoer is al gelezen voor een andere waarde
ctl-error-read-stdin = { $name }: de standaardinvoer lezen
ctl-error-too-many = { $value } is één argument te veel
ctl-error-no-command = er is geen opdracht { $command }
ctl-error-no-command-near = er is geen opdracht { $command }; bedoelde je { $near }?
ctl-error-flag-value = ongeldig argument { $value } voor de optie '{ $flag }'
ctl-error-no-flag = onbekende optie: { $flag }
ctl-error-flag-needs-value = de optie heeft een argument nodig: { $flag }
ctl-error-flag-syntax = verkeerde schrijfwijze van een optie: { $flag }
ctl-error-shell = SHELL is een van { $shells }
ctl-error-write-completions = de aanvullingen voor { $shell } schrijven
ctl-error-write-manual = de handleidingpagina schrijven
ctl-error-read-terminal = de instellingen van de terminal lezen
ctl-error-hide-typing = voorkomen dat de terminal toont wat er wordt getypt
ctl-error-show-typing = de terminal weer laten tonen wat er wordt getypt
ctl-error-not-connected = dit programma is niet met de bus verbonden
ctl-error-close-bus = de verbinding met de bus sluiten

## Services
ctl-service-compositor = de compositor
ctl-service-shell = de shell

## What several nouns share
ctl-on = aan
ctl-off = uit
ctl-workspace-help = Een werkblad is zijn nummer, de naam die een werkbladregel het geeft, e+1 of e-1 voor het volgende of vorige open werkblad van alle uitvoeren, m+1 of m-1 voor dat van de uitvoer met de focus, leeg voor het laagste vrije nummer, of previous voor het werkblad dat eerder werd getoond.
ctl-toward-output = de naam, een richting vanaf de uitvoer met de focus, of next
ctl-error-no-focused-output = geen uitvoer heeft de focus
ctl-error-no-output-called = geen uitvoer heet { $name }
ctl-error-any-window = dit kan in elk venster terechtkomen, en er is een venster open dat niet bereikt mag worden
ctl-error-no-app-called = geen app heet { $name }
ctl-error-several-apps-called =
    { $count ->
       *[other] { $count } apps heten { $name }; noem er een bij zijn id
    }
ctl-to-undo = ongedaan maken met:
ctl-undo = Een wijziging ongedaan maken
ctl-undo-help = Een wijziging kan één keer ongedaan worden gemaakt, zolang { $program } draait.
ctl-undo-change = Wat de wijziging toonde
ctl-edit-clear = Een deel om leeg te maken; kan vaker worden opgegeven
ctl-error-edit-nothing = er is niets te wijzigen: zeg wat anders moet worden, of wat leeg moet
ctl-error-edit-both = { $part } is opgegeven en moet ook leeg worden
ctl-error-edit-empty = { $part } is leeg opgegeven: maak het leeg met { $flag }
ctl-param-account = De naam, het adres of de id van een account
ctl-error-no-account-called = geen account heet { $name }
ctl-error-several-accounts-called =
    { $count ->
       *[other] { $count } accounts heten { $name }; noem er een bij zijn id
    }
ctl-error-connection-gone = de verbinding { $uuid } bestaat niet meer

## Labels that many results have
ctl-label-name = Naam
ctl-label-state = Toestand
ctl-label-id = ID
ctl-label-uuid = UUID
ctl-label-output = Uitvoer
ctl-label-app = App
ctl-label-device = Apparaat
ctl-label-size = Grootte
ctl-label-icon = Pictogram
ctl-label-kind = Soort
ctl-label-address = Adres
ctl-label-workspace = Werkblad
ctl-label-volume = Volume
ctl-label-muted = Gedempt
ctl-label-used = Gebruikt
ctl-label-title = Titel
ctl-label-profile = Profiel
ctl-label-folder = Map
ctl-label-file = Bestand
ctl-label-path = Pad
ctl-label-description = Beschrijving
ctl-label-account = Account
ctl-label-layout = Indeling
ctl-label-type = Type
ctl-label-status = Status
ctl-label-total = Totaal
ctl-label-available = Beschikbaar
ctl-label-modified = Gewijzigd
ctl-label-date = Datum
ctl-label-automatic = Automatisch
ctl-label-port = Poort
ctl-label-error = Fout
