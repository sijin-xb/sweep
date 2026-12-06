package main

import (
	"fmt"
	"os"

	"github.com/sijin-xb/sweep/internal/app"
)

func main() {
	if err := app.NewRoot().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "错误:", err)
		os.Exit(1)
	}
}
