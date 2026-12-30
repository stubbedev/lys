# See and plan your days

Open **Calendar** from the launcher, or run `lys-calendar-client`. It reopens on
the view you left.

<Shot name="calendar" alt="A week of events and todos, with the calendars and lists in the sidebar" themed />

Press **?** in the window for its list of keys.

## Move around

| To | Press |
| --- | --- |
| Show the day, work week, week, month, year, agenda or todos | **1** to **7** |
| Go to today | **T** |
| Page back and forth | **Ctrl+Page Up**, **Ctrl+Page Down**, or two fingers sideways |
| Pick a day | **G**, or click the title |
| Search | **Ctrl+F**; `"words in quotes"` stand together and `-word` leaves out |
| Hide the sidebar | **F9** |
| Hide the events you declined | **Ctrl+H** |

The boxes in the sidebar show and hide calendars.

## Write an event

1. Press **Ctrl+N**, double-click a free hour, or drag over the hours it takes.
2. Type it in words: `Lunch with Ana friday 12:30 at Noma` sets the day, the time and the
   place.
3. **Enter** adds it, **Escape** gives it up.

Click an event to change it; **More…** has every field. Drag it to move it, and its edge to
make it longer. **Ctrl+Z** takes back any change.

## Invite people

Type names or addresses under **People**, or drop people from Contacts there. Their free and
busy times show beside yours in the day view. **Find a Time** offers the first three in your
work hours that suit everyone.

An invitation shows **Accept**, **Maybe** and **Decline**. **Join** opens the call of an
event.

## Keep todos

<Shot name="calendar-todos" alt="The todos in three lists, and one of them open on its page" themed />

**Ctrl+Shift+N** writes a new todo from any view. `Call Ana tomorrow 9:00 !high #work` shows
as labels what it understood; click a label to change it.

| In the todos view | Do this |
| --- | --- |
| Check one off | Click its circle |
| Change its day, priority or list | **D**, **P** or **L** |
| Open its page, with notes and parts | **Enter**; **Esc** goes back |
| Make it a part of the one above | **Tab** |
| Group, sort and filter | **B** |
| Show a board with a column for each group | **V** |
| Move a card to the next column | Drag it, or **Alt+Left** and **Alt+Right** |

Drag a todo between others to reorder it, or into a group to give it that day, priority or
list.

## Files, mail and paper

- **Import:** open or drop an `.ics` file, or press **Ctrl+O**. Dropped on a
  calendar in the sidebar, it goes into that one.
- **Export:** **Ctrl+E** saves a calendar as an `.ics` file.
- **Drop** a person, a mail, a link or text on an hour to begin an event with it, or on a list
  of todos to begin a todo.
- **Drag a todo** onto a note to link it there.
- **Follow a calendar on the web:** open its `webcal:` address.
- **Print:** **Ctrl+P** prints the day, week or month on show.
- **Settings:** **Ctrl+,** opens the [Calendar page of Settings](/settings/guide/pages): where
  new events go, colors, the first day of the week, work hours, a second time zone and
  reminders.

Other programs open an event or a todo by its UID, or a day:

```sh
lysctl file open lys:day/2026-12-30   # also lys:event/<uid> and lys:todo/<uid>
```
