# AGENTS.md

Guidance for AI coding agents working in this repository. Humans should read `README.md` instead.

## Project

Octagon is a tournament management toolkit for **Super Smash Bros. Ultimate** tournaments, built for *The Octagon*, a weekly event in Seattle. It automates the repetitive parts of running a bracket: seeding players by rating, detecting and resolving conflicts, reporting sets, and more.

The project values:

- **UX.** Commands and TUIs save the TO time under pressure. Sensible defaults, clear errors, no surprises.
- **High test coverage.** New features ship with tests. Bug fixes ship with a regression test.
- **Clean, maintainable code.** Small packages with clear boundaries. Idiomatic Go.

## Domain glossary

Use these terms precisely. Agents that conflate them produce broken UX.

- **TO** — Tournament Organizer. The primary user of this tool.
- **SSBU** — Super Smash Bros. Ultimate (the game).
- **Set** — a match between two entrants, typically best-of-3 or best-of-5 games.
- **Game** — a single round inside a set.
- **Event** — a competition within a tournament (e.g. Ultimate Singles, Redemption Bracket).
- **Bracket** — the tournament structure; Octagon uses double-elimination by default.
- **Entrant** — a registered participant (one player in singles, a team in doubles).
- **Seed / seeding** — initial bracket placement based on player strength. Good seeding prevents top players from meeting early.
- **Conflict** — two players who should not be placed near each other in seeding (e.g. same crew, same region, personal history).
- **Pool** — a round-robin or mini-bracket group in the first phase of a multi-phase tournament.
- **DQ** — disqualification, usually for no-show.
- **Redemption bracket** — a secondary bracket for players eliminated early.
- **PR** — Power Ranking. **Not** "pull request" in this codebase. When an agent output could be ambiguous, prefer "power ranking" or "pull request" explicitly.
- **start.gg** — tournament hosting backend (GraphQL API, dev endpoint).
- **SchuStats** — external Elo-style rating service for SSBU players, read via Firebase.

## Repository map

```
AGENTS.md                    this file
README.md                    human-facing docs
main.go                      CLI entry point (binary name: octagon)
cmd/                         CLI subcommands (urfave/cli/v3)
  root.go                    registers all subcommands
  attendees/                 list attendees; `add` is broken and logs a warning
  awards/                    download many Octagons, then report awards from them
  bracket/                   print, seed, and list seeds
  cache/                     inspect, populate, clear local cache
  login/                     log in to start.gg's website (macOS window, swiftc) for startgg/prod
  conflicts/                 create/list manual conflicts and set requests
  rating/                    player rating lookups + per-player rating biases
  internal/cliutil/          shared y/N prompt and duration parsing
  report/                    interactive set reporting (bubbletea TUI)
  stream/                    the stream watcher: `watch` reports from OBS, `test` runs it on a recording, `setup` makes OBS's replay scene
startgg/                     start.gg GraphQL client (genqlient) — dev API, in use
  startggtest/               fake start.gg client for tests
  prod/                      start.gg website API (login-cookie auth): changes registrations
brackets/                    bracket data models and round logic (pure, stdlib only)
conflicts/                   conflict-checking algorithm, parallel Monte Carlo scorer
seeding/                     seeding algorithm (ratings + conflicts)
tournament/                  set fetching + reporting wrapper around startgg
ratings/                     SchuStats ratings via Firebase Realtime DB
awards/                      statistics over many Octagons for an awards ceremony
results/                     where each player stands in a bracket, live: place, SPR, record, losses
payments/                    who is checked in to a tournament, how they paid, and notes on them
hud/                         reads SSBU's HUD from a frame: percent, stocks, and fighters' names on the VS screen, with small embedded networks
watcher/                     follows games from HUD reads (Tracker), reports the stream's set (Session) through api/
obs/                         OBS WebSocket: source screenshots, replay buffer, playing clips
cache/                       Badger v4 key-value cache (singleton global db)
players/                     everyone who has entered an Octagon, with their old tags (aliases); lasts, unlike cache/
played/                      which characters each player has played, recent ones weighted more; tells the watcher who is on which side
characters/                  SSBU character metadata + fuzzy name lookup
config/                      env loading + aliases.json + bias.json
api/                         HTTP API entry point — consumed by web/
  server/                    gin router and handlers
web/                         React 19 + TypeScript frontend (pages in src/components; stream/ is the Stream page)
tools/                       standalone Python utilities (unrelated to go build)
  hud/                       trains hud/'s networks from VODs: see its README
  obs/                       draws the replay scene's plate and stinger (replay_assets.py) into obs/assets
```

## Setup

Required Go version: **1.27.5** (see `go.mod`). Older `go` commands download it automatically. Keep Go and dependencies up to date.

### Configuration

Config is loaded in this order (first hit wins):

1. `~/.config/octagon/octagonrc`
2. `./.env` (in the current working directory)

If neither exists, the command fatals.

Required and optional environment variables:

```dotenv
# start.gg — required for any tournament operation
STARTGG_API_KEY=

# Firebase (SchuStats ratings) — required for rating/seeding flows
FIREBASE_API_KEY=
FIREBASE_DATABASE_URL=

# Optional
DEBUG=1    # debug-level logging from charmbracelet/log
PORT=8080  # api/ HTTP server port

# Stream watcher (`octagon stream watch`), on the stream PC
OCTAGON_API=https://user:pass@octagon.beer  # default http://localhost:8080 (and with --local); never log it
OBS_WS_ADDR=localhost:4455                  # the default
OBS_WS_PASS=                                # OBS's WebSocket server password, if set
```

Additional Firebase vars (`FIREBASE_AUTH_DOMAIN`, `FIREBASE_PROJECT_ID`, `FIREBASE_STORAGE_BUCKET`, `FIREBASE_MESSAGING_SENDER_ID`, `FIREBASE_APP_ID`, `FIREBASE_MEASUREMENT_ID`) may appear in `.env` for the web frontend but are not read by Go code.

Never commit `.env` or `octagonrc`. `.env` is gitignored.

## Build, run, test

```bash
# Build the CLI binary
go build

# Install to $GOPATH/bin so `octagon` runs from anywhere
go build && go install

# Run without installing
go run . <subcommand> [flags]

# Run with debug logs
DEBUG=1 go run . <subcommand>

# Run all tests
go test ./...

# Run tests for a single package
go test ./conflicts/...

# Run a single test by name
go test ./conflicts/ -run TestScorer

# Start the dev HTTP API (feeds web/)
./start-dev.sh
```

Always run `go test ./...` before declaring a task complete.

## Code style

- Format with `gofmt`/`goimports`. No exceptions.
- Package comments on every package. Existing pattern: `// Package foo does X` or `/* Package foo does X */`.
- Error wrapping: `fmt.Errorf("context: %w", err)`. Always include actionable context.
- Logging: **`github.com/charmbracelet/log`** exclusively. Use structured fields: `log.Debug("fetching", "url", u)`. Do not introduce `fmt.Println` or the standard `log` package. Commands may print their results to stdout.
- External clients (start.gg, Firebase) use a `sync.Once` singleton with a `GetClient(ctx)` or `Client()` constructor, reading credentials from env at init. Follow this pattern for new backends.
- Prefer small files focused on one responsibility. `conflicts/` is the reference for splitting: models, checker, scorer, io, cache, printer.
- There is **no service-layer abstraction** between backends and consumers. Both `cmd/*` and `api/` import `startgg`, `tournament`, `seeding`, `conflicts` directly. `tournament/` is the closest thing to a service wrapper; follow it when adding new cross-cutting flows.

## Testing conventions

- Table-driven tests are the norm. See `conflicts/scorer_test.go` and `brackets/bracket_test.go` for the pattern.
- Tests live next to the code they test: `foo.go` paired with `foo_test.go`.
- Never call a real service from a test. For start.gg, use `startggtest.Install(t, handlers)`, which answers GraphQL operations with canned JSON and records the calls. For ratings, put them in the cache so that Firebase is never contacted.
- Isolate global state: `t.Setenv("HOME", t.TempDir())` for anything that reads or writes the config directory, and `cache.OpenInMemory()` for the cache. Tests that use these or `startggtest` must not run in parallel.
- `web/` uses React Testing Library + Jest via `react-scripts test`.
- New feature → add tests. Bug fix → add a regression test that fails without your fix.

## UX conventions for CLI and TUI work

- Subcommand names are verbs or short nouns: `attendees`, `report`, `bracket`, `conflicts`.
- Every subcommand provides `-h` / `--help` output via urfave/cli. Keep `Usage` strings short and action-oriented.
- Flags have both long and short forms where reasonable; short forms must not collide within a command.
- Defaults target *The Octagon* specifically: `--tournament=octagon`, `--event=<Ultimate Singles>`. Overridable.
- Destructive operations (cache clear, bracket reset) confirm before acting or require an explicit flag.
- TUIs use **bubbletea + bubbles + lipgloss**. Existing TUI: `octagon report`. Keybindings: `q`/`Ctrl+C` quits, `Esc` goes back, `Enter` submits/selects, `Tab` moves between fields. `cmd/report/model.go` is the reference state-machine implementation.
- Errors shown to the user are phrased for the TO, not the developer. Surface what to do next, not just what broke.

## Caching

- Backed by **Badger v4** at `/tmp/octagon-cache`. Ephemeral — wiped on system reboot.
- Default TTL is 90 days. Use `cache.Set` / `cache.Get` from `cache/`.
- Ratings are refreshed after 24 hours (`maxAge` in `ratings/cache.go`). Older ones are only used if Firebase can't be reached.
- Cache anything slow and deterministic (tournament metadata, player data). Do not cache anything with per-request auth state or PII beyond public tournament data.
- `octagon cache clear` drops the whole cache. It doesn't touch the player list, `players.json` in the config directory (`players/`), which `octagon cache populate` fills from every Octagon on start.gg and the attendees list updates whenever it loads an Octagon.

## External backends

### start.gg

- GraphQL via **Khan/genqlient**. Dev API at `https://api.start.gg/gql/alpha`, Bearer auth via `STARTGG_API_KEY`. start.gg answers a bad key with a bare 401; the client turns it into `startgg.ErrBadKey`, which says where the key is read from.
- `startgg/prod/` (package `startggprod`) talks to the website's API at `https://www.start.gg/api/-/gql`, the only way to change which events a player is in. It authenticates with a TO's login cookies, saved by `octagon login` in `startgg-session.json` in the config directory (mode 0600, written with `config.WriteJSONPrivate`). Never log, return or commit the cookie: `GET /api/startgg/session` reports only who is logged in.
- Its public schema hides admin fields; the ones used are hand-written in `startgg/prod/admin.graphql`, copied from start.gg's own admin pages. Run `go tool genqlient` inside `startgg/prod/`. Its `ID` binds to `int`, unlike the dev client.
- Starting a bracket without calling a set is only possible through the website's REST API: `POST /api/-/rest/phase_group/{id}/start` (`startggprod.StartPhaseGroup`). Never send `publishBrackets` with it.
- Adding a player is the admin mutation `registerPlayer` (`startggprod.Register`), with the player's ID or, for someone without a start.gg account, only a tag. It requires a pass (`passTypeId`, from the tournament's registration option of type `tournament`), `venueFeePaid` and `paid` on each event. It answers without the new participant's ID, so `Register` finds them through the website API, which shows them within seconds; the dev API took over 10.
- start.gg won't remove a participant from a bracket with reported sets: the bracket has to be reset first. The website resets a phase group with `POST /api/-/rest/phase_group/{id}/restart` (not used by Octagon): its sets go, and preview sets come back within a minute. Once, it answered 200 without taking, so read the state back after it. The admin page finds players with `players(query: {filter: {searchField}})`, which ranks by name alone.
- A participant's `gamerTag` is the tag they registered under, kept as it was; `player.gamerTag` is their tag now, even on old brackets. Aliases come from the difference.
- Removing a player from a tournament is the admin mutation `deleteParticipant` (`startggprod.RemoveParticipant`). Its answer isn't documented, so the participant is read back to confirm.
- `updateParticipantRegistration` replaces all of a participant's events at once. Always go through `startggprod.SetEvent`, which reads them first and changes one. In tests, use `startggtest.InstallProd`.
- The website API answers reads even with an expired or missing login, as if logged out: `currentUser` is null and admin-only fields (like `eventsInfo.paid`) are null. Check `currentUser` before acting, and treat a null admin field as "not an admin", never as false.
- `GET /api/startgg/session` asks start.gg whether the login still works, at most once a minute (`sessionTTL`), and reports `expired`. Clear that memo when start.gg refuses the login.
- `startgg.ID` is `type ID any` (binds GraphQL `ID` to `interface{}`). The same ID may be a `float64` (from JSON), an `int`, or a `string`, so compare IDs with `startgg.ToString`, never `==`.
- To change a query, edit `startgg/genqlient.graphql` and run `go tool genqlient` inside `startgg/`. Never edit `generated.go` by hand.
- `startgg/schema.graphql` is start.gg's public schema, printed from an introspection query. If a field start.gg documents is missing from it, download it again rather than working around it.
- start.gg allows 80 requests a minute for a key, and answers more with HTTP 429 and `{"data":null}` (it did on 2026-12-29, when a TO called 8 sets and started a bracket within 2 minutes, on top of the pages' polling: the report page lost its bracket to the errors). So the shared client queues every request (`startgg/limit.go`): at most 72 a minute (`limit`), of which page refreshes may take 56 (`background`), the rest kept for what changes something; the API marks every request that isn't a GET `startgg.Urgent`, which goes first. A 429 anyway holds every request for 15 s, doubling to a minute, then sends the refused one again (it did nothing, so a mutation is safe to send again). One that can't go within 90 s fails with `startgg.ErrBusy`, which the API answers as a 503 with `busy`. `startgg.Busy()` says requests are being held; `STARTGG_LIMIT=20` lowers the limit, to see the queue at work without coming near start.gg's.
- A query's fields count towards start.gg's limit of 1000 objects a request, scalars included, so adding fields to a 100-set page can break it on a big bracket. Measure on a big Octagon before adding any: #100 (74 players, two pools and a Top 16, 179 sets) is the biggest. start.gg's answer includes `extensions.queryComplexity`, the count. The report page's `GetReportableSets` was refused at 100 a page (1002) and now asks for 60; `GetResultSets` asks for 50. `startgg/pagesize_test.go` holds them to it.
- start.gg returns sets in call order, which isn't the order they were played: a losers set can come before the winners set its player lost.
- Stream sets: `reportBracketSet` without a winner saves a set's games so far (`tournament.SaveProgress`), replacing the ones saved before, and leaves the set in progress. An empty game list is ignored, so 0 - 0 is saved as one game with no winner. `assignStream` with stream `0` takes a set off stream.
- Each stream has a queue (`streamQueue`, `tournament.StreamQueues`): its sets in the order they were put on it, which stay in their place once started. There's no mutation to reorder it. The Stream page and the watcher order a stream's sets with `tournament.StreamOrder`: in progress, then called, then queue order.
- start.gg's `Set.bestOf` isn't set by the TOs, so it isn't used. The watcher takes every set to be a best of 5; one played as a best of 3 is finished from the Stream page's ⋯ menu (`POST /api/stream/finish`), which reports the games saved on start.gg.
- A game's `entrant1Score`/`entrant2Score` are the stocks each player had left (the loser 0). The API sends them as `p1Stocks`/`p2Stocks`, and the report page keeps the ones it loads, so saving games again doesn't wipe them. It loads a set's saved games when it opens one, reported sets included, so a reported set's winners and characters can be edited.
- A set in progress has no `displayScore`. The Stream page reads the saved games of the set on stream (`GetSetGames`, kept 15 s, `streamTTL`); adding `slots.standing` to `GetReportableSets` would take a page over start.gg's limit. `setsHandler.changed()` clears every memo after a change to a set.

### Firebase (SchuStats ratings)

- Read-only lookup of player ratings. Requires `FIREBASE_API_KEY` and `FIREBASE_DATABASE_URL`.
- Used by `ratings/` and consumed by `seeding/`.

## Commit and PR conventions

Conventional commits only. Types used in this repo:

```
feat:     new feature
fix:      bug fix
perf:     performance improvement
refactor: code change that neither fixes a bug nor adds a feature
docs:     documentation only
test:     test-only change
chore:    tooling, deps, non-code
style:    formatting, whitespace, no logic change
```

Examples:

```
feat: 'conflict remove' subcommand
fix: increase pageSize in getParticipants to prevent missing players
perf: cached getTournament responses
```

- Keep PRs small and scoped to one concern.
- Update the relevant `AGENTS.md` in the same PR as behavior changes that affect agent context.
- Commit features and fixes as they are completed, not at the end of a session. One logical change per commit. Agents should run `git commit` after verifying a change works, without waiting to be asked.
- Do not push commits unless the user explicitly asks. Committing is always safe; pushing isn't.
- Do not force-push to `main`.

## Gotchas

### start.gg

- Use the `startgg.All*` functions in `startgg/paginate.go` for lists. The generated query functions return a single page of at most 100 rows.
- Before a bracket starts, set IDs are strings like `preview_123`. `tournament.FetchReportableSets` skips those sets.
- With pools, each reportable set has a `pool` ("Pool 1", "Top 16"; empty for one bracket), and the report page offers a filter to show one pool, for a TO running it. The Top 16's sets keep `preview_` IDs until it is started, so once they have players the page offers to start it: `POST /api/brackets/start` with `phase`. Without `phase` it only starts an event that hasn't started, so a second TO's late click on "Start bracket" can't start the Top 16.
- Side brackets are every event of a tournament other than singles and redemption (#194's "6pm - Dubois Spacies Side Bracket", single elimination). `tournament.SideEvents` lists them (`GetTournamentEvents`, kept a minute, `sideTTL`, as a TO can add one during the night), and `GET /api/sets` fetches their sets and brackets with the other two: each set carries its `event` and, in a side bracket, `sideBracket`, its name, which the report and stream pages tag it with. If the list fails, singles and redemption still show, with a warning. Each side bracket costs a request per refresh, against start.gg's 80 a minute. Single elimination's rounds are "Round 1", "Quarter-Final", "Semi-Final" and "Final" (R1, QF, SF, F); the bracket view draws it as winners alone, without a Winners heading. A player is added to or taken out of a side bracket from their ⋯ menu on the attendees page, through `PUT /api/attendees/event` like redemption's switch; the menu ("Add to…" or "Take out of…") is the only place that says which they're in.
- A set on a stream's queue that isn't called yet (ready, not called or started) has the same stream marks as one being played, in grey: the lists' stream tag, and the bracket's LIVE, which beside a Call button is only its dot (the button covers the card's right side, so its marks move left of it). The stream's colour and the red LIVE are only for sets called or in progress.
- A set opened on the report page can be called from its header ("Call") while it's ready and hasn't been, as from the lists; it's offered from the set as the lists now have it, not as it was when opened, so once called it goes.
- In an event with more than one phase, `tournament.FetchSeeds` also reads exactly which earlier set each later slot takes its player from, and the bracket view uses it over its guesses (by seed, below) wherever start.gg has it: a pool set's `winnerProgressionSeed` and `loserProgressionSeed` (`GetSetProgressions`) are the Top 16 seeds its players become, and the Top 16's bye sets, which no other query lists, hold those seeds (`GetByeSets`, `showByes`: filtered, so possibly stale, but only the bracket's shape is read from it). Only sets of a seed and a bye count as byes: the Top 16's first winners sets hold seeds too, but the sets after them take their players. Bye sets get new IDs when the Top 16 starts, so seeds that name a bye not in the bracket are read again, at most every 10 s (`Seeds.Stale`, `staleSeedsAge`). Each slot then has `fromSet` and `fromLoser`. On #200 each of the Top 16's first losers sets takes one pool's losers set winner and the other pool's last-winners-round loser; guessed, half were wrong. That's about 3 more requests a minute per event with pools, none for one bracket.
- The report page offers to start a bracket that is laid out but not started. Redemption is only offered with at least 4 entrants (`tournament.MinRedemptionEntrants`), as with fewer it usually isn't run.
- After a bracket is started, start.gg takes up to a minute to make its sets; until then the event is `ACTIVE` with no sets, through every API. `GET /api/sets` reports such events in `building`. Later changes (reports, calls) show up within a second, despite the `max-age=60` header start.gg sends.
- Never filter sets in a start.gg query (`filters: {state, hideEmpty, showByes}`). Filtered queries are answered from data that can be seconds to half a minute old, so a set that just became ready was missing. Fetch every set and filter in Go, as `tournament.FetchEventSets` does.
- start.gg answers an unknown slug with `null` and no error. `GetTournamentSlug` turns that into an error; other queries return empty results.
- `cmd/attendees add` does not work (the dev API does not permit it) and is explicitly stubbed with a warning. Moving registered players between events works through `startgg/prod`.

### API server

- The API has no authentication of its own. In production Caddy adds it, so the API port must not be reachable from the internet.
- `octagon awards download` saves each finished Octagon to `awards/octagon-<n>.json` in the config directory, one request a second, and skips ones already saved. It looks Octagons up by short slug (`octagon-104`), because recreated tournaments have a different full slug. start.gg's lookup prefers a tournament whose full slug matches, so an empty placeholder left by recreating an Octagon is found first: then `octagon-104-1` to `-3` are tried, and the one with the short slug is taken. Octagons without finished brackets aren't saved, so a rerun tries them again. Events count if they are finished Ultimate singles brackets named for singles or redemption.
- `GET /api/results` works out placements itself (`results/`), so that players still in have one: the worst they can finish. Players knocked out in the same losers round tie, behind everyone knocked out later; start.gg leaves out sets with a bye, so this matches its standings. SPR counts groups of tied placements (1, 2, 3, 4, 5, 7, 9, 13…) between seed and placement, and is only final once a player is out or has won. An event with phases (like #100: pools, then a top bracket) places each player by the last phase they reached, behind everyone in later phases, and only counts their losses in it. A top bracket can start players in losers, so any losers loss knocks a player out, and so does losing grand finals after coming from losers. start.gg leaves sets with a bye out of its list, including the Top 16's own sets that take its losers-side players, so slots fed by a set it doesn't list count as places too. In losers, those sets take the first winners round's losers (`bracket.dropsTo`). A pool player whose loss can't knock them out of the pools is placed at worst last in the next phase.
- Conflicts are identified by `Conflict.Key()`, a hash of their contents. It is computed on read and not stored in `conflicts.json`.
- `GET /api/sets` shares start.gg responses between clients for 5 seconds (`memo` in `api/server`), because every open report page polls it and start.gg allows 80 requests a minute. The memo keeps each key's last good value, even past a clear, and returns it for up to 3 minutes (`maxStale`) when start.gg fails or a GET has waited 5 s in all for it (`patience`, shared by every memo one request reads), so pages keep what they show instead of an error. `GET /api/sets` then says `fetchedAt` (once over 15 s old), which the page's freshness shows, and `busy` while start.gg's queue holds requests: the report page says so above the lists, and a Call button shows a spinner and "Calling…" until start.gg has the set started, or "Queued" while busy, in the lists, the bracket and the reporter (`report/calling.tsx`). A set moves to in progress only once called, and isn't called twice. Pages with and without completed sets share one answer. A bracket with pools takes about 4 requests per refresh (3 pages of singles, 1 of redemption), so about 48 a minute however many TOs have the page open. Clear it after anything that changes a set.
- Never report a set from what a client last saw. `POST /api/sets/report` refetches the set and refuses if it is already completed (unless `replace` is set) or its entrants changed.
- Check-ins, payments and notes are in `payments.json` in the config directory, keyed by full tournament slug and player ID. Never key them by a short slug: `octagon` is a different tournament every week. The payout rules are in `web/src/utils/payout.ts`.
- Every page opened again, as when switching tabs, shows what it last loaded at once, as old as it is, while it loads the latest: `usePolling` and the pages that load their own data (conflicts, the seeding check) keep it in `utils/lastSeen.ts` by API path, for as long as the browser tab is open, and the seeding page keeps its seeds, changes by hand too, and the event chosen. Tests start with it empty (`setupTests.ts`).
- Web pages that must stay current load their data with `usePolling`. They show how old it is with `Freshness` (`common/Freshness.tsx`), which turns amber when a refresh fails or the data is over 30 seconds old. On the report page, sets running over 25 minutes (`LONG_SET_MS`) are flagged amber.
- Web colours each mean one thing, named in `web/src/index.css`: `--accent` (violet) for what to act on or what is chosen, `--ok` paid/won/done, `--warn` needs attention, `--danger` errors and removing, `--redemption`, `--stream`, and `--live`, the bracket's red LIVE dot. Text on a bright fill is `--on-accent`. Use the variables, not colour codes.
- The report page draws the whole bracket under its lists (`web/src/components/report/bracket/`). It comes from `GET /api/sets?bracket=true`, from the sets fetched for the lists, so it costs no extra set requests; seeds are one `GetEventSeeds` a minute (`seedsTTL`). Pools are bands of one bracket, boxed and named, and the next phase carries on to their right. A pool's last sets go in bracket order (1, 8, 4, 5), and each Top 16 set sits between the two pool sets its players leave from (those whose pool sets aren't known spread evenly, and any two in a column that would overlap are pushed apart: on #200 they overlapped): on losers, through the unlisted byes, the winners of a pool's last losers sets, and the losers of its last winners sets that no listed losers set takes (#200). A Top 16's seeds don't exist on start.gg until the pools are done, so until then its first sets are joined to the pools by halves: start.gg snakes its seeds, so the top half comes from Pool 1. Its slots name their seeds by ID even then, and the IDs run Pool 1, Pool 2, Pool 1… best first (checked on #100), so hovering over a set predicts who will be there. Its losers side starts with sets of a player and a bye, which start.gg doesn't list: they hold the next seeds in bracket order, the worse of each pair first (#100: 16, 9, 13, 12, 15, 10, 14, 11). start.gg names the round after them "Losers Round 1", so `tournament.roundLabels` counts the missing round, but only when every winners set's loser goes to a listed set: left-out sets that hold first-round losers with a bye are an ordinary losers round 1 (#191's redemption). It also numbers the rounds of a phase with pools: start.gg names a pool's last winners round "Winners Quarter-Final", like the Top 16's first. Losers sets, in pools or not, also take players through unlisted byes (#193, four players: both first-round losers): the losers of winners sets no listed set takes, each losers round the next winners round's, in ID order and then in reverse, alternately (all 32 on #100). When a winners round's losers go through byes for more than one round, as with 13 players (#193: each first-round loser gets a bye, then they meet in pairs, and LR2 takes those pairs that are byes too), the byes, in order down the losers bracket, take that round's losers in ID order. Grand finals' loser goes to the reset, not a bye. Grand finals reset is drawn only once it's played (`withoutUnplayedReset`). Scores come from `displayScore`, which has sponsor prefixes: the bracket shows tags only.
- The tournament selector at the top of every page names the tournament, its night and its slug from `GET /api/tournament` (kept 10 minutes, `tournamentTTL`), and remembers the last 5 in localStorage (`recent-tournaments`). Its menu links to the tournament's start.gg page, by its own slug (`octagon-194`, not this week's `octagon`), once start.gg has found it. The date is on the tournament's own time zone.
- Notices of what just happened (a call or report that failed, a set reported, seeds published, a player added or removed, a conflict saved) go to the notification hub (`common/NotificationHub.tsx`, mounted once in `App.tsx`), never inline: `notify(tone, text)` from `utils/notifications.ts`, tone `ok`, `error`, `warn` or `info`. Each pops up in the bottom right of the tab that raised it and goes by itself (5 s, 9 s for errors and warnings) unless hovered, or clicked, which keeps it until closed; the bell lists every one, with a count of new ones. They're kept in the browser's local storage (`notifications`, the newest 100, for a day), never on the server, so every tab of the site in that browser shares them and sees another's (by the `storage` event) without it popping up. What stays true until something changes stays on the page: load errors and "may be out of date", start.gg busy, a bracket setting up, the Stream page's "Needs you", a set no longer open, a score that isn't valid yet, a failed search. Tests read the store (`latestNotice()`), which `setupTests.ts` empties before each. The hub's tones are a `data-tone` attribute, as the class `error` is styled site-wide.
- Rarely used actions, such as removing a player or deleting a conflict, go in a ⋯ menu (`web/src/components/common/MoreMenu.tsx`), not a button on every row.
- Times cross the API in RFC 3339 with an offset. The server and the TO are not in the same time zone.

### Config and cache

- Read and write files in the config directory with `config.ReadJSON` and `config.WriteJSON`. If a file can't be parsed, return the error; never treat it as empty and save over it.

- `config.Load()` fatals if neither `~/.config/octagon/octagonrc` nor `./.env` is present.
- `api/main.go` bypasses `config.Load()` and calls `godotenv.Load()` directly. Changes to config loading must update both call sites.
- Cache is in `/tmp/octagon-cache` with a 90-day TTL. Wiped on system reboot. Do not rely on long-term persistence.
- `cache.Open()` must run before any other package calls `cache.Set`/`Get`, or they nil-deref. `main.go` and `api/main.go` do this.

### Workflow dependencies

- `octagon conflicts create` and `octagon rating bias add` match names, old tags included, against the player list (`players.Find`). Run `octagon cache populate` once first, or names won't resolve.
- `GET /api/players/search` lists players to add: ones who have been to an Octagon first (from `players.json`), then start.gg's search, sorted Washington, Oregon, Vancouver (Canada), then everyone else. One character is enough (there is a player called 1), and an exact tag or old tag comes first. start.gg is asked for 100 and the best 25 are shown. Searching works without the start.gg login for past Octagon players; `POST /api/attendees` needs it, and refuses events that have started and players already registered.
- Seeding avoids recent matchups (`seeding.RecentMatchups`): a pair gets a conflict if they played each other the last time both were in one of the recent brackets (`conflicts.MatchupConflicts`). Singles looks at the last 3 Octagons' singles; redemption at tonight's singles and the last redemption run, up to 3 Octagons back. Past Octagons are found by number from the slug (`octagon-<n>`), trying `octagon-<n>-1` to `-3` for recreated ones, named "Octagon #<n>". Non-standard slugs get no history.
- Some Octagons (#100, #200) split the bracket into pools: a first phase with two phase groups, then a Top 16. start.gg snakes the phase's seeds through the pools (1, 4, 5, 8… in pool 1; 2, 3, 6, 7… in pool 2: `brackets.PoolOf`). Seeding reads the pool count (`seeding.Pools`) and checks conflicts in `brackets.CreatePools`, where players in different pools never meet.
- Conflict priority is signed: `1..3` = conflict (avoid pairing), `-1..-3` = set request (prefer pairing). Same field, sign flips semantics.
- A conflict can list any number of players: it is broken when any two of them meet. Unresolved, it names only the players who meet (`conflicts.ListUnresolved`), not the rest of the group, who may not be entered. A set request is always between two. The web page calls them "Keep apart" and "Must play".
- Seeding ignores conflicts with fewer than two entrants, and set requests with anyone who isn't entered (`forPlayers` in `conflicts/`).
- The seeding page opens with a check of the event (`GET /api/seed/preflight`, `SeedPreflight.tsx`): entered and checked in, players with no rating (seeded as 0), players not checked in (flagged, still seeded), the saved conflicts and set requests that apply tonight (`conflicts.ForPlayers`, not recent matchups, which would cost a request per past bracket) and the biases of players entered. It stays above the seeds once they're generated, and is read again after each generation.
- Once published, the seeding page's Publish button reads "✓ Published", with how many seeds and since when beside it, until a seed is moved (start.gg then has another order); it still publishes again. It's kept with the seeds, through a tab switch.
- The seeding page can be reordered by hand. Each change is checked with `POST /api/seed/check` (`seeding.Check`), against the same conflicts as `seeding.Generate`: saved ones are read every time, and recent matchups from start.gg are kept a minute.
- A player has at most one rating bias: `config.SaveBias` replaces the last one. A bias is in SPR's placement groups (`brackets.PlacementGroup`), not a multiplier: +1 seeds a 9th seed 7th. It needs everyone's ratings, so seeding applies it (`seeding.applyBiases`), not `ratings.Get`, which returns ratings as they are.

### Firebase and ratings

- Firebase auth is API-key-only (`option.WithAPIKey`), no service-account JSON. `FIREBASE_API_KEY` and `FIREBASE_DATABASE_URL` are both required for any rating or seeding flow.
- Seeding continues with a 0 rating for players whose rating can't be fetched, and names them in a warning. If seed quality drops mysteriously, look for it.

### Stream watcher

- `octagon stream watch` runs on the stream PC. It screenshots the game source in OBS (no overlay on it) 5 times a second at 960 wide, reads each side's percent and stocks (`hud.Reader`), and turns them into games (`watcher.Tracker`). It reports through the Octagon API (`OCTAGON_API`, with the Caddy login in the URL), as the report page does, never straight to start.gg: each game is saved as progress, with the stocks its winner had left and any characters a TO saved, and the set is reported once someone has won 3 games. Its set is the first on its stream, from `GET /api/stream`.
- Accuracy comes first: a wrong report is worse than none. A game counts only from a clean start (both at 0% with equal stocks), and is won on a last KO (the loser's stocks read 0, or the loser was on their last stock and their percent or stocks vanished at least a second before the winner's) or on time. Whether a percent is up is the reader's `ShownSure`, not how sure it is of the digits: a clear percent over a busy background can be up for sure, its digits not (SS203 3:48, Greninja's 123% after the last KO), and timed by the digits the winner's panel looked gone with the loser's. Anything else (a quit, a disconnect, or a game under 75 s, which players reset by taking their own stocks) is `Unclear`: the watcher waits on that game, and the Stream page asks a TO to report it by hand or cancel it, as one replayed (`POST /api/stream/watchers/replayed`, heard with the watcher's next status). Then it carries on. At each game start it reads the set's saved games and takes on any a TO saved, unless its own score isn't saved yet. A button check (players trying their controllers before a set by taking their own stocks) is dropped without asking: a set's first game, under 90 s, in which more than half of the stocks lost were lost at 0% (`Event.ButtonCheck`, `buttonCheck`). After game 1 the same game counts as usual. Don't loosen these rules without running `octagon stream test` over a whole VOD.
- On time (`--timer`, 7 minutes by default): when the clock runs out, more stocks wins, then the lower percent, as The Octagon's ruleset says; sudden death (both at 300%) doesn't count. The watcher doesn't read the clock: it starts 2.3 s after the watcher sees the game start (`clockDelay`, measured on the VOD), so a game counts as timed out only if the HUD went within a few seconds of then, both players together, read in full until the end. A pause moves the clock, so a timeout after one is `Unclear`, as is a tie or a KO just before the end, whose stock icon hasn't gone yet. The VOD has no timeouts, so these rules are only tested on made-up games.
- Characters come from the VS screen before each game, which names both fighters at the top for about 2 s, a long name on two lines (`hud/names.go`, matched to start.gg characters by `characters.FromScreen`). A frame counts only if both sides read as fighters or Miis, so the character select screen's names don't, and a fighter needs 3 frames and twice the votes of any other. Some costumes have names of their own (the Koopalings are Bowser Jr., Alex, Zombie and Enderman are Steve, Alph is Olimar). ROY is both a Koopaling and Fire Emblem's Roy: it's taken to be Fire Emblem's. Miis at The Octagon are named for their specials, four digits from 1 to 4 (`characters.IsMii`), which don't say which kind of Mii: they're taken to be Mii Brawlers. The watcher's status carries the characters, and the Stream page draws stocks as their stock icons.
- The icon of a lost stock goes when the player respawns at 0%, not at the KO. The percent goes at the KO itself, so it tells when a stock was lost without waiting for the icon. So a stock counts as lost only once the player has respawned (`Tracker.respawned`): their percent reads 0 or hidden, or vanished within 8 s. The stock icons get misread too: on SS203 at 1:33:02 they read one fewer for a second at a steady 38%. Little hides a percent: smoke at high percents, shaking when hit, a background that blends with it. A KO'd player's stock icon can stay up for 5 to 7 s after their percent goes, through GAME!. When the reader misses a clear percent, as it did Zelda's 31.0% beside her series' emblem (Scrims Showdown 203 at 49:44, a game she won), retrain it: no rule over the reads tells a misread from a KO. The percent network is trained on the whole VOD, every reported game right; `go test ./hud` checks it on that Zelda crop. At a last KO there is no respawn: the loser's percent and icons go during GAME!, though their panel stays.
- Which side each player is on comes from the characters on the VS screen and what each has played (`played/`, in `played.json` in the config directory: a weight per player and character, halved every 180 days). The API imports the Octagons `octagon awards download` saved at start-up, counting each set once, and adds every set reported in full (not progress). Until the set's first game counts, the API answers the watcher's status with the likelier way round (`watchers.guess`, `played.Sides`); after that the sides stay unless a TO swaps them (`POST /api/stream/watchers/swap`), whose word stands. One way round must be 10 times likelier to be sure (`sureRatio`): on the last 10 saved Octagons that was right on 801 of 840 sets, wrong on 4, unsure on 35. When unsure (a ditto, players or characters never seen, no characters read) the status carries `checkSides` once a game is on, and the Stream page's "Needs you" asks a TO to check, with "Swap sides" and "They're right" (both a swap, which clears it). The production server needs the saved Octagons in its config directory (run `octagon awards download` there, or copy `awards/`) or it starts with no history. The set's players come from `GET /api/stream`, which the watcher calls at each game start. The watcher sends its status every 2 s (`POST /api/stream/watchers`) and the answer carries the swap. Statuses and swaps are kept in memory, shown for 30 s.
- The Stream page (`web/src/components/stream/`, `GET /api/stream`) has the set on stream: its sides, score, each side's stocks and percent live, and a card for each game (winner, stocks left, `?` when unknown, length). Clicking a game opens the report page's reporter (`SetReporter` with `embedded`), which saves no stocks. "Needs you" lists only what the watcher can't do: a game it wasn't sure of, and a score start.gg keeps refusing (`retrying`). After a set on stream is reported, the page shows it as final for a minute (`streamBreak`, `ended` in `GET /api/stream`, kept in memory per stream) with a countdown and "Bring it up now", then the next set: only the page waits, so the watcher takes on the next set at its first game. The queue says whether each set's players are free, from the sets in progress; sets to add show once searched for. The queue sits under "Needs you", so the Twitch chat can take the window's height. Twitch shows the chat only with `parent` set to the page's host name. The stream picked is remembered by name, because each tournament has its own stream IDs.
- Clips: OBS's replay buffer is saved 3 s after each stock lost and each cool moment (a rise of 40% within 2 s), and the set's clips played once it was reported, in the order they happened (switched off for now, `autoPlay` in `watcher/session.go`, as it was buggy at a live event: clips are still saved and a TO plays one from the Replays panel), each played only from just before its moment (`Clip.Last`): the buffer keeps 20 s. They play on the `Replays` scene that `octagon stream setup` makes (`obs/setup.go`): the clip full screen, as the stream showed it, with a big REPLAY plate in the bottom right, clear of the HUD and the clock, in the stream overlay's style, and nothing else on it: no caption saying what the clip is (`setup` removes the `Replay Caption` source an older scene has). (the Tournament Overlay app: sand, navy, brass, purple; Avenir Next). In and out goes through the `Replay Stinger` transition, an octagon that covers the screen, shows the logo (`web/public/octagon-logo.png`) and opens, with a swoosh in its own audio that rises to the transition point and falls, so it plays both into replays and back (`setup` removes the `Replay Sound` source an older one made, and reloads the stinger's file, which OBS keeps open like a media source's): OBS's WebSocket can't make transitions, so a TO adds it once by hand and `setup` points it at its file. The plate and stinger are drawn by `tools/obs/replay_assets.py` and embedded from `obs/assets/`. The scene has two media sources, `Replay` and `Replay 2`: each next clip is cued, paused at its moment, in the one underneath while the last plays, then uncovered, and the way back starts half a second before the last clip ends, so the scene, black once a clip ends, never shows. OBS quirks: a source's alignment 0 is its middle, not its corner; a media source that ends shows nothing; a hidden source has nothing to draw for a frame once shown, so the next one stays shown, underneath; a pause can land late, after the clip played on, so the cursor is checked before playing; a media source given the file it has, or restarted while it opens, sticks at its first frame, so it is cleared first; an image source keeps a file it has read; the replay buffer setting is only taken from OBS's Settings window. The set's clips stay until the watcher takes on the next set, at its first game, even once the page shows the next set or the watcher loses the set between games. Each has an ID, its game, what it was (a stock, the game's last stock, or a combo), who did it, how far into the game, and the damage of the string before it: everything the loser took since they last hit back (the winner's percent rose), went 8 s without being hit (`stringGap`: a player launched at high percent takes seconds to come back, and is edgeguarded as they do), or respawned, up to the KO, timed when their percent last began to read hidden (for under a second at a KO), within 8 s before the stock is counted. The KO hit itself flashes the percent hidden for a frame, then rolls its damage up, blurred, for 2 to 4 frames before the percent vanishes: so a percent hidden again within 2 s is the same KO if a read between was sure and none surely under half the percent (the respawn's 0), and the KO's percent is the last rolled up (`decoder.hidden`). The KO's explosion can be misread, unsurely, so an unsure frame leaves some likelihood to every percent (`doubt`). Scored with `--truth`, these took SS203 from 132 of 216 KO percents right to 206 of 219, and ULT32 from 13 of 24 to 23. The reader gets digits' places wrong both ways, sure of it for seconds: on SS203 it read a clear 133.7% as "1" for 7 s (1:01) and 69.0% as 690 for 6 s (14:17), the decimal as a digit. So no one read decides a percent: the reader gives each frame's likeliest percents (`hud.Side.Guesses`), and `watcher/decode.go` finds the likeliest run of percents through the stock from all of them (Viterbi decoding) that keeps the game's rules: a percent never drops within a stock (heals are rare, and small steps of one add up to a fall), and rises by at most 70% plus 30% a second (`maxHit`, `maxRate`), each percent risen costing a little. A read matching no guess costs most; one that is the percent with its digits misplaced (`misplacedAs`) less. It ends at the KO, before the respawn's reads. A KO percent no read was sure of is estimated: the Replays panel shows it as "~166%". `octagon stream test --reads` prints each frame's guesses, and `--truth tools/hud/truth/<vod>.csv` scores the KO percents against ones checked by hand (made with `tools/hud/ko_sheets.py`, see its README): 25 KOs on ULT32, 232 on SS203; the hit that takes the stock never shows its damage, so a KO alone is "one hit, at" its percent. A combo that ends in a stock is that stock's clip, which plays from a second before its string (at most 20 s). The watcher sends them in its status with the set they're of (`clipsOf`), and the Stream page's Replays panel draws a timeline per game, the game in play's spanning at least 4:30 (`MIN_LINE_S`, a usual game) so moments stay put while it's played, squeezed when it runs longer, and a game over spanning its own length, a lane per player labelled with that game's stock icon (which tells players apart in a ditto), each moment where it happened, pushed along when one by the same player is close, tagged on its right (always: the line runs on a tag's room past the game's time, `MARK_ROOM`, so tags never face each other and overlap), for a KO, with its percent over the damage of the combo before it ("118%" over "+64%"; a one-hit KO has only its percent), and for a combo with its damage, named for their set when it isn't the one shown; clicking one plays it on stream (`POST /api/stream/watchers/play`, kept in memory until the watcher's next status, whose answer carries it once). A clip picked while replays play waits for them. Its ⋯ menu's "Clear replays" deletes the set's clips, files too (`POST /api/stream/watchers/clear`): they go from the page at once, and the watcher deletes them when its next status is answered. `OBS_LIVE=1 go test ./obs -run LiveReplay` checks the scene against a running OBS without putting it on air; `OBS_LIVE_PLAY=1 CLIP=… go test ./obs -run LivePlay` plays a replay on program, refusing while OBS streams. OBS takes a change of transition while one plays and then forgets it, so the old one is put back once the stinger ends (`restoreTransition`).
- `stream` commands don't open the cache, so other commands can run while the watcher does.
- The networks are trained in `tools/hud` and exported to `hud/models/*.json`; `go test ./hud` checks the Go reader against PyTorch on a saved crop. Retrain after a game update that changes the HUD.

### Characters

- Adding a character to `characters.Characters` also needs its stock icon, 64x64, at `web/public/characters/<id>.webp`. start.gg has them: `videogame(id: 1386) { characters { id images { type url } } }`, type `stockIcon`. Lighten black art, which is invisible on the dark page.

### Terminology

- **`PR` is ambiguous.** In commit messages and comments it refers to Power Ranking, never pull requests. Use "pull request" in full when unclear.

### Dead code to avoid modeling

- `cmd/attendees/add.go` — documented broken.
