package main

import (
	"fmt"
	"slices"
	"strconv"
	"time"
)

// Set states, as start.gg numbers them.
const (
	notStarted = 1
	inProgress = 2
	completed  = 3
	called     = 6
)

type tourney struct {
	id       int
	number   int
	slug     string // like "octagon-200"
	name     string
	current  bool // what the short slug "octagon" points at
	startAt  time.Time
	timezone string
	streams  []stream
	people   []*participant
	events   []*event
	queue    map[int][]*set // by stream, in the order sets were put on it
}

type stream struct {
	id   int
	name string
}

type participant struct {
	id       int
	playerID int
	userID   int
	tag      string
	prefix   string
	first    string
	last     string
	rating   float64 // 0 for a player SchuStats doesn't rate
}

type event struct {
	t        *tourney
	id       int
	slug     string // like "ultimate-singles"
	name     string
	layout   string     // "pools" or "bracket"
	entrants []*entrant // in seed order
	phases   []*phase
	seedIDs  map[*entrant]int
	// topSeedIDs are a Top 16's, kept when the bracket is laid out again.
	topSeedIDs []int
}

type entrant struct {
	id int
	p  *participant
}

func (en *entrant) name() string {
	if en.p.prefix != "" {
		return en.p.prefix + " | " + en.p.tag
	}
	return en.p.tag
}

type phase struct {
	id     int
	name   string
	order  int
	groups []*group
	seeds  []*seed
}

type group struct {
	id    int
	ident string
	state int
	phase *phase
	sets  []*set // every set, byes included, in call order
}

type seed struct {
	id      int
	num     int
	group   *group
	entrant *entrant // set in the first phase; later phases take theirs from a set
	from    *set
	loser   bool
}

type set struct {
	key       string // the preview ID, used until its group starts
	num       int    // its ID once its group starts
	group     *group
	round     int
	text      string
	slots     [2]slot
	state     int
	winner    int // 1 or 2
	dq        bool
	games     []game
	startedAt time.Time
	stream    int
	reset     bool
}

type slot struct {
	kind  string // "seed", "set" or "bye"
	seed  *seed
	set   *set
	loser bool
	key   string // a bye's prereqId
}

type game struct {
	order      int
	winner     int // entrant ID
	scores     [2]int
	selections [][2]int // entrant ID, character ID
}

func (s *set) id() any {
	if s.num != 0 {
		return s.num
	}
	return s.key
}

func (s *set) idString() string {
	if s.num != 0 {
		return strconv.Itoa(s.num)
	}
	return s.key
}

func (s *slot) bye() bool {
	switch s.kind {
	case "bye":
		return true
	case "set":
		return s.set.byeOut(s.loser)
	}
	return false
}

// hasBye means start.gg leaves the set out of its lists.
func (s *set) hasBye() bool { return s.slots[0].bye() || s.slots[1].bye() }

// byeOut is whether the winner, or loser, of a set is known from the layout to be a bye.
func (s *set) byeOut(loser bool) bool {
	if !s.hasBye() {
		return false
	}
	return loser || (s.slots[0].bye() && s.slots[1].bye())
}

func (s *slot) entrant() *entrant {
	switch s.kind {
	case "seed":
		return s.seed.player()
	case "set":
		w, l := s.set.result()
		if s.loser {
			return l
		}
		return w
	}
	return nil
}

func (sd *seed) player() *entrant {
	if sd.entrant != nil {
		return sd.entrant
	}
	if sd.from == nil {
		return nil
	}
	w, l := sd.from.result()
	if sd.loser {
		return l
	}
	return w
}

// entrants are the set's players as known now; a reset has none unless grand finals' winner came from losers.
func (s *set) entrants() [2]*entrant {
	if s.reset {
		gf := s.slots[0].set
		if gf.state != completed || gf.winner != 2 {
			return [2]*entrant{}
		}
	}
	return [2]*entrant{s.slots[0].entrant(), s.slots[1].entrant()}
}

// result is a set's winner and loser once known: a set with a bye is won by its player as soon as they are known.
func (s *set) result() (winner, loser *entrant) {
	if s.hasBye() {
		for i := range s.slots {
			if !s.slots[i].bye() {
				return s.slots[i].entrant(), nil
			}
		}
		return nil, nil
	}
	if s.state != completed || s.winner == 0 {
		return nil, nil
	}
	e := s.entrants()
	return e[s.winner-1], e[2-s.winner]
}

func (s *set) entrantIndex(id int) int {
	for i, e := range s.entrants() {
		if e != nil && e.id == id {
			return i + 1
		}
	}
	return 0
}

func (s *set) displayScore() string {
	e := s.entrants()
	if s.state != completed || e[0] == nil || e[1] == nil {
		return ""
	}
	if s.dq {
		scores := [2]string{"0", "0"}
		scores[2-s.winner] = "DQ"
		return fmt.Sprintf("%s %s - %s %s", e[0].p.tag, scores[0], e[1].p.tag, scores[1])
	}
	var wins [2]int
	for _, g := range s.games {
		if i := s.entrantIndex(g.winner); i != 0 {
			wins[i-1]++
		}
	}
	if wins == [2]int{} {
		return ""
	}
	return fmt.Sprintf("%s %d - %s %d", e[0].p.tag, wins[0], e[1].p.tag, wins[1])
}

func (e *event) state() string {
	started, done := false, true
	for _, ph := range e.phases {
		for _, g := range ph.groups {
			if g.state != notStarted {
				started = true
			}
			if g.state != completed {
				done = false
			}
		}
	}
	switch {
	case !started:
		return "CREATED"
	case done:
		return "COMPLETED"
	}
	return "ACTIVE"
}

func (e *event) started() bool { return e.state() != "CREATED" }

func (e *event) fullSlug() string {
	return "tournament/" + e.t.slug + "/event/" + e.slug
}

// listed are the event's sets as start.gg lists them: without byes, in call order.
func (e *event) listed() []*set {
	var out []*set
	for _, ph := range e.phases {
		for _, g := range ph.groups {
			for _, s := range g.sets {
				if !s.hasBye() {
					out = append(out, s)
				}
			}
		}
	}
	return out
}

func (e *event) groups() []*group {
	var out []*group
	for _, ph := range e.phases {
		out = append(out, ph.groups...)
	}
	return out
}

func (e *event) has(p *participant) bool {
	return slices.ContainsFunc(e.entrants, func(en *entrant) bool { return en.p == p })
}

// progression is the set a later phase's seed takes its player from, as start.gg names it:
// through a pool's bye set, it is the set before the bye.
func (sd *seed) progression() (*set, bool) {
	s, loser := sd.from, sd.loser
	for s != nil && s.hasBye() && !loser {
		next := slices.IndexFunc(s.slots[:], func(sl slot) bool { return !sl.bye() })
		if next < 0 || s.slots[next].kind != "set" {
			break
		}
		s, loser = s.slots[next].set, s.slots[next].loser
	}
	return s, loser
}

// done updates the group's state once its last set is played.
func (g *group) update() {
	if g.state == notStarted {
		return
	}
	for _, s := range g.sets {
		if s.hasBye() {
			continue
		}
		e := s.entrants()
		if s.reset && e[0] == nil {
			continue
		}
		if s.state != completed {
			g.state = inProgress
			return
		}
	}
	g.state = completed
}
