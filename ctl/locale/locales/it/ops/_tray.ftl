### lysctl tray

tray-summary = Gli elementi che le app mettono nell’area di notifica, e i loro menu
tray-service = l’area di notifica
tray-gone = rimosso
tray-label-menu = Menu
tray-label-entry = Voce
tray-label-enabled = Disponibile
tray-param-item = L’ID o il titolo di un elemento, come li mostra list
tray-error-no-item = nessun elemento dell’area di notifica si chiama { $name }
tray-error-several-items =
    { $count ->
       *[other] { $count } elementi dell’area di notifica si chiamano { $name }; indicane uno con il suo ID
    }
tray-error-no-choice = nessuna scelta si chiama { $name }
tray-error-several-choices =
    { $count ->
       *[other] { $count } scelte si chiamano { $name }; indicane una con il suo ID
    }

## list
tray-list = Elenca gli elementi dell’area di notifica
tray-list-help = Un elemento è { $active }, { $passive } quando la sua app non ha nulla da comunicare, o { $attention } quando chiede attenzione.
tray-list-empty = L’area di notifica è vuota.

## activate
tray-activate = Fa ciò che fa un clic su un elemento
tray-activate-help = Cosa sia lo decide la sua app. Un elemento che ha solo un menu non può essere attivato.

## menu
tray-menu = Elenca cosa si può scegliere nel menu di un elemento
tray-menu-help = Una voce di un sottomenu è elencata dopo i nomi dei sottomenu che la contengono. Un’app può rinumerare le sue voci ogni volta che il suo menu si apre.
tray-menu-empty = Il menu è vuoto.

## choose
tray-choose = Sceglie una voce nel menu di un elemento
tray-choose-entry = L’ID o l’etichetta di una voce, come li mostra menu
tray-choose-example-1 = scegli una voce dalla sua etichetta

## watch
tray-watch = Mostra ogni elemento ora e ogni volta che compare, cambia o scompare
