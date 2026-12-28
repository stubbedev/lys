### Differenze tra due testi

diff-unchanged = { $count ->
    [one] { $count } riga invariata
    [many] { $count } de righe invariate
   *[other] { $count } righe invariate
}
diff-line = Riga { $line }
diff-lines = Righe { $first }–{ $last }
