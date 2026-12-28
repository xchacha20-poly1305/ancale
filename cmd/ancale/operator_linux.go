package main

import (
	"os"
	"os/user"
)

func missingOperator(operator string) bool {
	if os.Geteuid() == 0 {
		return false
	}
	current, err := user.Current()
	return err == nil && current.Username != operator
}
