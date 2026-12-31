// Package payments records who has been checked in to a tournament, how they paid,
// who brought a setup, and the TOs' notes about them.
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

const maxNotes = 500

// Payment is how a checked-in player paid; none means not checked in.
type Payment string

const (
	None    Payment = ""
	Five    Payment = "5" // redemption only
	Ten     Payment = "10"
	Fifteen Payment = "15"
	Free    Payment = "free"
	Unpaid  Payment = "unpaid" // checked in, but still owes
)

type Record struct {
	Payment Payment `json:"payment,omitempty"`
	Notes   string  `json:"notes,omitempty"`
	Setup   bool    `json:"setup,omitempty"` // brought a setup
}

// UnmarshalJSON also accepts a bare payment like "15", the format before notes.
func (r *Record) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		*r = Record{}
		return json.Unmarshal(data, &r.Payment)
	}
	type plain Record
	return json.Unmarshal(data, (*plain)(r))
}

// mu keeps concurrent API requests from overwriting each other's changes.
var mu sync.Mutex

func read() (map[string]map[string]Record, error) {
	all := map[string]map[string]Record{}
	err := config.ReadJSON(file, &all)
	return all, err
}

func ForTournament(tournamentSlug string) (map[string]Record, error) {
	mu.Lock()
	defer mu.Unlock()
	all, err := read()
	if err != nil {
		return nil, err
	}
	return all[tournamentSlug], nil
}

// Set records a player's payment, or undoes their check-in if it is None, keeping
// their notes.
func Set(tournamentSlug, playerID string, payment Payment) error {
	switch payment {
	case None, Five, Ten, Fifteen, Free, Unpaid:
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

// SetSetup records whether a player brought a setup, who need not be checked in.
func SetSetup(tournamentSlug, playerID string, setup bool) error {
	return update(tournamentSlug, playerID, func(r *Record) { r.Setup = setup })
}

// update needs the full slug: a short one like "octagon" moves to another
// tournament every week.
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
