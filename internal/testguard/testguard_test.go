// OSIRIS JSON SDK - tests for the test binary memory guard.
//
// TestGuardStops runs this test binary again as a child with a 64 MiB
// limit and a test that keeps allocating. The child must exit with
// status 2 and the guard message well before its own safety stop at
// 512 MiB, which keeps a broken guard from running away.

package testguard

import (
	"errors"
	"math"
	"os"
	"os/exec"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

// childEnv marks the child process of TestGuardStops.
const childEnv = "OSIRIS_TESTGUARD_CHILD"

func TestMain(m *testing.M) {
	Start()
	os.Exit(m.Run())
}

func TestParseLimit(t *testing.T) {
	tests := []struct {
		in   string
		want uint64
		ok   bool
	}{
		{"", DefaultLimit, true},
		{"0", 0, true},
		{"64", 64 << 20, true},
		{"-1", 0, false},
		{"1G", 0, false},
		{"99999999999", 0, false},
	}
	for _, tt := range tests {
		got, err := parseLimit(tt.in)
		if (err == nil) != tt.ok || got != tt.want {
			t.Errorf("parseLimit(%q) = %d, %v; want %d, ok %v",
				tt.in, got, err, tt.want, tt.ok)
		}
	}
}

func TestLowerMemoryLimit(t *testing.T) {
	orig := debug.SetMemoryLimit(-1)
	t.Cleanup(func() { debug.SetMemoryLimit(orig) })

	debug.SetMemoryLimit(128 << 20)
	if got := lowerMemoryLimit(DefaultLimit); got != 128<<20 {
		t.Fatalf("lower inherited limit: got %d, want %d", got, 128<<20)
	}
	if got := debug.SetMemoryLimit(-1); got != 128<<20 {
		t.Fatalf("inherited limit raised to %d", got)
	}

	debug.SetMemoryLimit(math.MaxInt64)
	if got := lowerMemoryLimit(DefaultLimit); got != DefaultLimit {
		t.Fatalf("no inherited limit: got %d, want %d", got, DefaultLimit)
	}
	if got := debug.SetMemoryLimit(-1); got != DefaultLimit {
		t.Fatalf("limit %d, want %d", got, DefaultLimit)
	}
}

func TestInUse(t *testing.T) {
	if n := inUse(); n == 0 || n > DefaultLimit {
		t.Fatalf("inUse() = %d", n)
	}
}

func TestGuardStops(t *testing.T) {
	if os.Getenv(childEnv) != "" {
		allocate()
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestGuardStops$",
		"-test.count=1", "-test.timeout=60s")
	cmd.Env = append(os.Environ(), childEnv+"=1", EnvLimit+"=64")
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 {
		t.Fatalf("child: %v, want exit status 2\n%.2000s", err, out)
	}
	if !strings.Contains(string(out), "testguard: memory use") {
		t.Fatalf("child output lacks the guard message:\n%.2000s", out)
	}
	if !strings.Contains(string(out), "testguard.allocate") {
		t.Fatalf("child output lacks the allocating goroutine:\n%.2000s", out)
	}
}

func TestAllStacks(t *testing.T) {
	done := make(chan struct{})
	defer close(done)
	go func() { <-done }()
	got := string(allStacks())
	if !strings.Contains(got, "TestAllStacks") ||
		strings.Count(got, "goroutine ") < 2 {
		t.Fatalf("allStacks lacks the test goroutines:\n%.2000s", got)
	}
}

// allocate keeps 1 MiB blocks alive until the guard stops the process,
// or exits with status 3 after 512 MiB.
func allocate() {
	var keep [][]byte
	for range 512 {
		b := make([]byte, 1<<20)
		for i := range b {
			b[i] = 1
		}
		keep = append(keep, b)
		time.Sleep(time.Millisecond)
	}
	_ = keep
	os.Exit(3)
}
