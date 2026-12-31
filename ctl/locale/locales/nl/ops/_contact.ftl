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
contact-create = Een contact toevoegen
contact-create-example = een contact met een adres en een verjaardag toevoegen
contact-create-name = Hoe het contact heet
contact-create-email = Een adres om naar te schrijven; mag herhaald worden
contact-create-phone = Een nummer om te bellen; mag herhaald worden
contact-create-organization = Waar het contact werkt
contact-create-birthday = De verjaardag, als 1990-03-31, of --03-31 zonder jaar
contact-create-note = Een notitie over het contact
contact-create-book = Het adresboek om aan toe te voegen, het gebruikelijke als er geen is genoemd

## edit
contact-edit = Een contact wijzigen
contact-edit-help = Alleen wat opgegeven is verandert. De opgegeven adressen of nummers zijn daarna alle die er zijn.
contact-edit-example-1 = wijzigen waar een contact werkt, en de verjaardag vergeten
contact-edit-example-2 = een adres toevoegen aan het adres dat er is
contact-edit-book = Het adresboek om het contact naar te verplaatsen
contact-error-several-cards =
    { $count ->
       *[other] het contact heeft { $count } kaarten, en er kan er maar één tegelijk worden verplaatst: verplaats die in het venster Contacten
    }

## delete
contact-delete = Een contact verwijderen
contact-delete-help = Alle kaarten van het contact worden verwijderd, ook op de server van een account.
contact-delete-confirm = { $name } verwijderen?
contact-deleted = Verwijderd

## import
contact-import = De contacten van een .vcf-bestand toevoegen
contact-import-help = Een contact dat er al is, wordt zoals het bestand het heeft.
contact-import-file = Het .vcf-bestand
contact-imported =
    { $count ->
        [one] { $count } contact toegevoegd
       *[other] { $count } contacten toegevoegd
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

## watch
contact-watch = De contacten tonen, nu en wanneer ze veranderen
