package main

import (
	"fmt"
	"net"
	"net/rpc"

	"uk.ac.bris.cs/gameoflife/stubs"
)

type Broker struct{}

func (b *Broker) Run(req stubs.RunRequest, res *stubs.RunResponse) error {
	height, width := len(req.World), len(req.World[0])
	src, dst := req.World, newWorld(height, width)

	turn := 0
	for turn < req.Turns {
		updateStrip(src, dst, 0, height)
		src, dst = dst, src
		turn++
	}

	res.Turn = turn
	res.World = src
	return nil
}

func main() {
	broker := new(Broker)
	rpc.Register(broker)

	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		fmt.Println("Error listening:", err)
		return
	}
	defer listener.Close()

	fmt.Println("Server is listening on port 8080...")
	rpc.Accept(listener)

}
