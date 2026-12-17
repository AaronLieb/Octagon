package config

import (
	"errors"
	"slices"
	"time"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

const BiasFile = "bias.json"

// Bias multiplies a player's rating when seeding, by Ratio.
type Bias struct {
	PlayerID string `json:"playerId"`
	// Name is their gamer tag when the bias was saved, for showing it.
	Name       string     `json:"name,omitempty"`
	Ratio      float64    `json:"ratio"`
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

// GetBiasForPlayer returns the player's active rating multiplier, or 1 if none.
func GetBiasForPlayer(userID startgg.ID) float64 {
	if bias, ok := ActiveBias(userID); ok {
		return bias.Ratio
	}
	return 1.0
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
