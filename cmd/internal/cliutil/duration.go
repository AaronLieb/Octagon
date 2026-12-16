// Package cliutil holds small helpers shared by the octagon subcommands.
package cliutil

import (
	"strconv"
	"strings"
	"time"
)

// ParseDuration is time.ParseDuration plus whole or fractional days ("7d") and
// weeks ("2w").
func ParseDuration(s string) (time.Duration, error) {
	const day = 24 * time.Hour
	for suffix, unit := range map[string]time.Duration{"d": day, "w": 7 * day} {
		number, ok := strings.CutSuffix(s, suffix)
		if !ok {
			continue
		}
		if n, err := strconv.ParseFloat(number, 64); err == nil {
			return time.Duration(n * float64(unit)), nil
		}
	}
	return time.ParseDuration(s)
}
