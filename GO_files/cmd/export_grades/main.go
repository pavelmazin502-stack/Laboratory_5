package main

import (
	"fmt"
	"os"

	"laboratory5/internal/gradebook"
)

func main() {
	if err := gradebook.RunExport(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
}
