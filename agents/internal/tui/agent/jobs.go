package agent

// JobState is where a background job's life stands. A job is cancellable
// while running and collectable once it is not.
type (
	JobState string
)

const (
	// JobRunning is a job whose command is still executing.
	JobRunning JobState = "running"
	// JobExited is a job whose command ended with status 0.
	JobExited JobState = "exited"
)
