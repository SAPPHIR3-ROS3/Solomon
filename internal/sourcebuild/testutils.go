package sourcebuild

// BuildEnvironmentForTest exposes the coordinator's Make environment.
func BuildEnvironmentForTest(environment []string, waitIdle bool) []string {
	return buildEnvironment(environment, waitIdle)
}

// SaveStatusForTest persists a status without launching a coordinator.
func SaveStatusForTest(status Status) error { return saveStatus(status) }

// AppendHistoryForTest records a finished rebuild in the history.
func AppendHistoryForTest(status Status) error { return appendHistory(status) }
