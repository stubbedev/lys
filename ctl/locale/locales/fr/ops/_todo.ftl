### lysctl todo

todo-summary = Les tâches et leurs listes
todo-param-todo = Le nom ou l’uid d’une tâche
todo-label-todo = Tâche
todo-label-due = Échéance
todo-label-list = Liste
todo-label-done = Faite
todo-empty = Il n’y a rien à faire.
todo-error-none-called = aucune tâche ne s’appelle { $name }
todo-error-several-called =
    { $count ->
       *[other] { $count } tâches s’appellent { $name } ; désignez-en une par son uid
    }

## list
todo-list = Lister les tâches à faire
todo-list-list = Le nom de la seule liste à afficher
todo-list-done = Lister plutôt les dernières tâches faites

## search
todo-search = Trouver des tâches par leurs mots
todo-search-words = Les mots à chercher
todo-search-empty = Aucune tâche ne contient ces mots.

## add
todo-create = Ajouter une tâche avec des mots
todo-create-help = Un jour, une heure, la répétition et !, !! ou !!! pour l’urgence sont compris.
todo-create-example = ajouter une tâche à faire pour lundi
todo-create-words = Que faire, et pour quand
todo-create-list = La liste où l’ajouter, l’habituelle si rien n’est donné

## edit
todo-edit = Modifier une tâche à faire
todo-edit-help = Seul ce qui est donné change. Les mots sont lus comme ceux d’une nouvelle tâche : un jour, une heure, la répétition et l’urgence changent ceux-ci, et le reste est son nouveau nom. Un autre jour, elle garde son heure.
todo-edit-example-1 = rendre une tâche due mardi, et plus urgente
todo-edit-example-2 = laisser une tâche sans échéance, dans une autre liste
todo-edit-words = Ce qui doit changer : un nouveau nom, un jour, une heure
todo-edit-list = La liste où la déplacer, avec ses parties et toutes ses occurrences
todo-edit-times = Quelles occurrences d’une tâche récurrente : celle-ci, celle-ci et les suivantes, ou toutes

## done
todo-done = Cocher une tâche

## reopen
todo-reopen = Remettre à faire une tâche faite

## delete
todo-delete = Supprimer une tâche et ses parties
todo-delete-confirm = Supprimer { $name } ?
todo-delete-help = Une tâche qui vous a été attribuée dans un document ou une discussion n’est supprimée que si son original peut l’être aussi.
todo-delete-originals = Supprimer aussi les originaux des tâches qui vous ont été attribuées dans un document ou une discussion, qui ne peuvent pas être rétablis
todo-delete-originals-confirm = Supprimer { $name } et les originaux, dans les documents et discussions, de ce qui vous a été attribué ? Ils ne peuvent pas être rétablis.

## watch
todo-watch = Afficher les tâches à faire, maintenant et quand elles changent
