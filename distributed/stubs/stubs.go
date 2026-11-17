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
