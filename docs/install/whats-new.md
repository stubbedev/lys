# What's new

lys was a shell with a few apps. It now has your calendar, people, notes and coding agents too.

This page is for an update from 0.5.6.

## Update

**NixOS and home-manager:** update as always. The shell brings Calendar, Contacts and Notes.

**Debian and Fedora:** the shell and Mail need packages that are new. Name them all in one command, in an empty folder:

::: code-group

```sh [Debian and Ubuntu]
gh release download --repo stubbedev/lys --pattern '*_amd64.deb'
sudo apt install ./lys-{shell,ctl,calendar,contacts,notes,accounts}_*.deb
```

```sh [Fedora]
gh release download --repo stubbedev/lys --pattern '*.x86_64.rpm'
sudo dnf install ./lys-{shell,ctl,calendar,contacts,notes,accounts}-[0-9]*.rpm
```

:::

Add `mail` to the list if you have Mail, and every other app of lys that you have. Mail without the shell needs `mail`, `accounts` and `contacts`.

**Log out and in again after the update.** Until then the former shell still runs, and a reminder may notify twice.

Mail makes its search index anew at its first start, once. That takes up to half a second for every 1,000 messages.

## What moves by itself

- **Calendars** in `modules.clock.calendars` are added to Calendar.
- **Reminders** from the launcher become todos with an alarm.
- **Contacts** in the folder of `launcher.search.contacts` are added to Contacts.
- **Notes** stay in the folder they were in.
- **Mail accounts** move to `~/.config/lys/accounts.yaml`, with a link in the old place, and passwords keep working. In home-manager, `services.lys-mail.accounts` is now `services.lys-accounts.accounts`; the old name still works.

## What you do yourself

- **Delete two settings:** `modules.clock.calendars` and `launcher.search.contacts`. lys reports them as removed until you do. Start the shell once first, so that they are taken over.
- **Add a CardDAV address book again**, on the **Accounts** page of Settings.
- **Change an AI backend** of `kind: harness` or `kind: peer`. Both are gone, and with them the chat with a running Claude Code session; `command` and [`socket`](/shell/guide/launcher-ai) remain.
- **Check an AI provider of `type: openai`** that has a `base-url` of your own: it still uses Chat Completions. Without one it now uses OpenAI's Responses API.
- **In scripts**, `lysctl mail sign-in` is now `lysctl account sign-in`.

## The new apps

- **[Calendar](/calendar/)** has your events and todos.
- **[Contacts](/contacts/)** has your people, and gives Mail and the launcher their names.
- **[Notes](/notes/)** are Markdown files that link to people, days, todos and mails.
- **[Agents](/agents/)** work on a project with a language model, in a window or a terminal. They ask before they do what you have not allowed, or never, if you [set it so](/agents/).

Add an account once, on the **Accounts** page of Settings, and choose what it is for: mail, calendar, contacts, todos. Google and Microsoft 365 need [a client that you register](/accounts/).

Calendar, Contacts and Notes start when something needs them. Agents come with the whole desktop, not with the shell alone, and need a model: a provider from the **AI** page of Settings, or Ollama on your machine. On Debian and Fedora, install `lys-agents` and turn them on:

```sh
systemctl --user enable --now lys-agentd.socket
```

## New in the shell

- **The next event** shows beside the clock 15 minutes before it starts. A click joins its call. **Clock** in Settings changes how long before; 0 turns it off.
- **The clock's dropdown** has the day's events and todos, and a field to add a todo.
- **The launcher** adds events and todos: type `event lunch with Ana friday 12:30` or `todo call the bank friday 9:00`. It opens notes in a small window, and shows a person's card with **Shift+Space**.
- **Search** finds a mistyped word, and a part of a word, in Mail, Calendar, Contacts, Notes, Agents and the text of files.
- **Agents** that wait for you show in the bar and the launcher, and notify you.
- **Undo** is offered where the shell checks off a todo.
- **Notifications** can have icons on their buttons and choices to pick from, and reminders have a sound.

## Off until you turn it on

| What | Setting |
| --- | --- |
| Todos in the bar | add `todos` to the bar's layout |
| The next event on the lock screen | `login.lock.next-event` |
| The day and a note on the wallpaper | `wallpaper.widgets.show` |
| Focus during meetings | `modules.focus.during-meetings` |
