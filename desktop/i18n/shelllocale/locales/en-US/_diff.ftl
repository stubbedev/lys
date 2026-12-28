### Differences between two texts

diff-unchanged = { $count ->
    [one] { $count } unchanged line
   *[other] { $count } unchanged lines
}
diff-line = Line { $line }
diff-lines = Lines { $first }–{ $last }
