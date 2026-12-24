### lysctl media

media-summary = The media players, and what they play
media-service = the media service
media-param-player = The ID or the name of a player, as list shows them, instead of the active one
media-no-player = no player
media-label-player = Player
media-label-artist = Artist
media-label-album = Album
media-label-length = Length
media-label-loop = Loop
media-label-shuffle = Shuffle
media-error-no-player = no player is called { $name }
media-error-several-players =
    { $count ->
       *[other] { $count } players are called { $name }; name one of them by its ID
    }
media-error-not-position = { $value } is neither a position such as 90 or 1m30s nor a step such as +10 or -10
media-error-no-shuffle = { $player } has no shuffle
media-error-no-loop = { $player } has no loop mode
media-error-no-lyrics = lrclib.net has no lyrics of { $title } by { $artist }

## list
media-list = List the players and mark the active one
media-list-empty = There are no players.

## status
media-status = Show a player and what it plays

## play, pause, toggle, stop, next, previous
media-play = Start or resume playing
media-pause = Pause
media-toggle = Pause a player that plays, and play one that does not
media-stop = Stop playing
media-next = Skip to the next track
media-previous = Go back to the previous track

## position
media-position = Print or set how far into its track a player is
media-position-help = Without POSITION it is printed, with the length of the track when the player tells it. A step stops at the start and at the end of the track.
media-position-position = The position, as 90 or 1m30s, or a step such as +10 or -10; a bare number is in seconds
media-position-example-1 = go to a minute and a half into the track
media-position-example-2 = skip 10 seconds
media-position-example-3 = go back 10 seconds

## shuffle
media-shuffle = Print or set whether the tracks play in a random order
media-shuffle-help = Without STATE it is printed.
media-shuffle-state = Turn it on or off, or switch between the two
media-shuffle-example-1 = turn it on, or off when it is on

## loop
media-loop = Print or set what a player repeats
media-loop-help = Without MODE it is printed.
media-loop-mode = Repeat nothing, the track or the playlist
media-loop-example-1 = repeat the track

## use
media-use = Choose the active player
media-use-help = The active player is the one that the media keys and every operation that names no player are on.
media-use-player = The ID or the name of a player, as list shows them
media-use-example-1 = make Spotify the active player

## lyrics
media-lyrics = Print the lyrics of the track that plays
media-lyrics-help = They come from lrclib.net, which is asked for them by the title, the artist, the album and the length of the track.

## watch
media-watch = Print what plays now, and whenever that changes
media-watch-help = The length of the track is left out, since that of a live stream grows all the time; status has it. While the player is not there, "{ media-no-player }" is printed, and the watch goes on.
