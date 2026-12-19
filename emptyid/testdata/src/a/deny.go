package a

import "net/http"

type proxy struct{ strict bool }

// From pinchtab: the other denial writes a 409 before it returns false,
// so the empty owner should be denied the same way.
func (o *proxy) allowRoute(w http.ResponseWriter, r *http.Request, ownerID string) bool {
	if !o.strict || ownerID == "" { // want `guard on empty ownerID exits silently by granting permission, so allowRoute lets every call with no ownerID through unchecked: deny it as allowRoute's other denials do, writing the response \(http.StatusConflict\) before it returns false`
		return true
	}
	if r.Header.Get("X-Session") != ownerID {
		http.Error(w, "bound elsewhere", http.StatusConflict)
		return false
	}
	return true
}
