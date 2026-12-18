// OSIRIS JSON SDK - tests for the schema walk budget.
//
// The step and depth bounds and cancellation are tested on a walk
// directly; a profile nested deeper than maxWalkDepth shows that Check
// stops with an operational error instead of walking on. A sweep over
// every step budget below the one a nested profile needs shows that
// Check always stops with the budget error and no findings, wherever
// the budget runs out.

package taxonomy

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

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

// nestTree returns testdata/valid with a nested location property
// declared in the network naming schema and on the router, partly
// through a "$ref", so the declaration and example walks nest and
// follow references.
func nestTree(t *testing.T) fstest.MapFS {
	t.Helper()
	m := validTree(t)
	edit(t, m, netNaming, func(d map[string]any) {
		obj(d, "/properties")["location"] = map[string]any{
			"type": "object",
			"properties": map[string]any{
				"site": map[string]any{"type": "string"},
				"rack": map[string]any{"type": "object",
					"properties": map[string]any{
						"unit": map[string]any{"type": "integer"}}},
			},
		}
	})
	edit(t, m, devices, func(d map[string]any) {
		ps := obj(d, routerPS)
		obj(ps, "/properties")["location"] = map[string]any{
			"type": "object",
			"properties": map[string]any{
				"site": map[string]any{"$ref": "#/$defs/site"},
				"rack": map[string]any{"type": "object",
					"properties": map[string]any{
						"unit": map[string]any{"type": "integer",
							"examples": []any{1}}}},
			},
		}
		ps["$defs"] = map[string]any{"site": map[string]any{
			"type": "string", "examples": []any{"MXP"}}}
	})
	return m
}

func TestCheckEveryBudget(t *testing.T) {
	m := nestTree(t)
	c := newChecker(t)
	for _, mode := range []Mode{Documented, Draft} {
		if got, err := c.Check(context.Background(), m,
			Options{Mode: mode}); err != nil || len(got) != 0 {
			t.Fatalf("mode %d: findings %v, err %v, want none", mode, got, err)
		}
		const ceiling = 5000
		n := 1
		for ; n <= ceiling; n++ {
			opts := Options{Mode: mode}
			opts.Limits.MaxSteps = n
			got, err := c.Check(context.Background(), m, opts)
			if err == nil {
				if len(got) != 0 {
					t.Fatalf("mode %d, %d steps: findings %v", mode, n, got)
				}
				break
			}
			if !errors.Is(err, schema.ErrBudgetExceeded) || got != nil {
				t.Fatalf("mode %d, %d steps: findings %v, err %v, want "+
					"the budget error alone", mode, n, got, err)
			}
		}
		if n > ceiling {
			t.Fatalf("mode %d: no budget up to %d completes", mode, ceiling)
		}
	}
}

func TestValidateAfterWalkBudget(t *testing.T) {
	c := newChecker(t)
	r := &run{c: c, ctx: context.Background(), walk: newWalk(
		context.Background(), 1)}
	r.walk.step(0)
	r.walk.step(0)
	if errs := r.validate(c.resource, "not a resource"); errs != nil {
		t.Fatalf("validate ran after the walk budget: %v", errs)
	}
	if !errors.Is(r.err, schema.ErrBudgetExceeded) {
		t.Fatalf("err %v, want the walk budget error", r.err)
	}
}
