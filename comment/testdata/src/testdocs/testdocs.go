// Package testdocs holds a swaggo-annotated handler, whose annotation lines
// are input to a generator and not counted, and tests with long docs.
package testdocs

// GetTask returns a task by id.
// @Summary Retrieve a task by id
// @Tags Tasks
// @Produce json
// @Param flowID path int true "flow id"
// @Param taskID path int true "task id"
// @Success 200 {object} task "task received"
// @Failure 403 {object} problem "not permitted"
// @Failure 404 {object} problem "not found"
// @Router /flows/{flowID}/tasks/{taskID} [get]
func GetTask() {}
