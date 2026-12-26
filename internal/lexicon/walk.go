// OSIRIS JSON SDK - work bound for the schema walks of one check.
//
// The declaration and example checks walk property profiles and naming
// schemas themselves, following "$ref", "allOf", "items" and nested
// "properties". Cycle detection makes each walk end, but a walk can
// still fan out or nest deeply on a large or adversarial source. A walk
// value shared by every walk of one Check call bounds the steps taken
// and the nesting depth, and stops the walks when the context is
// canceled, as the step budget of the schema evaluator does for each
// evaluation.

package lexicon

import (
	"context"
	"fmt"

	"go.osirisjson.org/sdk/internal/schema"
)

// maxWalkDepth is the deepest nesting a schema walk follows. OSIRIS
// JSON Lexicon sources nest a few dozen levels; the bound keeps the
// per-level state of a walk, such as the instance position of an
// example, small.
const maxWalkDepth = 1000

// A walk bounds the schema walks of one Check call. The first limit
// exceeded, or the cancellation of ctx, is kept in err and stops every
// walk sharing it. A nil *walk imposes no bound.
type walk struct {
	ctx   context.Context
	max   int // step budget
	steps int
	err   error
}

// newWalk returns a walk that takes at most max steps, or
// [schema.DefaultMaxSteps] when max is not positive.
func newWalk(ctx context.Context, max int) *walk {
	if max <= 0 {
		max = schema.DefaultMaxSteps
	}
	return &walk{ctx: ctx, max: max}
}

// step counts one step at nesting depth and reports whether the walk
// may continue.
func (w *walk) step(depth int) bool {
	if w == nil {
		return true
	}
	if w.err != nil {
		return false
	}
	w.steps++
	switch {
	case w.steps > w.max:
		w.err = fmt.Errorf("lexicon: schema walk exceeded %d steps: %w",
			w.max, schema.ErrBudgetExceeded)
	case depth > maxWalkDepth:
		w.err = fmt.Errorf("lexicon: schema walk deeper than %d levels: %w",
			maxWalkDepth, schema.ErrBudgetExceeded)
	case w.steps%4096 == 0:
		w.err = w.ctx.Err()
	}
	return w.err == nil
}
