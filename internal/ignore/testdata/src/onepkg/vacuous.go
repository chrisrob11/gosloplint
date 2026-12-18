package onepkg // want `one: onepkg`

// A reason that would fit any finding is treated as no reason: it
// suppresses nothing and is reported.

// want +2 `ignore: //gosloplint:ignore fake: "false positive" is no reason, it would fit any finding`
//
//gosloplint:ignore fake false positive
var oneFalsePositive int // want `one: oneFalsePositive`

// want +2 `ignore: //gosloplint:ignore fake:one: "Intentional." is no reason`
//
//gosloplint:ignore fake:one Intentional.
var oneIntentional int // want `one: oneIntentional`

// A reason that names why the code is right here suppresses, even with a
// vacuous phrase in it.
//
//gosloplint:ignore fake an empty ID purges nothing, by design
var oneByDesign int
