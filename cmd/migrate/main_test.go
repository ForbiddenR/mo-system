package main

import "testing"

func TestParseCommand(t *testing.T) {
	for _, cmd := range []string{"status", "up", "down"} {
		if got, n, err := parseCommand([]string{cmd}); got != cmd || n != 0 || err != nil {
			t.Errorf("%s: %s %d %v", cmd, got, n, err)
		}
	}
	if cmd, n, err := parseCommand([]string{"goto", "3"}); cmd != "goto" || n != 3 || err != nil {
		t.Fatal("expected goto 3")
	}
	for _, args := range [][]string{nil, {"other"}, {"up", "1"}, {"down", "2"}, {"goto"}, {"goto", "-1"}, {"goto", "x"}, {"goto", "2147483648"}} {
		if _, _, err := parseCommand(args); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}
