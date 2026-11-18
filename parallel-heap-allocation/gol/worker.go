package gol

import "uk.ac.bris.cs/gameoflife/util"

// strip is what a worker sends back each turn: its newly allocated rows and the cells that changed.
type strip struct {
	startY  int
	rows    [][]byte
	flipped []util.Cell
}

// worker owns the rows [startY, endY). Each turn it receives the current board (read-only),
// allocates fresh memory for its strip, computes the next state into it and returns it.
func worker(startY, endY int, boards <-chan [][]byte, results chan<- strip) {
	for world := range boards {
		rows, flipped := computeStrip(world, startY, endY)
		results <- strip{startY, rows, flipped}
	}
}

// computeStrip allocates new rows for [startY, endY), fills them with the next state and
// returns them along with the cells that changed. world is never written to.
func computeStrip(world [][]byte, startY, endY int) ([][]byte, []util.Cell) {
	width := len(world[0])
	rows := make([][]byte, endY-startY) // heap allocation every turn
	var flipped []util.Cell
	for y := startY; y < endY; y++ {
		row := make([]byte, width)
		for x := 0; x < width; x++ {
			neighbours := countNeighbours(world, x, y)
			if neighbours == 3 || (neighbours == 2 && world[y][x] == 255) {
				row[x] = 255
			}
			if row[x] != world[y][x] {
				flipped = append(flipped, util.Cell{X: x, Y: y})
			}
		}
		rows[y-startY] = row
	}
	return rows, flipped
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