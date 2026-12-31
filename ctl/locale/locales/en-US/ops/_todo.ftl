### lysctl todo

todo-summary = The todos and their lists
todo-param-todo = The name or the uid of a todo
todo-label-todo = Todo
todo-label-due = Due
todo-label-list = List
todo-label-done = Done
todo-empty = There is nothing to do.
todo-error-none-called = no todo is called { $name }
todo-error-several-called =
    { $count ->
       *[other] { $count } todos are called { $name }; name one of them by its uid
    }

## list
todo-list = List the todos that are not done
todo-list-list = The name of the only list to show
todo-list-done = List the last todos that are done instead

## search
todo-search = Find todos by the words in them
todo-search-words = The words to look for
todo-search-empty = No todo has these words.

## add
todo-create = Add a todo from words
todo-create-help = A day, a time, how it repeats and !, !! or !!! for how urgent it is are understood.
todo-create-example = add a todo that is due on Monday
todo-create-words = What to do, and by when
todo-create-list = The list to add it to, the usual one unless given

## edit
todo-edit = Change a todo that is not done
todo-edit-help = Only what is given changes. The words are read as those of a new todo: a day, a time, how it repeats and how urgent it is change those, and what is left is its new name. On another day it keeps its time.
todo-edit-example-1 = have a todo be due on Tuesday, and be more urgent
todo-edit-example-2 = have a todo be due no more, in another list
todo-edit-words = What is to be another: a new name, a day, a time
todo-edit-list = The list to move it to, with its parts and all its times
todo-edit-times = Which times of a todo that repeats: this one, this and later ones, or all

## done
todo-done = Check a todo off

## reopen
todo-reopen = Take back that a todo is done

## delete
todo-delete = Delete a todo and its parts
todo-delete-confirm = Delete { $name }?
todo-delete-help = A todo that was assigned to you in a document or a chat is only deleted when its original there may go too.
todo-delete-originals = Delete the originals too of todos that were assigned to you in a document or a chat, which no undo brings back
todo-delete-originals-confirm = Delete { $name }, and the originals in documents and chats of what was assigned to you? No undo brings those back.

## watch
todo-watch = Print the todos that are not done, now and when they change
