### lysctl contact

contact-summary = De contacten en hun adresboeken
contact-service = de contactendienst
contact-param-contact = De naam, een adres of de id van een contact
contact-label-name = Naam
contact-label-email = E-mail
contact-label-phone = Telefoon
contact-label-organization = Organisatie
contact-label-title = Functie
contact-label-link = Link
contact-label-address = Adres
contact-label-birthday = Verjaardag
contact-label-note = Notitie
contact-label-date = Datum
contact-label-occasion = Gelegenheid
contact-label-years = Jaren
contact-label-book = Adresboek
contact-label-from = Staat in
contact-error-none-called = geen contact heet { $name }
contact-error-several-called =
    { $count ->
       *[other] { $count } contacten heten { $name }; noem er een met een adres of zijn id
    }
contact-error-no-book = geen adresboek heet { $name }
contact-error-several-books =
    { $count ->
       *[other] { $count } adresboeken heten { $name }; noem er een met zijn id
    }
contact-error-no-usual = er is geen adresboek voor een nieuw contact; noem er een
contact-error-not-day = { $value } is geen dag zoals 1990-03-31, of --03-31 zonder jaar

## list
contact-list = De contacten tonen
contact-list-help = Kaarten van dezelfde persoon in meerdere adresboeken zijn één contact.
contact-list-empty = Er zijn geen contacten.

## search
contact-search = Contacten vinden op alles wat hun kaarten zeggen
contact-search-help = Woorden worden aan hun begin herkend, ook initialen en delen van een nummer, zonder accenten. Wie het vaakst post krijgt, komt eerst.
contact-search-words = De woorden om te zoeken
contact-search-empty = Geen contact heeft deze woorden.

## show
contact-show = Een contact volledig tonen

## birthdays
contact-birthdays = De verjaardagen en jubilea tonen, de eerstvolgende eerst
contact-birthdays-empty = Geen contact heeft een verjaardag.

## new
contact-new = Een contact toevoegen
contact-new-example = een contact met een adres en een verjaardag toevoegen
contact-new-name = Hoe het contact heet
contact-new-email = Een adres om naar te schrijven; mag herhaald worden
contact-new-phone = Een nummer om te bellen; mag herhaald worden
contact-new-organization = Waar het contact werkt
contact-new-birthday = De verjaardag, als 1990-03-31, of --03-31 zonder jaar
contact-new-note = Een notitie over het contact
contact-new-book = Het adresboek om aan toe te voegen, het gebruikelijke als er geen is genoemd

## delete
contact-delete = Een contact verwijderen
contact-delete-help = Alle kaarten van het contact worden verwijderd, ook op de server van een account. De opdracht die ze terughaalt, wordt getoond.
contact-delete-confirm = { $name } verwijderen?
contact-deleted = Verwijderd; ongedaan maken met:

## undo
contact-undo = Een wijziging ongedaan maken
contact-undo-help = Een wijziging kan één keer ongedaan worden gemaakt, zolang lys-contacts draait.
contact-undo-change = Wat de wijziging toonde

## import
contact-import = De contacten van een .vcf-bestand toevoegen
contact-import-help = Een contact dat er al is, wordt zoals het bestand het heeft.
contact-import-file = Het .vcf-bestand
contact-imported =
    { $count ->
        [one] { $count } contact toegevoegd; ongedaan maken met:
       *[other] { $count } contacten toegevoegd; ongedaan maken met:
    }

## export
contact-export = Contacten naar een .vcf-bestand schrijven
contact-export-file = Het bestand om te schrijven
contact-export-contacts = De contacten om te schrijven, alle als er geen zijn genoemd
contact-exported =
    { $count ->
        [one] { $count } contact geschreven
       *[other] { $count } contacten geschreven
    }

## books
contact-books = De adresboeken tonen
contact-books-help = Een adresboek staat alleen bij lys-contacts, in een map met .vcf-bestanden of op de server van een account.

## sync
contact-sync = De adresboeken nu synchroniseren
