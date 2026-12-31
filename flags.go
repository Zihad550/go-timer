package main

import (
	"flag"
	"strings"
)

// expandShortFlags splits combined shorthands so "-ip" parses as "-i -p".
// A shorthand that takes a value is moved last so it reads the next argument
// wherever it sits in the group: "-si NAME" and "-is NAME" both become
// "-i -s NAME". Defined flags such as "-ui" and flag values are left alone.
func expandShortFlags(fs *flag.FlagSet, args []string) []string {
	expanded := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return append(expanded, args[i:]...)
		}

		group := splitShortFlags(fs, arg)
		expanded = append(expanded, group...)

		// The next argument is this flag's value, not another flag
		if takesValue(fs, group[len(group)-1]) && i+1 < len(args) {
			i++
			expanded = append(expanded, args[i])
		}
	}
	return expanded
}

// splitShortFlags returns the separate flags in a combined group, or arg
// unchanged if it is not a valid group.
func splitShortFlags(fs *flag.FlagSet, arg string) []string {
	if len(arg) < 3 || arg[0] != '-' || arg[1] == '-' || fs.Lookup(arg[1:]) != nil {
		return []string{arg}
	}

	var flags []string
	valueFlag := ""
	for _, r := range arg[1:] {
		name := "-" + string(r)
		switch {
		case fs.Lookup(string(r)) == nil:
			return []string{arg}
		case !takesValue(fs, name):
			flags = append(flags, name)
		case valueFlag != "":
			// Only one flag can take the next argument
			return []string{arg}
		default:
			valueFlag = name
		}
	}
	if valueFlag != "" {
		flags = append(flags, valueFlag)
	}
	return flags
}

// takesValue reports whether arg is a defined flag that reads the next argument.
func takesValue(fs *flag.FlagSet, arg string) bool {
	if !strings.HasPrefix(arg, "-") {
		return false
	}
	f := fs.Lookup(strings.TrimPrefix(arg[1:], "-"))
	if f == nil {
		return false
	}
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return !ok || !b.IsBoolFlag()
}
