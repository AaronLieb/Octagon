package startggprod

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
)

// SetEvent adds a participant to one of their tournament's events, or removes them
// from it, and reports whether that changed anything. event is the last part of
// the event's slug, like "redemption-bracket".
//
// start.gg replaces all of a participant's events at once, so this reads their
// events first and changes only the one. It is an error if start.gg's answer
// doesn't match.
func SetEvent(ctx context.Context, participantID int, event string, in bool) (bool, error) {
	resp, err := GetParticipantRegistration(ctx, participantID)
	if err != nil {
		return false, explain(ctx, fmt.Errorf("failed to read the registration: %w", err))
	}
	p := resp.Participant
	if p.Id == 0 {
		return false, explain(ctx, errors.New("start.gg didn't find this player, or the logged-in account isn't an admin of the tournament"))
	}

	eventID := 0
	for _, e := range p.Tournament.Events {
		if path.Base(e.Slug) == event {
			eventID = e.Id
		}
	}
	if eventID == 0 {
		return false, fmt.Errorf("the tournament has no event %q", event)
	}

	var current []int
	for _, e := range p.Events {
		current = append(current, e.Id)
	}
	if slices.Contains(current, eventID) == in {
		return false, nil
	}
	var paid []int
	for _, info := range p.EventsInfo {
		if info.Paid {
			paid = append(paid, info.EventId)
		}
	}

	eventIDs, paidIDs := changeEvents(current, paid, eventID, in)
	if len(eventIDs) == 0 {
		return false, fmt.Errorf("%s would be left in no events: remove them on start.gg instead", p.GamerTag)
	}

	updated, err := UpdateParticipantEvents(ctx, participantID, eventIDs, paidIDs)
	if err != nil {
		return false, explain(ctx, fmt.Errorf("failed to change %s's events: %w", p.GamerTag, err))
	}
	var got []int
	for _, e := range updated.UpdateParticipantRegistration.Events {
		got = append(got, e.Id)
	}
	slices.Sort(got)
	if !slices.Equal(got, eventIDs) {
		return true, fmt.Errorf("start.gg now has %s in events %v instead of %v: check their registration on start.gg", p.GamerTag, got, eventIDs)
	}
	return true, nil
}

// changeEvents returns the sorted event IDs, and paid event IDs, after adding or
// removing one event. As on start.gg's admin page, an added event is marked paid.
func changeEvents(current, paid []int, eventID int, in bool) (eventIDs, paidIDs []int) {
	keep := func(id int) bool { return id != eventID }
	eventIDs = slices.DeleteFunc(slices.Clone(current), func(id int) bool { return !keep(id) })
	paidIDs = slices.DeleteFunc(slices.Clone(paid), func(id int) bool { return !keep(id) || !slices.Contains(current, id) })
	if in {
		eventIDs = append(eventIDs, eventID)
		paidIDs = append(paidIDs, eventID)
	}
	slices.Sort(eventIDs)
	slices.Sort(paidIDs)
	return eventIDs, paidIDs
}

// explain replaces err with ErrNotLoggedIn if that is the cause.
func explain(ctx context.Context, err error) error {
	if _, loginErr := currentUser(ctx); errors.Is(loginErr, ErrNotLoggedIn) {
		return ErrNotLoggedIn
	}
	return err
}
