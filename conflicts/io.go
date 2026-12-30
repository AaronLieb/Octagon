package conflicts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/AaronLieb/octagon/config"
	"github.com/charmbracelet/log"
)

const ConflictFile = "conflicts.json"

// fileMu keeps concurrent API requests from overwriting each other's changes.
var fileMu sync.Mutex

// GetConflicts returns the active conflicts from the main conflict file plus any
// extra files in the config directory. Expired conflicts are removed from the
// main file; extra files are never modified or copied into it.
func GetConflicts(conflictFiles []string) []Conflict {
	fileMu.Lock()
	defer fileMu.Unlock()

	conflicts, err := loadAndPrune()
	if err != nil {
		log.Error("Ignoring saved conflicts", "err", err)
	}
	for _, file := range conflictFiles {
		extra, err := readConflictsFile(file)
		if err != nil {
			log.Error("Ignoring conflict file", "file", file, "err", err)
			continue
		}
		conflicts = append(conflicts, removeExpiredConflicts(extra)...)
	}
	return conflicts
}

// SaveConflict adds a new conflict to the file. It fails without writing if the
// existing file can't be read, so that a typo in it doesn't erase every conflict.
func SaveConflict(newConflict Conflict) error {
	fileMu.Lock()
	defer fileMu.Unlock()

	conflicts, err := readConflictsFile(ConflictFile)
	if err != nil {
		return err
	}
	if newConflict.Created == nil {
		now := time.Now()
		newConflict.Created = &now
	}
	return writeConflictsFile(ConflictFile, append(removeExpiredConflicts(conflicts), newConflict))
}

// ErrNotFound is returned by DeleteConflict when no saved conflict has the key.
var ErrNotFound = errors.New("conflict not found")

// Key identifies a saved conflict by its contents, so that it stays valid when
// other conflicts are added, removed, or expire. Identical conflicts share a key.
func (con Conflict) Key() string {
	data, err := json.Marshal(con) //nolint:musttag // the key is a hash of this JSON: tagging Player or Round would change every saved conflict's key
	if err != nil {
		// Only an unsupported ID type could cause this, and IDs come from JSON.
		log.Error("Unable to identify conflict", "err", err)
		return ""
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

// DeleteConflict removes the saved conflict with the given key. If several are
// identical, it removes one of them.
func DeleteConflict(key string) error {
	fileMu.Lock()
	defer fileMu.Unlock()

	conflicts, err := loadAndPrune()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(conflicts, func(con Conflict) bool { return con.Key() == key })
	if key == "" || i < 0 {
		return ErrNotFound
	}
	return writeConflictsFile(ConflictFile, slices.Delete(conflicts, i, i+1))
}

// loadAndPrune reads the main file and rewrites it if any conflicts have expired.
func loadAndPrune() ([]Conflict, error) {
	all, err := readConflictsFile(ConflictFile)
	if err != nil {
		return nil, err
	}
	active := removeExpiredConflicts(all)
	if len(active) < len(all) {
		if err := writeConflictsFile(ConflictFile, active); err != nil {
			log.Error("Unable to remove expired conflicts", "err", err)
		}
	}
	return active, nil
}

func readConflictsFile(fileName string) ([]Conflict, error) {
	var conflicts []Conflict
	if err := config.ReadJSON(fileName, &conflicts); err != nil {
		return nil, err
	}
	log.Debug("Read conflicts", "file", fileName, "n", len(conflicts))
	return conflicts, nil
}

func writeConflictsFile(fileName string, conflicts []Conflict) error {
	return config.WriteJSON(fileName, conflicts)
}

// removeExpiredConflicts filters out expired conflicts
func removeExpiredConflicts(conflicts []Conflict) []Conflict {
	now := time.Now()
	active := []Conflict{}

	for _, conflict := range conflicts {
		if conflict.Expiration == nil || conflict.Expiration.After(now) {
			active = append(active, conflict)
		}
	}

	return active
}
