package ratings

import (
	"encoding/binary"
	"errors"
	"math"
	"time"

	"github.com/AaronLieb/octagon/cache"
	"github.com/AaronLieb/octagon/startgg"
	"github.com/charmbracelet/log"
	"github.com/dgraph-io/badger/v4"
)

// maxAge covers one tournament night. Older ratings are kept for when the
// ratings database can't be reached.
const maxAge = 24 * time.Hour

// cacheKey uses ToString so an ID gives the same key as a float64 or an int.
func cacheKey(userID startgg.ID) string {
	return "rating-" + startgg.ToString(userID)
}

type cachedRating struct {
	value     float64
	fetchedAt time.Time
}

func (r cachedRating) fresh() bool {
	return time.Since(r.fetchedAt) < maxAge
}

// checkCache returns the cached rating, however old. An entry is the rating and
// the Unix time it was fetched, 8 bytes each; older entries have no time and are stale.
func checkCache(userID startgg.ID) (cachedRating, bool) {
	key := cacheKey(userID)
	data, err := cache.Get([]byte(key))
	if err != nil {
		if !errors.Is(err, badger.ErrKeyNotFound) {
			log.Error("failed to read cached rating", "key", key, "err", err)
		}
		return cachedRating{}, false
	}

	var rating cachedRating
	switch len(data) {
	case 16:
		rating.fetchedAt = time.Unix(int64(binary.LittleEndian.Uint64(data[8:])), 0) //nolint:gosec // a Unix time written by updateCache
	case 8:
	default:
		log.Warn("ignoring malformed cached rating", "key", key)
		return cachedRating{}, false
	}
	rating.value = math.Float64frombits(binary.LittleEndian.Uint64(data))
	return rating, true
}

func updateCache(userID startgg.ID, rating float64, fetchedAt time.Time) {
	data := binary.LittleEndian.AppendUint64(nil, math.Float64bits(rating))
	data = binary.LittleEndian.AppendUint64(data, uint64(fetchedAt.Unix())) //nolint:gosec // times after 1970: read back by cachedRating
	if err := cache.Set([]byte(cacheKey(userID)), data); err != nil {
		log.Error("failed to cache rating", "player", userID, "err", err)
	}
}

// Remember caches a rating as if it had just been fetched, so that Get doesn't ask Firebase for it.
func Remember(userID startgg.ID, rating float64) {
	updateCache(userID, rating, time.Now())
}
