# Notes

Your notes, as plain Markdown files in a folder. Nothing but the files is needed to
read them: any editor or sync program works on them too.

<Shot name="notes" alt="The notes in a list beside one with a callout, todos and a table" themed />

- [Write and find notes](/notes/window): the window
- [`lysctl note`](/ctl/reference/note): every command

**Notes** in the launcher is their window, and the
[launcher](/shell/guide/launcher-files#notes) itself takes a note down and finds it. In a terminal:

```sh
lysctl note create "# Groceries"
lysctl note list
lysctl note search flour
lysctl note read groceries
```

## Where they are

In `~/.local/share/lys-shell/notes`. Every `.md` and `.markdown` file there and in the
folders below is a note, except hidden files and files over 16 MiB. To use another folder:

```yaml
# ~/.config/lys-shell/config.yaml
notes:
  folder: ~/Documents/notes
```

The folder has to exist. This leaves the notes where they are; the
[Notes page of Settings](/settings/guide/pages) can move them along.

Front matter is optional:

```markdown
---
title: Groceries
tags: [home, food]
icon: 🛒
pinned: true
---
- [ ] Flour #baking
```

Without a `title`, the first line is the title. `#tag` works anywhere in the text.

```sh
lysctl note pin groceries
lysctl note create-folder work
lysctl note move groceries work
```

## Get something back

A deleted note or folder goes to the trash; [Files](/files/) or `lysctl file restore` brings it
back. What a note held before an edit is kept as a version, at most one every ten minutes
while you write:

```sh
lysctl note versions groceries
lysctl note read groceries --version 12
lysctl note restore groceries 12
```

All versions of the last day are kept, then one an hour for a week, one a day for 90 days and
one a week. They are in `~/.local/share/lys-notes/versions.db`.

When another program changes the same lines as you, both are kept: yours becomes a new note
beside the file.

## Running it

lys-notes comes with the shell and with [the whole desktop](/install/), and starts by
itself. On its own:

::: code-group

```nix [NixOS]
{
  imports = [inputs.lys.nixosModules.lys-notes];
  services.lys-notes.enable = true;
}
```

```nix [home-manager]
{
  imports = [inputs.lys.homeModules.lys-notes];
  services.lys-notes.enable = true;
}
```

:::

`journalctl --user -u lys-notes` shows its log.
