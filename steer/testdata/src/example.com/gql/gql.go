// Package gql is a module whose generic interfaces fix its users' methods.
package gql

// Mutation is a typed resolver of any result.
type Mutation[In any] interface {
	Resolve(user string, args In) (any, error)
}

func Register[In any](name string, m Mutation[In]) {}
