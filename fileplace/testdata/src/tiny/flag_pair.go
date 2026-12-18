package tiny // want `tiny: flag_pair.go is \d+ lines and declares no type: fold it`

// flag_pair.go shares its prefix with flag_bits.go alone, two files, not a
// family: it is folded.
var flagPair = 2
