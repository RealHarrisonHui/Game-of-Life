package stubs

// Start hands the broker a world and starts evolving it in the background.
// It replies once the broker holds the new world at turn 0, so every call made after it applies to this run.
var Start = "Broker.Start"

// Run waits for the run that Start began to finish, and returns its final world.
var Run = "Broker.Run"

// StartRequest is what the controller sends: the starting world and how many TOTAL turns to evolve it.
// Threads is how many goroutines each worker should use for its strip.
type StartRequest struct {
	World   [][]byte
	Turns   int
	Threads int
}

// RunResponse is what the broker sends back: the world after the last turn and that turn's number.
type RunResponse struct {
	World [][]byte
	Turn  int
}

// Counts reports the alive cell count.
var Counts = "Broker.Counts"

// CountsRequest is what the controller sends every 2 seconds, the broker needs no input to answer.
type CountsRequest struct{}

// CountsResponse is the number of completed turns and the alive cells after that turn.
type CountsResponse struct {
	Turn  int
	Count int
}

// Names of the broker's key-press methods.
var Snapshot = "Broker.Snapshot"
var Pause = "Broker.Pause"
var Stop = "Broker.Stop"
var Kill = "Broker.Kill"

// Empty is the request for methods that need no input.
type Empty struct{}

// SnapshotResponse is the board and the turn it belongs to, for the s key.
type SnapshotResponse struct {
	World [][]byte
	Turn  int
}

// PauseRequest carries the state the controller wants: true to pause, false to resume.
type PauseRequest struct {
	Paused bool
}

// TurnResponse is the number of completed turns at the moment the broker handled the call.
type TurnResponse struct {
	Turn int
}

// Names of the worker's methods, called by the broker.
var Evolve = "Worker.Evolve"
var KillWorker = "Worker.Kill"

// EvolveRequest is one strip of the board for a worker to evolve by one turn.
// Rows is the strip with one extra row above it and one below it (the halo rows),
// which the worker needs to count neighbours for the strip's first and last rows.
// Threads is how many goroutines the worker splits the strip across.
type EvolveRequest struct {
	Rows    [][]byte
	Threads int
}

// EvolveResponse is the next state of the strip, without the halo rows.
type EvolveResponse struct {
	Rows [][]byte
}
