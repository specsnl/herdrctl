package main

import (
	"bytes"
	"errors"
	"testing"
)

func TestReport(t *testing.T) {
	var buf bytes.Buffer

	report(&buf, errors.New("boom"))

	if got, want := buf.String(), "herdrctl: boom\n"; got != want {
		t.Errorf("report wrote %q, want %q", got, want)
	}
}
