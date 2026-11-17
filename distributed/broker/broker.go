package main

import (
	"flag"
	"fmt"
	"net"
	"net/rpc"
	"sync"

	"uk.ac.bris.cs/gameoflife/stubs"
)

type Broker struct {
	mu    sync.Mutex
	board [][]byte
	turn  int
}

func (b *Broker) Run(req stubs.RunRequest, res *stubs.RunResponse) error {
	height, width := len(req.World), len(req.World[0])
	src, dst := req.World, newWorld(height, width)

	turn := 0

	// Reset Broker
	b.publish(src, turn)

	for turn < req.Turns {
		updateStrip(src, dst, 0, height)
		src, dst = dst, src
		turn++

		// Update Broker
		b.publish(src, turn)
	}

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
	defer listener.Close()

	fmt.Println("Server is listening on port", *port)
	rpc.Accept(listener)

}

// update *Broker to the latest completed generation and its turn number.
func (b *Broker) publish(board [][]byte, turn int) {
	b.mu.Lock()
	b.board = board
	b.turn = turn
	b.mu.Unlock()
}
