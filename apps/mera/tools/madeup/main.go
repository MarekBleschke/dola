// Command madeup fills an empty Mera running on this machine with made-up data. Phone
// previews use it, and so do agents that need screenshots. See docs/previews.md.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// livePort is where the owner's own Mera listens.
const livePort = 8581

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "madeup:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	url, err := target(args)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := load(ctx, url); err != nil {
		return err
	}
	fmt.Println("Loaded made-up data into", url)
	return nil
}

// target takes a port, so that the data can only go to this machine, and refuses the live app's.
func target(args []string) (string, error) {
	if len(args) != 1 {
		return "", errors.New("usage: madeup <port of an empty Mera on this machine>")
	}
	port, err := strconv.ParseUint(args[0], 10, 16)
	if err != nil || port == 0 {
		return "", fmt.Errorf("%q is not a port", args[0])
	}
	if port == livePort {
		return "", fmt.Errorf("port %d belongs to the live Mera: start another one with MERA_ADDR and MERA_DB", livePort)
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port), nil
}
