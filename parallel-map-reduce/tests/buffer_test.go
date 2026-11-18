package tests

import (
	"fmt"
	"testing"
	"time"

	"uk.ac.bris.cs/gameoflife/gol"
	"uk.ac.bris.cs/gameoflife/util"
)

// TestFlipBuffer checks the map-reduce version gives the right board and never deadlocks,
// even with tiny (or zero) capacity on the flips channel.
func TestFlipBuffer(t *testing.T) {
	original := gol.FlipBufferSize
	defer func() { gol.FlipBufferSize = original }()

	for _, size := range []int{0, 1, 2, 64} {
		for _, threads := range []int{1, 4, 16} {
			p := gol.Params{ImageWidth: 64, ImageHeight: 64, Turns: 100, Threads: threads}
			expected := readAliveCells(t, "check/images/64x64x100.pgm", 64, 64)

			t.Run(fmt.Sprintf("buffer=%d/threads=%d", size, threads), func(t *testing.T) {
				gol.FlipBufferSize = size
				events := make(chan gol.Event)
				go gol.Run(p, events, nil)

				var cells []util.Cell
				finished := make(chan struct{})
				go func() {
					for event := range events {
						if e, ok := event.(gol.FinalTurnComplete); ok {
							cells = e.Alive
						}
					}
					close(finished)
				}()

				select {
				case <-finished:
					assertEqualBoard(t, cells, expected, p)
				case <-time.After(30 * time.Second):
					t.Fatalf("deadlock? game did not finish within 30s with buffer size %d", size)
				}
			})
		}
	}
}