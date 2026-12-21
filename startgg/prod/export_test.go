package startggprod

import "time"

// SetConfirmWaits replaces the pauses between looks for a new participant, and
// returns a function that restores them.
func SetConfirmWaits(waits []time.Duration) (restore func()) {
	prev := confirmWaits
	confirmWaits = waits
	return func() { confirmWaits = prev }
}
