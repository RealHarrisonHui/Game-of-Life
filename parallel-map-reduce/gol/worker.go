package gol

import "uk.ac.bris.cs/gameoflife/util"

// worker owns the rows [startY, endY). Each turn it receives the current board (read-only),
// finds every cell in its strip that will change, and sends each one's coordinates into the
// shared buffered flips channel (the "map" step). When its whole strip is done it signals on done.
func worker(startY, endY int, boards <-chan [][]byte, flips chan<- util.Cell, done chan<- struct{}) {
	for world := range boards {
		mapStrip(world, startY, endY, flips)
		// All of this worker's sends have completed before this one, so once the distributor
		// has received done from every worker, every flip is already in the channel buffer.
		done <- struct{}{}
	}
}

// mapStrip sends the coordinates of every cell in [startY, endY) that changes this turn.
// world is never written to: it still holds the previous generation for every cell.
func mapStrip(world [][]byte, startY, endY int, flips chan<- util.Cell) {
	for y := startY; y < endY; y++ {
		for x := range world[y] {
			neighbours := countNeighbours(world, x, y)
			alive := world[y][x] == 255
			if alive && (neighbours < 2 || neighbours > 3) || !alive && neighbours == 3 {
				flips <- util.Cell{X: x, Y: y}
			}
		}
	}
}

// countNeighbours counts the live cells around (x, y), wrapping at the board edges.
func countNeighbours(world [][]byte, x, y int) int {
	height, width := len(world), len(world[0])
	up, down := y-1, y+1
	left, right := x-1, x+1

	// Wrap around: the row above the top row is the bottom row.
	if up < 0 {
		up = height - 1
	}
	// Wrap around: the row below the bottom row is the top row.
	if down == height {
		down = 0
	}
	// Wrap around: the column left of the first column is the last column.
	if left < 0 {
		left = width - 1
	}
	// Wrap around: the column right of the last column is the first column.
	if right == width {
		right = 0
	}

	// Check the 3x3 block centred on (x, y).
	count := 0
	for _, row := range [3]int{up, y, down} {
		for _, col := range [3]int{left, x, right} {
			// Count live neighbour cells, excluding centre (x, y).
			if world[row][col] == 255 && !(row == y && col == x) {
				count++
			}
		}
	}
	return count
}