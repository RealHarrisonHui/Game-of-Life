package gol

import (
	"fmt"

	"uk.ac.bris.cs/gameoflife/util"
)

type distributorChannels struct {
	events     chan<- Event
	ioCommand  chan<- ioCommand
	ioIdle     <-chan bool
	ioFilename chan<- string
	ioOutput   chan<- uint8
	ioInput    <-chan uint8
}

// distributor divides the work between workers and interacts with other goroutines.
func distributor(p Params, c distributorChannels) {
	src := newWorld(p)
	dst := newWorld(p)
	loadWorld(p, c, src)

	turn := 0
	c.events <- StateChange{turn, Executing}

	// Execute all turns of the Game of Life.
	for turn < p.Turns {
		updateStrip(src, dst, 0, p.ImageHeight)
		// src now holds the new generation; the old board gets overwritten next turn.
		src, dst = dst, src
		turn++
	}

	// Report the final state using FinalTurnCompleteEvent.
	c.events <- FinalTurnComplete{turn, aliveCells(src)}

	// Make sure that the Io has finished any output before exiting.
	c.ioCommand <- ioCheckIdle
	<-c.ioIdle

	c.events <- StateChange{turn, Quitting}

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
