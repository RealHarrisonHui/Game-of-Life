package main

import (
	"fmt"
	"io"
	"log"
	"testing"

	"uk.ac.bris.cs/gameoflife/gol"
)

// benchTurns is fixed so that every run does the same amount of work.
const benchTurns = 1000

// BenchmarkGol times whole games through gol.Run, including IO and events, for each board size and worker count.
func BenchmarkGol(b *testing.B) {
	// Hide the IO and event logs so that only benchmark results are printed.
	log.SetOutput(io.Discard)

	for _, size := range []int{16, 64, 256, 512} {
		for _, threads := range []int{1, 2, 4, 6, 8, 10, 12, 16} {
			p := gol.Params{
				Turns:       benchTurns,
				Threads:     threads,
				ImageWidth:  size,
				ImageHeight: size,
			}
			b.Run(fmt.Sprintf("size=%d/threads=%d", size, threads), func(b *testing.B) {
				for i := 0; i < b.N; i++ {
					events := make(chan gol.Event)
					go gol.Run(p, events, nil)
					for range events {
					}
				}
				// ns/op is a whole game, so also report the average time per turn.
				b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*benchTurns), "ns/turn")
			})
		}
	}
}
