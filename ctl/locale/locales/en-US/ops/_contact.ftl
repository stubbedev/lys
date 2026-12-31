### lysctl contact

contact-summary = The contacts and their address books
contact-service = the contacts service
contact-param-contact = The name, an address or the id of a contact
contact-label-name = Name
contact-label-email = Email
contact-label-phone = Phone
contact-label-organization = Organisation
contact-label-title = Title
contact-label-link = Link
contact-label-address = Address
contact-label-birthday = Birthday
contact-label-note = Note
contact-label-date = Date
contact-label-occasion = Occasion
contact-label-years = Years
contact-label-book = Address book
contact-label-from = Kept in
contact-error-none-called = no contact is called { $name }
contact-error-several-called =
    { $count ->
       *[other] { $count } contacts are called { $name }; name one of them by an address or its id
    }
contact-error-no-book = no address book is called { $name }
contact-error-several-books =
    { $count ->
       *[other] { $count } address books are called { $name }; name one of them by its id
    }
contact-error-no-usual = there is no address book for a new contact; name one
contact-error-not-day = { $value } is not a day such as 1990-03-31, or --03-31 without its year

## list
contact-list = List the contacts
contact-list-help = Cards of the same person in several address books are one contact.
contact-list-empty = There are no contacts.

## search
contact-search = Find contacts by any of what their cards say
contact-search-help = Words are found by how they begin, initials and parts of a number too, without accents. Those written to most come first.
contact-search-words = The words to look for
contact-search-empty = No contact has these words.

## show
contact-show = Show a contact in full

## birthdays
contact-birthdays = List the birthdays and anniversaries, the next one first
contact-birthdays-empty = No contact has a birthday.

## new
contact-create = Add a contact
contact-create-example = add a contact with an address and a birthday
contact-create-name = What the contact is called
contact-create-email = An address to write to, which can be given again
contact-create-phone = A number to call, which can be given again
contact-create-organization = Where the contact works
contact-create-birthday = The birthday, as 1990-03-31, or --03-31 without its year
contact-create-note = A note about the contact
contact-create-book = The address book to add to, the usual one unless given

## edit
contact-edit = Change a contact
contact-edit-help = Only what is given changes. The addresses or numbers that are given are then all there are.
contact-edit-example-1 = change where a contact works, and forget the birthday
contact-edit-example-2 = add an address to the one there is
contact-edit-book = The address book to move the contact to
contact-error-several-cards =
    { $count ->
       *[other] the contact has { $count } cards, and only one can be moved at a time: move it in the Contacts window
    }

## delete
contact-delete = Delete a contact
contact-delete-help = All cards of the contact are deleted, on the server of an account too.
contact-delete-confirm = Delete { $name }?
contact-deleted = Deleted

## import
contact-import = Add the contacts of a .vcf file
contact-import-help = One that is there already becomes as the file has it.
contact-import-file = The .vcf file
contact-imported =
    { $count ->
        [one] { $count } contact added
       *[other] { $count } contacts added
    }

## export
contact-export = Write contacts to a .vcf file
contact-export-file = The file to write
contact-export-contacts = The contacts to write, all of them unless given
contact-exported =
    { $count ->
        [one] { $count } contact written
       *[other] { $count } contacts written
    }

## books
contact-books = List the address books
contact-books-help = An address book is kept by lys-contacts alone, in a folder of .vcf files or on the server of an account.

## sync
contact-sync = Sync the address books now

## watch
contact-watch = Print the contacts, now and when they change
