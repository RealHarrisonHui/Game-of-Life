package main

import (
	"flag"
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
