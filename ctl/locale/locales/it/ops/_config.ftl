### lysctl config

config-summary = Le impostazioni del desktop
config-service = la configurazione
config-param-path = L’impostazione o la sezione
config-label-setting = Impostazione
config-label-value = Valore
config-label-set-by = Impostata da
config-label-section = Sezione
config-label-what-it-is = Che cos’è
config-not-overridden = non sovrascritta
config-dropped = annullata
config-every-override = Tutte le sovrascritture
config-error-no-section = nessuna sezione si chiama { $name }
config-error-not-set = { $path } non è impostata
config-error-no-default = { $path } non ha un valore predefinito

## list
config-list = Elenca le impostazioni con i loro valori e la loro origine
config-list-help = Un’impostazione è come la fornisce il desktop ({ $default }), impostata dal file di configurazione ({ $config }) o sovrascritta sopra di esso ({ $runtime }). Le chiavi API e i valori delle intestazioni di un fornitore di IA sono nascosti.
config-list-under = Solo le impostazioni di questa sezione
config-list-empty = Non ci sono impostazioni del genere.

## get
config-get = Stampa il valore di un’impostazione o di un’intera sezione
config-get-help = Ciò che stampa, config set lo riprende così com’è.
config-get-example-1 = stampa dove si trova la barra
config-get-example-2 = stampa tutte le impostazioni dell’orologio

## set
config-set = Sovrascrivi un’impostazione sopra il file di configurazione
config-set-help = Un’impostazione di testo prende il valore così com’è, ogni altra lo legge come YAML. Una shell in esecuzione si adegua subito.
config-set-value = Il valore, come lo stampa get
config-set-example-1 = sposta la barra
config-set-example-2 = imposta la sezione contenuta nello standard input

## reset
config-reset = Annulla la sovrascrittura di un’impostazione
config-reset-help = Torna a valere ciò che dice il file di configurazione, altrimenti il valore predefinito.
config-reset-path = L’impostazione

## reset-all
config-reset-all = Annulla tutte le sovrascritture
config-reset-all-help = Il file di configurazione resta com’è.
config-reset-all-confirm = Annullare tutte le impostazioni modificate al di fuori del file di configurazione?

## sections
config-sections = Elenca le sezioni in cui si trovano le impostazioni
config-sections-empty = Non ci sono sezioni.

## default
config-default = Stampa il valore di un’impostazione finché non viene impostata
config-default-help = Senza PATH sono tutte le impostazioni, come un file di configurazione che non cambia nulla.
config-default-example-1 = stampa dove si trova la barra finché non viene spostata
config-default-example-2 = conserva in un file tutte le impostazioni con i valori predefiniti

## schema
config-schema = Stampa lo schema JSON del file di configurazione
config-schema-help = Un editor lo usa per controllare e completare il file. La shell ne tiene una copia accanto al file, come schema.json.
