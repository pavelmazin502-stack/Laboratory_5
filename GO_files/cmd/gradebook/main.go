package main

import (
	"fmt"
	"os"

	"laboratory5/internal/gradebook"
)

func main() {
	if err := gradebook.RunJournal(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "Ошибка:", err)
		os.Exit(1)
	}
}
