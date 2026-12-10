package contrib

import (
	"math"

	minijinja "github.com/mitsuhiko/minijinja/minijinja-go/v3"
	"github.com/mitsuhiko/minijinja/minijinja-go/v3/internal/fuel"
)

// The online SMAWK algorithm below is adapted from smawk 0.3.2 and the cost
// model from textwrap 0.16.2. Both are by Martin Geisler and licensed under
// MIT; their copyright and license notices are in third_party/.

type wrapMinimum struct {
	row  int
	cost float64
}

// optimalWrap returns exclusive ends of lines for contiguous fragments.
// The online totally-monotone matrix search takes linear work in the number
// of fragments, rather than trying every possible pair of line breaks.
func optimalWrap(words []wrapWord, width int, tracker *fuel.Tracker) ([]int, error) {
	n := len(words)
	if n == 0 {
		return nil, nil
	}
	if n > math.MaxInt/128-1 {
		return nil, minijinja.NewError(minijinja.ErrInvalidOperation, "wordwrap input is too large")
	}
	if err := tracker.Ensure(fuel.CostOf(n+1, 128)); err != nil {
		return nil, err
	}
	positions := make([]float64, n+1)
	for i, word := range words {
		positions[i+1] = positions[i] + float64(word.width+len(word.space))
	}
	minima := make([]wrapMinimum, n+1)
	found := make([]int, n+1)
	target := float64(max(width, 1))
	matrix := func(i, j int) (float64, error) {
		if err := tracker.Consume(fuel.ItemCost); err != nil {
			return 0, err
		}
		lineWidth := positions[j] - positions[i] - float64(len(words[j-1].space))
		cost := minima[i].cost + 1000
		switch {
		case lineWidth > target:
			cost += (lineWidth - target) * 2500
		case j < n:
			gap := target - lineWidth
			cost += gap * gap
		case i+1 == j && lineWidth < target/4:
			cost += 25
		}
		return cost, nil
	}
	finished, base, tentative := 0, 0, 0
	for finished < n {
		i := finished + 1
		if i > tentative {
			rows := make([]int, finished-base+1)
			for k := range rows {
				rows[k] = base + k
			}
			tentative = min(finished+len(rows), n)
			cols := make([]int, tentative-finished)
			for k := range cols {
				cols[k] = finished + 1 + k
			}
			if err := smawkMinima(matrix, rows, cols, found); err != nil {
				return nil, err
			}
			for _, col := range cols {
				row := found[col]
				v, err := matrix(row, col)
				if err != nil {
					return nil, err
				}
				if col > finished && (minima[col].cost == 0 || v < minima[col].cost) {
					minima[col] = wrapMinimum{row, v}
				}
			}
			finished = i
			continue
		}
		diag, err := matrix(i-1, i)
		if err != nil {
			return nil, err
		}
		if diag < minima[i].cost {
			minima[i] = wrapMinimum{i - 1, diag}
			base = i - 1
			tentative = i
			finished = i
			continue
		}
		v, err := matrix(i-1, tentative)
		if err != nil {
			return nil, err
		}
		if v >= minima[tentative].cost {
			finished = i
			continue
		}
		base = i - 1
		tentative = i
		finished = i
	}
	ends := make([]int, 0)
	for pos := n; pos > 0; pos = minima[pos].row {
		ends = append(ends, pos)
	}
	for i, j := 0, len(ends)-1; i < j; i, j = i+1, j-1 {
		ends[i], ends[j] = ends[j], ends[i]
	}
	return ends, nil
}

// smawkMinima finds the lowest row for each column of a totally monotone
// matrix, breaking ties in favour of the earlier row.
func smawkMinima(matrix func(int, int) (float64, error), rows, cols, minima []int) error {
	if len(cols) == 0 {
		return nil
	}
	stack := make([]int, 0, len(cols))
	for _, row := range rows {
		for len(stack) > 0 {
			col := cols[len(stack)-1]
			a, err := matrix(stack[len(stack)-1], col)
			if err != nil {
				return err
			}
			b, err := matrix(row, col)
			if err != nil {
				return err
			}
			if a <= b {
				break
			}
			stack = stack[:len(stack)-1]
		}
		if len(stack) < len(cols) {
			stack = append(stack, row)
		}
	}
	odd := make([]int, 0, len(cols)/2)
	for i := 1; i < len(cols); i += 2 {
		odd = append(odd, cols[i])
	}
	if err := smawkMinima(matrix, stack, odd, minima); err != nil {
		return err
	}
	r := 0
	for c := 0; c < len(cols); c += 2 {
		col := cols[c]
		row := stack[r]
		last := stack[len(stack)-1]
		if c+1 < len(cols) {
			last = minima[cols[c+1]]
		}
		best, err := matrix(row, col)
		if err != nil {
			return err
		}
		bestRow := row
		for row != last {
			r++
			row = stack[r]
			v, err := matrix(row, col)
			if err != nil {
				return err
			}
			if v < best {
				best, bestRow = v, row
			}
		}
		minima[col] = bestRow
	}
	return nil
}
