### lysctl app

app-summary = De geïnstalleerde apps, en welke wat opent
app-param-app = De id of de naam van een app, zoals list die toont
app-param-type = Een type zoals image/png, een bestandsextensie zoals .png, of het begin van een link zoals https:
app-label-comment = Opmerking
app-label-command = Opdracht
app-label-opens = Opent
app-label-action = Actie
app-no-opener = geen app opent { $type }
app-error-action-and-target = een actie opent geen bestanden: geef een doel of een actie op, niet allebei
app-error-reach-portal = het portaal bereiken, dat eigen standaardapps bijhoudt
app-error-unknown-ending = er is geen bestandstype bekend dat eindigt op { $ending }
app-error-not-type = { $value } is geen type zoals image/png, .png of https:

## list
app-list = Toon de apps
app-list-all = Toon ook de apps die menu’s weglaten
app-list-empty = Er zijn geen apps.

## show
app-show = Toon een app, zijn opdracht en zijn acties

## start
app-start = Start een app, met bestanden of links als die opgegeven zijn
app-start-help = De app leeft langer dan de terminal waaruit hij gestart is.
app-start-example-1 = open een link in Firefox
app-start-example-2 = start hem met een van de acties die show toont
app-start-target = Een bestand of link om te openen
app-start-action = Een van de acties van de app

## run
app-run = Voer een opdracht uit die langer leeft dan de terminal
app-run-help = De opdracht draait zonder shell en zonder in- of uitvoer, in de huidige map. Zet -- voor een opdracht met eigen opties.
app-run-example-1 = speel een bestand af tot mpv gesloten wordt
app-run-example-2 = voer een shellregel uit
app-run-command = Het programma, dan zijn argumenten

## openers
app-openers = Toon de apps die een type openen en markeer de standaard
app-openers-example-1 = toon wat een PDF-document opent
app-openers-empty = Geen app opent dit type.

## default
app-default = Toon of kies de app die een type opent
app-default-help = Zonder APP wordt de standaard getoond.
app-default-example-1 = toon wat een PDF-document opent
app-default-example-2 = open links in Firefox
app-default-app = De id of de naam van de app die je vanaf nu gebruikt

## reset-default
app-reset-default = Laat het systeem weer de app kiezen die een type opent
