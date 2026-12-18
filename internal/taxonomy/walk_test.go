// OSIRIS JSON SDK - tests for the schema walk budget.
//
// The step and depth bounds and cancellation are tested on a walk
// directly; a profile nested deeper than maxWalkDepth shows that Check
// stops with an operational error instead of walking on.

package taxonomy

import (
	"context"
	"errors"
	"strings"
	"testing"

	"go.osirisjson.org/sdk/internal/schema"
)

func TestWalkStep(t *testing.T) {
	var nilWalk *walk
	if !nilWalk.step(maxWalkDepth + 1) {
		t.Fatal("nil walk stopped")
	}

	w := newWalk(context.Background(), 3)
	for i := range 3 {
		if !w.step(0) {
			t.Fatalf("step %d stopped: %v", i+1, w.err)
		}
	}
	if w.step(0) || !errors.Is(w.err, schema.ErrBudgetExceeded) {
		t.Fatalf("step 4: err %v, want budget exceeded", w.err)
	}
	if w.step(0) {
		t.Fatal("walk continued after its budget was spent")
	}

	w = newWalk(context.Background(), 0)
	if w.max != schema.DefaultMaxSteps {
		t.Fatalf("default budget %d", w.max)
	}
	if !w.step(maxWalkDepth) {
		t.Fatalf("depth %d stopped: %v", maxWalkDepth, w.err)
	}
	if w.step(maxWalkDepth+1) || !errors.Is(w.err, schema.ErrBudgetExceeded) {
		t.Fatalf("depth %d: err %v, want budget exceeded", maxWalkDepth+1, w.err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w = newWalk(ctx, 0)
	for w.step(0) {
		if w.steps > 4096 {
			t.Fatal("canceled walk continued")
		}
	}
	if !errors.Is(w.err, context.Canceled) {
		t.Fatalf("err %v, want context.Canceled", w.err)
	}
}

func TestCheckDeepProfile(t *testing.T) {
	m := validTree(t)
	edit(t, m, devices, func(d map[string]any) {
		node := map[string]any{"type": "string"}
		for range maxWalkDepth + 1 {
			node = map[string]any{"type": "object",
				"properties": map[string]any{"a": node}}
		}
		obj(d, routerPS)["$defs"] = map[string]any{"deep": node}
	})
	_, err := newChecker(t).Check(context.Background(), m,
		Options{Mode: Documented})
	if !errors.Is(err, schema.ErrBudgetExceeded) ||
		!strings.Contains(err.Error(), "schema walk deeper") {
		t.Fatalf("err %v, want the schema walk depth exceeded", err)
	}
}
