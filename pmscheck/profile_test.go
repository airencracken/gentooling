package pmscheck

import "testing"

func TestProfileAnswer(t *testing.T) {
	if got := ProfileAnswer(false, "b\ta  b"); got != "value=a b b" {
		t.Errorf("token answer %q", got)
	}
	if got := ProfileAnswer(true, "b\ta  b"); got != "value=b\ta  b" {
		t.Errorf("literal answer %q", got)
	}
	if got := ProfileAnswer(true, ""); got != "value=" {
		t.Errorf("empty answer %q", got)
	}
}
