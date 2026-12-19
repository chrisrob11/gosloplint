package concern

// types.go holds the package's types and one constant of the wire
// contract: mostly types, which is what Go's types.go convention means.
type Request struct{ ID string }

type Response struct{ OK bool }

const ContractVersion = "1"
