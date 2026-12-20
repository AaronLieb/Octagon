package config

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

const BiasFile = "bias.json"

// MaxBiasSPR is the most a bias can move a player, either way.
const MaxBiasSPR = 5

// CheckBiasSPR says what's wrong with a bias, if anything, for the TO.
func CheckBiasSPR(spr float64) error {
	if spr == 0 || math.IsNaN(spr) || math.Abs(spr) > MaxBiasSPR {
		return fmt.Errorf("a bias must be between -%d and +%d placement groups, and not 0", MaxBiasSPR, MaxBiasSPR)
	}
	return nil
}

// Bias moves a player when seeding, by SPR groups of placements: +1 seeds them as
// if they'll do one group better than their rating says (9th → 7th), -1 one
// worse, and fractions part of the way. See seeding.
type Bias struct {
	PlayerID string `json:"playerId"`
	// Name is their gamer tag when the bias was saved, for showing it.
	Name       string     `json:"name,omitempty"`
	SPR        float64    `json:"spr"`
	Reason     string     `json:"reason"`
	Expiration *time.Time `json:"expiration,omitempty"`
}

// GetBiases returns every saved bias, including expired ones.
func GetBiases() []Bias {
	biases, err := readBiasFile()
	if err != nil {
		log.Error("ignoring rating biases", "err", err)
	}
	return biases
}

// SaveBias adds a bias, replacing the player's last one, and drops expired ones.
// It fails without writing if the existing file can't be read, so that a typo in
// it doesn't erase every bias.
func SaveBias(newBias Bias) error {
	biases, err := readBiasFile()
	if err != nil {
		return err
	}
	biases = slices.DeleteFunc(removeExpiredBiases(biases), func(b Bias) bool { return b.PlayerID == newBias.PlayerID })
	return WriteJSON(BiasFile, append(biases, newBias))
}

// ErrNoBias is returned by DeleteBias when the player has no bias.
var ErrNoBias = errors.New("no bias for that player")

// DeleteBias removes a player's bias.
func DeleteBias(playerID string) error {
	biases, err := readBiasFile()
	if err != nil {
		return err
	}
	kept := slices.DeleteFunc(removeExpiredBiases(biases), func(b Bias) bool { return b.PlayerID == playerID })
	if len(kept) == len(removeExpiredBiases(biases)) {
		return ErrNoBias
	}
	return WriteJSON(BiasFile, kept)
}

// ActiveBiases returns the biases that haven't expired, in the order they were saved.
func ActiveBiases() []Bias {
	return removeExpiredBiases(GetBiases())
}

// ActiveBias returns the player's unexpired bias, if they have one.
func ActiveBias(userID startgg.ID) (Bias, bool) {
	userIDStr := startgg.ToString(userID)
	for _, bias := range removeExpiredBiases(GetBiases()) {
		if bias.PlayerID == userIDStr {
			return bias, true
		}
	}
	return Bias{}, false
}

func readBiasFile() ([]Bias, error) {
	var biases []Bias
	err := ReadJSON(BiasFile, &biases)
	return biases, err
}

func removeExpiredBiases(biases []Bias) []Bias {
	now := time.Now()
	var active []Bias

	for _, bias := range biases {
		if bias.Expiration == nil || bias.Expiration.After(now) {
			active = append(active, bias)
		}
	}

	return active
}
