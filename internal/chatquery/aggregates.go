package chatquery

import (
	"errors"
	"iter"
	"math"
	"slices"

	"github.com/ncruces/go-sqlite3"
)

func registerAggregates(conn *sqlite3.Conn) error {
	const flags = sqlite3.DETERMINISTIC | sqlite3.INNOCUOUS
	return errors.Join(
		conn.CreateAggregateFunction("median", 1, flags, func(ctx *sqlite3.Context, rows iter.Seq[[]sqlite3.Value]) {
			values, _ := collect(rows)
			percentile(ctx, values, 50)
		}),
		conn.CreateAggregateFunction("percentile", 2, flags, func(ctx *sqlite3.Context, rows iter.Seq[[]sqlite3.Value]) {
			values, rank := collect(rows)
			percentile(ctx, values, rank)
		}),
		conn.CreateAggregateFunction("stddev", 1, flags, func(ctx *sqlite3.Context, rows iter.Seq[[]sqlite3.Value]) {
			values, _ := collect(rows)
			deviation(ctx, values)
		}),
	)
}

func collect(rows iter.Seq[[]sqlite3.Value]) (values []float64, rank float64) {
	for row := range rows {
		if len(row) > 1 {
			rank = row[1].Float()
		}
		if kind := row[0].NumericType(); kind == sqlite3.INTEGER || kind == sqlite3.FLOAT {
			values = append(values, row[0].Float())
		}
	}
	return values, rank
}

func percentile(ctx *sqlite3.Context, values []float64, rank float64) {
	if !(rank >= 0 && rank <= 100) {
		ctx.ResultError(errors.New("percentile needs a rank between 0 and 100"))
		return
	}
	if len(values) == 0 {
		return
	}
	slices.Sort(values)
	position := rank / 100 * float64(len(values)-1)
	lower := int(position)
	upper := min(lower+1, len(values)-1)
	ctx.ResultFloat(values[lower] + (values[upper]-values[lower])*(position-float64(lower)))
}

func deviation(ctx *sqlite3.Context, values []float64) {
	if len(values) < 2 {
		return
	}
	mean, squares := 0.0, 0.0
	for index, value := range values {
		delta := value - mean
		mean += delta / float64(index+1)
		squares += delta * (value - mean)
	}
	ctx.ResultFloat(math.Sqrt(squares / float64(len(values)-1)))
}
