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

// Worker evolves strips of the board for the broker.
// It keeps no board between calls: everything it needs arrives in the request.
type Worker struct {
	mu       sync.Mutex
	killed   bool
	shutdown chan struct{}
}

// Evolve returns the next state of one strip of the board.
func (w *Worker) Evolve(req stubs.EvolveRequest, res *stubs.EvolveResponse) error {
	if len(req.Rows) < 3 {
		return errors.New("a strip needs at least one row and its two halo rows")
	}
	// A request that never set Threads arrives as 0, so use at least one goroutine.
	threads := req.Threads
	if threads < 1 {
		threads = 1
	}
	res.Rows = evolveStrip(req.Rows, threads)
	return nil
}

// Kill tells main to shut the worker down. The process exits once the broker has hung up.
func (w *Worker) Kill(req stubs.Empty, res *stubs.Empty) error {
	w.mu.Lock()
	if !w.killed {
		w.killed = true
		close(w.shutdown)
	}
	w.mu.Unlock()
	return nil
}

func main() {
	port := flag.String("port", "8081", "port to listen on")
	flag.Parse()

	worker := new(Worker)
	worker.shutdown = make(chan struct{})

	err := rpc.Register(worker)
	if err != nil {
		fmt.Println("Error registering worker:", err)
		return
	}

	listener, err := net.Listen("tcp", ":"+*port)
	if err != nil {
		fmt.Println("Error listening:", err)
		return
	}
	fmt.Println("Worker is listening on port", *port)

	// When Kill is called, close the listener so the accept loop below ends.
	go func() {
		<-worker.shutdown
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

	// Wait for the broker to hang up, so all replies have been sent.
	connections.Wait()
	fmt.Println("Worker shut down")
}
