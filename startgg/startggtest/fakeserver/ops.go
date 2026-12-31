package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

type obj = map[string]any

// devOps answer start.gg's public API, by operation name.
var devOps = map[string]op{
	"GetCurrentUser":        func(*server, obj, bool) (any, error) { return obj{"currentUser": obj{"id": 1, "name": "Fake TO"}}, nil },
	"GetTournament":         getTournament,
	"GetEvent":              getEvent,
	"GetParticipants":       getParticipants,
	"GetUsersForEvent":      getUsersForEvent,
	"GetEntrantsOut":        getEntrantsOut,
	"GetSets":               getSets,
	"GetReportableSets":     getReportableSets,
	"GetReportableSet":      getReportableSet,
	"GetSeedsPaginated":     getSeedsPaginated,
	"GetStreamQueue":        getStreamQueue,
	"GetEventPhaseGroups":   getEventPhaseGroups,
	"GetSetGames":           getSetGames,
	"GetTournamentStreams":  getTournamentStreams,
	"GetTournamentEvents":   getTournamentEvents,
	"GetEventSetsWithGames": getEventSetsWithGames,
	"GetResultSets":         getResultSets,
	"GetEventSeeds":         getEventSeeds,
	"GetSetProgressions":    getSetProgressions,
	"GetByeSets":            getByeSets,
	"ReportSet":             reportSet(false),
	"ReportDQ":              reportSet(true),
	"SaveSetProgress":       reportSet(false),
	"AssignStream":          assignStream,
	"StartSet":              startSet,
	"ResetSet":              resetSet,
	"MarkSetCalled":         markSetCalled,
	"UpdateSetGames":        updateSetGames,
	"UpdateSeeding":         updateSeeding,
}

// siteOps answer start.gg's website API, which needs a TO's login.
var siteOps = map[string]op{
	"GetCurrentUser": func(_ *server, _ obj, loggedIn bool) (any, error) {
		if !loggedIn {
			return obj{"currentUser": nil}, nil
		}
		return obj{"currentUser": obj{"id": 1, "player": obj{"gamerTag": "Fake TO"}}}, nil
	},
	"GetParticipantRegistration": getParticipantRegistration,
	"UpdateParticipantEvents":    updateParticipantEvents,
	"DeleteParticipant":          deleteParticipant,
	"SearchPlayers":              searchPlayers,
	"GetPlayers":                 getPlayers,
	"GetPassTypes": func(*server, obj, bool) (any, error) {
		return obj{"tournament": obj{"registrationOptions": []obj{{"visible": true, "values": []obj{{"id": 1, "additional": obj{"venueType": "competitor"}}}}}}}, nil
	},
	"RegisterPlayer":   registerPlayer,
	"FindParticipants": findParticipants,
}

const perPage = 100

// page cuts a list into start.gg's pages, which count from 1.
func page[T any](all []T, vars obj, size int) ([]T, obj) {
	n := max(1, intVar(vars, "page"))
	if size == 0 {
		size = perPage
	}
	total := max(1, (len(all)+size-1)/size)
	from := min(len(all), (n-1)*size)
	return all[from:min(len(all), from+size)], obj{"totalPages": total}
}

func unix(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.Unix()
}

func playerOf(p *participant) obj { return obj{"id": p.playerID, "gamerTag": p.tag} }

func entrantNode(en *entrant) any {
	if en == nil {
		return nil
	}
	return obj{"id": en.id, "name": en.name(), "participants": []obj{{"player": playerOf(en.p)}}}
}

func tournamentNode(t *tourney) obj {
	return obj{"id": t.id, "name": t.name, "slug": "tournament/" + t.slug, "shortSlug": "octagon", "startAt": t.startAt.Unix(), "timezone": t.timezone}
}

func getTournament(s *server, vars obj, _ bool) (any, error) {
	t := s.tournament(strVar(vars, "slug"))
	if t == nil {
		return obj{"tournament": nil}, nil
	}
	return obj{"tournament": tournamentNode(t)}, nil
}

func getEvent(s *server, vars obj, _ bool) (any, error) {
	e := s.eventOrNil(strVar(vars, "slug"))
	if e == nil {
		return obj{"event": nil}, nil
	}
	return obj{"event": obj{"id": e.id, "name": e.name}}, nil
}

func (t *tourney) eventsOf(p *participant) []*event {
	var out []*event
	for _, e := range t.events {
		if e.has(p) {
			out = append(out, e)
		}
	}
	return out
}

func getParticipants(s *server, vars obj, _ bool) (any, error) {
	t := s.tournament(strVar(vars, "slug"))
	if t == nil {
		return obj{"tournament": nil}, nil
	}
	node := tournamentNode(t)
	var events []obj
	for _, e := range t.events {
		events = append(events, obj{"id": e.id, "name": e.name, "slug": e.fullSlug(), "state": e.state()})
	}
	node["events"] = events
	people, info := page(t.people, vars, perPage)
	nodes := []obj{}
	for _, p := range people {
		var in []obj
		for _, e := range t.eventsOf(p) {
			in = append(in, obj{"name": e.name, "slug": e.fullSlug()})
		}
		nodes = append(nodes, obj{
			"id": p.id, "gamerTag": p.tag, "contactInfo": obj{"nameFirst": p.first, "nameLast": p.last},
			"player": playerOf(p), "events": in,
		})
	}
	node["participants"] = obj{"pageInfo": info, "nodes": nodes}
	return obj{"tournament": node}, nil
}

func getUsersForEvent(s *server, vars obj, _ bool) (any, error) {
	e := s.eventOrNil(strVar(vars, "slug"))
	if e == nil {
		return obj{"event": nil}, nil
	}
	entrants, info := page(e.entrants, vars, perPage)
	nodes := []obj{}
	for _, en := range entrants {
		nodes = append(nodes, obj{"id": en.id, "participants": []obj{{
			"id": en.p.id, "gamerTag": en.p.tag, "user": obj{"id": en.p.userID}, "player": obj{"id": en.p.playerID},
		}}})
	}
	return obj{"event": obj{"entrants": obj{"pageInfo": info, "nodes": nodes}}}, nil
}

func getEntrantsOut(s *server, vars obj, _ bool) (any, error) {
	e := s.eventOrNil(strVar(vars, "slug"))
	if e == nil {
		return obj{"event": nil}, nil
	}
	entrants, info := page(e.entrants, vars, perPage)
	nodes := []obj{}
	for _, en := range entrants {
		nodes = append(nodes, obj{"name": en.p.tag, "standing": nil, "participants": []obj{{"player": playerOf(en.p)}}})
	}
	return obj{"event": obj{"entrants": obj{"pageInfo": info, "nodes": nodes}}}, nil
}

func slots(st *set, withPrereqs bool) []obj {
	en := st.entrants()
	out := make([]obj, 2)
	for i, sl := range st.slots {
		slotNode := obj{"entrant": entrantNode(en[i])}
		if withPrereqs {
			slotNode["prereqType"], slotNode["prereqId"] = prereq(sl)
		}
		out[i] = slotNode
	}
	return out
}

func prereq(sl slot) (string, string) {
	switch sl.kind {
	case "seed":
		return "seed", fmt.Sprint(sl.seed.id)
	case "set":
		return "set", sl.set.idString()
	}
	return "bye", sl.key
}

func winnerID(st *set) any {
	if st.state != completed || st.winner == 0 {
		return nil
	}
	if en := st.entrants()[st.winner-1]; en != nil {
		return en.id
	}
	return nil
}

func getSets(s *server, vars obj, _ bool) (any, error) {
	e := s.eventOrNil(strVar(vars, "slug"))
	if e == nil {
		return obj{"event": nil}, nil
	}
	sets, info := page(e.listed(), vars, perPage)
	nodes := []obj{}
	for _, st := range sets {
		nodes = append(nodes, obj{"id": st.id(), "round": st.round, "state": st.state, "winnerId": winnerID(st), "displayScore": st.displayScore(), "slots": slots(st, false)})
	}
	return obj{"event": obj{"sets": obj{"pageInfo": info, "nodes": nodes}}}, nil
}

func (s *server) streamName(t *tourney, id int) any {
	for _, st := range t.streams {
		if st.id == id {
			return obj{"id": st.id, "streamName": st.name}
		}
	}
	return nil
}

func reportableSet(s *server, e *event, st *set) obj {
	return obj{
		"id": st.id(), "round": st.round, "fullRoundText": st.text, "state": st.state, "startedAt": unix(st.startedAt),
		"winnerId": winnerID(st), "displayScore": st.displayScore(),
		"phaseGroup": obj{"displayIdentifier": st.group.ident, "phase": obj{"name": st.group.phase.name}},
		"stream":     s.streamName(e.t, st.stream),
		"slots":      slots(st, true),
	}
}

func getReportableSets(s *server, vars obj, _ bool) (any, error) {
	e := s.eventOrNil(strVar(vars, "slug"))
	if e == nil {
		return obj{"event": nil}, nil
	}
	sets, info := page(e.listed(), vars, 60)
	nodes := []obj{}
	for _, st := range sets {
		nodes = append(nodes, reportableSet(s, e, st))
	}
	return obj{"event": obj{"state": e.state(), "numEntrants": len(e.entrants), "sets": obj{"pageInfo": info, "nodes": nodes}}}, nil
}

func getReportableSet(s *server, vars obj, _ bool) (any, error) {
	st, e := s.set(intVar(vars, "setId"))
	if st == nil {
		return obj{"set": nil}, nil
	}
	return obj{"set": reportableSet(s, e, st)}, nil
}

func seedPlayers(sd *seed) []obj {
	if en := sd.player(); en != nil {
		return []obj{playerOf(en.p)}
	}
	return nil
}

func getSeedsPaginated(s *server, vars obj, _ bool) (any, error) {
	e := s.eventOrNil(strVar(vars, "slug"))
	if e == nil {
		return obj{"event": nil}, nil
	}
	var phases []obj
	for _, ph := range e.phases {
		seeds, info := page(ph.seeds, vars, perPage)
		nodes := []obj{}
		for _, sd := range seeds {
			nodes = append(nodes, obj{"id": sd.id, "seedNum": sd.num, "players": seedPlayers(sd)})
		}
		phases = append(phases, obj{"id": ph.id, "seeds": obj{"pageInfo": info, "nodes": nodes}})
	}
	return obj{"event": obj{"phases": phases}}, nil
}

func getStreamQueue(s *server, vars obj, _ bool) (any, error) {
	t := s.tournament(strVar(vars, "slug"))
	if t == nil {
		return obj{"tournament": nil}, nil
	}
	var queues []obj
	for _, st := range t.streams {
		var sets []obj
		for _, q := range t.queue[st.id] {
			if q.stream == st.id && q.state != completed {
				sets = append(sets, obj{"id": q.id()})
			}
		}
		if len(sets) > 0 {
			queues = append(queues, obj{"stream": obj{"id": st.id}, "sets": sets})
		}
	}
	return obj{"tournament": obj{"streamQueue": queues}}, nil
}

func getEventPhaseGroups(s *server, vars obj, _ bool) (any, error) {
	e := s.eventOrNil(strVar(vars, "slug"))
	if e == nil {
		return obj{"event": nil}, nil
	}
	var phases []obj
	for _, ph := range e.phases {
		var groups []obj
		for _, g := range ph.groups {
			groups = append(groups, obj{"id": g.id, "state": g.state})
		}
		phases = append(phases, obj{"id": ph.id, "name": ph.name, "phaseGroups": obj{"nodes": groups}})
	}
	return obj{"event": obj{"state": e.state(), "phases": phases}}, nil
}

func gameNodes(st *set) []obj {
	out := []obj{}
	for _, g := range st.games {
		var selections []obj
		for _, sel := range g.selections {
			selections = append(selections, obj{"entrant": obj{"id": sel[0]}, "character": obj{"id": sel[1]}})
		}
		var winner any
		if g.winner != 0 {
			winner = g.winner
		}
		out = append(out, obj{"orderNum": g.order, "winnerId": winner, "entrant1Score": g.scores[0], "entrant2Score": g.scores[1], "selections": selections})
	}
	return out
}

func getSetGames(s *server, vars obj, _ bool) (any, error) {
	st, _ := s.set(intVar(vars, "setId"))
	if st == nil {
		return obj{"set": nil}, nil
	}
	return obj{"set": obj{"games": gameNodes(st)}}, nil
}

func getTournamentStreams(s *server, vars obj, _ bool) (any, error) {
	t := s.tournament(strVar(vars, "slug"))
	if t == nil {
		return obj{"tournament": nil}, nil
	}
	streams := []obj{}
	for _, st := range t.streams {
		streams = append(streams, obj{"id": st.id, "streamName": st.name, "streamSource": "TWITCH", "enabled": true})
	}
	return obj{"tournament": obj{"streams": streams}}, nil
}

func getTournamentEvents(s *server, vars obj, _ bool) (any, error) {
	t := s.tournament(strVar(vars, "slug"))
	if t == nil {
		return obj{"tournament": nil}, nil
	}
	node := tournamentNode(t)
	node["state"] = 2
	var events []obj
	for _, e := range t.events {
		events = append(events, obj{"id": e.id, "slug": e.fullSlug(), "name": e.name, "state": e.state(), "type": 1, "videogame": obj{"id": 1386}})
	}
	node["events"] = events
	return obj{"tournament": node}, nil
}

func (s *server) eventByID(id int) *event {
	for _, t := range s.ts {
		for _, e := range t.events {
			if e.id == id {
				return e
			}
		}
	}
	return nil
}

func getEventSetsWithGames(s *server, vars obj, _ bool) (any, error) {
	e := s.eventByID(intVar(vars, "eventId"))
	if e == nil {
		return obj{"event": nil}, nil
	}
	sets, info := page(e.listed(), vars, max(1, intVar(vars, "perPage")))
	nodes := []obj{}
	for _, st := range sets {
		node := reportableSet(s, e, st)
		node["totalGames"] = 5
		node["completedAt"] = nil
		node["games"] = gameNodes(st)
		nodes = append(nodes, node)
	}
	return obj{"event": obj{"sets": obj{"pageInfo": info, "nodes": nodes}}}, nil
}

func getResultSets(s *server, vars obj, _ bool) (any, error) {
	e := s.eventOrNil(strVar(vars, "slug"))
	if e == nil {
		return obj{"event": nil}, nil
	}
	sets, info := page(e.listed(), vars, 50)
	nodes := []obj{}
	for _, st := range sets {
		nodes = append(nodes, obj{
			"id": st.id(), "round": st.round, "fullRoundText": st.text, "state": st.state, "winnerId": winnerID(st), "displayScore": st.displayScore(),
			"phaseGroup": obj{"phase": obj{"phaseOrder": st.group.phase.order}},
			"slots":      slots(st, true),
		})
	}
	return obj{"event": obj{"state": e.state(), "sets": obj{"pageInfo": info, "nodes": nodes}}}, nil
}

func getEventSeeds(s *server, vars obj, _ bool) (any, error) {
	e := s.eventOrNil(strVar(vars, "slug"))
	if e == nil {
		return obj{"event": nil}, nil
	}
	var phases []obj
	for _, ph := range e.phases {
		nodes := []obj{}
		for _, sd := range ph.seeds {
			en := sd.player()
			// A later phase's seed is listed once its player is known.
			if en == nil {
				continue
			}
			var source any
			if from, _ := sd.progression(); from != nil {
				source = obj{"originPhaseGroup": obj{"id": from.group.id}}
			}
			nodes = append(nodes, obj{
				"id": sd.id, "seedNum": sd.num, "entrant": obj{"id": en.id},
				"phaseGroup": obj{"id": sd.group.id, "displayIdentifier": sd.group.ident}, "progressionSource": source,
			})
		}
		phases = append(phases, obj{"name": ph.name, "phaseOrder": ph.order, "seeds": obj{"nodes": nodes}})
	}
	return obj{"event": obj{"phases": phases}}, nil
}

func getSetProgressions(s *server, vars obj, _ bool) (any, error) {
	e := s.eventOrNil(strVar(vars, "slug"))
	if e == nil {
		return obj{"event": nil}, nil
	}
	winners, losers := map[*set]int{}, map[*set]int{}
	for _, ph := range e.phases {
		for _, sd := range ph.seeds {
			if from, loser := sd.progression(); from != nil && loser {
				losers[from] = sd.id
			} else if from != nil {
				winners[from] = sd.id
			}
		}
	}
	seedOf := func(m map[*set]int, st *set) any {
		if id, ok := m[st]; ok {
			return obj{"id": id}
		}
		return nil
	}
	sets, info := page(e.listed(), vars, perPage)
	nodes := []obj{}
	for _, st := range sets {
		nodes = append(nodes, obj{"id": st.id(), "winnerProgressionSeed": seedOf(winners, st), "loserProgressionSeed": seedOf(losers, st)})
	}
	return obj{"event": obj{"sets": obj{"pageInfo": info, "nodes": nodes}}}, nil
}

func getByeSets(s *server, vars obj, _ bool) (any, error) {
	g := s.group(intVar(vars, "phaseGroupId"))
	if g == nil {
		return obj{"phaseGroup": nil}, nil
	}
	sets, info := page(g.sets, vars, perPage)
	nodes := []obj{}
	for _, st := range sets {
		var sl []obj
		for _, x := range st.slots {
			kind, id := prereq(x)
			sl = append(sl, obj{"prereqType": kind, "prereqId": id})
		}
		nodes = append(nodes, obj{"id": st.id(), "slots": sl})
	}
	return obj{"phaseGroup": obj{"sets": obj{"pageInfo": info, "nodes": nodes}}}, nil
}

// playable is a set that can be called or reported: its group has started and both players are known.
func playable(st *set) error {
	en := st.entrants()
	if st.num == 0 || st.group.state == notStarted {
		return errors.New("this set's bracket hasn't started")
	}
	if en[0] == nil || en[1] == nil {
		return errors.New("this set doesn't have both of its entrants yet")
	}
	return nil
}

func reportSet(dq bool) op {
	return func(s *server, vars obj, _ bool) (any, error) { return reportBracketSet(s, vars, dq) }
}

func reportBracketSet(s *server, vars obj, dq bool) (any, error) {
	st, _ := s.set(intVar(vars, "setId"))
	if st == nil {
		return nil, errors.New("set not found")
	}
	if err := playable(st); err != nil {
		return nil, err
	}
	if st.state == completed {
		return nil, errors.New("cannot report a set that is already completed: reset it first")
	}
	games := gamesOf(vars)
	winner := intVar(vars, "winnerId")
	if winner == 0 {
		if len(games) > 0 {
			st.games = games
			st.state = inProgress
			if st.startedAt.IsZero() {
				st.startedAt = time.Now()
			}
		}
	} else if err := report(st, winner, games, dq); err != nil {
		return nil, err
	}
	return obj{"reportBracketSet": []obj{{"id": st.id(), "state": st.state}}}, nil
}

func gamesOf(vars obj) []game {
	var games []game
	if list, ok := vars["gameData"].([]any); ok {
		for _, raw := range list {
			g, _ := raw.(obj)
			gm := game{order: intVar(g, "gameNum"), winner: intVar(g, "winnerId"), scores: [2]int{intVar(g, "entrant1Score"), intVar(g, "entrant2Score")}}
			if sels, ok := g["selections"].([]any); ok {
				for _, rawSel := range sels {
					sel, _ := rawSel.(obj)
					gm.selections = append(gm.selections, [2]int{intVar(sel, "entrantId"), intVar(sel, "characterId")})
				}
			}
			games = append(games, gm)
		}
	}
	return games
}

func startSet(s *server, vars obj, _ bool) (any, error) {
	st, _ := s.set(intVar(vars, "setId"))
	if st == nil {
		return nil, errors.New("set not found")
	}
	if err := playable(st); err != nil {
		return nil, err
	}
	if st.state == completed {
		return nil, errors.New("this set is already completed")
	}
	st.state = inProgress
	if st.startedAt.IsZero() {
		st.startedAt = time.Now()
	}
	return obj{"markSetInProgress": obj{"id": st.id(), "state": st.state}}, nil
}

// resetSet refuses, as start.gg does, while a set its players went on to has
// started, unless resetDependentSets, which resets those too.
func resetSet(s *server, vars obj, _ bool) (any, error) {
	st, e := s.set(intVar(vars, "setId"))
	if st == nil {
		return nil, errors.New("set not found")
	}
	started := startedDependents(e, st)
	if len(started) > 0 && vars["resetDependentSets"] != true {
		return nil, fmt.Errorf("resetSet Resetting this set will also reset %d dependent sets. Please pass the argument resetDependentSets: true to this call in order to reset all dependent sets", len(started))
	}
	resetWithDependents(e, st)
	return obj{"resetSet": obj{"id": st.id(), "state": st.state}}, nil
}

func resetWithDependents(e *event, st *set) {
	for _, d := range startedDependents(e, st) {
		resetWithDependents(e, d)
	}
	st.state, st.winner, st.games, st.dq = notStarted, 0, nil, false
	st.group.update()
}

// startedDependents are the started sets a set's winner or loser plays next,
// through any byes in between.
func startedDependents(e *event, st *set) []*set {
	var out []*set
	for _, g := range e.groups() {
		for _, d := range g.sets {
			if d != st && d.state != notStarted && (feeds(d.slots[0], st) || feeds(d.slots[1], st)) {
				out = append(out, d)
			}
		}
	}
	return out
}

func feeds(sl slot, from *set) bool {
	if sl.kind != "set" {
		return false
	}
	if sl.set == from {
		return true
	}
	return sl.set.hasBye() && (feeds(sl.set.slots[0], from) || feeds(sl.set.slots[1], from))
}

func markSetCalled(s *server, vars obj, _ bool) (any, error) {
	st, _ := s.set(intVar(vars, "setId"))
	if st == nil {
		return nil, errors.New("set not found")
	}
	if err := playable(st); err != nil {
		return nil, err
	}
	if st.state == completed {
		return nil, errors.New("this set is already completed")
	}
	st.state = called
	if st.startedAt.IsZero() {
		st.startedAt = time.Now()
	}
	return obj{"markSetCalled": obj{"id": st.id(), "state": st.state}}, nil
}

// updateSetGames replaces a completed set's games, which start.gg allows only
// without changing its winner.
func updateSetGames(s *server, vars obj, _ bool) (any, error) {
	st, _ := s.set(intVar(vars, "setId"))
	if st == nil {
		return nil, errors.New("set not found")
	}
	if st.state != completed {
		return nil, errors.New("only a completed set's games can be updated")
	}
	if st.entrantIndex(intVar(vars, "winnerId")) != st.winner {
		return nil, errors.New("updateBracketSet Set winner cannot be changed with this function. Use resetSet/reportBracketSet mutations instead")
	}
	st.games = gamesOf(vars)
	st.dq = false
	return obj{"updateBracketSet": obj{"id": st.id(), "state": st.state}}, nil
}

func assignStream(s *server, vars obj, _ bool) (any, error) {
	st, e := s.set(intVar(vars, "setId"))
	if st == nil {
		return nil, errors.New("set not found")
	}
	id := intVar(vars, "streamId")
	if id != 0 && s.streamName(e.t, id) == nil {
		return nil, errors.New("stream not found")
	}
	st.stream = id
	if id != 0 {
		e.t.queue[id] = append(slices.DeleteFunc(e.t.queue[id], func(q *set) bool { return q == st }), st)
	}
	return obj{"assignStream": obj{"id": st.id()}}, nil
}

func updateSeeding(s *server, vars obj, _ bool) (any, error) {
	phaseID := intVar(vars, "phaseId")
	for _, t := range s.ts {
		for _, e := range t.events {
			if len(e.phases) == 0 || e.phases[0].id != phaseID {
				continue
			}
			if e.started() {
				return nil, errors.New("seeding can't be changed once the bracket has started")
			}
			mapping, _ := vars["seedMapping"].([]any)
			nums := map[int]int{}
			for _, raw := range mapping {
				m, _ := raw.(obj)
				nums[intVar(m, "seedId")] = intVar(m, "seedNum")
			}
			if len(nums) != len(e.entrants) {
				return nil, fmt.Errorf("strict mode: %d seeds given for %d entrants", len(nums), len(e.entrants))
			}
			order := slices.Clone(e.entrants)
			for _, en := range order {
				if nums[e.seedIDs[en]] < 1 || nums[e.seedIDs[en]] > len(order) {
					return nil, fmt.Errorf("strict mode: no valid seed number for seed %d", e.seedIDs[en])
				}
			}
			slices.SortStableFunc(order, func(a, b *entrant) int { return nums[e.seedIDs[a]] - nums[e.seedIDs[b]] })
			e.entrants = order
			e.lay(s.id)
			return obj{"updatePhaseSeeding": obj{"id": phaseID}}, nil
		}
	}
	return nil, errors.New("phase not found")
}

func needLogin(loggedIn bool) error {
	if !loggedIn {
		return errors.New("you must be logged in")
	}
	return nil
}

func getParticipantRegistration(s *server, vars obj, loggedIn bool) (any, error) {
	p, t := s.participant(intVar(vars, "participantId"))
	if p == nil {
		return obj{"participant": nil}, nil
	}
	var events, info, all []obj
	for _, e := range t.eventsOf(p) {
		events = append(events, obj{"id": e.id, "slug": e.fullSlug()})
		var paid any
		if loggedIn {
			paid = true
		}
		info = append(info, obj{"eventId": e.id, "paid": paid})
	}
	for _, e := range t.events {
		all = append(all, obj{"id": e.id, "slug": e.fullSlug(), "name": e.name})
	}
	return obj{"participant": obj{"id": p.id, "gamerTag": p.tag, "events": events, "eventsInfo": info, "tournament": obj{"events": all}}}, nil
}

func (s *server) setEvents(t *tourney, p *participant, ids []int) error {
	for _, e := range t.events {
		want := slices.Contains(ids, e.id)
		if want == e.has(p) {
			continue
		}
		if e.started() {
			return fmt.Errorf("%s has started: its entrants can't change", e.name)
		}
		if want {
			e.entrants = append(e.entrants, &entrant{id: s.id.new("entrant"), p: p})
		} else {
			e.entrants = slices.DeleteFunc(e.entrants, func(en *entrant) bool { return en.p == p })
		}
		e.lay(s.id)
	}
	return nil
}

func idsVar(vars obj, name string) []int {
	var out []int
	list, _ := vars[name].([]any)
	for i := range list {
		out = append(out, intVar(obj{"x": list[i]}, "x"))
	}
	return out
}

func updateParticipantEvents(s *server, vars obj, loggedIn bool) (any, error) {
	if err := needLogin(loggedIn); err != nil {
		return nil, err
	}
	p, t := s.participant(intVar(vars, "participantId"))
	if p == nil {
		return nil, errors.New("participant not found")
	}
	if err := s.setEvents(t, p, idsVar(vars, "eventIds")); err != nil {
		return nil, err
	}
	var events []obj
	for _, e := range t.eventsOf(p) {
		events = append(events, obj{"id": e.id})
	}
	return obj{"updateParticipantRegistration": obj{"id": p.id, "events": events}}, nil
}

func deleteParticipant(s *server, vars obj, loggedIn bool) (any, error) {
	if err := needLogin(loggedIn); err != nil {
		return nil, err
	}
	p, t := s.participant(intVar(vars, "participantId"))
	if p == nil {
		return nil, errors.New("participant not found")
	}
	if err := s.setEvents(t, p, nil); err != nil {
		return nil, err
	}
	t.people = slices.DeleteFunc(t.people, func(q *participant) bool { return q == p })
	return obj{"deleteParticipant": true}, nil
}

func foundPlayer(p *participant, in bool) obj {
	return obj{"id": p.playerID, "prefix": "", "gamerTag": p.tag, "isInTournament": in, "user": obj{
		"id": p.userID, "slug": fmt.Sprintf("user/%d", p.userID), "images": []obj{}, "location": obj{"city": "Seattle", "state": "WA", "country": "United States"},
	}}
}

// players are everyone the fake knows, once each, by player ID, with whether they are in tournament t.
func (s *server) players(t *tourney) ([]*participant, map[int]bool) {
	var out []*participant
	in := map[int]bool{}
	seen := map[int]bool{}
	for _, other := range s.ts {
		for _, p := range other.people {
			if other == t {
				in[p.playerID] = true
			}
			if !seen[p.playerID] {
				seen[p.playerID] = true
				out = append(out, p)
			}
		}
	}
	return out, in
}

func (s *server) tournamentByID(id int) *tourney {
	for _, t := range s.ts {
		if t.id == id {
			return t
		}
	}
	return nil
}

func searchPlayers(s *server, vars obj, loggedIn bool) (any, error) {
	if err := needLogin(loggedIn); err != nil {
		return nil, err
	}
	all, in := s.players(s.tournamentByID(intVar(vars, "tournamentId")))
	query := strings.ToLower(strVar(vars, "search"))
	nodes := []obj{}
	for _, p := range all {
		if strings.Contains(strings.ToLower(p.tag), query) {
			nodes = append(nodes, foundPlayer(p, in[p.playerID]))
		}
	}
	return obj{"players": obj{"nodes": nodes}}, nil
}

func getPlayers(s *server, vars obj, loggedIn bool) (any, error) {
	if err := needLogin(loggedIn); err != nil {
		return nil, err
	}
	all, in := s.players(s.tournamentByID(intVar(vars, "tournamentId")))
	ids := idsVar(vars, "ids")
	nodes := []obj{}
	for _, p := range all {
		if slices.Contains(ids, p.playerID) {
			nodes = append(nodes, foundPlayer(p, in[p.playerID]))
		}
	}
	return obj{"players": obj{"nodes": nodes}}, nil
}

func registerPlayer(s *server, vars obj, loggedIn bool) (any, error) {
	if err := needLogin(loggedIn); err != nil {
		return nil, err
	}
	t := s.tournamentByID(intVar(vars, "tournamentId"))
	if t == nil {
		return nil, errors.New("tournament not found")
	}
	fields, _ := vars["fields"].(obj)
	player, _ := fields["player"].(obj)
	p := &participant{id: s.id.new("participant"), playerID: intVar(player, "id"), userID: s.id.new("user"), tag: strVar(player, "gamerTag")}
	if p.playerID == 0 {
		p.playerID = s.id.new("player")
	}
	var events []int
	list, _ := fields["events"].([]any)
	for _, raw := range list {
		ev, _ := raw.(obj)
		events = append(events, intVar(ev, "eventId"))
	}
	t.people = append(t.people, p)
	if err := s.setEvents(t, p, events); err != nil {
		t.people = t.people[:len(t.people)-1]
		return nil, err
	}
	return obj{"registerPlayer": obj{"id": nil}}, nil
}

func findParticipants(s *server, vars obj, loggedIn bool) (any, error) {
	t := s.tournamentByID(intVar(vars, "tournamentId"))
	if t == nil {
		return obj{"tournament": nil}, nil
	}
	tag := strings.ToLower(strVar(vars, "gamerTag"))
	nodes := []obj{}
	for _, p := range t.people {
		if strings.ToLower(p.tag) != tag {
			continue
		}
		var events []obj
		for _, e := range t.eventsOf(p) {
			events = append(events, obj{"id": e.id})
		}
		nodes = append(nodes, obj{"id": p.id, "gamerTag": p.tag, "player": obj{"id": p.playerID}, "events": events})
	}
	return obj{"tournament": obj{"participants": obj{"nodes": nodes}}}, nil
}
