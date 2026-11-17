package stubs

// Run is the name of the broker's RPC method that evolves a world for a number of turns.
var Run = "Broker.Run"

// RunRequest is what the controller sends: the starting world and how many TOTAL turns to evolve it.
type RunRequest struct {
	World [][]byte
	Turns int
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
