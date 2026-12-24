package main

import (
	"bytes"
	"testing"
)

func TestVersionFlag(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := run([]string{"--version"}, &out, &errOut); code != 0 || out.String() != "kubew dev\n" {
		t.Errorf("code %d, out %q", code, out.String())
	}
	if code := run([]string{"--nope"}, &out, &errOut); code != 2 {
		t.Errorf("unknown flag: code %d", code)
	}
}
