package fixture

import nd "example.com/other"

func Aliased() nd.Node { return nd.NewLeaf() } // want `returns-one-concrete: Aliased returns the interface nd.Node, but every return statement returns \*other.Leaf`
