package dictated

import "example.com/gql"

// adoptDish is registered as a gql.Mutation[adoptArgs], whose Resolve
// returns any: another result type would no longer satisfy it.
type adoptDish struct{}

type adoptArgs struct{ ID string }

type adopted struct{ ID string }

func (adoptDish) Resolve(user string, args adoptArgs) (any, error) {
	return adopted{ID: args.ID}, nil
}

func init() { gql.Register[adoptArgs]("adopt", adoptDish{}) }

// other has more parameters than any Mutation's Resolve: reported.
type other struct{}

func (other) Resolve(user, tenant string, args adoptArgs) (any, error) { // want `returns-any: other.Resolve returns any, but every value it returns is adopted`
	return adopted{ID: args.ID}, nil
}
