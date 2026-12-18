module example.com/slop

go 1.26.6

// The store package once lived in a module of its own, example.com/oldstore.
// Nothing requires that module any more, so the go command ignores this
// replace: gosloplint layout reports it (want-layout.txt).
replace example.com/oldstore => ./oldstore
