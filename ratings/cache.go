package ratings

import (
	"encoding/binary"
	"math"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
	"github.com/dgraph-io/badger/v4"
)

// cacheKey formats the ID with ToString so that the same player gets the same key
// whether the ID arrived as a float64 from start.gg or an int from the user.
func cacheKey(userID startgg.ID) string {
	return "rating-" + startgg.ToString(userID)
}

func checkCache(userID startgg.ID) (float64, bool) {
	key := cacheKey(userID)

	log.Debugf("checking cache for '%s'", key)

	bytes, err := cache.Get([]byte(key))
	if err != nil {
		if err != badger.ErrKeyNotFound {
			log.Errorf("error while trying to read rating for '%v' from cache: %v", userID, err)
		}
		return 0.0, false
	}
	if len(bytes) != 8 {
		log.Warn("ignoring malformed cached rating", "key", key)
		return 0.0, false
	}
	bits := binary.LittleEndian.Uint64(bytes)
	val := math.Float64frombits(bits)

	log.Debugf("found cached value for '%s': %f", key, val)

	return val, true
}

func updateCache(userID startgg.ID, rating float64) {
	key := cacheKey(userID)

	log.Debugf("updating cache for '%s'", key)

	ratingBits := math.Float64bits(rating)
	ratingBytes := make([]byte, 8)
	binary.LittleEndian.PutUint64(ratingBytes, ratingBits)
	err := cache.Set([]byte(key), []byte(ratingBytes))
	if err != nil {
		log.Errorf("error while trying to update cache for '%v': %v", userID, err)
	}
}
