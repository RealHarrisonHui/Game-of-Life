package main

import "sync"

// evolveStrip returns the next state of one strip of the board, using threads goroutines.
// rows holds the strip with one halo row above it and one below it,
// so the strip itself is rows[1] up to rows[len(rows)-2].
func evolveStrip(rows [][]byte, threads int) [][]byte {
	height := len(rows) - 2 // the strip's height, without the halo rows

	// One part per goroutine, but never more parts than there are rows.
	if threads > height {
		threads = height
	}

	// Made before the goroutines start, because they all write into it.
	next := make([][]byte, height)

	var wg sync.WaitGroup
	for i := 0; i < threads; i++ {
		// Same split as the broker uses: positions in next, from start up to end.
		start, end := i*height/threads, (i+1)*height/threads

		wg.Add(1)
		// start and end are passed in, so each goroutine keeps its own copy of them.
		go func(start, end int) {
			defer wg.Done()
			evolveRows(rows, next, start, end)
		}(start, end)
	}

	// Each goroutine writes only its own rows of next, and rows is only read,
	// so no mutex is needed. Waiting here is the only synchronisation.
	wg.Wait()
	return next
}

// evolveRows fills next[start] up to next[end-1].
// next[i] is the next state of rows[i+1], because rows[0] is the top halo row.
func evolveRows(rows, next [][]byte, start, end int) {
	for y := start + 1; y < end+1; y++ {
		next[y-1] = make([]byte, len(rows[y]))
		for x := range rows[y] {
			neighbours := countNeighbours(rows, x, y)
			if neighbours == 3 || (neighbours == 2 && rows[y][x] == 255) {
				next[y-1][x] = 255
			}
		}
	}
}

// countNeighbours counts the live cells around (x, y).
// Columns wrap at the board edges. Rows do not: the broker has already put
// the correct rows above and below the strip, as the halo rows.
func countNeighbours(rows [][]byte, x, y int) int {
	width := len(rows[y])
	up, down := y-1, y+1
	left, right := x-1, x+1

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
			if rows[row][col] == 255 && !(row == y && col == x) {
				count++
			}
		}
	}
	return count
}
