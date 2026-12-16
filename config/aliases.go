package config

import (
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
)

const AliasFile = "aliases.json"

var aliasConfig map[string]string

// LoadAliases reads the aliases file. Only the first successful call does anything.
func LoadAliases() error {
	if aliasConfig != nil {
		return nil
	}

	aliases := make(map[string]string)
	if err := ReadJSON(AliasFile, &aliases); err != nil {
		return err
	}
	aliasConfig = aliases
	log.Debug("Read aliases", "n", len(aliasConfig))
	return nil
}

// ResolveAlias maps a player's alternate account to their main one. IDs without
// an alias are returned unchanged.
func ResolveAlias(userID startgg.ID) startgg.ID {
	if err := LoadAliases(); err != nil {
		log.Error("ignoring player aliases", "err", err)
		return userID
	}
	if realID, exists := aliasConfig[startgg.ToString(userID)]; exists {
		return startgg.ToID(realID)
	}
	return userID
}
