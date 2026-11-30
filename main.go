package main

import (
	"fmt"
	"os"

	"dcord/internal/app"
)

func main() {
	if err := app.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "dcord:", err)
		os.Exit(1)
	}
}
