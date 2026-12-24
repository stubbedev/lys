### lysctl file

file-summary = Il cestino, le unità, i percorsi di rete e la ricerca dei file
file-service-drives = il servizio delle unità
file-location-help = Una posizione è un percorso, oppure come sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ o mtp://1-3/ per ciò che si trova altrove.
file-param-password = La password del server, invece di quella conservata dal gestore dei file
file-param-file-or-folder = Un file o una cartella
file-param-drive = Il nome di un’unità, il suo dispositivo o dove è montata
file-label-drive = Unità
file-label-mounted-at = Montata in
file-label-target = Destinazione
file-label-from = Provenienza
file-label-trashed = Cestinato
file-transferred = { $count ->
    [one] { $count } file in { $to }
   *[other] { $count } file in { $to }
}
file-skipped = { $count ->
    [one] { $count } saltato
   *[other] { $count } saltati
}
file-written = { $size } in { $path }
file-deleted = { $count ->
    [one] { $count } file eliminato
   *[other] { $count } file eliminati
}
file-error-no-location = { $value } non è una posizione
file-error-find = trova { $value }
file-error-part = leggi una parte a partire da 0 e di al massimo { $longest } byte
file-error-too-long = ne restano più di { $longest } byte; leggine una parte di quella lunghezza
file-error-is-folder = { $path } è una cartella
file-error-read = leggi { $path }
file-error-not-regular = { $path } non è un file con un contenuto proprio
file-error-not-folder = { $path } non è una cartella
file-error-no-home = non c’è una cartella home
file-error-connect = connettiti a { $server }
file-error-auth = { $detail }; indica la password, oppure lascia che il gestore dei file la conservi
file-error-host-key = { $detail }; connettiti prima con il gestore dei file per considerarlo attendibile
file-error-certificate = { $detail }; connettiti invece con il gestore dei file per considerarlo attendibile
file-error-limit = il limite { $limit } non è compreso tra 1 e { $longest }
file-error-no-drive = nessuna unità si chiama { $name }
file-error-several-drives = { $count ->
    [one] { $count } unità si chiamano { $name }; indicane una per il suo dispositivo
   *[other] { $count } unità si chiamano { $name }; indicane una per il suo dispositivo
}
file-error-encrypted = { $drive } è cifrata; indica la sua passphrase
file-error-not-removable = { $drive } non è un’unità da scollegare; file unmount la smonta
file-error-no-shell = la shell, che raggiunge { $drive }, non è in esecuzione
file-error-drive-gone = { $drive } non c’è più
file-error-busy = { $detail } da { $holders }
file-error-no-trashed = nessun file nel cestino si chiama { $name }
file-error-several-trashed = { $count ->
    [one] { $count } file nel cestino si chiamano { $name }; indicane uno per il suo nome nel cestino
   *[other] { $count } file nel cestino si chiamano { $name }; indicane uno per il suo nome nel cestino
}
file-error-holds-unreachable = { $location } contiene file che non devono essere raggiunti
file-error-trash-unreachable = il cestino contiene file che non devono essere raggiunti

## search
file-search = Trova i file dalle parole nei loro nomi
file-search-help = La corrispondenza migliore viene per prima, i file usati di recente prima degli altri. Cache, risultati di compilazione e altre unità sono esclusi.
file-search-word = Una parte del nome, maiuscole o minuscole non contano
file-search-in = La cartella in cui cercare, altrimenti la cartella home
file-search-limit = Il numero massimo di file da elencare
file-search-hidden = Cerca anche tra i file nascosti
file-search-empty = Nessun file si chiama così.
file-search-example-1 = trova i nomi con entrambe le parole

## open
file-open = Apri file o link con l’app adatta
file-open-help = app default dice quale app è, e app openers quali altre ci sono.
file-open-target = Un file o un link
file-open-app = L’ID o il nome dell’app da usare
file-open-example-1 = apri un’immagine con un’altra app

## reveal
file-reveal = Mostra i file selezionati nel gestore dei file

## list
file-list = Elenca una cartella, anche su un server o un telefono
file-list-help = ls fa lo stesso per una cartella di questo computer. { file-location-help }
file-list-location = La cartella da elencare
file-list-empty = La cartella è vuota.
file-list-example-1 = elenca una cartella su un server
file-list-example-2 = accedi con la password contenuta in un file

## read
file-read = Stampa un file, anche su un server o un telefono
file-read-help = cat fa lo stesso per un file di questo computer. { ctl-content-help } Di un file più lungo di { $mebibytes } MiB viene letta una parte, indicata da uno scostamento e da una lunghezza; copy lo prende tutto. { file-location-help }
file-read-location = Il file da leggere
file-read-offset = Quanti byte saltare
file-read-length = Il numero massimo di byte da leggere, altrimenti tutto ciò che resta
file-read-example-1 = stampa un file su un server
file-read-example-2 = stampa una parte di un file

## write
file-write = Scrivi un testo in un file
file-write-help = Prende in un colpo solo il posto di tutto ciò che il file conteneva: chi legge il file ottiene il testo vecchio o quello nuovo. Le cartelle necessarie vengono create.
file-write-text = Cosa scrivere
file-write-path = Il file da scrivere
file-write-confirm = Scrivere { $size } in { $path }, al posto di ciò che contiene?
file-write-example-1 = scrivi ciò che contiene un altro file

## copy and move
file-transfer-to = La cartella in cui metterli
file-transfer-existing = Cosa fare quando un nome è già usato
file-transfer-confirm = Sostituire ciò che ha lo stesso nome in { $to }?
file-transfer-example-1 = invia un file a un server
file-transfer-example-2 = prendi le foto di un telefono
file-copy = Copia file verso o da un server, un telefono o un’unità
file-copy-help = cp fa lo stesso tra due cartelle di questo computer. Niente di ciò che c’è viene sovrascritto, a meno che l’esistente non vada sostituito. { file-location-help }
file-move = Sposta file verso o da un server, un telefono o un’unità
file-move-help = mv fa lo stesso tra due cartelle di questo computer. Ciò che non si può rinominare viene copiato per intero prima di rimuovere l’originale. Niente di ciò che c’è viene sovrascritto, a meno che l’esistente non vada sostituito. { file-location-help }

## trash
file-trash = Sposta i file nel cestino
file-trash-help = Ognuno va nel cestino dell’unità su cui si trova, e restore lo riporta indietro.

## list-trash
file-list-trash = Elenca ciò che c’è nel cestino di ogni unità
file-list-trash-empty = Il cestino è vuoto.

## restore
file-restore = Riporta i file dal cestino dove si trovavano
file-restore-help = Niente di ciò che nel frattempo si trova lì viene sovrascritto.
file-restore-file = Il suo nome nel cestino, come lo mostra list-trash, o il percorso che aveva

## empty-trash
file-empty-trash = Elimina per sempre tutto ciò che c’è nel cestino
file-empty-trash-confirm = Eliminare per sempre tutto ciò che c’è nel cestino?

## list-drives
file-list-drives = Elenca le unità e i telefoni e segna quelli montati
file-list-drives-empty = Nessuna unità è collegata.

## mount
file-mount = Monta un’unità, sbloccandola se è cifrata
file-mount-passphrase = Ciò che sblocca un’unità cifrata
file-mount-example-1 = monta un’unità dal suo nome
file-mount-example-2 = chiedi la passphrase e monta un’unità cifrata

## unmount
file-unmount = Smonta un’unità, che resta collegata

## eject
file-eject = Smonta un’unità e spegnila, per scollegarla

## watch
file-watch = Stampa ogni unità ora e quando viene collegata, montata o rimossa
