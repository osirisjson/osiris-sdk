// OSIRIS JSON SDK - tests for the build-information engine version.

package validation

import (
	"runtime/debug"
	"testing"
)

func TestModuleVersion(t *testing.T) {
	sdk := func(v string) debug.Module {
		return debug.Module{Path: modulePath, Version: v}
	}
	other := debug.Module{Path: "example.com/app", Version: "v1.2.3"}
	dep := func(m debug.Module) *debug.Module { return &m }
	tests := []struct {
		name string
		info *debug.BuildInfo
		ok   bool
		want string
	}{
		{"go install of a tag",
			&debug.BuildInfo{Main: sdk("v0.1.0")}, true, "0.1.0"},
		{"source checkout",
			&debug.BuildInfo{Main: sdk("(devel)")}, true, develVersion},
		{"pseudo-version",
			&debug.BuildInfo{Main: sdk("v0.1.1-0.20261208113146-7493a7717713")},
			true, "0.1.1-0.20261208113146-7493a7717713"},
		{"dependency of an application",
			&debug.BuildInfo{Main: other,
				Deps: []*debug.Module{dep(sdk("v0.1.0"))}},
			true, "0.1.0"},
		{"replaced by another version",
			&debug.BuildInfo{Main: other, Deps: []*debug.Module{{
				Path: modulePath, Version: "v0.1.0",
				Replace: dep(sdk("v0.1.2"))}}},
			true, "0.1.2"},
		{"replaced by a local directory",
			&debug.BuildInfo{Main: other, Deps: []*debug.Module{{
				Path: modulePath, Version: "v0.1.0",
				Replace: &debug.Module{Path: "../osiris-sdk"}}}},
			true, develVersion},
		{"not in the build", &debug.BuildInfo{Main: other}, true, develVersion},
		{"no build information", nil, false, develVersion},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := moduleVersion(tt.info, tt.ok); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEngineVersionIsSet(t *testing.T) {
	if EngineVersion == "" {
		t.Fatal("EngineVersion is empty after package initialization")
	}
}
