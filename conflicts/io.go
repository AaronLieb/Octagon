package conflicts

import (
	"fmt"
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
	return writeConflictsFile(ConflictFile, append(removeExpiredConflicts(conflicts), newConflict))
}

// DeleteConflict removes the conflict at an index of the list GetConflicts
// returns when it is called without extra files.
func DeleteConflict(index int) error {
	fileMu.Lock()
	defer fileMu.Unlock()

	conflicts, err := loadAndPrune()
	if err != nil {
		return err
	}
	if index < 0 || index >= len(conflicts) {
		return ErrIndexOutOfRange
	}
	return writeConflictsFile(ConflictFile, slices.Delete(conflicts, index, index+1))
}

// ErrIndexOutOfRange is returned by DeleteConflict for an index with no conflict.
var ErrIndexOutOfRange = fmt.Errorf("index out of range")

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
