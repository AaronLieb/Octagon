/* Package cache uses Badger to manage caching */
package cache

import (
	"os"
	"time"

	"github.com/charmbracelet/log"
	badger "github.com/dgraph-io/badger/v4"
)

const PATH = "/tmp/octagon-cache"

var db *badger.DB

// Path is PATH, unless OCTAGON_CACHE names another directory.
func Path() string {
	if path := os.Getenv("OCTAGON_CACHE"); path != "" {
		return path
	}
	return PATH
}

func Open() *badger.DB {
	path := Path()
	log.Debug("Opening cache", "path", path)

	var err error
	db, err = badger.Open(badger.DefaultOptions(path).WithLoggingLevel(badger.WARNING))
	if err != nil {
		log.Fatal(err)
	}

	return db
}

// OpenInMemory opens an empty cache that is never written to disk, for tests.
func OpenInMemory() (*badger.DB, error) {
	var err error
	db, err = badger.Open(badger.DefaultOptions("").WithInMemory(true).WithLoggingLevel(badger.ERROR))
	return db, err
}

func Set(key []byte, value []byte) error {
	log.Debug("Setting key-pair in cache", "key", string(key), "value", value)
	err := db.Update(func(txn *badger.Txn) error {
		entry := badger.NewEntry(key, value).WithTTL(time.Hour * 24 * 90)
		err := txn.SetEntry(entry)
		return err
	})

	return err
}

func Get(key []byte) ([]byte, error) {
	var valCopy []byte

	err := db.View(func(txn *badger.Txn) error {
		item, err := txn.Get(key)
		if err != nil {
			return err
		}

		err = item.Value(func(val []byte) error {
			log.Debug("Fetching value from cache", "key", string(key), "value", val)

			valCopy = append([]byte{}, val...)
			return nil
		})

		return err
	})
	if err != nil {
		return nil, err
	}

	return valCopy, nil
}

func Clear() error {
	err := db.DropAll()
	return err
}
