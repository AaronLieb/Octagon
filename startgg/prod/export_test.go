package startggprod

import "time"

func SetConfirmWaits(waits []time.Duration) (restore func()) {
	prev := confirmWaits
	confirmWaits = waits
	return func() { confirmWaits = prev }
}

var SiteURL = siteURL
