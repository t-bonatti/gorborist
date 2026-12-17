package main

import (
	"github.com/t-bonatti/gorborist/cmd"

	_ "modernc.org/sqlite"
)

func main() {
	cmd.Execute()
}
