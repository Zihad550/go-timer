package main

import (
	"flag"
	"slices"
	"strings"
	"testing"
)

func TestExpandShortFlags(t *testing.T) {
	tests := []struct {
		name string
		args string
		want string
	}{
		{"booleans", "-ip 5m", "-i -p 5m"},
		{"value flag first", "-si NAME 25m", "-i -s NAME 25m"},
		{"value flag last", "-is NAME 25m", "-i -s NAME 25m"},
		{"value flag in the middle", "-psi NAME", "-p -i -s NAME"},
		{"after duration", "5m -ip", "5m -i -p"},
		{"separate flags", "-s NAME -i 5m", "-s NAME -i 5m"},
		{"defined flag wins", "-ui", "-ui"},
		{"long flags", "-inline --paused -session=NAME", "-inline --paused -session=NAME"},
		{"value of short flag", "-s -ip", "-s -ip"},
		{"value of long flag", "--session -ip -pr", "--session -ip -p -r"},
		{"value of group", "-is -pr", "-i -s -pr"},
		{"missing value", "-si", "-i -s"},
		{"unknown letter", "-ix", "-ix"},
		{"two value flags", "-ss NAME", "-ss NAME"},
		{"double dash group", "--ip", "--ip"},
		{"after terminator", "-ip -- -ip", "-i -p -- -ip"},
		{"lone dash", "-", "-"},
		{"no args", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := expandShortFlags(flag.CommandLine, strings.Fields(tt.args))
			if want := strings.Fields(tt.want); !slices.Equal(got, want) {
				t.Fatalf("expandShortFlags(%q) = %q, want %q", tt.args, got, want)
			}
		})
	}
}
