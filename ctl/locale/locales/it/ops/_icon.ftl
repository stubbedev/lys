### lysctl icon

icon-summary = Le icone della barra e dei menu
icon-service = le icone
icon-installed = installata
icon-import-by-hand = importala a mano
icon-removed = rimosse
icon-opened = aperta
icon-copied = { $count ->
    [one] icona in { $directory }
   *[other] icone in { $directory }
}
icon-every-icon-there = Tutte le icone che la configurazione nomina sono installate.
icon-label-set = Set
icon-label-result = Esito
icon-label-prefix = Prefisso
icon-label-has = Contenuto
icon-label-site = Le sue icone
icon-label-installed-by = Installata con
icon-error-none-installed = nessuna icona è stata installata: { $failures }
icon-error-name-required = { $path } è un singolo file, la cui icona ha bisogno di un nome

## list
icon-list = Elenca le icone installate
icon-list-help = Le icone che corrispondono a QUERY vengono dalla più somigliante.
icon-list-query = Solo quelle il cui nome corrisponde a questo, come nel launcher
icon-list-set = Solo quelle di questo set
icon-list-example-1 = trova un’icona per spegnere le cose
icon-list-example-2 = elenca le icone importate
icon-list-empty = Nessuna icona del genere è installata.

## install
icon-install = Scarica icone da un set
icon-install-help = icon sets elenca i set, con i siti che ne mostrano le icone.
icon-install-set = Il set da cui scaricarle
icon-install-slug = Come il set chiama l’icona
icon-install-example-1 = installa tb-home-symbolic e tb-settings-symbolic

## import
icon-import = Installa icone da file SVG tuoi
icon-import-help = Un’icona si chiama cm-NAME-symbolic. Quelle di una cartella prendono il nome dai loro file e mantengono il prefisso di un set.
icon-import-path = Il file SVG o una cartella che li contiene
icon-import-name = Come chiamare l’icona di un singolo file
icon-import-example-1 = installa cm-logo-symbolic
icon-import-example-2 = installa tutte le icone di una cartella
icon-import-empty = Non contiene file SVG.

## remove
icon-remove = Rimuovi icone installate
icon-remove-help = Solo quelle nella tua cartella: ciò che lys fornisce resta.
icon-remove-name = L’icona, come la mostra list
icon-remove-confirm = Rimuovere { $icons }?

## export
icon-export = Copia tutte le icone installate in una cartella
icon-export-help = Su un altro computer, icon import le prende da lì.
icon-export-directory = Dove copiarle; viene creata se non c’è

## setup
icon-setup = Installa le icone fornite con lys

## sets
icon-sets = Elenca i set di icone da cui installare
icon-sets-empty = Non ci sono set di icone.

## missing
icon-missing = Elenca le icone che la configurazione nomina e che nessuno ha installato

## sync
icon-sync = Installa le icone che la configurazione nomina e che nessuno ha installato
icon-sync-help = Per una configurazione condivisa tra più computer. Le icone importate non si possono scaricare da nessuna parte; vengono nominate.

## open
icon-open = Apri la cartella delle tue icone nel file manager
