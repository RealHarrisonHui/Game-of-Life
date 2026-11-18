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
	// Only one board: it is updated in place from the flipped cells, never copied.
	world := newWorld(p)
	loadWorld(p, c, world)

	turn := 0
	c.events <- StateChange{turn, Executing}

	// Workers send flipped-cell coordinates into one shared buffered channel.
	flips := make(chan util.Cell, FlipBufferSize)
	done := make(chan struct{})

	// Start one worker per thread, each owning a fixed strip of rows.
	// i*H/T to (i+1)*H/T gives strips whose heights differ by at most one row.
	jobs := make([]chan [][]byte, p.Threads)
	for i := range jobs {
		jobs[i] = make(chan [][]byte)
		go worker(i*p.ImageHeight/p.Threads, (i+1)*p.ImageHeight/p.Threads, jobs[i], flips, done)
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

		// Map: every worker scans its strip of the current board.
		for _, workerJobs := range jobs {
			workerJobs <- world
		}
		// Reduce: collect flips while the workers are still running, so a full buffer
		// never blocks them. This is what makes any buffer size (even 0 or 1) deadlock-free.
		flipped := collectFlips(flips, done, p.Threads)
		// Every worker has finished reading, so it is now safe to update the board in place.
		for _, cell := range flipped {
			world[cell.Y][cell.X] ^= 255 // 255 -> 0, 0 -> 255
		}
		// The same list that updated the board drives the GUI.
		if len(flipped) > 0 {
			c.events <- CellsFlipped{turn, flipped}
		}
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

// FlipBufferSize is the capacity of the flips channel. It is a variable so that the
// benchmarks and tests can try different sizes, including very small ones.
var FlipBufferSize = 1024

// collectFlips receives flipped cells until all workers have reported done, then drains
// whatever is left in the buffer. A worker only sends done after all of its own flips have
// been sent, so after the last done, the remaining flips are all sitting in the buffer.
func collectFlips(flips <-chan util.Cell, done <-chan struct{}, workers int) []util.Cell {
	var flipped []util.Cell
	for workers > 0 {
		select {
		case cell := <-flips:
			flipped = append(flipped, cell)
		case <-done:
			workers--
		}
	}
	for {
		select {
		case cell := <-flips:
			flipped = append(flipped, cell)
		default:
			return flipped
		}
	}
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