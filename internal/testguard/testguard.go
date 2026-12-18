// Package testguard stops an OSIRIS JSON SDK test binary whose memory
// use runs away, before it exhausts the machine it runs on.
//
// A walk or evaluation that never ends usually fails slowly: the stack
// is allowed to grow to 1 GB, and heap allocated on every level keeps
// growing long before that. Every test package of the module calls
// [Start] from its TestMain, which
//
//   - caps the goroutine stack at 256 MiB, so unbounded recursion
//     fails with a stack overflow and its trace
//   - lowers the runtime soft memory limit to the guard limit, so the
//     garbage collector works harder before the guard trips; a lower
//     limit already set, such as through GOMEMLIMIT, is kept
//   - samples the memory the Go runtime holds from the operating
//     system every 10 ms and, above the limit, prints the stacks of
//     all goroutines to standard error and exits with status 2
//
// The limit is 1 GiB, far above what the tests use. It applies to each
// test binary on its own: go test runs the binaries of several
// packages at once, so the run as a whole can hold several times the
// limit. Set OSIRIS_TEST_MEMORY_MIB to another number of MiB to change
// it, or to 0 to disable the memory check; the stack cap stays. Test
// time is bounded separately by the -timeout flag of go test.
//
// The package is imported by test files only and is never linked into
// the SDK or its command.
package testguard

import (
	"fmt"
	"os"
	"runtime"
	"runtime/debug"
	"runtime/metrics"
	"strconv"
	"sync"
	"time"
)

// EnvLimit names the environment variable that sets the memory limit
// in MiB.
const EnvLimit = "OSIRIS_TEST_MEMORY_MIB"

// DefaultLimit is the memory limit in bytes when EnvLimit is unset.
const DefaultLimit = 1 << 30

// maxStack is the goroutine stack cap in bytes.
const maxStack = 256 << 20

// interval is the time between two memory samples.
const interval = 10 * time.Millisecond

var once sync.Once

// Start installs the guard. Call it first in TestMain, before m.Run;
// later calls do nothing. An invalid EnvLimit value stops the binary
// with status 2.
func Start() {
	once.Do(func() {
		limit, err := parseLimit(os.Getenv(EnvLimit))
		if err != nil {
			fmt.Fprintf(os.Stderr, "testguard: %v\n", err)
			os.Exit(2)
		}
		debug.SetMaxStack(maxStack)
		if limit == 0 {
			return
		}
		lowerMemoryLimit(int64(limit))
		go watch(limit)
	})
}

// lowerMemoryLimit sets the runtime soft memory limit to limit unless
// the current limit is already lower, and returns the limit in effect.
func lowerMemoryLimit(limit int64) int64 {
	if cur := debug.SetMemoryLimit(-1); cur <= limit {
		return cur
	}
	debug.SetMemoryLimit(limit)
	return limit
}

// parseLimit returns the limit in bytes for the EnvLimit value v. An
// empty value selects DefaultLimit and "0" disables the check.
func parseLimit(v string) (uint64, error) {
	if v == "" {
		return DefaultLimit, nil
	}
	mib, err := strconv.ParseUint(v, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%s=%q: want a number of MiB", EnvLimit, v)
	}
	return mib << 20, nil
}

// watch samples memory use until it exceeds limit, then reports the
// goroutine stacks and exits.
func watch(limit uint64) {
	for range time.Tick(interval) {
		if used := inUse(); used > limit {
			fmt.Fprintf(os.Stderr, "testguard: memory use %d MiB exceeds the "+
				"limit of %d MiB; set %s to change it\n",
				used>>20, limit>>20, EnvLimit)
			_, _ = os.Stderr.Write(allStacks())
			os.Exit(2)
		}
	}
}

// allStacks returns the stacks of all goroutines in the format of an
// unrecovered panic, growing its buffer until the trace fits.
func allStacks() []byte {
	buf := make([]byte, 64<<10)
	for {
		n := runtime.Stack(buf, true)
		if n < len(buf) {
			return buf[:n]
		}
		buf = make([]byte, 2*len(buf))
	}
}

// inUse returns the bytes of memory the Go runtime holds from the
// operating system and has not released: heap, stacks and runtime
// metadata.
func inUse() uint64 {
	s := []metrics.Sample{
		{Name: "/memory/classes/total:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
	}
	metrics.Read(s)
	return s[0].Value.Uint64() - s[1].Value.Uint64()
}
