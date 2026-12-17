package conflicts

import (
	"strings"
	"time"

	"github.com/AaronLieb/octagon/brackets"
	"github.com/AaronLieb/octagon/startgg"
)

type Player struct {
	Name string     `json:"name"`
	ID   startgg.ID `json:"id"`
}

type Conflict struct {
	Priority   int        `json:"priority"`
	Reason     string     `json:"reason"`
	Players    []Player   `json:"players"`
	Expiration *time.Time `json:"expiration,omitempty"`
	// Created is when it was saved. Conflicts saved before it existed have none.
	Created *time.Time      `json:"created,omitempty"`
	Round   *brackets.Round `json:"round,omitempty"`
}

// Names lists the conflict's players, like "A vs B vs C".
func (con Conflict) Names() string {
	names := make([]string, len(con.Players))
	for i, p := range con.Players {
		names[i] = p.Name
	}
	return strings.Join(names, " vs ")
}
