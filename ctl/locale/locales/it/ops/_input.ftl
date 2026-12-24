### lysctl input

input-summary = I dispositivi di input, il layout della tastiera e i tasti di blocco
input-label-number = Numero
input-label-caps-lock = Bloc Maiusc
input-label-num-lock = Bloc Num
input-label-scroll-lock = Bloc Scorr
input-error-no-active-layout = la tastiera non ha un layout attivo
input-error-no-layout = nessun layout si chiama { $name }
input-error-several-layouts =
    { $count ->
       *[other] { $count } layout si chiamano { $name }; indicane uno con il suo numero
    }
input-error-delay = { $value } non è né { $off } né un tempo da 0ms a { $longest }ms

## list
input-list = Elenca i dispositivi di input
input-list-empty = Non ci sono dispositivi di input.

## layouts
input-layouts = Elenca i layout della tastiera e segna quello attivo
input-layouts-empty = La tastiera non ha layout.

## layout
input-layout = Mostra o sceglie il layout della tastiera
input-layout-layout = Il numero o il nome di un layout, come li elenca layouts, oppure { $next }
input-layout-example-1 = passa al layout successivo, e dall’ultimo al primo
input-layout-example-2 = scrivi con il layout danese

## locks
input-locks = Mostra quali tasti di blocco sono attivi

## sticky-keys
input-sticky-keys = Fa restare attivo per il tasto successivo un modificatore premuto da solo
input-sticky-keys-help = Premuto due volte, il modificatore resta attivo finché non lo premi di nuovo.
input-sticky-keys-state = Attivalo o disattivalo

## slow-keys
input-slow-keys = Accetta un tasto solo dopo che è stato tenuto premuto per un po’
input-slow-keys-delay = Quanto tenere premuto un tasto, oppure { $off }
input-slow-keys-example-1 = ignora i tasti appena sfiorati
input-slow-keys-example-2 = accetta subito ogni tasto
