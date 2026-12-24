### lysctl input

input-summary = Die Eingabegeräte, die Tastaturbelegung und die Feststelltasten
input-label-number = Nummer
input-label-caps-lock = Feststelltaste
input-label-num-lock = Num-Taste
input-label-scroll-lock = Rollen-Taste
input-error-no-active-layout = die Tastatur hat keine aktive Belegung
input-error-no-layout = keine Belegung heißt { $name }
input-error-several-layouts =
    { $count ->
       *[other] { $count } Belegungen heißen { $name }; nennen Sie eine davon über ihre Nummer
    }
input-error-delay = { $value } ist weder { $off } noch eine Zeit von 0ms bis { $longest }ms

## list
input-list = Die Eingabegeräte auflisten
input-list-empty = Es gibt keine Eingabegeräte.

## layouts
input-layouts = Die Belegungen der Tastatur auflisten und die aktive markieren
input-layouts-empty = Die Tastatur hat keine Belegung.

## layout
input-layout = Die Tastaturbelegung ausgeben oder wählen
input-layout-layout = Die Nummer oder der Name einer Belegung, wie layouts sie auflistet, oder { $next }
input-layout-example-1 = zur nächsten Belegung wechseln, von der letzten zur ersten
input-layout-example-2 = mit der dänischen Belegung tippen

## locks
input-locks = Anzeigen, welche Feststelltasten aktiv sind

## sticky-keys
input-sticky-keys = Eine allein gedrückte Sondertaste für die nächste Taste halten
input-sticky-keys-help = Zweimal gedrückt bleibt die Sondertaste aktiv, bis sie erneut gedrückt wird.
input-sticky-keys-state = Ein- oder ausschalten

## slow-keys
input-slow-keys = Eine Taste erst annehmen, wenn sie eine Weile gehalten wurde
input-slow-keys-delay = Wie lange eine Taste gehalten werden muss, oder { $off }
input-slow-keys-example-1 = nur gestreifte Tasten ignorieren
input-slow-keys-example-2 = jede Taste sofort annehmen
