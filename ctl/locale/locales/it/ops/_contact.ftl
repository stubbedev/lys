### lysctl contact

contact-summary = I contatti e le loro rubriche
contact-service = il servizio dei contatti
contact-param-contact = Il nome, un indirizzo o l’id di un contatto
contact-label-name = Nome
contact-label-email = Email
contact-label-phone = Telefono
contact-label-organization = Organizzazione
contact-label-title = Qualifica
contact-label-link = Link
contact-label-address = Indirizzo
contact-label-birthday = Compleanno
contact-label-note = Nota
contact-label-date = Data
contact-label-occasion = Occasione
contact-label-years = Anni
contact-label-book = Rubrica
contact-label-from = Si trova in
contact-error-none-called = nessun contatto si chiama { $name }
contact-error-several-called =
    { $count ->
       *[other] { $count } contatti si chiamano { $name }; indicane uno con un indirizzo o il suo id
    }
contact-error-no-book = nessuna rubrica si chiama { $name }
contact-error-several-books =
    { $count ->
       *[other] { $count } rubriche si chiamano { $name }; indicane una con il suo id
    }
contact-error-no-usual = non c’è una rubrica per un nuovo contatto; indicane una
contact-error-not-day = { $value } non è un giorno come 1990-03-31, o --03-31 senza l’anno

## list
contact-list = Elencare i contatti
contact-list-help = Le schede della stessa persona in più rubriche sono un solo contatto.
contact-list-empty = Non ci sono contatti.

## search
contact-search = Trovare contatti da tutto ciò che dicono le loro schede
contact-search-help = Le parole si trovano dal loro inizio, anche le iniziali e parti di un numero, senza accenti. Prima vengono quelli a cui si scrive di più.
contact-search-words = Le parole da cercare
contact-search-empty = Nessun contatto ha queste parole.

## show
contact-show = Mostrare un contatto per intero

## birthdays
contact-birthdays = Elencare i compleanni e gli anniversari, prima il prossimo
contact-birthdays-empty = Nessun contatto ha un compleanno.

## new
contact-create = Aggiungere un contatto
contact-create-example = aggiungere un contatto con un indirizzo e un compleanno
contact-create-name = Come si chiama il contatto
contact-create-email = Un indirizzo a cui scrivere; si può ripetere
contact-create-phone = Un numero da chiamare; si può ripetere
contact-create-organization = Dove lavora il contatto
contact-create-birthday = Il compleanno, come 1990-03-31, o --03-31 senza l’anno
contact-create-note = Una nota sul contatto
contact-create-book = La rubrica a cui aggiungere, la solita se non indicata

## edit
contact-edit = Modificare un contatto
contact-edit-help = Cambia solo ciò che è indicato. Gli indirizzi o i numeri indicati sono poi tutti quelli che ci sono.
contact-edit-example-1 = cambiare dove lavora un contatto, e dimenticare il compleanno
contact-edit-example-2 = aggiungere un indirizzo a quello che c’è
contact-edit-book = La rubrica in cui spostare il contatto
contact-error-several-cards =
    { $count ->
       *[other] il contatto ha { $count } schede, e se ne può spostare solo una alla volta: spostarla nella finestra Contatti
    }

## delete
contact-delete = Eliminare un contatto
contact-delete-help = Tutte le schede del contatto vengono eliminate, anche sul server di un account.
contact-delete-confirm = Eliminare { $name }?
contact-deleted = Eliminato

## import
contact-import = Aggiungere i contatti di un file .vcf
contact-import-help = Quello che c’è già diventa come lo ha il file.
contact-import-file = Il file .vcf
contact-imported =
    { $count ->
        [one] { $count } contatto aggiunto
       *[other] { $count } contatti aggiunti
    }

## export
contact-export = Scrivere contatti in un file .vcf
contact-export-file = Il file da scrivere
contact-export-contacts = I contatti da scrivere, tutti se non indicati
contact-exported =
    { $count ->
        [one] { $count } contatto scritto
       *[other] { $count } contatti scritti
    }

## books
contact-books = Elencare le rubriche
contact-books-help = Una rubrica è tenuta solo da lys-contacts, in una cartella di file .vcf o sul server di un account.

## sync
contact-sync = Sincronizzare ora le rubriche

## watch
contact-watch = Mostra i contatti, ora e quando cambiano
