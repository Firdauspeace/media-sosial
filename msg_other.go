//go:build !windows

package main

import (
	"fmt"
	"os"
)

func fail(text string) { fmt.Fprintln(os.Stderr, text); os.Exit(1) }
