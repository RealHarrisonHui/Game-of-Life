package gol

import (
	"fmt"
	"time"

	"uk.ac.bris.cs/gameoflife/util"
)

type distributorChannels struct {
	events     chan<- Event
	ioCommand  chan<- ioCommand
	ioIdle     <-chan bool
	ioFilename chan<- string
	ioOutput   chan<- uint8
	ioInput    <-chan uint8
	keyPresses <-chan rune
}

// distributor divides the work between workers and interacts with other goroutines.
func distributor(p Params, c distributorChannels) {
	world := newWorld(p)
	loadWorld(p, c, world)

	turn := 0
	c.events <- StateChange{turn, Executing}

	// Start one worker per thread, each owning a fixed strip of rows.
	// i*H/T to (i+1)*H/T gives strips whose heights differ by at most one row.
	results := make(chan strip)
	jobs := make([]chan [][]byte, p.Threads)
	for i := range jobs {
		jobs[i] = make(chan [][]byte)
		go worker(i*p.ImageHeight/p.Threads, (i+1)*p.ImageHeight/p.Threads, jobs[i], results)
	}

	// Report the alive count every 2 seconds, but only between turns.
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	// Execute all turns of the Game of Life.
turns:
	for turn < p.Turns {
		select {
		case <-ticker.C:
			c.events <- AliveCellsCount{turn, len(aliveCells(world))}
		case key := <-c.keyPresses:
			switch key {
			case 's':
				saveWorld(p, c, world, turn)
			case 'q':
				break turns
			case 'p':
				if quit := pause(p, c, world, turn); quit {
					break turns
				}
			}
		default:
		}

		// Give every worker the current board. They only read it.
		for _, workerJobs := range jobs {
			workerJobs <- world
		}
		// Collect each worker's freshly allocated strip and slot its rows into a new board.
		// Strips arrive in any order, so each one says where it starts.
		next := make([][]byte, p.ImageHeight)
		for range jobs {
			s := <-results
			copy(next[s.startY:], s.rows)
			if len(s.flipped) > 0 {
				c.events <- CellsFlipped{turn, s.flipped}
			}
		}
		// The old board is no longer referenced, so the garbage collector reclaims it.
		world = next
		turn++
		c.events <- TurnComplete{turn}
	}

	// Closing the job channels ends each worker's range loop.
	for _, workerJobs := range jobs {
		close(workerJobs)
	}

	// Report the final state using FinalTurnCompleteEvent.
	c.events <- FinalTurnComplete{turn, aliveCells(world)}

	// Save the final board as a PGM image.
	saveWorld(p, c, world, turn)

	close(c.ioCommand)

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