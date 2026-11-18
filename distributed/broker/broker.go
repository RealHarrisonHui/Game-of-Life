package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/rpc"
	"strings"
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

	// Connections to the workers. Set once in main before serving, never changed afterwards.
	workers []*rpc.Client

	// Where the current run sends its result when it finishes. Run waits on it.
	done chan result
}

// result is what a finished run hands to Run: the final board and turn, or the error that ended it.
type result struct {
	world [][]byte
	turn  int
	err   error
}

// Start claims the broker for a new run and starts evolving the world in the background.
// It replies only once the broker holds the new world at turn 0. Without this, a key press
// sent straight after the world could reach the broker first and see the previous run's turn.
func (b *Broker) Start(req stubs.StartRequest, res *stubs.Empty) error {
	if len(req.World) == 0 {
		return errors.New("the world has no rows")
	}

	// Claim the broker for this run. If an old run is still going (its controller quit
	// or crashed, or is still winding down after q), stop it and wait until it has finished.
	// This is how a new controller takes over.
	b.mu.Lock()
	for b.running {
		b.stop = true
		b.cond.Broadcast() // wake the old run if it is paused, so it can see stop
		b.cond.Wait()      // release() broadcasts when the old run has finished
	}
	b.running = true
	b.stop = false
	b.paused = false
	b.board = req.World
	b.turn = 0
	done := make(chan result, 1) // room for one result, so the run never waits for Run
	b.done = done
	b.mu.Unlock()

	go func() {
		world, turn, err := b.run(req.World, req.Turns, req.Threads)
		done <- result{world, turn, err}
	}()
	return nil
}

// Run waits for the run that Start began to finish, and returns its final board and turn.
func (b *Broker) Run(req stubs.Empty, res *stubs.RunResponse) error {
	b.mu.Lock()
	done := b.done
	b.mu.Unlock()

	if done == nil {
		return errors.New("no run has been started")
	}

	r := <-done
	res.World = r.world
	res.Turn = r.turn
	return r.err
}

// run evolves board until it reaches turns, or until it is stopped, and returns the last board and turn.
func (b *Broker) run(board [][]byte, turns, threads int) ([][]byte, int, error) {
	turn := 0

	for turn < turns {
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

		// The workers compute the next board between them.
		next, err := b.evolve(board, threads)
		if err != nil {
			// A worker failed, so the run cannot continue. Tell the controller why.
			b.release()
			return board, turn, err
		}
		board = next
		turn++

		// Update Broker
		b.publish(board, turn)
	}

	b.release()
	return board, turn, nil
}

// evolve asks the workers for the next state of the board, one strip each, and joins their replies.
// threads is passed on to every worker, which splits its strip across that many goroutines.
func (b *Broker) evolve(board [][]byte, threads int) ([][]byte, error) {
	height := len(board)

	// One strip per worker, but never more strips than there are rows.
	strips := len(b.workers)
	if strips > height {
		strips = height
	}

	calls := make([]*rpc.Call, strips)
	for i := 0; i < strips; i++ {
		start, end := i*height/strips, (i+1)*height/strips

		// The strip plus its halo rows: the row above and the row below, wrapping at the board edges.
		rows := make([][]byte, 0, end-start+2)
		rows = append(rows, board[(start-1+height)%height])
		rows = append(rows, board[start:end]...)
		rows = append(rows, board[end%height])

		// Go does not wait for the reply, so all the workers compute at the same time.
		// Each call gets a new response, so a reply never overwrites rows of an earlier board.
		calls[i] = b.workers[i].Go(stubs.Evolve, stubs.EvolveRequest{Rows: rows, Threads: threads}, new(stubs.EvolveResponse), nil)
	}

	// Wait for every worker, and join the strips in order to form the next board.
	next := make([][]byte, 0, height)
	var failed error
	for _, call := range calls {
		<-call.Done
		if call.Error != nil {
			failed = call.Error
			continue
		}
		next = append(next, call.Reply.(*stubs.EvolveResponse).Rows...)
	}
	return next, failed
}

// release leaves the broker clean for the next controller.
func (b *Broker) release() {
	b.mu.Lock()
	b.running = false
	b.paused = false
	b.stop = false
	b.cond.Broadcast() // wake a new run waiting to take over
	b.mu.Unlock()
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
	workerAddrs := flag.String("workers", "127.0.0.1:8081", "addresses of the workers, as host:port separated by commas")
	flag.Parse()

	broker := new(Broker)
	broker.cond = sync.NewCond(&broker.mu)
	broker.shutdown = make(chan struct{})

	// Connect to every worker before accepting any controller.
	for _, addr := range strings.Split(*workerAddrs, ",") {
		worker, err := rpc.Dial("tcp", addr)
		if err != nil {
			fmt.Println("Error connecting to worker", addr+":", err)
			return
		}
		broker.workers = append(broker.workers, worker)
	}
	fmt.Println("Connected to", len(broker.workers), "workers")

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

	// Hang up on the workers, which lets them finish shutting down too.
	for _, worker := range broker.workers {
		worker.Close()
	}
	fmt.Println("Broker shut down")
}

// update *Broker to the latest completed generation and its turn number.
func (b *Broker) publish(board [][]byte, turn int) {
	b.mu.Lock()
	b.board = board
	b.turn = turn
	b.mu.Unlock()
}

// Snapshot returns the latest completed board and its turn number.
func (b *Broker) Snapshot(req stubs.Empty, res *stubs.SnapshotResponse) error {
	b.mu.Lock()

	// No copy is needed any more: every turn builds a new board from the workers' replies,
	// and a published board is never written to again, so it is safe to send after unlocking.
	world := b.board
	turn := b.turn

	b.mu.Unlock()

	res.World = world
	res.Turn = turn
	return nil
}

// Pause sets whether the run is paused and returns the number of completed turns.
func (b *Broker) Pause(req stubs.PauseRequest, res *stubs.TurnResponse) error {
	b.mu.Lock()
	// Only a run can be paused. A pause that arrives after the run has finished must not
	// stay set, or the next run would start paused.
	if b.running {
		b.paused = req.Paused
	}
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

// Kill shuts the workers down, then tells main to shut the broker down.
// The process exits once all connections have closed.
func (b *Broker) Kill(req stubs.Empty, res *stubs.TurnResponse) error {
	b.mu.Lock()
	first := !b.killed
	b.killed = true
	turn := b.turn
	b.mu.Unlock()

	// Only the first Kill does the work. The lock is not held during the calls to the workers.
	if first {
		for _, worker := range b.workers {
			err := worker.Call(stubs.KillWorker, stubs.Empty{}, &stubs.Empty{})
			if err != nil {
				fmt.Println("Error shutting down a worker:", err)
			}
		}
		close(b.shutdown)
	}

	res.Turn = turn
	return nil
}
