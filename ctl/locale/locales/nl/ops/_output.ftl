### lysctl output

output-summary = De uitvoeren: hun focus, hun stroom, hun licht en wat ze tonen
output-service-brightness = de helderheidsdienst
output-service-auto-brightness = de automatische helderheid
output-service-night-light = het nachtlicht
output-empty = Er zijn geen uitvoeren.
output-until-reload = Dit geldt tot lys-wm zijn configuratie opnieuw inleest.
output-when-enabled = Een uitgeschakelde uitvoer krijgt het zodra die wordt ingeschakeld.
output-param-name = De naam van de uitvoer
output-param-or-focused = De naam van de uitvoer; weggelaten die met focus
output-param-or-all = De naam van de uitvoer; weggelaten alle
output-param-toward = De uitvoer: { ctl-toward-output }
output-label-mode = Modus
output-label-scale = Schaal
output-label-position = Positie
output-label-rotation = Rotatie
output-label-zoom = Zoom
output-label-hdr = HDR
output-label-shader = Shader
output-label-shader-error = Shaderfout
output-label-frames = Beelden
output-is-primary = primair
output-mirrors = spiegelt { $output }
output-disabled = uitgeschakeld
output-preferred = voorkeur
output-not-supported = niet ondersteund
output-error-scale = { $value } is geen schaal boven 0
output-error-zoom = { $value } is geen in, out, reset of factor
output-error-not-dimmable = geen dimbare uitvoer heet { $name }
output-error-focus-unknown = het is niet bekend welke uitvoer de focus heeft; noem er een

## list
output-list = De uitvoeren tonen en die met focus markeren

## show
output-show = Een uitvoer tonen

## focus
output-focus = Een uitvoer focus geven, en het venster dat daar de focus heeft

## power
output-power = De uitvoeren aan- of uitzetten
output-power-help = Een uitvoer die uit staat, houdt zijn vensters, en alleen dit zet hem weer aan.
output-power-state = Aanzetten, uitzetten of naar de andere toestand wisselen
output-power-example-1 = alle uitvoeren uitzetten
output-power-example-2 = er een uitzetten, of weer aanzetten

## modes
output-modes = De modi tonen die de uitvoeren kunnen weergeven en de huidige markeren
output-modes-help = Ook uitgeschakelde uitvoeren worden getoond.

## mode
output-mode = De grootte en verversingsfrequentie van een uitvoer instellen
output-mode-help = modes toont wat een uitvoer kan weergeven. { output-when-enabled } { output-until-reload }
output-mode-mode = De grootte in pixels en na een @ de verversingsfrequentie in hertz; weggelaten de snelste
output-mode-example-1 = die grootte op 144 hertz tonen
output-mode-example-2 = die grootte zo snel tonen als de uitvoer kan

## scale
output-scale = Instellen hoe groot een uitvoer tekent
output-scale-help = { output-when-enabled } { output-until-reload }
output-scale-scale = Hoeveel keer de grootte van zijn pixels, van 0.25 tot 10
output-scale-example-1 = anderhalf keer zo groot tekenen

## rotate
output-rotate = Draaien of spiegelen wat een uitvoer toont
output-rotate-help = { output-when-enabled } { output-until-reload }
output-rotate-rotation = Hoe ver hij tegen de klok in is gedraaid, in graden; een gespiegelde nadat hij van links naar rechts is gespiegeld
output-rotate-example-1 = het tonen op een monitor die op zijn kant staat

## enable
output-enable = Een uitgeschakelde uitvoer terugzetten in de indeling

## disable
output-disable = Een uitvoer uit de indeling halen
output-disable-help = Zijn werkbladen verhuizen naar een andere uitvoer, wat power off niet doet. De laatste uitvoer die het bureaublad toont, blijft. { output-until-reload }

## primary
output-primary = Een uitvoer de primaire maken

## clear-primary
output-clear-primary = Geen enkele uitvoer primair laten

## mirror
output-mirror = Een uitvoer laten tonen wat een andere toont
output-mirror-shown = De naam van de uitvoer die hij toont
output-mirror-example-1 = het scherm van de laptop op de projector tonen

## unmirror
output-unmirror = Een uitvoer die een andere spiegelt weer eigen werkbladen geven

## create
output-create = Een virtuele uitvoer toevoegen en de naam ervan tonen
output-create-mode = De grootte in pixels en na een @ de verversingsfrequentie in hertz als die niet 60 is
output-create-name = De naam; weggelaten kiest lys-wm er een
output-create-scale = De schaal; weggelaten die van de configuratie
output-create-example-1 = een uitvoer toevoegen om te delen of te streamen
output-create-example-2 = er een toevoegen voor een tablet

## remove
output-remove = Een virtuele uitvoer verwijderen
output-remove-help = Zijn werkbladen verhuizen naar een andere uitvoer, zoals wanneer een kabel wordt losgetrokken.

## zoom
output-zoom = De uitvoer onder de aanwijzer vergroten
output-zoom-to = in, out, reset of een factor van 1 tot 16
output-zoom-example-1 = nog de helft meer vergroten, rond de aanwijzer
output-zoom-example-2 = drie keer vergroten
output-zoom-example-3 = weer alles tonen

## cast
output-cast = Een uitvoer tonen in de dynamische schermdelingen
output-cast-help = Een dynamische schermdeling loopt zonder onderbreking door als die op iets anders wordt gericht.

## frames
output-frames = De beelden tellen die elke uitvoer heeft getoond

## brightness
output-brightness = Tonen of instellen hoe helder een uitvoer is
output-brightness-help = Zonder LEVEL wordt de helderheid getoond. Een wijziging stopt bij het laagste niveau dat de configuratie van lys-shell toestaat, en het bereikte niveau wordt getoond.
output-brightness-level = Het niveau van 0 tot 100, of een stap zoals +5 of -10
output-brightness-example-1 = de uitvoer met focus op 50% zetten
output-brightness-example-2 = hem 10 punten verhogen
output-brightness-example-3 = een andere 10 punten verlagen

## resume-auto-brightness
output-resume-auto-brightness = Het licht in de kamer weer de helderheid laten bepalen
output-resume-auto-brightness-help = De automatische helderheid pauzeert wanneer de helderheid met de hand wordt gewijzigd.

## night-light
output-night-light = Tonen of instellen of de uitvoeren ’s nachts warmere kleuren tonen
output-night-light-help = Zonder STATE wordt het getoond, met de kleurtemperatuur zolang het aan staat. Een schema zet het bij de volgende wissel weer aan of uit.
output-night-light-state = Aan- of uitzetten, of wisselen tussen beide
output-night-light-example-1 = het aanzetten, of uitzetten als het aan staat

## preview-night-light
output-preview-night-light = { $seconds ->
    [one] Een kleurtemperatuur { $seconds } seconde lang tonen
   *[other] Een kleurtemperatuur { $seconds } seconden lang tonen
}
output-preview-night-light-help = Daarna tonen de uitvoeren weer wat ze ervoor toonden, het nachtlicht als het aan staat.
output-preview-night-light-kelvin = De kleurtemperatuur, van { $warmest }, de warmste, tot { $coolest }
output-preview-night-light-example-1 = zien hoe warm 3000 kelvin is
