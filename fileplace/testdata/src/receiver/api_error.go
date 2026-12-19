package shape

// apiError is an error of the API.
type apiError struct{ status int }

func (e *apiError) Error() string { return "api error" }

// catalogRequest belongs with its one caller, Models in models.go, not in
// shape.go.
func (s shape[T]) catalogRequest() error { return &apiError{status: 500} } // want `receiver: method shape.catalogRequest is outside shape.go, the file that declares shape, in api_error.go, the file of apiError; neither its name nor its signature names a type or a word of api_error.go \(its files hold \d+ lines, at most 1500, so no concern files\): move it into models.go, the one file that calls it`
