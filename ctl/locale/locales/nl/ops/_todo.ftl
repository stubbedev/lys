### lysctl todo

todo-summary = De taken en hun lijsten
todo-param-todo = De naam of de uid van een taak
todo-label-todo = Taak
todo-label-due = Klaar voor
todo-label-list = Lijst
todo-label-done = Gedaan
todo-empty = Er is niets te doen.
todo-error-none-called = geen taak heet { $name }
todo-error-several-called =
    { $count ->
       *[other] { $count } taken heten { $name }; noem er een bij zijn uid
    }

## list
todo-list = Toon de taken die niet gedaan zijn
todo-list-list = De naam van de enige lijst om te tonen
todo-list-done = Toon in plaats daarvan de laatst gedane taken

## search
todo-search = Zoek taken op de woorden erin
todo-search-words = De woorden om te zoeken
todo-search-empty = Geen taak bevat deze woorden.

## add
todo-create = Voeg een taak toe met woorden
todo-create-help = Een dag, een tijd, de herhaling en !, !! of !!! voor hoe dringend hij is worden begrepen.
todo-create-example = voeg een taak toe voor maandag
todo-create-words = Wat te doen, en voor wanneer
todo-create-list = De lijst om hem aan toe te voegen, de gebruikelijke als niets opgegeven is

## edit
todo-edit = Wijzig een taak die niet gedaan is
todo-edit-help = Alleen wat opgegeven is verandert. De woorden worden gelezen als die van een nieuwe taak: een dag, een tijd, de herhaling en hoe dringend hij is veranderen die, en de rest is zijn nieuwe naam. Op een andere dag houdt hij zijn tijd.
todo-edit-example-1 = een taak op dinsdag zetten, en dringender maken
todo-edit-example-2 = een taak zonder datum in een andere lijst zetten
todo-edit-words = Wat anders moet worden: een nieuwe naam, een dag, een tijd
todo-edit-list = De lijst om hem naar te verplaatsen, met zijn onderdelen en al zijn keren
todo-edit-times = Welke keren van een terugkerende taak: deze, deze en latere, of alle

## done
todo-done = Vink een taak af

## reopen
todo-reopen = Zet een gedane taak weer open

## delete
todo-delete = Verwijder een taak met zijn onderdelen
todo-delete-confirm = { $name } verwijderen?
todo-delete-help = Een taak die je in een document of een chat is toegewezen, wordt alleen verwijderd als het origineel daar ook weg mag.
todo-delete-originals = Verwijder ook de originelen van taken die je in een document of een chat zijn toegewezen; die zijn niet terug te halen
todo-delete-originals-confirm = { $name } verwijderen, met de originelen in documenten en chats van wat je is toegewezen? Die zijn niet terug te halen.

## watch
todo-watch = Toon de taken die niet gedaan zijn, nu en wanneer ze veranderen
