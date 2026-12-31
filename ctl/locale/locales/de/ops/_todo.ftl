### lysctl todo

todo-summary = Die Aufgaben und ihre Listen
todo-param-todo = Der Name oder die UID einer Aufgabe
todo-label-todo = Aufgabe
todo-label-due = Fällig
todo-label-list = Liste
todo-label-done = Erledigt
todo-empty = Es gibt nichts zu tun.
todo-error-none-called = keine Aufgabe heißt { $name }
todo-error-several-called =
    { $count ->
       *[other] { $count } Aufgaben heißen { $name }; nennen Sie eine davon über ihre UID
    }

## list
todo-list = Die offenen Aufgaben auflisten
todo-list-list = Der Name der einzigen Liste, die gezeigt wird
todo-list-done = Stattdessen die zuletzt erledigten Aufgaben auflisten

## search
todo-search = Aufgaben über die Wörter darin finden
todo-search-words = Die gesuchten Wörter
todo-search-empty = Keine Aufgabe enthält diese Wörter.

## add
todo-create = Eine Aufgabe aus Worten hinzufügen
todo-create-help = Ein Tag, eine Uhrzeit, die Wiederholung und !, !! oder !!! für die Dringlichkeit werden verstanden.
todo-create-example = eine Aufgabe hinzufügen, die am Montag fällig ist
todo-create-words = Was zu tun ist, und bis wann
todo-create-list = Die Liste, zu der sie kommt, die übliche, wenn nicht angegeben

## edit
todo-edit = Eine offene Aufgabe ändern
todo-edit-help = Nur was angegeben ist, ändert sich. Die Wörter werden wie bei einer neuen Aufgabe gelesen: Tag, Uhrzeit, Wiederholung und Dringlichkeit ändern diese, und der Rest ist ihr neuer Name. An einem anderen Tag behält sie ihre Uhrzeit.
todo-edit-example-1 = eine Aufgabe am Dienstag fällig und dringender machen
todo-edit-example-2 = eine Aufgabe ohne Termin in eine andere Liste legen
todo-edit-words = Was anders werden soll: ein neuer Name, ein Tag, eine Uhrzeit
todo-edit-list = Die Liste, in die sie mit ihren Teilen und allen Malen kommt
todo-edit-times = Welche Male einer wiederkehrenden Aufgabe: dieses, dieses und spätere oder alle

## done
todo-done = Eine Aufgabe abhaken

## reopen
todo-reopen = Eine erledigte Aufgabe wieder öffnen

## delete
todo-delete = Eine Aufgabe mit ihren Teilen löschen
todo-delete-confirm = { $name } löschen?
todo-delete-help = Eine Aufgabe, die Ihnen in einem Dokument oder Chat zugewiesen wurde, wird nur gelöscht, wenn auch ihr Original dort gelöscht werden darf.
todo-delete-originals = Auch die Originale der Aufgaben löschen, die Ihnen in einem Dokument oder Chat zugewiesen wurden; sie lassen sich nicht zurückholen
todo-delete-originals-confirm = { $name } löschen, auch die Originale in Dokumenten und Chats von Aufgaben, die Ihnen zugewiesen wurden? Diese lassen sich nicht zurückholen.

## watch
todo-watch = Die offenen Aufgaben ausgeben, jetzt und wenn sie sich ändern
