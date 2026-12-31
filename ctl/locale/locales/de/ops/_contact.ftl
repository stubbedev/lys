### lysctl contact

contact-summary = Die Kontakte und ihre Adressbücher
contact-service = der Kontaktdienst
contact-param-contact = Der Name, eine Adresse oder die ID eines Kontakts
contact-label-name = Name
contact-label-email = E-Mail
contact-label-phone = Telefon
contact-label-organization = Organisation
contact-label-title = Position
contact-label-link = Link
contact-label-address = Adresse
contact-label-birthday = Geburtstag
contact-label-note = Notiz
contact-label-date = Datum
contact-label-occasion = Anlass
contact-label-years = Jahre
contact-label-book = Adressbuch
contact-label-from = Liegt in
contact-error-none-called = kein Kontakt heißt { $name }
contact-error-several-called =
    { $count ->
       *[other] { $count } Kontakte heißen { $name }; nennen Sie einen davon über eine Adresse oder seine ID
    }
contact-error-no-book = kein Adressbuch heißt { $name }
contact-error-several-books =
    { $count ->
       *[other] { $count } Adressbücher heißen { $name }; nennen Sie eines davon über seine ID
    }
contact-error-no-usual = es gibt kein Adressbuch für neue Kontakte; nennen Sie eines
contact-error-not-day = { $value } ist kein Tag wie 1990-03-31 oder ohne Jahr --03-31

## list
contact-list = Die Kontakte auflisten
contact-list-help = Karten derselben Person in mehreren Adressbüchern sind ein Kontakt.
contact-list-empty = Es gibt keine Kontakte.

## search
contact-search = Kontakte über alles finden, was ihre Karten sagen
contact-search-help = Wörter werden an ihrem Anfang erkannt, auch Initialen und Teile einer Nummer, ohne Akzente. Wem am meisten geschrieben wird, kommt zuerst.
contact-search-words = Die gesuchten Wörter
contact-search-empty = Kein Kontakt hat diese Wörter.

## show
contact-show = Einen Kontakt ganz zeigen

## birthdays
contact-birthdays = Die Geburts- und Jahrestage auflisten, der nächste zuerst
contact-birthdays-empty = Kein Kontakt hat einen Geburtstag.

## new
contact-create = Einen Kontakt hinzufügen
contact-create-example = einen Kontakt mit Adresse und Geburtstag hinzufügen
contact-create-name = Wie der Kontakt heißt
contact-create-email = Eine Adresse, an die geschrieben wird; mehrmals möglich
contact-create-phone = Eine Nummer zum Anrufen; mehrmals möglich
contact-create-organization = Wo der Kontakt arbeitet
contact-create-birthday = Der Geburtstag, als 1990-03-31 oder ohne Jahr --03-31
contact-create-note = Eine Notiz zum Kontakt
contact-create-book = Das Adressbuch dafür, das übliche, wenn nicht angegeben

## edit
contact-edit = Einen Kontakt ändern
contact-edit-help = Nur was angegeben ist, ändert sich. Die angegebenen Adressen oder Nummern sind danach alle, die es gibt.
contact-edit-example-1 = ändern, wo ein Kontakt arbeitet, und den Geburtstag vergessen
contact-edit-example-2 = der vorhandenen Adresse eine hinzufügen
contact-edit-book = Das Adressbuch, in das der Kontakt kommt
contact-error-several-cards =
    { $count ->
       *[other] der Kontakt hat { $count } Karten, und nur eine kann auf einmal verschoben werden: verschieben Sie sie im Fenster der Kontakte
    }

## delete
contact-delete = Einen Kontakt löschen
contact-delete-help = Alle Karten des Kontakts werden gelöscht, auch auf dem Server eines Kontos.
contact-delete-confirm = { $name } löschen?
contact-deleted = Gelöscht

## import
contact-import = Die Kontakte einer .vcf-Datei hinzufügen
contact-import-help = Einer, den es schon gibt, wird so, wie die Datei ihn hat.
contact-import-file = Die .vcf-Datei
contact-imported =
    { $count ->
        [one] { $count } Kontakt hinzugefügt
       *[other] { $count } Kontakte hinzugefügt
    }

## export
contact-export = Kontakte in eine .vcf-Datei schreiben
contact-export-file = Die Datei, die geschrieben wird
contact-export-contacts = Die Kontakte dafür, alle, wenn nicht angegeben
contact-exported =
    { $count ->
        [one] { $count } Kontakt geschrieben
       *[other] { $count } Kontakte geschrieben
    }

## books
contact-books = Die Adressbücher auflisten
contact-books-help = Ein Adressbuch liegt bei lys-contacts allein, in einem Ordner mit .vcf-Dateien oder auf dem Server eines Kontos.

## sync
contact-sync = Die Adressbücher jetzt abgleichen

## watch
contact-watch = Die Kontakte ausgeben, jetzt und wenn sie sich ändern
