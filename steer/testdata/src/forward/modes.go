package forward

import "errors"

type limit struct{ n int }

type registry struct{ ids []string }

// revokeAndRemove is revoke for a member who leaves.
func (r *registry) revokeAndRemove(id string) error { return r.revoke(id, nil, "", limit{}) }

// revokeAndDemote is revoke for a member who becomes a guest of projects:
// the name says which of the two modes of revoke a caller asks for.
func (r *registry) revokeAndDemote(id string, projects []string, role string, l limit) error {
	return r.revoke(id, projects, role, l)
}

func (r *registry) revoke(id string, projects []string, role string, l limit) error {
	if projects != nil && (role == "" || l.n == 0) {
		return errors.New("no role")
	}
	r.ids = append(r.ids, id)
	return nil
}

// A predicate may be a question of its own with today's answer of another.
func drawsPlan(plan string) bool { return plan == "workbuddy" }

func searchesPlan(plan string) bool { return drawsPlan(plan) } // want `alias: searchesPlan only calls drawsPlan, of the same signature, with its own parameters: call the original; a second name for one function is two things to keep in step\. If searchesPlan asks a question of its own, which only shares today's answer, keep it and say so in a comment inside its body$`

func filmsPlan(plan string) bool {
	// Films are drawn by the same plan today; its maker sells them apart.
	return drawsPlan(plan)
}
