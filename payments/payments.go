// Package payments records who has been checked in to a tournament, how they paid,
// and the TOs' notes about them.
package payments

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/AaronLieb/octagon/config"
)

const file = "payments.json"

// maxNotes is the longest note allowed, in characters.
const maxNotes = 500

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

// Record is what the TOs have entered about one player.
type Record struct {
	Payment Payment `json:"payment,omitempty"`
	Notes   string  `json:"notes,omitempty"`
}

// UnmarshalJSON also accepts a bare payment like "15", which is how records were
// saved before they had notes.
func (r *Record) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		*r = Record{}
		return json.Unmarshal(data, &r.Payment)
	}
	type plain Record // without this method
	return json.Unmarshal(data, (*plain)(r))
}

// mu keeps concurrent API requests from overwriting each other's changes.
var mu sync.Mutex

// read returns records by full tournament slug, then by player ID.
func read() (map[string]map[string]Record, error) {
	all := map[string]map[string]Record{}
	err := config.ReadJSON(file, &all)
	return all, err
}

// ForTournament returns the records for a tournament by player ID.
func ForTournament(tournamentSlug string) (map[string]Record, error) {
	mu.Lock()
	defer mu.Unlock()
	all, err := read()
	if err != nil {
		return nil, err
	}
	return all[tournamentSlug], nil
}

// Set records a player's payment, or undoes their check-in if it is None. Their
// notes are kept.
func Set(tournamentSlug, playerID string, payment Payment) error {
	switch payment {
	case None, Ten, Fifteen, Free, Unpaid:
	default:
		return fmt.Errorf("unknown payment %q", payment)
	}
	return update(tournamentSlug, playerID, func(r *Record) { r.Payment = payment })
}

// SetNotes replaces the notes about a player, who need not be checked in.
func SetNotes(tournamentSlug, playerID, notes string) error {
	notes = strings.TrimSpace(notes)
	if utf8.RuneCountInString(notes) > maxNotes {
		return fmt.Errorf("notes can't be longer than %d characters", maxNotes)
	}
	return update(tournamentSlug, playerID, func(r *Record) { r.Notes = notes })
}

// update changes one player's record. It needs the full slug, because a short one
// like "octagon" moves to another tournament every week.
func update(tournamentSlug, playerID string, change func(*Record)) error {
	if !strings.HasPrefix(tournamentSlug, "tournament/") {
		return fmt.Errorf("%q is not a full tournament slug", tournamentSlug)
	}
	if playerID == "" {
		return fmt.Errorf("missing player ID")
	}

	mu.Lock()
	defer mu.Unlock()
	all, err := read()
	if err != nil {
		return err
	}
	if all == nil { // the file holds "null"
		all = map[string]map[string]Record{}
	}
	record := all[tournamentSlug][playerID]
	change(&record)
	if record == (Record{}) {
		delete(all[tournamentSlug], playerID)
	} else {
		if all[tournamentSlug] == nil {
			all[tournamentSlug] = map[string]Record{}
		}
		all[tournamentSlug][playerID] = record
	}
	return config.WriteJSON(file, all)
}
