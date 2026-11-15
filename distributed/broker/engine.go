package gol

import "uk.ac.bris.cs/gameoflife/util"

// job tells a worker which board to read and which board to write for one turn.
type job struct {
	src, dst [][]byte
}

// worker owns the rows [startY, endY) and computes them once per job.
func worker(startY, endY int, jobs <-chan job, results chan<- []util.Cell) {
	for j := range jobs {
		results <- updateStrip(j.src, j.dst, startY, endY)
	}
}

// updateStrip writes the next state of rows [startY, endY) into dst and returns the cells that changed.
func updateStrip(src, dst [][]byte, startY, endY int) []util.Cell {
	var flipped []util.Cell
	for y := startY; y < endY; y++ {
		for x := range src[y] {
			neighbours := countNeighbours(src, x, y)
			next := byte(0)
			if neighbours == 3 || (neighbours == 2 && src[y][x] == 255) {
				next = 255
			}
			dst[y][x] = next
			if next != src[y][x] {
				flipped = append(flipped, util.Cell{X: x, Y: y})
			}
		}
	}
	return flipped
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
