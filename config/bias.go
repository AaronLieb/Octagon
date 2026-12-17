package config

import (
	"time"

	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

const BiasFile = "bias.json"

type Bias struct {
	PlayerID   string     `json:"playerId"`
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

// SaveBias adds a bias and drops expired ones. It fails without writing if the
// existing file can't be read, so that a typo in it doesn't erase every bias.
func SaveBias(newBias Bias) error {
	biases, err := readBiasFile()
	if err != nil {
		return err
	}
	return WriteJSON(BiasFile, append(removeExpiredBiases(biases), newBias))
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
