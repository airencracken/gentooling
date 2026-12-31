//go:build !tui

package main

import (
	"errors"
	"io"
)

func interactive(report, io.Writer) error { return errors.New("rebuild with -tags tui or omit --tui") }
