package main

import "runtime/debug"

const memoryWanted = 1 << 30

func limitMemory(own string) bool {
	if own != "" {
		return false
	}
	debug.SetMemoryLimit(memoryWanted)
	return true
}
