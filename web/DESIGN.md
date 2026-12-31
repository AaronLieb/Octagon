# Octagon web: design guide

This guide is the brief for the web app's design: who uses it, what they do, what they must see, and the rules every screen follows. It describes needs, not today's screens. Where today's app does something differently, the guide wins, and nothing in the current layout, navigation, colours or components has to stay.

Read it before designing or building any page. When a design decision isn't covered here, decide it by the principles below, then add the rule here.

## Who uses it

- **The TO (tournament organizer)** runs The Octagon, a weekly Super Smash Bros. Ultimate bracket in Seattle: roughly 30–75 players, about 60–180 sets a night. They are the primary user, and they're always short on time.
- **Two TOs, one primary.** One TO runs the night; the second sometimes works alongside on the other computer. Everyone sees everyone's changes, and both may act on the same sets at once.
- Players never use the app. They walk up to the TO desk to report their scores. They see its effects: sets called on start.gg, scores reported, seeds published, the stream.

### Where and how

- A loud, crowded venue. The TO is interrupted constantly: a player asking where they are, a score being shouted, a controller problem. Every screen must survive being glanced at for one second and left mid-task.
- **Two computers, side by side.** The TO desk has a reporting computer, and the stream desk next to it has the stream computer, within arm's reach. Both have octagon.beer open, sometimes both in use at once: the reporting computer on Run, the stream computer on Stream beside OBS.
- **Computer first.** Every TO task is designed for a keyboard and mouse on those two screens.
- **Phones are secondary, but supported.** No one TOs from a phone today, but it must keep working. The phone tasks that matter most are adding and removing players, seeding, and conflicts; everything else must still be possible there, but needn't be fast.
- There are no setups (stations) to track, and no separate door: check-in and payment happen at the TO desk.
- Dim lighting: a dark theme, high contrast, nothing that glares.
- The venue's network is unreliable, and start.gg is slow and rate-limited (80 requests a minute; `startgg/limit.go` queues past it). The app must always say what it's waiting for, and never lose a change it was given.

## The night

| Phase | When | What the TO does | How often |
|---|---|---|---|
| Before | days before | Check registrations; add conflicts ("keep apart", "must play") and rating biases | a few times a week |
| Check-in | ~1 h before the start, at the TO desk | Check players in and take payment ($10, $15, free); add walk-ins; fix tags; remove no-shows | once per player, in a rush |
| Seeding | just before the start | Generate seeds; read the check (unrated players, not checked in, conflicts); move seeds by hand; publish | 1–3 times per event |
| Start | the start | Start the bracket (or the pools) | once per event |
| Running | 2–4 hours | **Call sets** as setups free up; **report sets** as players come to the desk; put sets on stream; chase no-shows and DQ them; answer "when do I play?" | **100+ calls and 100+ reports a night**, often several a minute |
| Redemption | once enough players are out | Start redemption, seed it, run it like the main bracket | once |
| Pools → Top 16 | nights with pools | Start the Top 16 once the pools are done | once |
| Stream | throughout | Keep the stream queue right; confirm sides when the watcher is unsure; fix games it couldn't read; play replays | every set on stream |
| Wrap-up | the end | Read the results, top 3/4 and payouts; pay players | once |

**Calling and reporting sets is the job.** Everything else happens once per player or once per night. The running phase decides the design: it must be the fastest, most legible part of the app.

## What must always be visible

On every screen, without scrolling or opening anything:

1. **Which tournament it is,** by name and night, and its phase (checking in, seeding, running, done). A TO with last week's Octagon open must notice at once.
2. **What needs the TO right now**, as one queue, with a count. For example:
   - sets ready to call with nobody calling them
   - a watcher that's unsure of sides or of a game
   - a score start.gg keeps refusing
   - a bracket ready to start (the Top 16, redemption)
   - players not checked in when seeding

   Each entry has its action right there. Sets waiting to be reported, long ones included, aren't in it: players bring their scores to the desk, and the sets in progress list them, marking the long ones.
3. **Whether the data is current**: how old it is when it's old, and when start.gg is busy or unreachable. Amber over 30 s or after a failed refresh (`Freshness`).
4. **Anything in flight**: a call or report that hasn't reached start.gg yet ("Calling…", "Queued") stays visibly pending until it has.

During the running phase, also visible at a glance:

- the sets ready to call, in the order to call them
- the sets in progress, with how long each has run
- the stream's set and what's next on its queue
- the bracket, so "when do I play?" is answered by looking

## Design principles

In priority order: when two conflict, the earlier one wins.

1. **Never wrong, never lost.** A wrong report is worse than a slow one. Don't show a change as done until start.gg has it. Never drop a change because of a refresh, a network error or another TO's change. If an action can't be done, say so on the spot it was done from, and keep what was entered.
2. **The common path is the short path.**
   - Calling a set takes one action from wherever the set is shown.
   - Reporting a set takes at most one action per game plus one to submit.
   - Checking a player in and recording payment takes one action each.
   - Count the clicks and keys for the top tasks (below), and don't add any.
3. **Glanceable.** A TO looking up for one second should get the state of the night:
   - colour and position carry the meaning, and text confirms it
   - the most important number on a card is the biggest thing on it
   - a set's state reads from across the desk
4. **Interruptible.** Leaving a task midway loses nothing:
   - a half-entered report stays when you switch pages or reload (it's in the URL or kept)
   - returning shows the last data at once while the latest loads (`utils/lastSeen.ts`)
5. **Shared, not personal.** Several TOs act on the same night at once:
   - show what others are doing (a set being called, a set someone has open to report)
   - refuse stale actions with a clear message rather than overwrite
   - every page refreshes by itself
6. **Calm by default, loud when it matters.** Most of the screen is quiet. Colour and motion are for what needs attention, and it disappears once dealt with. No decoration, no celebratory animation, no colour used for branding inside the app.
7. **Say what to do next.** Errors are written for a TO, not a developer: what happened, then what to do ("start.gg is busy: the call is queued and will go through within a minute"). No raw errors, codes or stack traces.
8. **Everything has a button.** Every action is a visible control, usable by touch, mouse and screen reader. Keys are a shortcut to a control, never the only way (see Keyboard).

## Top tasks

These are the tasks to optimise and to test for speed, in order. Each new design must state the steps it takes for each.

1. Call the next ready set.
2. Report a set: winner of each game, then submit (optionally characters and stocks).
3. Answer "when do I play?": find a player and see their next set and opponent.
4. Check a player in and record how they paid.
5. Add a walk-in player.
6. Put a set on stream, or reorder the stream's queue.
7. DQ a player who didn't show.
8. Generate, check and publish seeds.
9. Start a bracket (main, pools, Top 16, redemption, side bracket).
10. Fix a reported set's score.
11. Read the payouts at the end.

## Information architecture

Organise the app by what the TO is doing, not by start.gg's data model.

**Recommended structure, for the redesign to confirm or replace:**

- **Run**: the running phase in one place: the attention queue, the sets to call, the sets in progress, the bracket, reporting. The home screen once a bracket has started.
- **Players**: check-in, payments, notes, adding and removing players. Home before the start.
- **Setup**: seeding with its check, conflicts and biases, starting brackets. Several events (singles, redemption, side brackets) are tabs within it, not separate pages.
- **Stream**: the stream computer's screen, built to sit beside OBS and the Twitch chat. It is also a second place to call and report from when both TOs are working.
- **Results**: placements, SPR, payouts; live during the night, final at the end. Once singles is finished, the top 8 graphic to post: a 1920×1080 PNG, checked in a preview before it is downloaded.

Rules:

- **The phase picks the default page.** Opening the app goes to the page for the tournament's phase. Navigation never moves the TO on its own while they're working.
- **One place per thing.** A set opened from the attention queue, the bracket, a search or the list is the same set view.
- **Search reaches everything.** One search finds players, sets and actions from any page:
  - a player shows their next set, their check-in and their placement
  - a set shows its state and its actions
- **Events side by side.** Singles, redemption and side brackets appear together wherever sets are listed, each tagged with its event. Showing one event is a filter, never a separate page.

## Patterns

### States of a set

Every set is in exactly one state, and every view shows it the same way:

| State | Meaning | Main action |
|---|---|---|
| Waiting | its players aren't known yet | none |
| Ready | both players known, not called | Call |
| Called | called on start.gg, not started | Report, Reset (rare) |
| On stream (queued) | on a stream's queue, not called | Call, Remove from stream |
| In progress | being played (and on stream, if it is) | Report; Mark as called, Reset (rare) |
| Long | in progress over 25 minutes, marked in the sets in progress | Report, and check on it |
| Reported | done | Edit score; Reset (rare) |

- **Pending variants:** "Calling…", "Queued" and "Reporting…" are their own state, shown on the set itself.
- **Fixed colour and marks:** a state always has the same colour and mark, everywhere it appears.

### Actions and feedback

- **Buttons say what they do,** with the object: "Call set", "Report 3–1", "Publish 24 seeds". Never "OK" or "Submit".
- **An action in flight shows a spinner and its status on the control itself.** It can't be done twice.
- **Undo and confirmation:**
  - Destructive or public actions (DQ, remove a player, publish seeds, start a bracket) show their effect before they happen ("Publishing 24 seeds to start.gg").
  - The easily undone ones offer undo afterwards.
  - Ones start.gg can't undo (start a bracket, remove a player with sets, reset a set) confirm first, with the confirm button naming the action. When start.gg says a reset or a new winner also resets later sets that have started, that is a second confirmation, naming it: "Reset this and later sets".
- **Transient vs. standing messages:**
  - Notices of what just happened go to the notification hub (`notify()`, `common/NotificationHub.tsx`), in the corner, never inline.
  - What stays true until something changes (load errors, a set no longer open, a score that isn't valid yet) stays on the page, next to what it affects.
  - start.gg limiting requests is a notice, raised once when it starts; the calls it holds up still say "Queued" on the page.

### Loading, empty and error states

Every view designs all four states: loading, empty, error and loaded.

- **Loading** shows the last data, or a skeleton the shape of the content, never a blank page or a lone spinner.
- **Empty** says why and what's next ("No sets ready: 6 in progress").
- **Error** keeps the last good data visible, and says it may be out of date.

### Density and layout

- **Density:** dense on the computers (the TO wants to see many sets at once), roomy on the phone (touch targets of at least 44 px).
- **No hover-only information:** anything on hover is also reachable by tap or focus.
- **Lists:**
  - Lists that change while being read (sets moving between states) animate their moves briefly (under 200 ms), so the eye can follow.
  - The row under the pointer or focus never jumps away from it (see Stable targets).
  - Sort lists by what the TO does next: ready sets in call order, then by how long the players have waited.

### Stable targets (no layout shift)

What the TO is about to click must not move or change under them. Data arrives all the time (polling, another TO's change, search results), and a target that shifts at the last moment turns a click into the wrong action: calling the wrong set, opening the wrong player. Designers call this layout shift (Google's metric for it is Cumulative Layout Shift); the rule is spatial stability.

- **Search results settle before they act.** Results update as the TO types, but once they stop typing or move toward a result, the list holds still:
  - don't reorder or replace results within about 500 ms of the last keystroke, or while the pointer is over the list or a result is highlighted
  - a late answer for an older query never replaces a newer one
  - `Enter` acts on the result that was highlighted when it was pressed, never on one that just arrived
- **New data doesn't move what's under the pointer or focus.**
  - While the pointer is over a list, or something in it has focus, updates change rows in place but don't add, remove or reorder rows above the pointer.
  - Hold those moves until the pointer leaves, or show a quiet "3 new · show" marker instead.
  - When a row must go (a set someone else called), leave its space for a moment, marked, rather than pulling the next row up under the cursor.
- **Reserve space for what loads.** Skeletons, counts, badges, images and late-loading sections take their final size from the start, so nothing below them jumps when they fill in.
- **Buttons keep their place and size across states.** "Call" → "Calling…" → gone happens in the same box. A confirmation appears where the button was, or in a dialog, never by pushing other controls aside.
- **Notices never cover or push a target.** Toasts sit in their own corner, and banners that appear mid-page reserve their space or slide in above the fold of what the TO is reading, without moving it.
- **Test it:** an end-to-end test that changes data while the pointer rests on a target (a search result, a Call button) asserts the target under the pointer is still the same item.

## Keyboard

Keys make the computers fast for the top tasks. They are shortcuts to visible controls: every key does exactly what a visible button, menu item or link does, and that control shows its key (in its label or tooltip, as `<kbd>`). Nothing can only be done by key.

### Rules

- **Typing fields:** keys don't act while focus is in a text field, except `Esc` (leave the field) and `Enter` (submit it).
- **No single key for destructive or public actions.** DQ, remove, publish, start a bracket and undo a call open their confirmation; the key never acts on its own.
- **Modifiers:** single letters are for the context the TO is in. `⌘`/`Ctrl` combinations are only for the browser-like actions below.
- **Collisions:** never override a browser or OS shortcut (`⌘R`, `⌘W`, `⌘L`, `⌘F` stays the browser's find).
- **Discoverable:**
  - `?` shows every key for the current page.
  - The command menu lists every action with its key.
  - Phones have no keys, so the controls must be enough there.
- **No key is both a page's and a prefix:** `g` starts navigation everywhere, so no page uses `g` alone.
- **Typing fields come first:** global single keys (`f`, `n`, `/`, `?`, `g`) do nothing while a field has focus.
- **Shown inline:** a key sits inside the control it triggers (a button, a search box, a section heading), as a `<kbd>` badge.
- **One layout of keys,** the same on every page where a context repeats (a list of sets behaves the same in Run, Stream and Results).

### Global

| Key | Action | Equivalent control |
|---|---|---|
| `f` | Search players, sets and actions | the search field in the header |
| `/` | Focus search on this page | the page's search field |
| `?` | Show the keys for this page | "Keyboard shortcuts" in the header's menu |
| `g` then `r` | Go to Run | navigation |
| `g` then `p` | Go to Players | navigation |
| `g` then `s` | Go to Setup | navigation |
| `g` then `t` | Go to Stream | navigation |
| `g` then `x` | Go to Results | navigation |
| `n` | Open the attention queue's first item | the item in the attention queue |
| `Esc` | Close the open menu, dialog or set; leave a field | the close or back button |

### Lists of sets (Run, Stream, search results)

| Key | Action | Equivalent control |
|---|---|---|
| `↓` / `↑` or `j` / `k` | Move the highlight | pointer or tap |
| `Enter` | Open the highlighted set | clicking the set |
| `c` | Call the highlighted set | its Call button |
| `s` | Put the highlighted set on stream / take it off | its stream control in its ⋯ menu |
| `.` | Open the highlighted set's ⋯ menu | its ⋯ button |

### Reporting a set

These are kept from today's reporter, which TOs already know.

| Key | Action | Equivalent control |
|---|---|---|
| `a` or `j` | Left player wins the next game | the left player's button for that game |
| `d` or `k` | Right player wins the next game | the right player's button for that game |
| `q` or `Shift+A` | Left player's character | the left character picker |
| `e` or `Shift+D` | Right player's character | the right character picker |
| `Backspace` | Undo the last game | the game's clear button |
| `Enter` | Report the set (once the score is a valid best of 3 or 5) | "Report 3–1" |
| `x` | DQ: opens the DQ confirmation | "DQ" beside the player |
| `Esc` | Back to the list (the entry is kept) | the back button |

### Players

| Key | Action | Equivalent control |
|---|---|---|
| `/` | Find a player | the search field |
| `Enter` (on a player) | Check them in | their check-in control |
| `1` / `2` / `3` / `0` | Paid $10 / $15 / free / unpaid | their payment control |
| `+` | Add a player | "Add player" |

### Seeding

| Key | Action | Equivalent control |
|---|---|---|
| `↑` / `↓` on a focused seed | Move the highlight | pointer |
| `Alt+↑` / `Alt+↓` | Move the seed up or down | drag handle, or the seed's move buttons |
| `Shift+G` | Generate seeds (asks before replacing hand edits) | "Generate seeds" |
| `p` | Publish: opens its confirmation | "Publish N seeds" |

## Visual language

### Colour

Colour carries meaning, so each meaning gets one colour and each colour one meaning. Define them as tokens in `web/src/index.css`, and never write colour codes in components. The redesign may change every value; it keeps the meanings:

| Token | Meaning |
|---|---|
| accent | what to act on, or what is chosen |
| ok | done, paid, won |
| warn | needs attention soon (long set, data getting old, unsure watcher) |
| danger | an error, or an action that removes |
| live | the stream: a set on stream, its tag, the Stream page's set and games in play (red) |
| redemption (blue), side brackets | which event a set or player belongs to; never violet, which is for actions |
| neutral greys | everything else |

- **Contrast:** text and the meaningful marks meet WCAG AA contrast on the dark background (4.5:1 for text, 3:1 for marks and control borders), in every state including hover and disabled.
- **Colour is never the only signal:** a state also has a word, icon or shape (for colour-blind TOs, and for glances in bad light).
- **Restraint:** at most one bright, saturated colour per card at a time.
- **Selection** is shown by the row's or card's own background and border, not a stripe down one edge.
- **No octagons:** "The Octagon" is only the tournament's name. Never use a literal octagon (a badge, frame, cut corners, a pattern) as a shape or motif, in the app or in anything it exports.
- **No labels for the obvious:** a section whose content says what it is (the bracket) needs no heading; it keeps an accessible name.

### Type and numbers

- **Sizes:** one font family and a small scale (about 4 sizes).
- **Numbers that change** (scores, seeds, counts, timers) use tabular figures, so they don't shift as they change.
- **Player tags** are shown as players know them (start.gg's current tag), never truncated so badly two players look alike.
  - A tag that fits its space keeps its full size, however many characters it has: fit is measured where it's drawn, never guessed from its length.
  - One that doesn't fit steps down at most two sizes, then ends in an ellipsis, with the whole tag on hover, focus or tap.
- **Times:** relative times for things happening now ("12 min"), clock times for things that happened earlier (on the tournament's time zone).

### Motion

- **Purpose only:** motion shows change (a set moving between states, a toast arriving) and stays under 200 ms. No looping animation, except a pending spinner and the live dot.
- **Reduced motion:** honour `prefers-reduced-motion`.
- **Stream pop-outs** (the free drink bottle, `/wheel`) are made for viewers, not the TO: no navigation, their own palette, and they may celebrate. They still honour reduced motion.

### Icons

- **With a label:** an icon is always paired with a word, or has one as its accessible name and tooltip.
- **Characters:** use the characters' stock icons (`web/public/characters/<id>.webp`).

## Accessibility

- **Semantics:**
  - Every control is a real button, link or input with an accessible name.
  - Lists and tables use their roles.
  - Tests find elements by role and name (Testing Library), so semantics are checked by the tests.
- **Focus:** always visible, never trapped, except inside an open dialog, which returns focus when it closes.
- **Live regions:** pending and finished actions, and new attention-queue items, are announced (`aria-live="polite"`); errors use `assertive`.
- **Zoom:** the app works zoomed to 200% and at 320 px wide.

## Devices

- **Reporting computer (1280 px and up):** the full Run screen. The attention queue, the sets to call, the sets in progress and the bracket are visible together. Design here first.
- **Stream computer:** the Stream page shares the screen with OBS, so it must work in a half-width window (about 960 px), with the Twitch chat beside or below. Run must also work in that window, for when the second TO uses it.
- **Two computers at once:** a change on one shows on the other within a refresh; neither holds state the other needs (a half-entered report lives on the computer it's entered on).
- **Phone:**
  - Players, seeding and conflicts are designed for the phone too: one-thumb reach, no hover, a layout made for it rather than the desktop squeezed.
  - The rest (Run, Stream, Results) must work and lose no action, but may be the desktop layout reflowed.

## Checking a design

A screen is done when:

- [ ] Each top task it serves has its steps counted, and it is no slower than before.
- [ ] It shows the four always-visible items.
- [ ] Loading, empty, error, pending and loaded are each designed.
- [ ] Every action has a visible control. Every key is listed under `?` and shown on its control.
- [ ] It works at 320 px, at 200% zoom, by keyboard alone, and with a screen reader's names.
- [ ] Colours come from tokens, meet contrast, and never carry meaning alone.
- [ ] Two TOs acting on it at once can't overwrite each other, and the loser is told why.
- [ ] Nothing moves under the pointer or focus when data arrives, search results included (Stable targets).
- [ ] It has unit tests by role and name, and an end-to-end test of its top task (`scripts/e2e.sh`, `web/e2e`), with a screenshot for layouts that have broken before.

