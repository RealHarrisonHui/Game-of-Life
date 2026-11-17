package gol

import (
	"flag"
	"fmt"
	"net/rpc"
	"time"

	"uk.ac.bris.cs/gameoflife/stubs"
	"uk.ac.bris.cs/gameoflife/util"
)

var brokerAddr = flag.String("broker", "127.0.0.1:8080", "address of the broker, as host:port")

type distributorChannels struct {
	events     chan<- Event
	ioCommand  chan<- ioCommand
	ioIdle     <-chan bool
	ioFilename chan<- string
	ioOutput   chan<- uint8
	ioInput    <-chan uint8
	keyPresses <-chan rune
}

// distributor loads the world, asks the broker to evolve it, and reports and saves the result.
func distributor(p Params, c distributorChannels) {
	src := newWorld(p)
	loadWorld(p, c, src)

	turn := 0
	c.events <- StateChange{turn, Executing}

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	// Connect to server
	client, err := rpc.Dial("tcp", *brokerAddr)
	util.Check(err)
	defer client.Close()

	req := stubs.RunRequest{
		World: src,
		Turns: p.Turns,
	}
	res := stubs.RunResponse{}

	// Start the Run call in a go routine
	call := client.Go(stubs.Run, req, &res, nil)

turns:
	for {
		select {
		case <-call.Done:
			util.Check(call.Error)
			break turns

		case <-ticker.C:
			countsReq := stubs.CountsRequest{}
			countsRes := stubs.CountsResponse{}

			err := client.Call(stubs.Counts, countsReq, &countsRes)
			util.Check(err)

			c.events <- AliveCellsCount{countsRes.Turn, countsRes.Count}
		}
	}

	// Report the final state using FinalTurnCompleteEvent.
	c.events <- FinalTurnComplete{res.Turn, aliveCells(res.World)}

	// Save the final board as a PGM image.
	saveWorld(p, c, res.World, res.Turn)

	close(c.ioCommand)

	c.events <- StateChange{res.Turn, Quitting}

	// Close the channel to stop the SDL goroutine gracefully. Removing may cause deadlock.
	close(c.events)
}

// Create a new world[][]
func newWorld(p Params) [][]byte {
	world := make([][]byte, p.ImageHeight)
	for y := range world {
		world[y] = make([]byte, p.ImageWidth)
	}
	return world
}

// Load world from starting image, one byte at a time,
func loadWorld(p Params, c distributorChannels, world [][]byte) {
	c.ioCommand <- ioInput
	c.ioFilename <- fmt.Sprintf("%vx%v", p.ImageWidth, p.ImageHeight)
	for y := range world {
		for x := range world[y] {
			world[y][x] = <-c.ioInput
		}
	}

	// Tell the GUI which cells start alive, before StateChange Executing is sent.
	if alive := aliveCells(world); len(alive) > 0 {
		c.events <- CellsFlipped{0, alive}
	}
}

func saveWorld(p Params, c distributorChannels, world [][]byte, turn int) {
	filename := fmt.Sprintf("%vx%vx%v", p.ImageWidth, p.ImageHeight, turn)
	c.ioCommand <- ioOutput
	c.ioFilename <- filename
	for y := range world {
		for x := range world[y] {
			c.ioOutput <- world[y][x]
		}
	}

	// send IO the "are you finished?" command
	c.ioCommand <- ioCheckIdle
	// wait for its reply
	<-c.ioIdle

	c.events <- ImageOutputComplete{turn, filename}
}

// pause blocks until user resumes or quits, and reports whether they quit.
func pause(p Params, c distributorChannels, world [][]byte, turn int) bool {
	c.events <- StateChange{turn, Paused}
	for {
		switch <-c.keyPresses {
		case 's':
			saveWorld(p, c, world, turn)
		case 'q':
			return true
		case 'p':
			c.events <- StateChange{turn, Executing}
			return false
		}
	}
}

// Return a list of alive cells
func aliveCells(world [][]byte) []util.Cell {
	var alive []util.Cell
	for y := range world {
		for x := range world[y] {
			if world[y][x] == 255 {
				alive = append(alive, util.Cell{X: x, Y: y})
			}
		}
	}
	return alive
}
