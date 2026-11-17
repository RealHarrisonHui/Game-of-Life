package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/rpc"
	"sync"

	"uk.ac.bris.cs/gameoflife/stubs"
)

type Broker struct {
	mu       sync.Mutex
	cond     *sync.Cond
	board    [][]byte
	turn     int
	paused   bool
	running  bool
	stop     bool
	killed   bool
	shutdown chan struct{}
}

func (b *Broker) Run(req stubs.RunRequest, res *stubs.RunResponse) error {
	height, width := len(req.World), len(req.World[0])
	src, dst := req.World, newWorld(height, width)

	turn := 0

	// Claim the broker for this run, or refuse if another run is in progress.
	b.mu.Lock()
	if b.running {
		b.mu.Unlock()
		return errors.New("broker is already running a world")
	}
	b.running = true
	b.stop = false
	b.board = src
	b.turn = turn
	b.mu.Unlock()

	for turn < req.Turns {
		// Wait here while paused, then check whether we were asked to stop.
		b.mu.Lock()
		for b.paused && !b.stop {
			b.cond.Wait()
		}
		stop := b.stop
		b.mu.Unlock()

		if stop {
			break
		}

		updateStrip(src, dst, 0, height)
		src, dst = dst, src
		turn++

		// Update Broker
		b.publish(src, turn)
	}

	// Leave the broker clean for the next controller.
	b.mu.Lock()
	b.running = false
	b.paused = false
	b.stop = false
	b.mu.Unlock()

	res.Turn = turn
	res.World = src
	return nil
}

func (b *Broker) Counts(req stubs.CountsRequest, res *stubs.CountsResponse) error {
	b.mu.Lock()

	count := 0
	for y := range b.board {
		for x := range b.board[y] {
			if b.board[y][x] == 255 {
				count++
			}
		}
	}

	res.Turn = b.turn
	res.Count = count
	b.mu.Unlock()

	return nil
}

func main() {
	port := flag.String("port", "8080", "port to listen on")
	flag.Parse()

	broker := new(Broker)
	broker.cond = sync.NewCond(&broker.mu)
	broker.shutdown = make(chan struct{})

	err := rpc.Register(broker)
	if err != nil {
		fmt.Println("Error registering broker:", err)
		return
	}

	listener, err := net.Listen("tcp", ":"+*port)
	if err != nil {
		fmt.Println("Error listening:", err)
		return
	}
	fmt.Println("Server is listening on port", *port)

	// When Kill is called, close the listener so the accept loop below ends.
	go func() {
		<-broker.shutdown
		listener.Close()
	}()

	// Serve each connection in its own goroutine, and count them.
	var connections sync.WaitGroup
	for {
		conn, err := listener.Accept()
		if err != nil {
			break // the listener was closed by Kill
		}
		connections.Add(1)
		go func() {
			rpc.ServeConn(conn)
			connections.Done()
		}()
	}

	// Wait for every controller to hang up, so all replies have been sent.
	connections.Wait()
	fmt.Println("Broker shut down")
}

// update *Broker to the latest completed generation and its turn number.
func (b *Broker) publish(board [][]byte, turn int) {
	b.mu.Lock()
	b.board = board
	b.turn = turn
	b.mu.Unlock()
}

// Snapshot returns a copy of the latest completed board and its turn number.
func (b *Broker) Snapshot(req stubs.Empty, res *stubs.SnapshotResponse) error {
	b.mu.Lock()

	// Copy the board while holding the lock, so the turn loop cannot overwrite it mid-send.
	world := make([][]byte, len(b.board))
	for y := range b.board {
		world[y] = make([]byte, len(b.board[y]))
		copy(world[y], b.board[y])
	}
	turn := b.turn

	b.mu.Unlock()

	res.World = world
	res.Turn = turn
	return nil
}

// Pause sets whether the run is paused and returns the number of completed turns.
func (b *Broker) Pause(req stubs.PauseRequest, res *stubs.TurnResponse) error {
	b.mu.Lock()
	b.paused = req.Paused
	turn := b.turn
	b.cond.Broadcast()
	b.mu.Unlock()

	res.Turn = turn
	return nil
}

// Stop asks the current run to end early and returns the number of completed turns.
func (b *Broker) Stop(req stubs.Empty, res *stubs.TurnResponse) error {
	b.mu.Lock()
	if b.running {
		b.stop = true
	}
	b.paused = false
	turn := b.turn
	b.cond.Broadcast()
	b.mu.Unlock()

	res.Turn = turn
	return nil
}

// Kill tells main to shut the broker down. The process exits once all connections have closed.
func (b *Broker) Kill(req stubs.Empty, res *stubs.TurnResponse) error {
	b.mu.Lock()
	if !b.killed {
		b.killed = true
		close(b.shutdown)
	}
	turn := b.turn
	b.mu.Unlock()

	res.Turn = turn
	return nil
}
