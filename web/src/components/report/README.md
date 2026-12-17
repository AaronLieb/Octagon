# Set Reporter

React-based interface for reporting tournament sets with optimized keyboard shortcuts.

## Features

### Set List View
- Lists every open set in Ultimate Singles and the redemption bracket
- Refreshes every 10 seconds while the page is visible, and when it becomes visible again
- Search by player name, arrow keys to navigate, `Enter` to select
- "Ready to Call" lists the sets that haven't started

### Set Reporter View
- Grid showing up to 5 games (best of 3 or best of 5), usable by touch
- "DQ" next to a player's name gives the other player the set. It is only reported on submit, and replaces any games entered
- Color-coded wins (green) and losses (red)
- Refreshes never change a set while its games are being entered. The server refuses
  the report if the set was already reported or its players changed
- The set is in the URL (`?set=<id>`), so reloading reopens it

### Keyboard Shortcuts
- `A` / `J` - Player 1 wins a game
- `D` / `K` - Player 2 wins a game
- `Shift+A` / `Shift+J` / `Q` - Select character for player 1
- `Shift+D` / `Shift+K` / `E` - Select character for player 2
- `Backspace` - Undo the last game
- `Enter` - Submit set (validates Bo3/Bo5)
- `Esc` - Go back

### Character Selection
- Searchable character list with Levenshtein distance sorting
- Selected character becomes default for future games
- Retroactively applies to games without characters

## Components

- `Report.tsx` - Main container
- `useSets.ts` - Loads the sets and keeps them up to date
- `SetList.tsx` - List of reportable sets with filtering
- `SetReporter.tsx` - Set reporting interface
- `CharacterIcon.tsx` - A character's stock icon, from `web/public/characters/<start.gg character ID>.webp`
- `ListSearch.tsx` - Reusable search component

## API Endpoints

- `GET /api/sets?tournament=octagon&includeCompleted=false` - Fetch reportable sets
- `POST /api/sets/report` - Report set with game results
- `GET /api/characters` - Get character list

## Validation

Validates that sets are either:
- Best of 3: 2-0 or 2-1
- Best of 5: 3-0, 3-1, or 3-2

Shows error message if validation fails.
