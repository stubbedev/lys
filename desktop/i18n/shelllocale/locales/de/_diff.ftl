### Unterschiede zwischen zwei Texten

diff-unchanged = { $count ->
    [one] { $count } unveränderte Zeile
   *[other] { $count } unveränderte Zeilen
}
diff-line = Zeile { $line }
diff-lines = Zeilen { $first }–{ $last }
