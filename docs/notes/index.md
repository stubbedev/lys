# Notes

Your notes, as plain Markdown files in a folder. Nothing but the files is needed to
read them: any editor or sync program works on them too.

<Shot name="notes" alt="The notes in a list beside one with a callout, todos and a table" themed />

- [Write and find notes](/notes/window): the window
- [How it works](/notes/how-it-works): files, merging, versions and the D-Bus API
- [`lysctl note`](/ctl/reference/note): every command

**Notes** in the launcher is their window, and the
[launcher](/shell/guide/launcher-files#notes) itself takes a note down and finds it. In a terminal:

```sh
lysctl note add "# Groceries"
lysctl note list
lysctl note search flour
lysctl note read groceries
```

## Where they are

In `$XDG_DATA_HOME/lys-shell/notes`, usually `~/.local/share/lys-shell/notes`, where
the launcher has always kept them. **Ctrl+,** in the window opens the
[Notes page of Settings](/settings/guide/pages), where you choose another folder and
whether the notes move along; [`notes.folder`](/shell/config/notes) is that choice. Every `.md` and `.markdown` file in it and in the
folders below is a note, except hidden ones.

- The title is the first line, or `title:` in the front matter.
- `#tag` anywhere in the text, or `tags:` in the front matter, tags a note.
- `icon:` in the front matter is what a note shows beside its title.
- `lysctl note pin` writes `pinned: true` into the front matter. A note without
  any setting has no front matter.
- `lysctl note create-folder`, `rename-folder` and `delete-folder` keep the folders.

## Get something back

A deleted note or folder goes to the trash; [Files](/files/) or `lysctl file restore` brings it
back. What a note held before an edit is kept as a version:

```sh
lysctl note versions groceries
lysctl note read groceries --version 12
lysctl note restore groceries 12
```

## Running it

lys-notes comes with the shell and with [the whole desktop](/install/). The session
bus starts it when something first asks for a note; there is nothing to enable. On its
own:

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
