package startggprod

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// RemoveParticipant takes a participant out of the tournament, and so out of all
// its events, as "Remove attendee" does on start.gg. It reports false if they
// were already gone.
func RemoveParticipant(ctx context.Context, participantID int) (bool, error) {
	// start.gg answers the read below even when logged out, so check first.
	if _, err := currentUser(ctx); err != nil {
		return false, err
	}
	resp, err := GetParticipantRegistration(ctx, participantID)
	if err != nil {
		return false, explain(ctx, fmt.Errorf("failed to read the registration: %w", err))
	}
	if resp.Participant.Id == 0 {
		return false, nil
	}
	// start.gg shows whether each event is paid only to admins.
	for _, info := range resp.Participant.EventsInfo {
		if info.Paid == nil {
			return false, ErrNotAdmin
		}
	}

	if _, err := DeleteParticipant(ctx, participantID); err != nil {
		return false, explain(ctx, fmt.Errorf("start.gg refused to remove them: %w", err))
	}

	// What start.gg answers isn't documented, so check that they're gone.
	after, err := GetParticipantRegistration(ctx, participantID)
	if err != nil && !strings.Contains(strings.ToLower(err.Error()), "not found") {
		return false, fmt.Errorf("couldn't check that they were removed: %w", err)
	}
	if err == nil && after.Participant.Id != 0 {
		return false, errors.New("start.gg didn't remove them: try again, or remove them on start.gg")
	}
	return true, nil
}
