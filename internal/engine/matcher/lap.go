package matcher

import "math"

// solveLAP returns, for each column, the row assigned to it, or -1.
// It reproduces lap.lapjv(costs, extend_cost=True) (match.py:66):
// a dense Jonker-Volgenant solve over the matrix padded to
// n = max(rows, cols) with ZERO, which is the extension model measured
// against the pinned solver rather than the
// (rows+cols, max+1) recipe derive_ties.py's docstring assumes, which
// disagrees with this lap build on 30% of rectangular ties.
//
// The reproduction is exact rather than merely optimal: a matrix with
// several equally cheap assignments has to come back with the one lap
// 0.5.13 returns, because two committed corpus cases record that choice
// and nothing but the pivot order decides it. The three routines below
// are that solver's own, in its own order, and
// testdata/lapjv-optima.json freezes 404 of its answers as the
// differential evidence.
func solveLAP(costs [][]float64) []int {
	rows := len(costs)
	if rows == 0 {
		return nil
	}
	cols := len(costs[0])
	if cols == 0 {
		return nil
	}
	n := max(rows, cols)

	c := make([][]float64, n)
	for i := range c {
		c[i] = make([]float64, n)
		if i < rows {
			copy(c[i], costs[i])
		}
	}

	x := make([]int, n) // row to column
	y := make([]int, n) // column to row
	v := make([]float64, n)
	free := columnReduce(c, x, y, v)
	// Two augmenting row reduction sweeps, then Dijkstra augmentation
	// for whatever is still free: lap's own schedule, which bounds the
	// cheap sweeps rather than iterating them to a fixed point.
	for range 2 {
		if len(free) == 0 {
			break
		}
		free = augmentingRowReduce(c, free, x, y, v)
	}
	augment(c, free, x, y, v)

	assigned := make([]int, cols)
	for j := range assigned {
		if y[j] < rows {
			assigned[j] = y[j]
		} else {
			assigned[j] = -1
		}
	}
	return assigned
}

// columnReduce assigns each column to its cheapest row, keeps the
// assignment only where that row is one column's unique cheapest, and
// transfers the slack of every uniquely assigned row back into its
// column's dual. It returns the rows left free.
func columnReduce(c [][]float64, x, y []int, v []float64) []int {
	n := len(c)
	unique := make([]bool, n)
	for i := range n {
		x[i] = -1
		unique[i] = true
		v[i] = math.Inf(1)
	}
	for i := range n {
		for j := range n {
			if c[i][j] < v[j] {
				v[j] = c[i][j]
				y[j] = i
			}
		}
	}
	for j := n - 1; j >= 0; j-- {
		i := y[j]
		if x[i] < 0 {
			x[i] = j
			continue
		}
		unique[i] = false
		y[j] = -1
	}

	var free []int
	for i := range n {
		if x[i] < 0 {
			free = append(free, i)
			continue
		}
		if !unique[i] {
			continue
		}
		j := x[i]
		slack := math.Inf(1)
		for j2 := range n {
			if j2 != j {
				slack = min(slack, c[i][j2]-v[j2])
			}
		}
		v[j] -= slack
	}
	return free
}

// augmentingRowReduce runs one sweep of lap's augmenting row reduction
// over the free rows, assigning each to its cheapest reduced column and
// returning the rows its reassignments freed in turn.
func augmentingRowReduce(c [][]float64, free []int, x, y []int, v []float64) []int {
	n := len(c)
	var newFree []int
	// rrCount bounds the requeue-in-place path, so a pathological
	// matrix falls back to plain augmentation instead of cycling here.
	rrCount := 0
	for current := 0; current < len(free); {
		rrCount++
		i := free[current]
		current++

		j1, j2 := 0, -1
		v1, v2 := c[i][0]-v[0], math.Inf(1)
		for j := 1; j < n; j++ {
			red := c[i][j] - v[j]
			if red >= v2 {
				continue
			}
			if red >= v1 {
				v2, j2 = red, j
				continue
			}
			v2, v1 = v1, red
			j2, j1 = j1, j
		}

		i0 := y[j1]
		lowers := v[j1]-(v2-v1) < v[j1]
		switch {
		case rrCount >= current*n:
			if i0 >= 0 {
				newFree = append(newFree, i0)
			}
		case lowers:
			v[j1] -= v2 - v1
			if i0 >= 0 {
				current--
				free[current] = i0
			}
		default:
			if i0 >= 0 && j2 >= 0 {
				j1 = j2
				i0 = y[j1]
			}
			if i0 >= 0 {
				newFree = append(newFree, i0)
			}
		}
		x[i] = j1
		y[j1] = i
	}
	return newFree
}

// augment routes each still-free row down a shortest augmenting path
// (Dijkstra over reduced costs) and flips the path into the assignment.
func augment(c [][]float64, free []int, x, y []int, v []float64) {
	pred := make([]int, len(c))
	for _, i := range free {
		j := findPath(c, i, y, v, pred)
		for row := -1; row != i; {
			row = pred[j]
			y[j] = row
			j, x[row] = x[row], j
		}
	}
}

// findPath returns the unassigned column ending the shortest augmenting
// path out of start, filling pred with the path's predecessors and
// updating the duals of every column the search settled.
func findPath(c [][]float64, start int, y []int, v []float64, pred []int) int {
	n := len(c)
	cols := make([]int, n)
	d := make([]float64, n)
	for j := range n {
		cols[j] = j
		pred[j] = start
		d[j] = c[start][j] - v[j]
	}

	// cols[:lo] holds the settled columns, cols[lo:hi] the unsettled
	// ones at distance minD, and cols[hi:] the rest.
	lo, hi, ready := 0, 0, 0
	var minD float64
	final := -1
	for final < 0 {
		if lo == hi {
			ready = lo
			hi, minD = gatherNearest(cols, d, lo)
			if final = lastUnassigned(cols[lo:hi], y); final >= 0 {
				break
			}
		}
		j := cols[lo]
		lo++
		hi, final = relaxThrough(c, y[j], j, cols, hi, minD, d, v, pred, y)
	}

	// The path's own length prices the columns the search settled, and
	// minD is that length whichever way the loop ended: a column taken
	// from the scan's own minimum window carries d[j] == minD, and so
	// does one relaxThrough found unassigned, since it returns one only
	// on red == minD.
	for _, j := range cols[:ready] {
		v[j] += d[j] - minD
	}
	return final
}

// gatherNearest finds the smallest distance d holds for any column in
// cols[lo:], moves every column at that distance to the front of
// cols[lo:], and returns the end of that window and the distance.
func gatherNearest(cols []int, d []float64, lo int) (hi int, minD float64) {
	hi = lo + 1
	minD = d[cols[lo]]
	for k := hi; k < len(cols); k++ {
		j := cols[k]
		if d[j] > minD {
			continue
		}
		if d[j] < minD {
			hi = lo
			minD = d[j]
		}
		cols[k] = cols[hi]
		cols[hi] = j
		hi++
	}
	return hi, minD
}

// lastUnassigned returns the last column in cols that no row holds, or
// -1 when every one is assigned. The last one wins, as in the solver
// [solveLAP] reproduces, and the pick decides between tied paths.
func lastUnassigned(cols, y []int) int {
	final := -1
	for _, j := range cols {
		if y[j] < 0 {
			final = j
		}
	}
	return final
}

// relaxThrough takes column settled, held by row i, and shortens the
// distance of every column in cols[hi:] that a path through i reaches
// more cheaply. A column whose new distance is minD joins the window
// ending at hi. It returns the window's new end, and the first such
// column no row holds, or -1 when there is none.
func relaxThrough(c [][]float64, i, settled int, cols []int, hi int, minD float64, d, v []float64, pred, y []int) (int, int) {
	h := c[i][settled] - v[settled] - d[settled]
	for k := hi; k < len(cols); k++ {
		j := cols[k]
		red := c[i][j] - v[j] - h
		if red >= d[j] {
			continue
		}
		d[j] = red
		pred[j] = i
		if red != minD {
			continue
		}
		if y[j] < 0 {
			return hi, j
		}
		cols[k] = cols[hi]
		cols[hi] = j
		hi++
	}
	return hi, -1
}
