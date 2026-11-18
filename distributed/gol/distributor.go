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

	// Connect to server
	client, err := rpc.Dial("tcp", *brokerAddr)
	util.Check(err)
	defer client.Close()

	req := stubs.StartRequest{
		World:   src,
		Turns:   p.Turns,
		Threads: p.Threads,
	}

	// Hand the world to the broker and wait until it has started this run.
	// Only then are we executing, and only then may key presses reach the broker,
	// so they always see this run's turn, never the previous run's.
	err = client.Call(stubs.Start, req, &stubs.Empty{})
	util.Check(err)

	c.events <- StateChange{0, Executing}

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	// Wait for the run to finish in the background, so we can handle keys and the ticker meanwhile.
	res := stubs.RunResponse{}
	call := client.Go(stubs.Run, stubs.Empty{}, &res, nil)

	paused := false // whether this controller has paused the broker
	kill := false   // whether to shut the broker down after the run ends

turns:
	for {
		// While paused, leave a finished run's reply waiting, so we do not quit until unpaused.
		// Over a slow network the run can finish before the pause even reaches the broker.
		done := call.Done
		if paused {
			done = nil
		}

		select {
		case <-done:
			util.Check(call.Error)
			break turns

		case <-ticker.C:
			// No count reports while paused: nothing is changing.
			if paused {
				continue
			}

			countsReq := stubs.CountsRequest{}
			countsRes := stubs.CountsResponse{}

			err := client.Call(stubs.Counts, countsReq, &countsRes)
			util.Check(err)

			c.events <- AliveCellsCount{countsRes.Turn, countsRes.Count}

		case key := <-c.keyPresses:
			switch key {
			case 's':
				// Fetch the current board and save it; the run carries on.
				snapshot := stubs.SnapshotResponse{}
				err := client.Call(stubs.Snapshot, stubs.Empty{}, &snapshot)
				util.Check(err)
				saveWorld(p, c, snapshot.World, snapshot.Turn)

			case 'p':
				// Ask for the opposite of the current state.
				paused = !paused
				reply := stubs.TurnResponse{}
				err := client.Call(stubs.Pause, stubs.PauseRequest{Paused: paused}, &reply)
				util.Check(err)

				if paused {
					c.events <- StateChange{reply.Turn, Paused}
				} else {
					fmt.Println("Continuing")
					c.events <- StateChange{reply.Turn, Executing}
				}

			case 'q', 'k':
				if key == 'k' {
					kill = true
				}

				// Ask the broker to end the run early, then wait for Run to reply with the board.
				reply := stubs.TurnResponse{}
				err := client.Call(stubs.Stop, stubs.Empty{}, &reply)
				util.Check(err)

				<-call.Done
				util.Check(call.Error)
				break turns
			}
		}
	}

	// For k: the Run reply has arrived, so the broker can now shut down.
	if kill {
		reply := stubs.TurnResponse{}
		err := client.Call(stubs.Kill, stubs.Empty{}, &reply)
		if err != nil {
			fmt.Println("Error shutting down the broker:", err)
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
