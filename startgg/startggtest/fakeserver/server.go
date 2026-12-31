package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/log"
)

// Key and Cookie are what the fake accepts as start.gg's API key and a TO's login.
const (
	Key    = "fake-startgg-key"
	Cookie = "fake-startgg-session"
)

type server struct {
	fixtures string

	mu     sync.Mutex
	id     *ids
	ts     []*tourney
	faults []*fault
	calls  []call
}

type fault struct {
	op     string // "*" for every operation
	page   int    // 0 for any
	status int    // 429, 500, or 200 for a GraphQL error
	delay  time.Duration
	times  int // 0 for no limit
	until  time.Time
}

type call struct {
	Op     string         `json:"op"`
	Vars   map[string]any `json:"vars"`
	At     time.Time      `json:"at"`
	Status int            `json:"status"`
}

type fixture struct {
	Number   int      `json:"number"`
	Name     string   `json:"name"`
	Current  bool     `json:"current"`
	StartAt  string   `json:"startAt"`
	Timezone string   `json:"timezone"`
	Streams  []string `json:"streams"`
	Players  []struct {
		Tag    string  `json:"tag"`
		Prefix string  `json:"prefix"` // a sponsor, shown before the tag in their entrant's name
		First  string  `json:"first"`
		Last   string  `json:"last"`
		Rating float64 `json:"rating"`
	} `json:"players"`
	Events []struct {
		Slug    string   `json:"slug"`
		Name    string   `json:"name"`
		Layout  string   `json:"layout"`
		Players []string `json:"players"` // in seed order; every player if empty
		Start   bool     `json:"start"`
		Results []struct {
			Winner    string `json:"winner"`
			Loser     string `json:"loser"`
			Score     [2]int `json:"score"` // the winner's, then the loser's
			StartedAt string `json:"startedAt"`
			// Characters are the winner's and the loser's in each game, by start.gg's IDs.
			Characters [][2]int `json:"characters"`
		} `json:"results"`
		// Queued are put on the stream's queue, not called.
		Queued  [][2]string `json:"queued"`
		Playing []struct {
			Players   [2]string `json:"players"`
			StartedAt string    `json:"startedAt"`
			Stream    bool      `json:"stream"`
		} `json:"playing"`
	} `json:"events"`
}

func newServer(fixtures string) (*server, error) {
	s := &server{fixtures: fixtures}
	return s, s.reset()
}

func (s *server) reset() error {
	files, err := filepath.Glob(filepath.Join(s.fixtures, "*.json"))
	if err != nil {
		return err
	}
	// IDs are given in this order: a fixture that sorts before the others changes theirs.
	sort.Strings(files)
	id := newIDs()
	var ts []*tourney
	for _, file := range files {
		t, err := load(file, id)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		ts = append(ts, t)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.id, s.ts, s.faults, s.calls = id, ts, nil, nil
	return nil
}

func load(file string, id *ids) (*tourney, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var f fixture
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	start, err := time.Parse(time.RFC3339, f.StartAt)
	if err != nil {
		return nil, fmt.Errorf("startAt: %w", err)
	}
	t := &tourney{
		id: id.new("tournament"), number: f.Number, slug: fmt.Sprintf("octagon-%d", f.Number), name: f.Name,
		current: f.Current, startAt: start, timezone: f.Timezone, queue: map[int][]*set{},
	}
	for _, name := range f.Streams {
		t.streams = append(t.streams, stream{id: id.new("stream"), name: name})
	}
	byTag := map[string]*participant{}
	for _, p := range f.Players {
		person := &participant{id: id.new("participant"), playerID: id.new("player"), userID: id.new("user"), tag: p.Tag, prefix: p.Prefix, first: p.First, last: p.Last, rating: p.Rating}
		t.people = append(t.people, person)
		byTag[p.Tag] = person
	}
	for _, fe := range f.Events {
		e := &event{t: t, id: id.new("event"), slug: fe.Slug, name: fe.Name, layout: fe.Layout}
		tags := fe.Players
		if len(tags) == 0 {
			for _, p := range t.people {
				tags = append(tags, p.tag)
			}
		}
		for _, tag := range tags {
			p := byTag[tag]
			if p == nil {
				return nil, fmt.Errorf("event %s: no player %q", fe.Slug, tag)
			}
			e.entrants = append(e.entrants, &entrant{id: id.new("entrant"), p: p})
		}
		e.lay(id)
		t.events = append(t.events, e)
		if fe.Start {
			for _, g := range e.phases[0].groups {
				startGroup(g, id)
			}
		}
		for _, r := range fe.Results {
			at, _ := time.Parse(time.RFC3339, r.StartedAt)
			st, err := findSet(e, r.Winner, r.Loser)
			if err != nil {
				return nil, err
			}
			winner := st.entrants()[0]
			if winner.p.tag != r.Winner {
				winner = st.entrants()[1]
			}
			st.startedAt = at
			var games []game
			for i := range r.Score[0] + r.Score[1] {
				g := game{order: i + 1, winner: winner.id}
				if i < r.Score[1] {
					g.winner = otherEntrant(st, winner.id)
				}
				if i < len(r.Characters) {
					g.selections = [][2]int{{winner.id, r.Characters[i][0]}, {otherEntrant(st, winner.id), r.Characters[i][1]}}
				}
				games = append(games, g)
			}
			if err := report(st, winner.id, games, false); err != nil {
				return nil, err
			}
		}
		for _, q := range fe.Queued {
			st, err := findSet(e, q[0], q[1])
			if err != nil {
				return nil, err
			}
			st.stream = t.streams[0].id
			t.queue[st.stream] = append(t.queue[st.stream], st)
		}
		for _, pl := range fe.Playing {
			st, err := findSet(e, pl.Players[0], pl.Players[1])
			if err != nil {
				return nil, err
			}
			st.state = inProgress
			st.startedAt, _ = time.Parse(time.RFC3339, pl.StartedAt)
			if pl.Stream && len(t.streams) > 0 {
				st.stream = t.streams[0].id
				t.queue[st.stream] = append(t.queue[st.stream], st)
			}
		}
	}
	return t, nil
}

func findSet(e *event, a, b string) (*set, error) {
	for _, st := range e.listed() {
		en := st.entrants()
		if st.num == 0 || st.state == completed || en[0] == nil || en[1] == nil {
			continue
		}
		tags := []string{en[0].p.tag, en[1].p.tag}
		if slices.Contains(tags, a) && slices.Contains(tags, b) {
			return st, nil
		}
	}
	return nil, fmt.Errorf("event %s: no set of %s and %s to play", e.slug, a, b)
}

func otherEntrant(st *set, id int) int {
	for _, en := range st.entrants() {
		if en != nil && en.id != id {
			return en.id
		}
	}
	return 0
}

// startGroup gives every set of a group its ID, as start.gg does when a TO starts it.
func startGroup(g *group, id *ids) {
	g.state = inProgress
	for _, st := range g.sets {
		st.num = id.new("set")
	}
}

func report(st *set, winner int, games []game, dq bool) error {
	i := st.entrantIndex(winner)
	if i == 0 {
		return fmt.Errorf("entrant %d isn't in set %s", winner, st.idString())
	}
	st.state, st.winner, st.games, st.dq = completed, i, games, dq
	st.group.update()
	return nil
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasPrefix(r.URL.Path, "/_fake/"):
		s.control(w, r)
	case r.URL.Path == "/gql/alpha" && r.Method == http.MethodPost:
		if r.Header.Get("Authorization") != "Bearer "+Key {
			http.Error(w, `{"success":false,"message":"Invalid authentication token"}`, http.StatusUnauthorized)
			return
		}
		s.graphql(w, r, devOps, true)
	case r.URL.Path == "/api/-/gql" && r.Method == http.MethodPost:
		s.graphql(w, r, siteOps, strings.Contains(r.Header.Get("Cookie"), Cookie))
	case strings.HasPrefix(r.URL.Path, "/api/-/rest/phase_group/") && r.Method == http.MethodPost:
		s.startPhaseGroup(w, r)
	default:
		http.Error(w, "fake start.gg: nothing at "+r.Method+" "+r.URL.Path, http.StatusNotFound)
	}
}

type request struct {
	OperationName string         `json:"operationName"`
	Query         string         `json:"query"`
	Variables     map[string]any `json:"variables"`
}

// op answers one GraphQL operation with its "data", while s.mu is held.
type op func(s *server, vars map[string]any, loggedIn bool) (any, error)

func (s *server) graphql(w http.ResponseWriter, r *http.Request, ops map[string]op, authorized bool) {
	var req request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	f := s.fault(req.OperationName, req.Variables)
	if f != nil && f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-r.Context().Done():
			return
		}
	}
	status := http.StatusOK
	defer func() { s.record(req, status) }()
	if f != nil && f.status != 0 {
		status = f.status
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(f.status)
		if f.status == http.StatusOK {
			writeJSON(w, map[string]any{"data": nil, "errors": []map[string]any{{"message": "fake start.gg: failure injected"}}})
		} else {
			// start.gg answers a 429 with no data, as it does every other failure.
			writeJSON(w, map[string]any{"data": nil})
		}
		return
	}
	handler, ok := ops[req.OperationName]
	if !ok {
		status = http.StatusBadRequest
		http.Error(w, "fake start.gg: no operation "+req.OperationName, status)
		return
	}
	s.mu.Lock()
	data, err := handler(s, req.Variables, authorized)
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		writeJSON(w, map[string]any{"data": nil, "errors": []map[string]any{{"message": err.Error()}}})
		return
	}
	writeJSON(w, map[string]any{"data": data})
}

func writeJSON(w http.ResponseWriter, v any) {
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Warn("Couldn't write an answer", "err", err)
	}
}

func (s *server) record(req request, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, call{Op: req.OperationName, Vars: req.Variables, At: time.Now(), Status: status})
}

// fault is the first injected failure or delay for an operation, used up by this request.
func (s *server) fault(op string, vars map[string]any) *fault {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for i, f := range s.faults {
		if f.op != "*" && f.op != op || f.page != 0 && intVar(vars, "page") != f.page {
			continue
		}
		if !f.until.IsZero() && now.After(f.until) {
			continue
		}
		if f.times > 0 {
			f.times--
			if f.times == 0 {
				s.faults = slices.Delete(s.faults, i, i+1)
			}
		}
		return f
	}
	return nil
}

func (s *server) startPhaseGroup(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	idText := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/-/rest/phase_group/"), "/start")
	vars := map[string]any{"phaseGroupId": idText}
	status := http.StatusOK
	defer func() { s.record(request{OperationName: "REST phase_group/start", Variables: vars}, status) }()
	if !strings.Contains(r.Header.Get("Cookie"), Cookie) {
		status = http.StatusUnauthorized
		http.Error(w, `{"message":"You must be logged in"}`, status)
		return
	}
	// Octagon sends only the phase group: anything more, like publishing the bracket, is refused.
	if _, ok := body["phaseGroupId"]; !ok || len(body) != 1 {
		status = http.StatusBadRequest
		http.Error(w, `{"message":"fake start.gg: the start request must have only phaseGroupId"}`, status)
		return
	}
	id, _ := strconv.Atoi(idText)
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.group(id)
	switch {
	case g == nil:
		status = http.StatusNotFound
		http.Error(w, `{"message":"Phase group not found"}`, status)
	case g.state != notStarted:
		status = http.StatusBadRequest
		http.Error(w, `{"message":"This bracket has already been started"}`, status)
	default:
		startGroup(g, s.id)
		writeJSON(w, map[string]any{"success": true})
	}
}

func (s *server) control(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch strings.TrimPrefix(r.URL.Path, "/_fake/") {
	case "reset":
		if err := s.reset(); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	case "fail", "delay":
		f := &fault{op: q.Get("op")}
		if f.op == "" {
			f.op = "*"
		}
		f.page, _ = strconv.Atoi(q.Get("page"))
		f.times, _ = strconv.Atoi(q.Get("times"))
		if d, err := time.ParseDuration(q.Get("for")); err == nil {
			f.until = time.Now().Add(d)
		}
		if r.URL.Path == "/_fake/fail" {
			f.status, _ = strconv.Atoi(q.Get("status"))
			if f.status == 0 {
				f.status = http.StatusTooManyRequests
			}
		} else {
			ms, _ := strconv.Atoi(q.Get("ms"))
			f.delay = time.Duration(ms) * time.Millisecond
		}
		if f.times == 0 && f.until.IsZero() {
			http.Error(w, "give times= or for=", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		s.faults = append(s.faults, f)
		s.mu.Unlock()
	case "recover":
		s.mu.Lock()
		s.faults = nil
		s.mu.Unlock()
	case "calls":
		s.mu.Lock()
		calls := []call{}
		for _, c := range s.calls {
			if q.Get("op") == "" || c.Op == q.Get("op") {
				calls = append(calls, c)
			}
		}
		s.mu.Unlock()
		writeJSON(w, calls)
		return
	case "sets":
		s.mu.Lock()
		defer s.mu.Unlock()
		e, err := s.event(q.Get("tournament"), q.Get("event"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		if q.Has("seeds") {
			tags := []string{}
			for _, en := range e.entrants {
				tags = append(tags, en.p.tag)
			}
			writeJSON(w, tags)
			return
		}
		writeJSON(w, setSummaries(e))
		return
	default:
		http.Error(w, "unknown control "+r.URL.Path, http.StatusNotFound)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

type setSummary struct {
	ID      any       `json:"id"`
	Round   string    `json:"round"`
	Players [2]string `json:"players"`
	State   int       `json:"state"`
	Winner  string    `json:"winner,omitempty"`
	Score   string    `json:"score,omitempty"`
	Stream  int       `json:"stream,omitempty"`
	Games   int       `json:"games"`
}

func setSummaries(e *event) []setSummary {
	out := []setSummary{}
	for _, st := range e.listed() {
		sum := setSummary{ID: st.id(), Round: st.text, State: st.state, Score: st.displayScore(), Stream: st.stream, Games: len(st.games)}
		en := st.entrants()
		for i := range en {
			if en[i] != nil {
				sum.Players[i] = en[i].p.tag
			}
		}
		if st.winner != 0 && en[st.winner-1] != nil {
			sum.Winner = en[st.winner-1].p.tag
		}
		out = append(out, sum)
	}
	return out
}

func (s *server) tournament(slug string) *tourney {
	slug = strings.TrimPrefix(slug, "tournament/")
	for _, t := range s.ts {
		if t.slug == slug || slug == "octagon" && t.current {
			return t
		}
	}
	return nil
}

var errNoEvent = errors.New("no such event")

// event finds an event by its full slug, or by tournament and event slugs.
func (s *server) event(slug string, eventSlug ...string) (*event, error) {
	if len(eventSlug) == 0 {
		parts := strings.Split(slug, "/event/")
		if len(parts) != 2 {
			return nil, errNoEvent
		}
		slug, eventSlug = parts[0], parts[1:]
	}
	t := s.tournament(slug)
	if t == nil {
		return nil, errNoEvent
	}
	for _, e := range t.events {
		if e.slug == eventSlug[0] {
			return e, nil
		}
	}
	return nil, errNoEvent
}

func (s *server) group(id int) *group {
	for _, t := range s.ts {
		for _, e := range t.events {
			for _, g := range e.groups() {
				if g.id == id {
					return g
				}
			}
		}
	}
	return nil
}

func (s *server) set(id int) (*set, *event) {
	for _, t := range s.ts {
		for _, e := range t.events {
			for _, g := range e.groups() {
				for _, st := range g.sets {
					if st.num == id && id != 0 {
						return st, e
					}
				}
			}
		}
	}
	return nil, nil
}

func (s *server) participant(id int) (*participant, *tourney) {
	for _, t := range s.ts {
		for _, p := range t.people {
			if p.id == id {
				return p, t
			}
		}
	}
	return nil, nil
}

func intVar(vars map[string]any, name string) int {
	switch v := vars[name].(type) {
	case float64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(v)
		return n
	}
	return 0
}

func strVar(vars map[string]any, name string) string {
	s, _ := vars[name].(string)
	return s
}

// eventOrNil is event for operations that answer an unknown slug with null, as start.gg does.
func (s *server) eventOrNil(slug string) *event {
	e, _ := s.event(slug)
	return e
}
