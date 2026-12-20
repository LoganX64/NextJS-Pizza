// Command migrate applies, rolls back and inspects the embedded database
// migrations.
package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/database"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: migrate up | down [steps|all] | version")
	}

	databaseURL, err := config.LoadDatabaseURL()
	if err != nil {
		return err
	}

	switch args[0] {
	case "up":
		if err := database.Up(databaseURL); err != nil {
			return err
		}
		fmt.Println("migrations applied")
		return nil
	case "down":
		steps := 1
		if len(args) > 1 {
			if args[1] == "all" {
				steps = 0
			} else {
				n, convErr := strconv.Atoi(args[1])
				if convErr != nil || n < 1 {
					return fmt.Errorf("invalid down steps %q: must be a positive integer or \"all\"", args[1])
				}
				steps = n
			}
		}
		if err := database.Down(databaseURL, steps); err != nil {
			return err
		}
		fmt.Println("migrations rolled back")
		return nil
	case "version":
		version, dirty, err := database.Version(databaseURL)
		if err != nil {
			if errors.Is(err, database.ErrNoMigration) {
				fmt.Println("version: none")
				return nil
			}
			return err
		}
		fmt.Printf("version: %d dirty: %t\n", version, dirty)
		return nil
	default:
		return fmt.Errorf("unknown command %q: usage: migrate up | down [steps|all] | version", args[0])
	}
}
