package main

import (
	"runtime/debug"
	"testing"
)

func TestTheMemoryLimitOfWhoRunsItIsKept(t *testing.T) {
	before := debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(before)
	if limitMemory("3GiB") || debug.SetMemoryLimit(-1) != before {
		t.Error("GOMEMLIMIT was given and it has been changed")
	}
	if !limitMemory("") || debug.SetMemoryLimit(-1) != memoryWanted {
		t.Error("without GOMEMLIMIT there has to be a limit")
	}
}
