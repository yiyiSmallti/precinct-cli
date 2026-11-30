// Command bundletool assembles build.sh's portable plugin artifacts.
package main

import (
	"errors"
	"fmt"
	"os"
)

func main() {
	args := os.Args[1:]
	var err error
	switch {
	case len(args) == 4 && args[0] == "universal":
		err = universal(args[1], args[2], args[3])
	case len(args) == 3 && args[0] == "pack":
		err = pack(args[1], args[2])
	default:
		fmt.Fprintln(os.Stderr, "usage: bundletool universal <output> <arm64> <amd64> | pack <output> <staged-plugin>")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// The caller stages artifacts privately before moving them to the output
// directory. Remove a partially written file if a build step fails.
func writeOutput(path string, mode os.FileMode, emit func(*os.File) error) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	err = errors.Join(emit(f), f.Close())
	if err != nil {
		return errors.Join(err, os.Remove(path))
	}
	return nil
}
