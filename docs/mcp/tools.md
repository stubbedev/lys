---
title: Tools
outline: 2
---

<div v-pre>

# Tools

Every tool of `lys-mcp` as a client is told of it. A `read` tool changes nothing, what a `write` tool changes can be changed back, and a `destructive` one asks before it runs, whatever the rules say. Each is the operation of `lysctl` that its heading links to.

## account

[`lysctl account`](/ctl/reference/account)

| Tool | Effect | What it does |
| --- | --- | --- |
| `account_list` | read | List the accounts and how their services do. |
| `account_show` | read | Show an account with its servers. |
| `account_add` | write | Add an account by its address. Its servers are looked for, and only those that are not found have to be given. An account of Google or Microsoft 365 needs no password: sign in to it with sign-in afterwards. |
| `account_remove` | destructive | Forget an account with its passwords and its sign-in. |
| `account_use` | write | Turn a service of an account on or off. A server that is missing for it is looked for. If the sign-in does not allow the service yet, the next sign-in asks for it. |
| `account_password` | write | Change the password of an account. |
| `account_sign_in` | write | Begin to sign in to an account in a browser. It prints the address of the page to sign in on. The services of the account connect once that is done there; list shows how they do. |
| `account_sync` | write | Sync an account now. It returns once the services of the account have begun to look, not once they are done; list shows how they do. |
| `account_clients` | read | List the OAuth clients that accounts sign in through. |
| `account_set_client` | write | Set the OAuth client of a provider. lys has no client of its own. clients shows the guide on getting one. |

## app

[`lysctl app`](/ctl/reference/app)

| Tool | Effect | What it does |
| --- | --- | --- |
| `app_list` | read | List the apps. |
| `app_show` | read | Show an app, its command and its actions. |
| `app_start` | write | Start an app, on files or links if any are given. The app outlives the terminal it is started from. |
| `app_run` | destructive | Run a command that outlives the terminal. The command runs without a shell and without input or output, in the current directory. Put -- before one that has options of its own. |
| `app_openers` | read | List the apps that open a type and mark the default. |
| `app_default` | write | Print or set the app that opens a type. Without APP the default is printed. |
| `app_reset_default` | write | Let the system choose the app that opens a type again. |

## audio

[`lysctl audio`](/ctl/reference/audio)

| Tool | Effect | What it does |
| --- | --- | --- |
| `audio_status` | read | Show the device in use, or another, and how it is set. |
| `audio_volume` | write | Print or set the volume. Without LEVEL the volume is printed. A mute stays as it is. |
| `audio_mute` | write | Print or set the mute. Without STATE the mute is printed. |
| `audio_list` | read | List the devices and mark the one in use. |
| `audio_use` | write | Choose the device to use. |
| `audio_apps` | read | List the apps that play or record. |
| `audio_move` | write | Move an app to another device. |
| `audio_cards` | read | List the sound cards and the profile of each. |
| `audio_profile` | write | Print or set the profile of a sound card. Without PROFILE it is printed. The profiles are those that what is plugged in allows. |

## auth

[`lysctl auth`](/ctl/reference/auth)

| Tool | Effect | What it does |
| --- | --- | --- |
| `auth_list` | read | List the retained authorizations and when they expire. |
| `auth_revoke` | write | Give up one retained authorization or all of them. Without ID every one is given up. The next action that needs one asks for the password again. The authorizations given up are listed. |

## bar

[`lysctl bar`](/ctl/reference/bar)

| Tool | Effect | What it does |
| --- | --- | --- |
| `bar_list` | read | List the outputs that have a bar, and whether it is hidden. |
| `bar_show` | write | Show a hidden bar. |
| `bar_hide` | write | Hide a bar until it is shown again. |
| `bar_toggle` | write | Hide a bar, or show a hidden one. Without OUTPUT every bar is shown when one is hidden, and all are hidden when none is. |
| `bar_reveal` | write | Show for a few seconds a bar that hides by itself. |
| `bar_focus` | write | Give a bar the keyboard. The arrows walk its modules, Enter or Space opens one, and Escape leaves. |
| `bar_dashboard` | write | Open the dashboard of a bar, or close it. |

## bluetooth

[`lysctl bluetooth`](/ctl/reference/bluetooth)

| Tool | Effect | What it does |
| --- | --- | --- |
| `bluetooth_status` | read | Show the adapter and what is connected. |
| `bluetooth_power` | write | Print whether Bluetooth is on, or turn it on or off. Without STATE the power is printed. |
| `bluetooth_discoverable` | write | Print or set whether other devices can find this computer. Without STATE it is printed. The adapter turns it off by itself after a while. |
| `bluetooth_name` | write | Print or set the name other devices see. Without NAME the name is printed. |
| `bluetooth_list` | read | List the devices and mark the connected ones. The devices are those that were paired and those heard of late; scan listens for more. |
| `bluetooth_show` | read | Show a device, its battery and its signal. |
| `bluetooth_scan` | write | Listen for devices and list them. A device tells of itself only while it is on and ready to pair. |
| `bluetooth_connect` | write | Connect a device, pairing it first if it is new. The desktop asks for the code when pairing needs one. A device that was never paired has to be ready to pair and heard by scan just before. |
| `bluetooth_disconnect` | write | Disconnect a device, which stays paired. |
| `bluetooth_trust` | write | Print or set whether a device connects without asking. Without STATE it is printed. |
| `bluetooth_rename` | write | Give a device a name of your own. |
| `bluetooth_forget` | destructive | Remove a device and its pairing. To use the device again it has to be paired again. |

## calendar

[`lysctl calendar`](/ctl/reference/calendar)

| Tool | Effect | What it does |
| --- | --- | --- |
| `calendar_list` | read | List the calendars. A calendar is kept by lys-calendar alone, in a folder of .ics files, at an address on the web or on the server of an account. |
| `calendar_add` | write | Add a calendar. Without a folder, an address or an account, the calendar is kept on this computer alone. |
| `calendar_remove` | destructive | Remove a calendar. A calendar kept on this computer is deleted with its events, and one of an account is deleted on its server too. A folder and an address stay as they are. |
| `calendar_sync` | write | Sync the calendars now. |
| `calendar_events` | read | List the events of the next week, or of other days. A time is a day such as 2026-03-04, today, tomorrow or yesterday, or a minute such as 2026-03-04T15:30. Each occurrence of an event that repeats is listed. |
| `calendar_search` | read | Find events by the words in them. Words are found by how they begin. Of an event that repeats, its next time is shown. |
| `calendar_show` | read | Show an event of the next 31 days in full. Of an event that repeats it shows the first that is not over. |
| `calendar_next` | read | Print the event that starts next. Events that last whole days are left out. |
| `calendar_join` | write | Open the call of the event that is on or comes next. It finds the links of Google Meet, Microsoft Teams, Zoom and Jitsi Meet in an event. |
| `calendar_create` | write | Add an event from words. A day, a time, a place after “at” and how it repeats are understood. Nobody is invited. |
| `calendar_edit` | destructive | Change an event of the next 31 days. Only what is given changes. The words are read as those of a new event: a day, a time, a place after “at” and how it repeats change those, and what is left is its new name. On another day it keeps its time, and it stays as long as it was. Of an event that repeats, its next time alone changes unless other times are given. |
| `calendar_answer` | destructive | Answer an invitation. The organizer is told by mail. |
| `calendar_delete` | destructive | Delete an event of the next 31 days. Of an event that repeats, its next time alone is deleted unless other times are given. |
| `calendar_problems` | read | List the changes that did not go through. A server can refuse a change, and a message to guests can fail. Events and todos are both listed. |
| `calendar_settle` | destructive | Settle a change that did not go through. The event or todo is as the server has it once its change is given up, and a message is not sent. |
| `calendar_undo` | write | Take a change back. A change can be taken back once, and for as long as lys-calendar runs. |

## capture

[`lysctl capture`](/ctl/reference/capture)

| Tool | Effect | What it does |
| --- | --- | --- |
| `capture_output` | write | Take a screenshot of an output, and print its file. It is saved, copied and announced as the settings say. |
| `capture_window` | write | Take a screenshot of a window, and print its file. It is saved, copied and announced as the settings say. |
| `capture_screen` | write | Take a screenshot of every output side by side, and print its file. It is saved, copied and announced as the settings say. |
| `capture_text` | write | Copy the text in a region that is dragged, and print it. |
| `capture_qr` | write | Read the QR code in a region that is dragged, and print what it says. A notification offers to copy it, and to open a link. |
| `capture_color` | write | Pick a color on the screen, and print it. Tab goes on to the next format. Escape cancels it, which ends the command with status 4. |
| `capture_start` | write | Record the screen, and print the file once the recording has begun. What to record is picked first, unless the settings name it. Closing that ends the command with status 4. |
| `capture_stop` | write | Stop the recording, and print the file once it is finished. |
| `capture_pause` | write | Pause the recording. |
| `capture_resume` | write | Go on with a paused recording. |
| `capture_status` | read | Show what is recorded, and the instant replay. |
| `capture_replay` | write | Print, set or toggle the instant replay. While it is on, the last seconds of an output are kept in memory, for save-replay to write to a file. |
| `capture_save_replay` | write | Write the last seconds that the instant replay kept to a file, and print it. |

## clipboard

[`lysctl clipboard`](/ctl/reference/clipboard)

| Tool | Effect | What it does |
| --- | --- | --- |
| `clipboard_list` | read | List what the clipboard remembers, newest first. The preview is the start of a text on one line, or the paths of files; get prints all that an entry holds. An ID is good until the shell restarts. What a password manager marks as secret is not remembered. |
| `clipboard_status` | read | Print how many entries the clipboard remembers. |
| `clipboard_get` | read | Print what an entry holds. It is printed byte for byte. In JSON it is text, or base64 data when it is no UTF-8 text. |
| `clipboard_copy` | write | Put a text on the clipboard. It stays there after the command is done. Standard input is copied as it is, with the end of its last line. |
| `clipboard_restore` | write | Put an entry back on the clipboard. An entry comes back in the type that list shows, and a text in every type of text. It is on the clipboard once the command is done. |
| `clipboard_pin` | write | Keep an entry until it is unpinned or removed. |
| `clipboard_unpin` | write | Let an entry make way for newer ones again. |
| `clipboard_remove` | destructive | Forget an entry, pinned or not. |
| `clipboard_clear` | destructive | Forget every entry that is not pinned. |

## compositor

[`lysctl compositor`](/ctl/reference/compositor)

| Tool | Effect | What it does |
| --- | --- | --- |
| `compositor_status` | read | Show the state of the compositor. |
| `compositor_reload` | write | Read the config again and list what of it was not applied. A config that cannot be read is refused, and the running one stays. |
| `compositor_problems` | read | List what the last load of the config did not apply. |
| `compositor_dismiss_notice` | write | Hide the notice on screen about the config or a failed upgrade. |
| `compositor_dispatch` | destructive | Run actions by their names, as a keybind does. Each ACTION is one action with its arguments, quoted. They run in order and at once, and stop at the first that fails. https://stubbedev.github.io/lys/wm/actions lists them; most have a command of their own under window, workspace, output and input. |
| `compositor_binds` | read | List the keybinds. |
| `compositor_submap` | write | Print or choose the submap whose binds are in force. |
| `compositor_layers` | read | List the bars, panels and wallpapers. |
| `compositor_overview` | write | Print whether the overview is open, or open and close it. |
| `compositor_show_desktop` | write | Slide the windows aside to reach the desktop, or back. |
| `compositor_cast` | read | Print what the dynamic screencasts show. The cast commands of window and output point them at one. |
| `compositor_stop_cast` | write | Show nothing in the dynamic screencasts. |

## config

[`lysctl config`](/ctl/reference/config)

| Tool | Effect | What it does |
| --- | --- | --- |
| `config_list` | read | List the settings with their values and what set them. A setting is as the desktop ships it (default), set by the config file (config), or overridden on top of it (runtime). API keys and the header values of an AI provider are hidden. |
| `config_get` | read | Print the value of a setting or of a whole section. What it prints, config set takes back. |
| `config_set` | write | Override a setting on top of the config file. A setting that holds text takes the value as it is, and any other takes it as YAML. A running shell follows at once. |
| `config_reset` | write | Drop the override of a setting. What the config file says applies again, or else the default. |
| `config_reset_all` | destructive | Drop every override. The config file is left as it is. |
| `config_sections` | read | List the sections that the settings are in. |
| `config_default` | read | Print what a setting is until it is set. Without PATH it is every setting, as a config file that changes nothing. |

## contact

[`lysctl contact`](/ctl/reference/contact)

| Tool | Effect | What it does |
| --- | --- | --- |
| `contact_list` | read | List the contacts. Cards of the same person in several address books are one contact. |
| `contact_search` | read | Find contacts by any of what their cards say. Words are found by how they begin, initials and parts of a number too, without accents. Those written to most come first. |
| `contact_show` | read | Show a contact in full. |
| `contact_birthdays` | read | List the birthdays and anniversaries, the next one first. |
| `contact_create` | write | Add a contact. |
| `contact_edit` | write | Change a contact. Only what is given changes. The addresses or numbers that are given are then all there are. |
| `contact_delete` | destructive | Delete a contact. All cards of the contact are deleted, on the server of an account too. |
| `contact_undo` | write | Take a change back. A change can be taken back once, and for as long as lys-contacts runs. |
| `contact_import` | write | Add the contacts of a .vcf file. One that is there already becomes as the file has it. |
| `contact_export` | write | Write contacts to a .vcf file. |
| `contact_books` | read | List the address books. An address book is kept by lys-contacts alone, in a folder of .vcf files or on the server of an account. |
| `contact_sync` | write | Sync the address books now. |

## file

[`lysctl file`](/ctl/reference/file)

| Tool | Effect | What it does |
| --- | --- | --- |
| `file_search` | read | Find files by the words in their names. The best match comes first, files used of late before the rest. Caches, build outputs and other drives are left out. |
| `file_open` | write | Open files or links with the app for them. app default tells which app that is, and app openers which others there are. |
| `file_reveal` | write | Show files selected in the file manager. |
| `file_list` | read | List a folder, on a server or a phone too. ls does the same for a folder on this computer. A location is a path, or as in sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ or mtp://1-3/ for what is elsewhere. |
| `file_read` | read | Print a file, on a server or a phone too. It is printed byte for byte. In JSON it is text, or base64 data when it is no UTF-8 text. Of a file longer than 32 MiB a part is read, which an offset and a length name; copy takes all of it. A location is a path, or as in sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ or mtp://1-3/ for what is elsewhere. |
| `file_write` | destructive | Write a text to a file. It takes the place of all that the file held, at once: whoever reads the file gets the old text or the new one. The folders it needs are made. |
| `file_copy` | destructive | Copy files to or from a server, a phone or a drive. cp does the same between two folders of this computer. Nothing that is there is written over unless what exists is to be replaced. A location is a path, or as in sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ or mtp://1-3/ for what is elsewhere. |
| `file_move` | destructive | Move files to or from a server, a phone or a drive. mv does the same between two folders of this computer. What cannot be renamed is copied whole before the original is removed. Nothing that is there is written over unless what exists is to be replaced. A location is a path, or as in sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ or mtp://1-3/ for what is elsewhere. |
| `file_trash` | write | Put files in the trash. Each goes to the trash of the drive it is on, and restore brings it back. |
| `file_list_trash` | read | List what is in the trash of every drive. |
| `file_restore` | write | Put files from the trash back where they were. Nothing that is there by now is written over. |
| `file_empty_trash` | destructive | Delete everything in the trash for good. |
| `file_list_drives` | read | List the drives and phones and mark the mounted ones. |
| `file_mount` | write | Mount a drive, unlocking it if it is encrypted. |
| `file_unmount` | write | Unmount a drive, which stays plugged in. |
| `file_eject` | write | Unmount a drive and turn it off, to unplug it. |

## focus

[`lysctl focus`](/ctl/reference/focus)

| Tool | Effect | What it does |
| --- | --- | --- |
| `focus_status` | read | Show the Focus session that runs and how long it has left. |
| `focus_list` | read | List the profiles a session can be started with. |
| `focus_start` | write | Start a Focus session. Do-not-disturb is on and the windows of the profile's blocked apps are hidden until the session ends. It takes the place of one that runs. |
| `focus_stop` | write | End the Focus session that runs. It succeeds, and says so, when none runs. |

## icon

[`lysctl icon`](/ctl/reference/icon)

| Tool | Effect | What it does |
| --- | --- | --- |
| `icon_list` | read | List the installed icons. The icons that match QUERY come best match first. |
| `icon_install` | write | Fetch icons of a set. icon sets lists the sets, with the sites that show their icons. |
| `icon_import` | write | Install icons from SVG files of your own. An icon is called cm-NAME-symbolic. Those of a directory are named after their files, and keep the prefix of a set. |
| `icon_remove` | destructive | Remove installed icons. Only those in your own directory: what lys ships stays. |
| `icon_export` | write | Copy every installed icon to a directory. On another machine, icon import takes them from it. |
| `icon_sets` | read | List the icon sets to install from. |
| `icon_missing` | read | List the icons that the config names and nobody installed. |
| `icon_sync` | write | Install the icons that the config names and nobody installed. For a config that is shared between machines. Imported icons are nowhere to be fetched from; it names those. |
| `icon_setup` | write | Install the icons that lys ships. |
| `icon_open` | write | Open the directory of your icons in the file manager. |

## idle

[`lysctl idle`](/ctl/reference/idle)

| Tool | Effect | What it does |
| --- | --- | --- |
| `idle_status` | read | Show whether the desktop is kept awake, for how long and by which apps. |
| `idle_on` | write | Keep the desktop awake. The outputs do not dim, the session does not lock and the machine does not suspend because nobody uses it. While it is on already, it gets a new end. |
| `idle_off` | write | Stop keeping the desktop awake. An app that keeps it awake goes on doing so. |
| `idle_toggle` | write | Keep the desktop awake, or stop when it is kept awake already. |
| `idle_duration` | write | Print or set how long the desktop is kept awake unless told. Without DURATION it is printed. Setting it starts the time over while the desktop is kept awake. |
| `idle_holds` | read | List the apps that keep the desktop awake, and why. |

## input

[`lysctl input`](/ctl/reference/input)

| Tool | Effect | What it does |
| --- | --- | --- |
| `input_list` | read | List the input devices. |
| `input_layouts` | read | List the layouts of the keyboard and mark the active one. |
| `input_layout` | write | Print or choose the layout of the keyboard. |
| `input_locks` | read | Show which lock keys are on. |
| `input_sticky_keys` | write | Let a modifier pressed alone hold for the next key. Pressed twice, the modifier stays on until it is pressed again. |
| `input_slow_keys` | write | Take a key only once it was held for a time. |

## launcher

[`lysctl launcher`](/ctl/reference/launcher)

| Tool | Effect | What it does |
| --- | --- | --- |
| `launcher_search` | read | List what the launcher finds, the best first. It lists what the launcher shows for the same text, but for passwords and what the clipboard holds. A row without an ID is an answer, and nothing to run. |
| `launcher_run` | destructive | Do what Enter does to a row of the launcher. The launcher opens only for a row that asks for more, as shutting down does. |
| `launcher_history` | read | List what was launched in a mode, the last first. |
| `launcher_clear` | destructive | Forget what was launched, and what searches learned from it. |

## mail

[`lysctl mail`](/ctl/reference/mail)

| Tool | Effect | What it does |
| --- | --- | --- |
| `mail_accounts` | read | List the accounts and how they are connected. |
| `mail_folders` | read | List the folders and how many unread messages each holds. |
| `mail_identities` | read | List the addresses that mail is sent from. |
| `mail_sync` | write | Look for new mail now. It returns once the accounts have begun to look, not once the mail is there. |
| `mail_list` | read | List the newest messages of the inboxes, or of a folder. |
| `mail_search` | read | List the messages that hold some words, newest first. Every word must be in the message; the last may be only the beginning of one. "Words in quotes" stand together, and a minus sign before a word leaves out the messages that have it. |
| `mail_thread` | read | List the messages of the conversation a message is in. The first 100 are listed. |
| `mail_show` | read | Print a message. It is printed as text, also when it was sent as a web page. An unread message stays unread. |
| `mail_envelope` | read | Print who sent a message, to whom, when and about what. |
| `mail_display` | read | Print a message as the mail client shows it, headers and all. Scripts are taken out of it. The pictures it shows from the web are left out unless they are asked for, which tells the sender that the message was read. |
| `mail_raw` | read | Print a message as it was sent, headers and all. It is printed byte for byte. In JSON it is text, or base64 data when it is no UTF-8 text. |
| `mail_attachment` | read | Print what an attachment holds. It is printed byte for byte. In JSON it is text, or base64 data when it is no UTF-8 text. |
| `mail_save` | write | Save the attachments of a message as files. A file that is there already is kept, and the attachment gets a number after its name. |
| `mail_mark` | write | Mark messages read, unread, flagged or unflagged. |
| `mail_archive` | write | Move messages to the archive. |
| `mail_trash` | write | Move messages to the trash. |
| `mail_junk` | write | Move messages to the junk folder. |
| `mail_move` | write | Move messages to a folder of their account. |
| `mail_delete` | destructive | Delete messages for good, past the trash. |
| `mail_send` | destructive | Send a message. It is sent as it is, without a window to look it over in; compose opens one. |
| `mail_send_reply` | destructive | Send a reply to a message. The message is quoted below the text. The reply is sent as it is, without a window to look it over in; reply opens one. |
| `mail_send_forward` | destructive | Forward a message with its attachments. The message stands below the text. It is sent as it is, without a window to look it over in; forward opens one. |
| `mail_drafts` | read | List the drafts, newest first. |
| `mail_draft` | read | Print a draft. open opens it in the mail client, to go on with it. |
| `mail_save_draft` | write | Keep a message as a draft, without sending it. |
| `mail_compose` | write | Open a new message in the mail client. |
| `mail_open` | write | Open a message in the mail client. A draft opens to be written on. |
| `mail_reply` | write | Begin a reply in the mail client. |
| `mail_forward` | write | Begin to forward a message in the mail client. |

## media

[`lysctl media`](/ctl/reference/media)

| Tool | Effect | What it does |
| --- | --- | --- |
| `media_list` | read | List the players and mark the active one. |
| `media_status` | read | Show a player and what it plays. |
| `media_play` | write | Start or resume playing. |
| `media_pause` | write | Pause. |
| `media_toggle` | write | Pause a player that plays, and play one that does not. |
| `media_stop` | write | Stop playing. |
| `media_next` | write | Skip to the next track. |
| `media_previous` | write | Go back to the previous track. |
| `media_position` | write | Print or set how far into its track a player is. Without POSITION it is printed, with the length of the track when the player tells it. A step stops at the start and at the end of the track. |
| `media_shuffle` | write | Print or set whether the tracks play in a random order. Without STATE it is printed. |
| `media_loop` | write | Print or set what a player repeats. Without MODE it is printed. |
| `media_use` | write | Choose the active player. The active player is the one that the media keys and every operation that names no player are on. |
| `media_lyrics` | read | Print the lyrics of the track that plays. They come from lrclib.net, which is asked for them by the title, the artist, the album and the length of the track. |

## network

[`lysctl network`](/ctl/reference/network)

| Tool | Effect | What it does |
| --- | --- | --- |
| `network_status` | read | Show what the computer is connected to. |
| `network_airplane` | write | Print whether airplane mode is on, or turn it on or off. Airplane mode turns off every radio, Wi-Fi and Bluetooth among them. Without STATE it is printed. |
| `network_list` | read | List the saved connections and mark those that are up. |
| `network_show` | read | Show a saved connection. |
| `network_connect` | write | Bring a saved connection up. The desktop asks for a password that is not saved. A new Wi-Fi network is joined with wifi connect. |
| `network_disconnect` | write | Take a connection down, which stays saved. |
| `network_autoconnect` | write | Print or set whether a connection comes up by itself. Without STATE it is printed. |
| `network_proxy` | write | Print or set how a connection finds its proxy. PROXY is none, auto, which asks the network, or the address of a PAC file. Without it the proxy is printed. A change applies the next time the connection comes up. |
| `network_forget` | destructive | Delete a saved connection and its password. |

## note

[`lysctl note`](/ctl/reference/note)

| Tool | Effect | What it does |
| --- | --- | --- |
| `note_list` | read | List the notes, the last changed first. |
| `note_search` | read | Find notes by the words in them. |
| `note_read` | read | Print the text of a note. |
| `note_create` | write | Write a new note. |
| `note_write` | write | Replace the text of a note. What it held before is kept as a version. |
| `note_delete` | write | Put a note in the trash. |
| `note_pin` | write | Pin a note. |
| `note_unpin` | write | Let go of a pinned note. |
| `note_move` | write | Move a note to another folder. |
| `note_versions` | read | List what a note once held. |
| `note_restore` | write | Give a note the text it once had. What it holds now is kept as a version. |
| `note_folders` | read | List the folders of the notes. |
| `note_create_folder` | write | Make a folder for notes. The folder it goes into has to be there. |
| `note_rename_folder` | write | Rename a folder of notes, or move it into another. The notes in it go with it. |
| `note_delete_folder` | write | Put a folder of notes in the trash with all that is in it. |
| `note_open` | write | Open a note in the Notes window. |
| `note_compose` | write | Begin a note in the Notes window. |

## notification

[`lysctl notification`](/ctl/reference/notification)

| Tool | Effect | What it does |
| --- | --- | --- |
| `notification_list` | read | List the notifications that arrived, newest first. One that an app sends as transient shows once, and is not remembered. |
| `notification_show` | read | Show a notification in full, with its actions. |
| `notification_status` | read | Show how many notifications there are, and do-not-disturb. |
| `notification_create` | write | Send a notification, and print its ID. A critical one stays until it is dismissed, and passes do-not-disturb unless the settings keep it back. |
| `notification_ask` | write | Send a notification with buttons, and print the key of the one that is pressed. A notification that is closed instead, or not answered in time, ends the command with status 4. default is the key of a click on the notification itself. |
| `notification_invoke` | write | Pick an action of a notification, as a press on its button does. The app that sent it has to be running still. default is a click on the notification itself. |
| `notification_dismiss` | write | Close notifications and forget them. |
| `notification_clear` | destructive | Close every notification and forget them. |
| `notification_dnd` | write | Print, set or toggle do-not-disturb. While it is on, notifications are remembered without being shown. |

## output

[`lysctl output`](/ctl/reference/output)

| Tool | Effect | What it does |
| --- | --- | --- |
| `output_list` | read | List the outputs and mark the focused one. |
| `output_show` | read | Show an output. |
| `output_focus` | write | Focus an output and the window focused there. |
| `output_power` | write | Turn the outputs on or off. An output that is off keeps its windows, and only this turns it on again. |
| `output_modes` | read | List the modes the outputs can show and mark the current ones. It lists the outputs that are disabled as well. |
| `output_mode` | write | Set the size and the refresh rate of an output. Modes lists what an output can show. An output that is disabled has it once it is enabled. This lasts until lys-wm reads its config again. |
| `output_scale` | write | Set how large an output draws. An output that is disabled has it once it is enabled. This lasts until lys-wm reads its config again. |
| `output_rotate` | write | Turn or flip what an output shows. An output that is disabled has it once it is enabled. This lasts until lys-wm reads its config again. |
| `output_enable` | write | Bring a disabled output back into the layout. This lasts until lys-wm reads its config again. |
| `output_disable` | write | Take an output out of the layout. Its workspaces move to another output, which power off does not do. The last output that shows the desktop stays. This lasts until lys-wm reads its config again. |
| `output_primary` | write | Make an output the primary one. This lasts until lys-wm reads its config again. |
| `output_clear_primary` | write | Leave no output the primary one. This lasts until lys-wm reads its config again. |
| `output_mirror` | write | Make an output show what another one does. This lasts until lys-wm reads its config again. |
| `output_unmirror` | write | Give an output that mirrors another its own workspaces again. This lasts until lys-wm reads its config again. |
| `output_create` | write | Add a virtual output and print its name. |
| `output_remove` | write | Remove a virtual output. Its workspaces move to another output, as when a cable is pulled. |
| `output_zoom` | write | Magnify the output under the pointer. |
| `output_cast` | write | Show an output in the dynamic screencasts. A dynamic screencast goes on without a stop when it is pointed at something else. |
| `output_brightness` | write | Print or set how bright an output is. Without LEVEL the brightness is printed. A change stops at the lowest level that the config of lys-shell allows, and the level it reached is printed. |
| `output_resume_auto_brightness` | write | Let the light in the room set the brightness again. Automatic brightness pauses when the brightness is changed by hand. |
| `output_night_light` | write | Print or set whether the outputs show warmer colours for the night. Without STATE it is printed, with the colour temperature while it is on. A schedule turns it on or off again at its next change. |
| `output_preview_night_light` | write | Show a colour temperature for 5 seconds. Afterwards the outputs show what they did before, the night light when it is on. |

## portal

[`lysctl portal`](/ctl/reference/portal)

| Tool | Effect | What it does |
| --- | --- | --- |
| `portal_list_permissions` | read | List what each app was granted through the portal. It lists the screens an app may share again, its devices, its shortcuts, and whatever else it asked for. |
| `portal_revoke_permission` | destructive | Take back what an app was granted. The app has to ask again. Without an entry it takes back every one of the table. |

## power

[`lysctl power`](/ctl/reference/power)

| Tool | Effect | What it does |
| --- | --- | --- |
| `power_status` | read | Show the profile, the battery, the power drawn, what is paused and the last sleep. A part that lys-power runs without, as on a machine without the hardware, is off. The next unplug is what the unplugs recorded at this time of the week predict for today. |
| `power_profile` | write | Print or switch the power profile. Without PROFILE the active one is printed. |
| `power_limit` | write | Print or set the charge the battery stops at. Without PERCENT the limit is printed, with why the battery holds or charges to full. A limit of 100 holds nothing. |
| `power_full` | write | Charge to 100% until the next unplug. |
| `power_energy` | read | Show the energy each app uses, the hungriest first. On battery lys-power measures all the time and answers at once. Otherwise it starts to, and the answer waits until it has covered the time asked for. |
| `power_paused` | read | List the background units picked to pause on battery, and which are paused. |
| `power_resume` | write | Resume the paused units until the next unplug. |
| `power_sleeps` | read | Show how the last sleeps went, the newest first. Each with how deep it was, what it drew from the battery, what kept it shallow and what woke it. |
| `power_devices` | read | Show the setting that powers each idle device down, and why it is managed or left alone. A value that lys-power has yet to set is shown with the one it is moving to. While another power manager runs, every setting is left to it. |
| `power_wakers` | read | List the devices that may wake the machine. Under the USB policy battery, removable USB devices lose that while on battery; under keep every device keeps it. |

## secret

[`lysctl secret`](/ctl/reference/secret)

| Tool | Effect | What it does |
| --- | --- | --- |
| `secret_list` | read | List the secrets, without what they hold. The secrets of a locked collection show nothing but their path. |
| `secret_get` | read | Print what a secret holds. A locked keyring is unlocked first, which asks for its password. |
| `secret_set` | write | Keep a secret in the keyring. A secret with the same attributes is replaced. Without any attribute, the label tells the secrets apart. |
| `secret_remove` | destructive | Delete a secret from the keyring. |
| `secret_collections` | read | List the collections that hold the secrets. |

## session

[`lysctl session`](/ctl/reference/session)

| Tool | Effect | What it does |
| --- | --- | --- |
| `session_lock` | write | Lock the session, and return once it is locked. It fails, and the session is not locked, while login.lock.enabled is off or when the compositor refuses the lock. |
| `session_logout` | destructive | Log out of the session. lys-wm exits when it runs. Otherwise logind ends the session of the caller, or the graphical one when the caller has none. |
| `session_suspend` | write | Suspend the machine, or hibernate it. auto suspends, and hibernates later where logind allows that without asking. The way the idle policy and the power menu sleep is idle.suspend-action. |
| `session_reboot` | destructive | Restart the machine. |
| `session_shutdown` | destructive | Turn the machine off. |

## shell

[`lysctl shell`](/ctl/reference/shell)

| Tool | Effect | What it does |
| --- | --- | --- |
| `shell_status` | read | Show whether the shell runs. It is stopped, starting, or running once every bar is on screen. A session without a shell is an answer and no failure. |
| `shell_start` | write | Start the shell, and return once it answers. A shell that already runs is left as it is. |

## system

[`lysctl system`](/ctl/reference/system)

| Tool | Effect | What it does |
| --- | --- | --- |
| `system_status` | read | Show the host, the uptime, the memory and the disks. |
| `system_cpu` | read | Measure how busy the processor and each of its cores is. |
| `system_memory` | read | Show how much of the memory and the swap is in use. |
| `system_disks` | read | List the mounted disks and how full they are. |

## todo

[`lysctl todo`](/ctl/reference/todo)

| Tool | Effect | What it does |
| --- | --- | --- |
| `todo_list` | read | List the todos that are not done. |
| `todo_search` | read | Find todos by the words in them. |
| `todo_create` | write | Add a todo from words. A day, a time, how it repeats and !, !! or !!! for how urgent it is are understood. |
| `todo_edit` | write | Change a todo that is not done. Only what is given changes. The words are read as those of a new todo: a day, a time, how it repeats and how urgent it is change those, and what is left is its new name. On another day it keeps its time. |
| `todo_done` | write | Check a todo off. |
| `todo_reopen` | write | Take back that a todo is done. |
| `todo_delete` | destructive | Delete a todo and its parts. A todo that was assigned to you in a document or a chat is only deleted when its original there may go too. |

## tray

[`lysctl tray`](/ctl/reference/tray)

| Tool | Effect | What it does |
| --- | --- | --- |
| `tray_list` | read | List the items in the tray. An item is active, passive when its app has nothing to tell, or asks for attention. |
| `tray_activate` | write | Do what a click on an item does. What that is, its app decides. An item that only has a menu cannot be activated. |
| `tray_menu` | read | List what can be chosen in the menu of an item. An entry of a submenu is listed after the names of the submenus it is in. An app may number its entries anew whenever its menu opens. |
| `tray_choose` | write | Choose an entry in the menu of an item. |

## vault

[`lysctl vault`](/ctl/reference/vault)

| Tool | Effect | What it does |
| --- | --- | --- |
| `vault_status` | read | Show whether the vault is open, and for which account. |
| `vault_list` | read | List the vault's items, without what they hold. |
| `vault_get` | read | Print one field of an item. Without FIELD it is the item's first, which is the password of a login. |
| `vault_lock` | write | Lock the vault. |
| `vault_sync` | write | Fetch the open vault from its server again. |

## vpn

[`lysctl vpn`](/ctl/reference/vpn)

| Tool | Effect | What it does |
| --- | --- | --- |
| `vpn_status` | read | Show whether a VPN is up, and which. |
| `vpn_list` | read | List the saved VPNs and mark those that are up. |
| `vpn_show` | read | Show a saved VPN. |
| `vpn_connect` | write | Bring a saved VPN up. The desktop asks for a password that is not saved. A sign-in in the browser is waited for. |
| `vpn_disconnect` | write | Take a VPN down, which stays saved. |

## wallpaper

[`lysctl wallpaper`](/ctl/reference/wallpaper)

| Tool | Effect | What it does |
| --- | --- | --- |
| `wallpaper_status` | read | Show the wallpaper of every output, what changes them and where the colors come from. |
| `wallpaper_set` | write | Show an image as the wallpaper. It lasts until the shell ends or the configuration changes; the setting wallpaper.wallpaper keeps one. |
| `wallpaper_fit` | write | Set how the wallpaper is scaled. fill covers the output and crops what is over, fit shows the whole image, center shows it at its own size, and stretch gives it the shape of the output. |
| `wallpaper_cycle` | write | Change the wallpapers to the images of a directory, one after the other. |
| `wallpaper_stop` | write | Stop changing the wallpapers, and keep those that show. |
| `wallpaper_next` | write | Show the next wallpaper of the cycle. |
| `wallpaper_previous` | write | Show the previous wallpaper of the cycle. |
| `wallpaper_theming` | write | Print or set the output whose wallpaper the colors of the theme come from. Without OUTPUT it is printed. default is the first output by name. |
| `wallpaper_extract_colors` | write | Take the colors of the theme from the wallpaper again. |

## widget

[`lysctl widget`](/ctl/reference/widget)

| Tool | Effect | What it does |
| --- | --- | --- |
| `widget_list` | read | List the custom widgets by their ID. |
| `widget_update` | write | Give a custom widget a text to show. It is read as what the widget's own command prints: a plain text, or JSON with text, alt, percentage, class and tooltip. |
| `widget_list_presets` | read | List the toasts of the settings that toast can start from. |
| `widget_toast` | write | Show a message on the screen for a moment. A preset of osd.presets gives the label and the icon that are left out. An empty LABEL shows an icon alone. |

## wifi

[`lysctl wifi`](/ctl/reference/wifi)

| Tool | Effect | What it does |
| --- | --- | --- |
| `wifi_status` | read | Show whether Wi-Fi is on and the network it is on. |
| `wifi_power` | write | Print whether Wi-Fi is on, or turn it on or off. Without STATE the power is printed. |
| `wifi_list` | read | List the networks in range and the saved ones. The networks in range are those heard of late; scan listens anew. |
| `wifi_scan` | write | Listen for networks and list those in range. |
| `wifi_connect` | write | Connect to a network. A saved network needs no passphrase; one that is given replaces the saved one. A network that signs in with an account is joined first from the network menu, and by name after that. |
| `wifi_disconnect` | write | Leave the network, which stays saved. |
| `wifi_forget` | destructive | Delete a saved network and its passphrase. |

## window

[`lysctl window`](/ctl/reference/window)

| Tool | Effect | What it does |
| --- | --- | --- |
| `window_list` | read | List the windows, oldest first, and mark the focused one. |
| `window_show` | read | Show a window. |
| `window_icon` | read | Print the icon a window gave itself, as a PNG. |
| `window_focus` | write | Focus a window. Besides an ID, WINDOW is left, right, up or down, last for the window focused before, urgent for one that asks for attention, floating or tiled for the windows of that kind on the workspace, or parent and child for the group around the focused window and back. |
| `window_close` | write | Ask a window to close. |
| `window_minimize` | write | Hide a window with its dialogs. |
| `window_restore` | write | Bring a minimized window back and focus it. |
| `window_summon` | destructive | Bring an app's window here and focus it, or start the app. |
| `window_float` | write | Print or set whether a window floats. Without STATE it is printed. |
| `window_fullscreen` | write | Print or set whether a window covers its output. Without STATE it is printed. |
| `window_maximize` | write | Print or set whether a window fills the usable area. Without STATE it is printed. A maximized window leaves the bars in sight. |
| `window_pin` | write | Print or set whether a window stays on every workspace. Without STATE it is printed. A tiled window floats first. |
| `window_swallow` | write | Print or set whether a window hides its terminal. Without STATE it is printed. It is on for a window shown in place of the terminal it was started from. |
| `window_move` | write | Move a window. At the edge of its workspace the window crosses to the neighbouring output. Out lifts it out of its group. |
| `window_swap` | write | Exchange a window with its neighbour. Each place keeps its size. |
| `window_resize` | write | Grow or shrink a window. |
| `window_place` | write | Float a window onto a part of the screen. Restore returns the window to where it was before, floating or tiled. |
| `window_move_to_workspace` | write | Move a window to a workspace. A workspace is its number, the name a workspace rule gives it, e+1 or e-1 for the next or previous open one of every output, m+1 or m-1 for that of the focused output, empty for the lowest free number, or previous for the one shown before. |
| `window_move_to_output` | write | Move a window to an output and focus it there. |
| `window_move_to_scratchpad` | write | Move a window into a scratchpad. |
| `window_group` | write | Wrap a window in a new group. |
| `window_regroup` | write | Change the layout of a window's group. Toggle-tabs goes between tabs and the split before them, opposite between the two splits. |
| `window_tab` | write | Show a tab of the nearest tab group around the focused window. |
| `window_lock_tabs` | write | Keep new windows out of the nearest tab group around a window. |
| `window_equalize` | write | Give the windows of a window's group equal shares. |
| `window_consume` | write | Move a window into the column beside it. It is for a scrolling workspace. |
| `window_expel` | write | Take a window out into a column of its own. It is for a scrolling workspace. |
| `window_center` | write | Scroll a window's column to the middle of the output. It is for a scrolling workspace. |
| `window_column_width` | write | Set the width of a window's column. WIDTH is a share of the output such as 50%, pixels such as 800px, either with + or - to change it by that much, or next and prev for the presets of the config. It is for a scrolling workspace. |
| `window_column_layout` | write | Show the windows of a window's column stacked or as tabs. It is for a scrolling workspace. |
| `window_set` | write | Give a window a rule of its own until it closes. KEY and VALUE are those of a window rule in lys-wm's config, and win over every rule there. |
| `window_cast` | write | Show a window in the dynamic screencasts. A dynamic screencast goes on without a stop when it is pointed at something else. |

## workspace

[`lysctl workspace`](/ctl/reference/workspace)

| Tool | Effect | What it does |
| --- | --- | --- |
| `workspace_list` | read | List the open workspaces and mark the focused one. |
| `workspace_focus` | write | Show a workspace and focus it. A workspace is its number, the name a workspace rule gives it, e+1 or e-1 for the next or previous open one of every output, m+1 or m-1 for that of the focused output, empty for the lowest free number, or previous for the one shown before. |
| `workspace_move_to_output` | write | Move the focused workspace with its windows to an output. |
| `workspace_swap` | write | Swap the workspaces two outputs show. |
| `workspace_arrange` | write | Lay out the focused workspace as a tree or a strip of columns. A tree is of splits and tab groups. A strip scrolls sideways, and each window that is not nested becomes a column of it. |
| `workspace_layouts` | read | List how the windows of each workspace are laid out. As JSON each layout is one that set-layout takes. |
| `workspace_set_layout` | write | Build the layout of a workspace. The windows the layout names move to its workspace, its tree is built anew and its floating windows take their places. |
| `workspace_scratchpads` | read | List the scratchpads and mark those that show. |
| `workspace_scratchpad` | write | Show a scratchpad over the focused output, or hide it there. |
| `workspace_hide_scratchpad` | write | Hide the scratchpad over the focused output. |

</div>
