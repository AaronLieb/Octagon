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

// maxAge is how long a cached rating is used without checking for a newer one.
// It covers one tournament night. Older ratings are kept as a fallback for when
// the ratings database can't be reached.
const maxAge = 24 * time.Hour

// cacheKey formats the ID with ToString so that the same player gets the same key
// whether the ID arrived as a float64 from start.gg or an int from the user.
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

// checkCache returns the cached rating, however old it is. Entries hold the rating
// and the Unix time it was fetched, 8 bytes each. Entries from older versions have
// no time and are treated as stale.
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
