# AGENTS.md

Rules for AI coding agents in this repository. Humans: read `README.md`.

Octagon runs *The Octagon*, a weekly Super Smash Bros. Ultimate tournament in Seattle, on start.gg: seeding, conflicts, set reporting, results, payments, and a stream watcher that reports sets from OBS.

Tournament organizers (TOs) use it live, under pressure: a wrong report or a broken page during an event is the worst outcome.

## Glossary

- **TO**: tournament organizer, the user.
- **Set**: a match between two entrants, best of 3 or 5 **games**.
- **Event**: a competition in a tournament (Ultimate Singles, Redemption Bracket, side brackets). **Entrant**: a participant in an event.
- **Seed**: a starting place in a bracket. **Pool**: a first-phase group in a bracket with phases (pools, then a Top 16).
- **Conflict** ("Keep apart"): players to seed apart, priority 1..3. **Set request** ("Must play"): the same field, priority -1..-3.
- **Redemption**: a second bracket for players knocked out early.
- **PR** means power ranking, never pull request. Write "pull request" in full.
- **start.gg**: the tournament host (GraphQL). **SchuStats**: player ratings, read from Firebase.

## Repository map

```
main.go          CLI entry point (binary: octagon)
cmd/             CLI subcommands (urfave/cli/v3), registered in cmd/root.go
  report/        set reporting TUI (bubbletea); model.go is the reference state machine
  stream/        the stream watcher: watch, test (on a recording or saved reads), setup (OBS scene)
  login/         saves start.gg website login cookies (macOS window, swiftc)
  internal/cliutil/  shared prompts and flag parsing
api/             HTTP API for web/ (main.go); handlers in api/server (gin)
  wire/          JSON shared by api/server and the watcher (no gin)
startgg/         start.gg public API client (genqlient), rate limiter (limit.go)
  prod/          start.gg website API (login cookies): registrations, starting brackets
  startggtest/   fake start.gg for tests; fakeserver/ is one over HTTP, for web/e2e
tournament/      set fetching, reporting, streams, seeds: the wrapper over startgg
brackets/        bracket models and round logic (pure)
conflicts/       conflict checking and Monte Carlo scoring
seeding/         seeding from ratings and conflicts
ratings/         SchuStats ratings via Firebase
results/         live placements, SPR, records
awards/          statistics over many Octagons
payments/        check-ins, payments, who brought a setup, notes
players/         everyone who has entered an Octagon, with old tags
played/          characters each player has played (tells the watcher who is on which side)
alts/            the costume (alt) each player uses for each character, for the top 8 graphic
characters/      character metadata and name matching
hud/             reads SSBU's HUD from a frame (embedded networks in hud/models)
watcher/         turns HUD reads into games (Tracker) and reports a set (Session)
obs/             OBS WebSocket: screenshots, replay buffer, replay scene
cache/           Badger key-value cache at /tmp/octagon-cache
config/          env loading, JSON files in the config directory
web/             React + TypeScript frontend (Vite, Vitest); see web/package.json scripts
  e2e/           end-to-end tests (Playwright), run by scripts/e2e.sh
tools/           Python: hud/ trains hud's networks (see its README), obs/ draws replay assets,
                 smash_percentage_extractor/ crops percents from videos,
                 renders/ downloads the characters' full-body renders and stock icons, in every costume
```

## Setup

Go version is in `go.mod`; `go` downloads it. Keep Go and dependencies current rather than working around old versions.

Config comes from `~/.config/octagon/octagonrc`, else `./.env` (`config.Load`, which fatals if neither exists). `api/main.go` calls `godotenv.Load()` itself: change both when changing config loading. Never commit either file.

```dotenv
STARTGG_API_KEY=          # required for anything on start.gg
FIREBASE_API_KEY=         # required for ratings and seeding
FIREBASE_DATABASE_URL=
DEBUG=1                   # optional: debug logging
PORT=8080                 # optional: API port
STARTGG_LIMIT=            # optional: lower the start.gg request limit, to test the queue
STARTGG_API_URL=          # optional: start.gg's public API, for a fake (default https://api.start.gg/gql/alpha)
STARTGG_SITE_URL=         # optional: start.gg's website, for a fake (default https://www.start.gg)
OCTAGON_CACHE=            # optional: the cache's directory (default /tmp/octagon-cache)
OCTAGON_API=https://user:pass@host  # stream watcher: the API, with the Caddy login; never log it
OBS_WS_ADDR=localhost:4455          # stream watcher
OBS_WS_PASS=
```

The config directory (`~/.config/octagon`) also holds the files that must last: players, conflicts, biases, payments, stream plans, costumes (`alts.json`), saved Octagons and the start.gg login.

## Commands

```bash
go build ./...                 # build; `go install` puts octagon on PATH
go run . <subcommand>          # run the CLI
go test ./...                  # all Go tests
go test ./conflicts -run TestCalculateImportance
./start-dev.sh                 # API on :8080 and the web dev server
go tool genqlient              # in startgg/ or startgg/prod/, after editing a .graphql file
```

## Verification

- `scripts/check.sh` runs gofmt, go vet, shellcheck, golangci-lint (`.golangci.yml`), `go test -race ./...`, govulncheck, and in web/ typecheck, lint, test and build. Run it before committing. CI (`.github/workflows/check.yml`) runs the same script on every push and pull request.
- A pre-commit hook (`scripts/install-hooks.sh`) runs the fast part (`scripts/check.sh --fast`).
- `scripts/e2e.sh` runs the end-to-end tests (`web/e2e`, Playwright): the API binary and the built web app in Chromium, against a fake start.gg (`startgg/startggtest/fakeserver`, whose fixtures are in its `testdata`), each test with a fresh API, HOME and cache. Fixtures load in file-name order and IDs follow it, so a new one must sort after the others (`past-octagon-188.json`, a finished Octagon with characters and sponsors). Run it after changes to web/ or api/; CI runs it as a second job. Ratings are cached before the API starts, so Firebase is never asked. Screenshots (`web/e2e/screenshots`) are compared only on macOS, where they were made: after a meant change to the bracket's look, `scripts/e2e.sh bracket --update-snapshots` and review them.
- A bug fix needs a test that fails without it.
- Don't loosen a lint rule or a test's expectation to make a change pass. Say so to the user instead.
- Don't add `//nolint` or `eslint-disable` without a reason on the same line.

## Code style

- gofmt. Idiomatic Go, small packages, small files with one responsibility (`conflicts/` is the model).
- Wrap errors with context: `fmt.Errorf("reading seeds: %w", err)`; match them with `errors.Is`/`errors.As` (errorlint).
- Log with `github.com/charmbracelet/log` and structured fields, never the standard `log` (depguard). `fmt.Print*` only in `cmd/` and `startgg/print.go` (forbidigo).
- Check every error (errcheck). Close response bodies (bodyclose); send requests with a context (noctx).
- External clients are `sync.Once` singletons behind `GetClient(ctx)` or `Client()`, reading credentials from env.
- No service layer: `cmd/` and `api/` call `startgg`, `tournament`, `seeding`, `conflicts` directly. New cross-cutting flows go in `tournament/`.
- Errors shown to a TO say what to do next, in their words, not the developer's.
- CLI flags default to The Octagon (`--tournament=octagon`). TUIs use bubbletea: `q`/`Ctrl+C` quits, `Esc` goes back, `Enter` selects, `Tab` moves between fields.

## Comments

A comment must say something the code can't. First try a better name, a smaller function or a test.

Allowed:

- **A non-obvious why**: a constraint from start.gg, OBS, the game or the browser; a workaround; why the obvious approach is wrong.
- **A warning** about a trap the next reader would fall into.
- **Doc comments** on every package and on exported identifiers, as Go expects: one sentence, `Name does X`. Add a second only for units, allowed values or a contract the signature can't show ("-1 if unknown").
- **The source of a number** that would otherwise look arbitrary: one short clause.

Not allowed:

- Restating what the code does, or what a name already says.
- History: incidents, dates, VOD timestamps, "used to", "now", "added for", "fixed".
- Evidence and measurements: put them in the commit message, or in a test that checks them.
- Commented-out code, section dividers, TODOs.
- JSX comments describing the markup; CSS comments naming what a rule styles.
- Doc comments on unexported helpers whose name and signature already say it.

Tests: the test's name says what it checks; comment only setup or data whose purpose isn't obvious.

Keep comments to one or two lines. A why that needs a paragraph is a rule: put it in the package doc or here.

## Testing

- Tests sit beside the code (`foo_test.go`), table-driven where there are cases (`conflicts/scorer_test.go`).
- Test behaviour through the package's API and assert exact values. A test that only runs code without checking its result is not a test (mutation testing catches weak assertions).
- Never call a real service from a test. start.gg: `startggtest.Install(t, handlers)` and `startggtest.InstallProd`, which answer operations with canned JSON and record calls. Ratings: put them in the cache.
- web/: Vitest (jsdom) and React Testing Library; `npm run check` in web/ runs typecheck, lint and tests. Node 22.22+ or 24.15+ (`web/.nvmrc`). `REACT_APP_*` variables reach the browser through `import.meta.env`, at build time.
- Parsers of messy input (`characters.FromScreen`, `parseScores`, the percent decoder, round labels, config files) have fuzz tests (`FuzzXxx`); their seeds run in `go test ./...`. Commit any failing input `-fuzz` saves under `testdata/fuzz`.
- Property tests use `math/rand/v2` with a fixed seed: `results/property_test.go` simulates whole brackets, `conflicts/resolve_property_test.go` brute-forces small seedings.
- `scripts/check.sh` fails if a package's coverage drops over 0.5 points below `coverage-baseline.txt`; after adding tests, run `scripts/coverage-ratchet.sh --update -race` and commit the baseline.
- `scripts/mutation.sh ./pkg` lists mutants the tests miss (occasional, not CI): a surviving mutant is a missing assertion.
- Isolate global state: `t.Setenv("HOME", t.TempDir())` for the config directory, `cache.OpenInMemory()` for the cache. Tests that use these or `startggtest` must not run in parallel.

## Commits

- Conventional commits: `feat`, `fix`, `perf`, `refactor`, `docs`, `test`, `chore`, `style`. Example: `fix: report page keeps its sets while start.gg is busy`.
- One logical change per commit; commit each change once it is verified, without being asked.
- Update AGENTS.md in the same commit as a change that makes it wrong.
- Never push unless the user asks. Never force-push `main`.

## start.gg rules

- Requests go through `startgg.GetClient`, whose limiter (`startgg/limit.go`) keeps under start.gg's 80 requests a minute and queues the rest (`startgg/limit_test.go`).
- Requests a TO waits on go first: the API marks non-GET requests `startgg.Urgent` (`urgentChanges` in `api/server/server.go`).
- Every open report page polls; `GET /api/sets` shares answers between clients through `memo` (`api/server/memo.go`). A change to a set must call `setsHandler.changed()` so the next read is fresh (not checked).
- A query costs one object per field per row, and start.gg refuses over 1000 a request. Measure on a big bracket before adding fields to a set query; `startgg/pagesize_test.go` holds the page sizes.
- Never filter sets in a query (`filters:`): filtered queries are answered from data up to half a minute old. Fetch every set and filter in Go (`tournament.FetchEventSets`).
- The one exception is `GetByeSets`, which needs `showByes` and only reads the bracket's shape from it. `TestQueriesDontFilterSets` in `startgg/rules_test.go` checks the rule and its allowlist.
- Never send `publishBrackets` when starting a bracket (`startggprod.StartPhaseGroup`; `TestNoPublishBrackets` in `startgg/rules_test.go`, `TestStartPhaseGroup`).
- Never report a set from what a client last saw: `POST /api/sets/report` refetches it and refuses if it is completed (unless `replace`) or its entrants changed (`TestReportSetRejects`).
- IDs are `startgg.ID` (`any`: float64, int or string). Compare them with `startgg.ToString`, never `==` (not checked).
- Lists use the `startgg.All*` functions (`startgg/paginate.go`); a generated query returns one page.
- Edit `.graphql` files and run `go tool genqlient`; never edit `generated.go`. If a documented field is missing from `schema.graphql`, download the schema again.
- start.gg answers an unknown slug with `null`, not an error; `GetTournamentSlug` turns it into one.
- Before a bracket starts, set IDs are `preview_…` and can't be reported (`tournament.FetchReportableSets` skips them). After it starts, start.gg takes up to a minute to make the sets.
- A set still waiting on a player goes on a stream through `tournament.PlanStream`: if start.gg refuses it, the stream is saved in `stream-plans.json` (by full tournament slug) and every sets fetch applies it once both players are in (`tournament.ApplyStreamPlans`). Sets with preview IDs can't be planned: their IDs change when the phase starts.
- Sets come in call order, not play order. `Set.bestOf` isn't set by TOs: don't use it.
- `resetSet` takes a set's players out of the sets they went on to. It refuses while one of those has started, unless `resetDependentSets`, which resets them too: the API answers `resets_later_sets` and the TO confirms (`tournament.ResetSet`, `startgg/startggtest/fakeserver/reset_test.go`).
- A completed set can't be reported again without a reset. A new score with the same winner goes through `updateBracketSet` instead, which keeps later sets; it refuses a new winner.
- `reportBracketSet` without a winner saves progress (`tournament.SaveProgress`) and replaces the games saved before; an empty game list is ignored.
- A game's `entrant1Score`/`entrant2Score` are stocks left. Saving games again must send the stocks loaded, or they are wiped.
- `POST /api/brackets/start` without `phase` only starts an event that hasn't started (`tournament.ErrAlreadyStarted`), so a late second click can't start the Top 16.
- A participant's `gamerTag` is the tag they entered under; `player.gamerTag` is their tag now. Old tags come from the difference (`players/`).

## start.gg website API (`startgg/prod`)

- It authenticates with a TO's cookies in `startgg-session.json`, written with `config.WriteJSONPrivate` (mode 0600). Never log, return or commit the cookie: `GET /api/startgg/session` reports only who is logged in (`TestStartGGSession`).
- Reads succeed when logged out: `currentUser` and admin fields are null. Check `currentUser` before acting, and treat a null admin field as "not an admin", never as false (not checked).
- `updateParticipantRegistration` replaces all of a participant's events: change one only through `startggprod.SetEvent` (`TestSetEvent`).
- Its admin fields are hand-written in `startgg/prod/admin.graphql`; its `ID` binds to `int`, unlike the public client.
- Mutations whose answers aren't documented (`Register`, `RemoveParticipant`) read the result back to confirm it.
- A player can't be removed from a bracket with reported sets until it is reset.

## API server and web

- The API has no authentication; Caddy adds it in production. The API port must not be reachable from the internet.
- Times cross the API as RFC 3339 with an offset: the server and the TO are in different time zones.
- Every request and response is a named struct, never `gin.H`; ones the watcher also uses live in `api/wire`. A new one goes in `wireTypes` (`api/server/tsgen_test.go`).
- `web/src/types/api.gen.ts` is generated: never edit it. After changing a wire type run `go test ./api/server -run TestTypeScript -update`; `go test` fails while it is out of date. Mark a slice Go can send as null with `ts:"nullable"`, and a request field the client may leave out with `omitempty`.
- Errors are `wire.Error`. Give one a `wire.ErrorCode` only when a client acts on its kind, and branch on the code (`errorCode(err)` in the web), never the message.
- Files in the config directory are read and written with `config.ReadJSON`/`config.WriteJSON`. If a file can't be parsed, return the error; never save over it (`TestSaveBiasKeepsInvalidFile`).
- `payments.json` is keyed by full tournament slug and player ID, never a short slug: `octagon` is a different tournament each week (not checked).
- Pages that must stay current load with `usePolling` and show their age with `Freshness`. When a refresh fails, keep showing the last data.
- A page opened again shows what it last loaded while it loads the latest: `usePolling` and pages that load their own data keep it in `utils/lastSeen.ts`. `setupTests.ts` empties it before each test.
- `GET /api/sets` reports `busy` while start.gg's queue holds requests; the Run page notifies once (not again within two minutes, in any tab) and a clicked Call button shows it is queued (`report/calling.tsx`).
- Notices of what just happened (a report saved or failed, seeds published) go to the notification hub through `notify(tone, text)` (`utils/notifications.ts`), never inline. It is kept in localStorage, so every tab shares it. Tests read it with `latestNotice()`.
- What stays true until something changes (a load error, "Needs you") stays on the page, not in a notice. start.gg being busy is the exception: a notice, as the queued Call buttons show it on the page.
- Design and UX rules for the web app (users, top tasks, what must stay visible, keys, colour meanings) are in `web/DESIGN.md`. Read it before designing or building a page.
- Colours mean one thing each: use the variables in `web/src/index.css` (`--accent`, `--ok`, `--warn`, `--danger`, `--redemption`, `--live`), never colour codes.
- Rarely used actions go in a ⋯ menu (`common/MoreMenu.tsx`), not a button on every row.
- The top 8 graphic (`web/src/components/top8`) is drawn on a canvas, not from HTML: `layout.ts` turns `GET /api/results/top8` into drawing operations (pure, tested), `draw.ts` draws them, `paint.ts` loads the fonts (Barlow Condensed, from `@fontsource`) and images first, and `grade.ts` measures each render (so every main is zoomed to cover the same share of its card) and lights it in its card's colour. Its colours are the CSS variables, read when it is drawn.
- Each character in the top 8 graphic is drawn in its player's costume: a TO clicks it (a button over the canvas, from `layout.ts`'s `hit` operations) to choose, and `PUT /api/alts` saves it in `alts.json` by start.gg player ID and character, so `GET /api/results/top8` returns it every week after. A Mii and Random have one costume.
- The top 8 dialog's Tweet button (`top8/tweet.ts`) copies the PNG and opens X's composer with the placements, as X's web composer can't be given a picture; on a phone it uses the share sheet instead.
- `GET /api/results/top8` reads every game of singles and redemption (`results.FetchCharacters`, about 15 requests for a big Octagon), and only once singles is finished. A player with no character reported blocks the download: the dialog names them.

## Cache

- `cache.Open()` (or `cache.OpenInMemory()`) must run before any `cache.Get`/`Set`, or they nil-deref: `main.go` and `api/main.go` open it.
- The cache (`/tmp/octagon-cache`, 90-day TTL) is wiped on reboot: never rely on it lasting. Data that must last goes in the config directory.
- Cache slow, deterministic, public data. Never cache login state or private data.
- Ratings are refetched after 24 hours (`ratings/cache.go`); older ones are used only when Firebase can't be reached.

## Operations

- Production runs as the systemd service `octagon`. Deploy with `scripts/deploy.sh` on the server (it tests, builds, restarts and rolls back if `GET /api/health` doesn't answer); `scripts/rollback.sh` puts the last build back.
- Watcher statuses, swaps and best-ofs, games entered by hand on the Stream page, the Stream page's break after a set, and every memo are in memory and lost on restart: don't deploy during an event. `deploy.sh` refuses while `GET /api/health` counts a running watcher, unless `--force`.
- The production server needs the saved Octagons (`octagon awards download`, into `awards/` in the config directory) or the watcher has no history to tell sides by.
- `octagon conflicts create` and `octagon rating bias add` match names against `players.json`: run `octagon cache populate` once first.
- `stream` commands don't open the cache, so other commands can run beside the watcher.
- Recreated Octagons have slugs like `octagon-104-1`, and an empty placeholder may hold `octagon-104`: past Octagons are looked up by number, trying `-1` to `-3` (`awards/download.go`, `seeding.RecentMatchups`).

## Domain rules

- Seeding gives an unrated player 0 and names them in a warning.
- With pools, start.gg snakes the seeds through them (`brackets.PoolOf`); players in different pools never meet (`brackets.CreatePools`).
- A conflict can name any number of players and is broken when any two meet; a set request is always between two.
- A player has at most one rating bias (`config.SaveBias` replaces it), measured in placement groups, applied by `seeding.applyBiases`.
- Side brackets are every event other than singles and redemption (`tournament.SideEvents`). Each costs a request per refresh.
- Redemption is offered to start only with `tournament.MinRedemptionEntrants` entrants.
- Adding a character to `characters.Characters` needs its 64x64 stock icon at `web/public/characters/<id>.webp`, and, for each costume 1 to 8, its full-body render at `web/public/renders/<id>/<costume>.webp` and stock icon at `web/public/characters/<id>/<costume>.webp` (`tools/renders/fetch.py`; Random has none), with its face in `web/src/components/top8/faces.ts` (`FACES`, and `COSTUME_FACES` for a costume framed apart).
- `cmd/attendees add` is broken (the public API can't register players) and only warns; registration goes through `startgg/prod`.

## Stream watcher

- A wrong report is worse than none. A game counts only from a clean start and a clear end; anything else is `Unclear` and a TO decides. `TestRecordingsGolden` (`cmd/stream`) replays SS203's and ULT32's saved reads through the tracker and checks every game, stock and KO percent against `testdata/<vod>.golden.txt`, with accuracy floors in the test.
- After a meant change to `watcher/`, review the golden diff, then `go test ./cmd/stream -run Golden -update`. Lower a floor only by hand, as a decision for the user.
- After a change to `hud/`'s networks, save the reads again: `octagon stream test --save-reads cmd/stream/testdata/<vod>.reads.gz media/<vod>.mp4` (about 45 min for SS203), then `-update`. Surenesses are saved exactly: the decoder's runs tie, so rounding changes its output.
- For the same reason, round each product in `watcher/decode.go` on its own (`float64(a*b)`): arm64 fuses `a*b+c` into one multiply-add, and the golden output would then differ from CI's amd64 and the stream PC's.
- The watcher reports through the Octagon API (`OCTAGON_API`), never straight to start.gg.
- A set is a best of 5 in Ultimate Singles and a best of 3 elsewhere (`tournament.DefaultBestOf`) unless a TO marks it on the Stream page (kept in memory, like swaps). The watcher hears it from the API and reports the set at 2 or 3 wins; a TO can still finish a set by hand.
- What a TO enters by hand on the Stream page (`POST /api/stream/manual`) wins over the watcher: the API merges it over each watcher report (`"watcher": true`) before saving or reporting, a result as one unit (winner and stocks) and each character on its own (`api/server/manual.go`). Its merge in the web (`stream/manual.ts`) must match.
- The VS screen's ROY is taken to be Fire Emblem's Roy, and a Mii a Mii Brawler (`characters.FromScreen`).
- Retrain `hud`'s networks (`tools/hud`) after a game update that changes the HUD; `go test ./hud` checks the Go reader against PyTorch on saved crops.
- Between a set's games the watcher shows the players' camera (`Player Cam Full`), and goes back to `Octagon` as the next starts (`Session.switchScene`). Only a game won switches to the camera: after an `Unclear` end the game may still be going. It never leaves a scene other than those two, and waits for replays, which return to the scene they left.
- OBS can't make transitions over its WebSocket: a TO adds the `Replay Stinger` transition once, and `octagon stream setup` points it at its file.
