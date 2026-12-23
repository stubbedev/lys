---
title: media
outline: 2
---

<div v-pre>

# lysctl media

The media players, and what they play.

## list

List the players and mark the active one. It changes nothing.

```sh
lysctl media list [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].identity` | string |
| `[].desktop_entry` | string |
| `[].state` | string |
| `[].title` | string |
| `[].artist` | string |
| `[].album` | string |
| `[].art_url` | string |
| `[].loop` | string (none, track, playlist) |
| `[].shuffle` | string |
| `[].volume` | number |
| `[].can_seek` | boolean |
| `[].can_go_next` | boolean |
| `[].can_go_previous` | boolean |
| `[].length_seconds` | number, left out when empty |
| `[].active` | boolean |

## status

Show a player and what it plays. It changes nothing.

```sh
lysctl media status [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-p, --player STRING` | The ID or the name of a player, as list shows them, instead of the active one |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `identity` | string |
| `desktop_entry` | string |
| `state` | string |
| `title` | string |
| `artist` | string |
| `album` | string |
| `art_url` | string |
| `loop` | string (none, track, playlist) |
| `shuffle` | string |
| `volume` | number |
| `can_seek` | boolean |
| `can_go_next` | boolean |
| `can_go_previous` | boolean |
| `length_seconds` | number, left out when empty |
| `active` | boolean |

## play

Start or resume playing. It changes what can be changed back.

```sh
lysctl media play [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-p, --player STRING` | The ID or the name of a player, as list shows them, instead of the active one |

With `--json` it prints an empty object.

## pause

Pause. It changes what can be changed back.

```sh
lysctl media pause [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-p, --player STRING` | The ID or the name of a player, as list shows them, instead of the active one |

With `--json` it prints an empty object.

## toggle

Pause a player that plays, and play one that does not. It changes what can be changed back.

```sh
lysctl media toggle [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-p, --player STRING` | The ID or the name of a player, as list shows them, instead of the active one |

With `--json` it prints an empty object.

## stop

Stop playing. It changes what can be changed back.

```sh
lysctl media stop [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-p, --player STRING` | The ID or the name of a player, as list shows them, instead of the active one |

With `--json` it prints an empty object.

## next

Skip to the next track. It changes what can be changed back.

```sh
lysctl media next [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-p, --player STRING` | The ID or the name of a player, as list shows them, instead of the active one |

With `--json` it prints an empty object.

## previous

Go back to the previous track. It changes what can be changed back.

```sh
lysctl media previous [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-p, --player STRING` | The ID or the name of a player, as list shows them, instead of the active one |

With `--json` it prints an empty object.

## position

Print or set how far into its track a player is. It changes what can be changed back.

```sh
lysctl media position [POSITION] [OPTION]...
```

Without POSITION it is printed, with the length of the track when the player tells it. A step stops at the start and at the end of the track.

| Argument | Meaning |
| --- | --- |
| `POSITION` | The position, as 90 or 1m30s, or a step such as +10 or -10; a bare number is in seconds |

| Option | Meaning |
| --- | --- |
| `-p, --player STRING` | The ID or the name of a player, as list shows them, instead of the active one |

```sh
# go to a minute and a half into the track
lysctl media position 1m30s
# skip 10 seconds
lysctl media position +10
# go back 10 seconds
lysctl media position -10
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `position_seconds` | number |
| `length_seconds` | number, left out when empty |

## shuffle

Print or set whether the tracks play in a random order. It changes what can be changed back.

```sh
lysctl media shuffle [STATE] [OPTION]...
```

Without STATE it is printed.

| Argument | Meaning |
| --- | --- |
| `STATE` | Turn it on or off, or switch between the two (on, off, toggle) |

| Option | Meaning |
| --- | --- |
| `-p, --player STRING` | The ID or the name of a player, as list shows them, instead of the active one |

```sh
# turn it on, or off when it is on
lysctl media shuffle toggle
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `shuffle` | boolean |

## loop

Print or set what a player repeats. It changes what can be changed back.

```sh
lysctl media loop [MODE] [OPTION]...
```

Without MODE it is printed.

| Argument | Meaning |
| --- | --- |
| `MODE` | Repeat nothing, the track or the playlist (none, track, playlist) |

| Option | Meaning |
| --- | --- |
| `-p, --player STRING` | The ID or the name of a player, as list shows them, instead of the active one |

```sh
# repeat the track
lysctl media loop track
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `loop` | string (none, track, playlist) |

## use

Choose the active player. It changes what can be changed back.

```sh
lysctl media use PLAYER [OPTION]...
```

The active player is the one that the media keys and every operation that names no player are on.

| Argument | Meaning |
| --- | --- |
| `PLAYER` | The ID or the name of a player, as list shows them |

```sh
# make Spotify the active player
lysctl media use Spotify
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `identity` | string |
| `desktop_entry` | string |
| `state` | string |
| `title` | string |
| `artist` | string |
| `album` | string |
| `art_url` | string |
| `loop` | string (none, track, playlist) |
| `shuffle` | string |
| `volume` | number |
| `can_seek` | boolean |
| `can_go_next` | boolean |
| `can_go_previous` | boolean |
| `length_seconds` | number, left out when empty |
| `active` | boolean |

## lyrics

Print the lyrics of the track that plays. It changes nothing.

```sh
lysctl media lyrics [OPTION]...
```

They come from lrclib.net, which is asked for them by the title, the artist, the album and the length of the track.

| Option | Meaning |
| --- | --- |
| `-p, --player STRING` | The ID or the name of a player, as list shows them, instead of the active one |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `title` | string |
| `artist` | string |
| `text` | string |

## watch

Print what plays now, and whenever that changes. It changes nothing.

```sh
lysctl media watch [OPTION]...
```

The length of the track is left out, since that of a live stream grows all the time; status has it. While the player is not there, "no player" is printed, and the watch goes on.

| Option | Meaning |
| --- | --- |
| `-p, --player STRING` | The ID or the name of a player, as list shows them, instead of the active one |

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `player` | object or null |
| `player.id` | string |
| `player.identity` | string |
| `player.desktop_entry` | string |
| `player.state` | string |
| `player.title` | string |
| `player.artist` | string |
| `player.album` | string |
| `player.art_url` | string |
| `player.loop` | string (none, track, playlist) |
| `player.shuffle` | string |
| `player.volume` | number |
| `player.can_seek` | boolean |
| `player.can_go_next` | boolean |
| `player.can_go_previous` | boolean |
| `player.length_seconds` | number, left out when empty |
| `player.active` | boolean |

</div>
