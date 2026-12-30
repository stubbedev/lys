# cavacore traces

`oracle_mono.txt` and `oracle_stereo.txt` are the bars that upstream cava's `cavacore.c`
computes for the rising chirp of `oracle_test.go`, captured with a small C driver.
`TestExecuteMatchesTheCOracle` compares the Go translation with them.
