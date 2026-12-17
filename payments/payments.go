// Package payments records who has been checked in to a tournament and how they paid.
package payments

import (
	"fmt"
	"strings"
	"sync"

	"github.com/AaronLieb/octagon/config"
)

const file = "payments.json"

// Payment is how a checked-in player paid. A player with no payment has not been
// checked in.
type Payment string

const (
	None    Payment = ""
	Ten     Payment = "10"
	Fifteen Payment = "15"
	Free    Payment = "free"
	Unpaid  Payment = "unpaid" // checked in, but still owes
)

// mu keeps concurrent API requests from overwriting each other's changes.
var mu sync.Mutex

// read returns payments by full tournament slug, then by player ID.
func read() (map[string]map[string]Payment, error) {
	all := map[string]map[string]Payment{}
	err := config.ReadJSON(file, &all)
	return all, err
}

// ForTournament returns the payments for a tournament by player ID.
func ForTournament(tournamentSlug string) (map[string]Payment, error) {
	mu.Lock()
	defer mu.Unlock()
	all, err := read()
	if err != nil {
		return nil, err
	}
	return all[tournamentSlug], nil
}

// Set records a player's payment, or undoes their check-in if it is None. It needs
// the full slug, because a short one like "octagon" moves to another tournament
// every week.
func Set(tournamentSlug, playerID string, payment Payment) error {
	if !strings.HasPrefix(tournamentSlug, "tournament/") {
		return fmt.Errorf("%q is not a full tournament slug", tournamentSlug)
	}
	if playerID == "" {
		return fmt.Errorf("missing player ID")
	}
	switch payment {
	case None, Ten, Fifteen, Free, Unpaid:
	default:
		return fmt.Errorf("unknown payment %q", payment)
	}

	mu.Lock()
	defer mu.Unlock()
	all, err := read()
	if err != nil {
		return err
	}
	if all == nil { // the file holds "null"
		all = map[string]map[string]Payment{}
	}
	if payment == None {
		delete(all[tournamentSlug], playerID)
	} else {
		if all[tournamentSlug] == nil {
			all[tournamentSlug] = map[string]Payment{}
		}
		all[tournamentSlug][playerID] = payment
	}
	return config.WriteJSON(file, all)
}
