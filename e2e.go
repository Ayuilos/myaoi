//go:build e2e

package main

import (
	"os"

	"github.com/egoist/mygo"
	_ "github.com/egoist/mygo/plugins/automation"
)

// MYAOI_DATA keeps an end-to-end run's config apart from the user's.
func init() {
	secretBacking = nil
	if d := os.Getenv("MYAOI_DATA"); d != "" {
		mygo.App.SetPath(mygo.PathUserData, d)
	}
}
