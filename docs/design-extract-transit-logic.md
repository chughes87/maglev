# Design: move transit logic out of `restapi`

**Status:** draft for discussion. Steps 2 and 3 are done on the fork, on the
`extract-situation` and `extract-reference` branches. The packages there are
named `situation` and `reference`. Step 1 was tried in a throwaway copy (see
[Evidence](#evidence)). The rest of this document was written before that work.

This expands change 3 of the
[architecture improvement proposal](architecture-proposal.md). For background
on how Maglev works today, see [architecture.md](architecture.md).

For how to shrink what the new packages export, see
[narrower interfaces](narrow-interfaces.md). It suggests narrowing `tripstatus`
before moving it, not after as step 7 below says.

## Summary

`internal/restapi` contains two things: HTTP handling, and the calculations
that work out where buses are and when they arrive. This design moves the
calculations into five packages that know nothing about HTTP.

- **The split works.** Once a handful of shared helpers are placed as described
  below, the five packages have no import cycles.
- **It moves about 6,800 lines, or 39% of `restapi`.** 24 of its 123 test files
  use code that moves.
- **Moving code is not enough by itself.** `tripstatus` would have to export 52
  names, because handlers reach deep into it. Shrinking that list is a separate
  step, and it is where much of the benefit comes from.
- **It does not have to wait for the rest of the proposal.** Changes 1 and 2
  make it tidier, but neither is a prerequisite.

**Recommendation:** do step 1 (`shapematch`) as a trial. It is small, only 2
open pull requests touch the affected files, and it shows whether maintainers like the
result. Decide on `tripstatus`, the expensive step, after that.

## Goals and non-goals

Goals:

- Transit logic can be read and tested without HTTP.
- Each piece states what it depends on, and the compiler enforces it.
- API responses do not change.

Non-goals:

- Making anything faster.
- Fixing bugs or changing behavior. If a move uncovers a bug, it gets its own
  issue.
- Rewriting the algorithms, many of which deliberately mirror the Java server.
- Moving every calculation. Logic used by a single handler can stay there.

## The problem

Every calculation is a method on `RestAPI`:

```go
func (api *RestAPI) BuildTripStatus(ctx, agencyID, tripID, vehicle, ...) 
```

`RestAPI` holds the whole application, so the signature says nothing about what
the function needs. In practice, trip status uses only three things: the
database, the real-time data and the clock. Arrivals and references also use
the stop direction calculator.

There is also a hidden input. Handlers put a cache into the request context,
and five functions look for it there. If a handler forgets, everything still
works, but it silently runs more queries.

## Target structure

```mermaid
flowchart TD
    restapi["restapi<br/>HTTP: parse, call, respond"]
    arrivals["arrivals<br/>What is coming to this stop?"]
    tripstatus["tripstatus<br/>Where is this bus, and how late?"]
    references["references<br/>Stops, routes and agencies<br/>a response mentions"]
    situations["situations<br/>Which alerts apply?"]
    shapematch["shapematch<br/>Where are stops along a line?"]
    data["gtfs, gtfsdb, models,<br/>servicedate, utils"]

    restapi --> arrivals
    restapi --> tripstatus
    restapi --> references
    restapi --> situations
    arrivals --> tripstatus
    arrivals --> references
    arrivals --> situations
    tripstatus --> situations
    tripstatus --> shapematch
    references --> data
    situations --> data
    shapematch --> data

    classDef new fill:#d1fae5,stroke:#047857,color:#111
    class arrivals,tripstatus,references,situations,shapematch new
```

Green packages are new. They can all use the bottom layer; only some of those
arrows are drawn.

| Package | Lines | Names to export | Test files using it | Commits in 6 months |
| --- | --- | --- | --- | --- |
| `shapematch` | 655 | 5 | 1 | 8 |
| `situations` | 345 | 11 | 8 | 78, shared with `references` |
| `references` | 608 | 20 | 3 | 78, shared with `situations` |
| `tripstatus` | 3,804 | 52 | 12 | 95 |
| `arrivals` | 1,371 | 22 | 5 | 68 |

Lines count code inside declarations, without the comments above them. The
commit count is for the busiest file in each package. `tripstatus` and
`arrivals` would also export 11 and 15 struct fields. Some test files use more
than one package, so that column adds up to more than 24.

### Correction to the proposal

The proposal draws `references` depending on `tripstatus` and `situations`. It
needs neither. The links came from two short functions, `TripSituations` and
`tripSituationsFor`, that only handlers call. They stay in `restapi`, and
`references` stands alone.

## Where things go

Most code moves with its file. These are the exceptions, and they are what
keeps the graph free of cycles:

| Code | Goes to | Why |
| --- | --- | --- |
| Alert code in `reference_utils.go` | `situations` | Trip status needs it, and references does not |
| `getPredictedTimes` | `tripstatus` | Lives in a handler file, but arrivals uses it. It relies on trip status internals |
| `startTripStatusAtServiceStart`, `combinedVehicleID` | `tripstatus` | They adjust a trip status, and several handlers call them |
| `shapePointsByShapeIDs` | `tripstatus` | Used to load block shapes |
| `parentStationID` | `references` | Used by references and arrivals |
| `stopAgencyIndex` and `agenciesForStops` | `arrivals` | Arrivals needs them, but they live in a handler file |
| `extractBareEntityID` | `utils` for now | Change 1 would later move it to `entityid` |
| `loadAgencyLocation` | `servicedate` | Loads a time zone |
| `warnIfRealDBError`, `logQueryError` | `logging` | Used on both sides |
| `wrapLongitude` and three polyline functions | `shapematch` | Pure geometry. Trip status can import them from there |

These stay in `restapi`, although their files move:

- **`serviceDateResolver` and its helpers**, plus the direction grouping code.
  Both are in `trips_helper.go`, but nothing in trip status uses them. Only
  handlers do.
- **`ShouldIncludeReferences`**, because it reads an HTTP request.
- **`referenceBuilder`** and the code that collects stops for the trips
  endpoints.

## What the code looks like

### A builder instead of `RestAPI`

```go
package tripstatus

// Builder works out trip status for one request. It is not safe for
// concurrent use.
type Builder struct {
    manager *gtfs.Manager // later: *gtfs.Snapshot and *gtfsdb.Queries
    clock   clock.Clock
    cache   *requestCache // was carried in the context
}

func NewBuilder(m *gtfs.Manager, c clock.Clock) *Builder
```

A handler creates one builder per request:

```go
// Before
ctx := WithSnapshotCache(gtfsdb.WithReadMemo(r.Context()), newSnapshotCache())
status, extras, err := api.BuildTripStatus(ctx, agencyID, trip.ID, ...)

// After
ctx := gtfsdb.WithReadMemo(r.Context())
trips := tripstatus.NewBuilder(api.GtfsManager, api.Clock)
status, extras, err := trips.Status(ctx, tripstatus.Input{...})
```

A forgotten cache is no longer possible, because the only way to get a builder
is to get one with a cache. `arrivals` follows the same pattern and takes a
`*tripstatus.Builder`, so both share one cache.

`shapematch` and most of `situations` need no builder. They are plain
functions.

### Request flow

```mermaid
sequenceDiagram
    participant C as Client
    participant H as restapi handler
    participant A as arrivals
    participant T as tripstatus
    participant D as Database and live data

    C->>H: GET arrivals for a stop
    H->>H: Parse and validate
    H->>T: Create builder
    H->>A: Arrivals for this stop and window
    A->>D: Load stop times
    loop Each arrival
        A->>T: Status of this trip
        T->>D: Load block, shape and live updates
        T-->>A: Position, delay, next stop
    end
    A-->>H: Arrivals and what they refer to
    H-->>C: JSON
```

### Decisions

**Use the concrete `*gtfs.Manager`, not an interface.** Tests already use a real
manager with real SQLite, and there is only one implementation. An interface
would be one more thing to keep in step. If change 2 lands, the field becomes a
`*gtfs.Snapshot`.

**Keep the database read memo in the context.** It belongs to `gtfsdb` and works
well. Only the trip status cache moves.

**Keep returning `models` types.** They describe JSON, so this is not a perfectly
clean boundary, but separate types would mean a lot of copying for little gain.

**Return errors and let handlers choose the status code.** Moved code never calls
`api.dbErrorResponse` or writes a response. Today it already doesn't, so this
only has to stay true.

**Keep log component names.** Moved code logs as `http_server`. Changing that
could break someone's log filters, so it is not part of a move.

## The hard part: `tripstatus` is wide

This is where the 52 names are used:

| Caller | Names it uses | Used by nobody else |
| --- | --- | --- |
| `arrivals` | 22 | 7 |
| Trips for location handler | 19 | 10 |
| Arrival and departure for stop handler | 17 | 2 |
| Trip for vehicle handler | 12 | 3 |
| Trip details handler | 11 | 0 |
| Trips for route handler | 10 | 0 |
| Vehicles for agency handler | 8 | 5 |

After a plain move, `tripstatus` is a separate package that still exposes its
insides. That is an improvement, because dependencies become visible and run one way,
but it is not yet a good API. Two follow-ups narrow it:

1. **Move whole questions, not helpers.** The trips for location handler uses
   10 names nobody else does, to work out which scheduled trips are inside a
   box. One method that answers that question could replace most of them.
2. **Build a single arrival in one place.** `arrivalAndDepartureForStopHandler`
   is 509 lines and assembles an arrival itself, in parallel with
   `buildScheduledArrival` and `attachTripStatus` in `arrivals`. It should call
   `arrivals` too.

The second one is **not a pure move**, because the two versions differ. One
difference looks like a bug. Trip status names the next and closest stops using
the *route's* agency, but the handler lists those stops in `references` under
the *requested stop's* agency. When the two agencies differ, the IDs do not
match. The `arrivals` code handles this case. I found this by reading the code
and have not reproduced it. Differences like this have to be checked against
the wiki before the versions are merged, so this needs its own issue.

## Plan

```mermaid
flowchart LR
    s1["1. shapematch<br/>trial"] --> gate{"Worth<br/>continuing?"}
    gate -->|"yes"| s2["2. situations<br/>and shared<br/>test fixture"]
    gate -->|"no"| stop["Stop, and keep<br/>shapematch"]
    s2 --> s3["3. references"]
    s2 --> s4["4. Builder inside<br/>restapi"]
    s4 --> s5["5. tripstatus"]
    s3 --> s6["6. arrivals"]
    s5 --> s6
    s6 --> s7["7. Narrow the<br/>exports"]

    classDef trial fill:#d1fae5,stroke:#047857,color:#111
    classDef big fill:#fde8c8,stroke:#b45309,color:#111
    class s1 trial
    class s4,s5 big
```

Each step is one issue and one pull request, and leaves the code in a sensible
state. Step 7 is several.

| Step | What happens | Open PRs touching these files |
| --- | --- | --- |
| 1 | Move projection code and polyline geometry, with their tests | 2, plus overlap in `trips_helper.go` and `scheduled_block_helper.go` |
| 2 | Move alert code. Add the shared test fixture | 3, shared with step 3 |
| 3 | Move reference building | 3, shared with step 2 |
| 4 | Change trip status methods from `RestAPI` to a builder type, still in `restapi` | 20 |
| 5 | Move the builder to `tripstatus`. Files and names change, logic does not | 20 |
| 6 | Move `arrivals_core.go` | 14 |
| 7 | Narrow the exports, as described above | 14 for the single-arrival handler |

Steps 4 and 5 are separate on purpose. Step 4 changes how the code is wired and
is easy to review as a normal diff. Step 5 is then only a move. Doing both at
once would hide the wiring changes inside a move of nearly 4,000 lines. Step 4
is also useful by itself, because it removes the hidden cache.

Within each pull request, put the file move in its own commit, so that Git can follow the
history.

## Tests

**Endpoint tests stay where they are, and must pass without edits to expected
results.** They are the main safety net.

Tests that call moved functions directly go with them. Most of that work is in
`tripstatus`: five test files hold about 9,300 lines, and all of them use
`createTestApi`.

### A shared fixture

Go does not let one package import another's test files, so the new packages
cannot use `createTestApi`. Step 2 adds a small package, for example
`internal/gtfstest`, that returns a loaded `gtfs.Manager` and a direction
calculator. `createTestApi` then uses it too.

**It must not reuse the current database path.** `restapi` tests load the
fixture into `testdata/raba-test.db`, and delete that file at the start and end
of the run. Go runs different packages' tests at the same time, so two packages
sharing the path would delete each other's database. The fixture should use a
temporary directory or an in-memory database.

### Continuous integration

`.github/workflows/go.yml` runs the race detector on a fixed list of packages:
`internal/gtfs`, `internal/restapi` and `gtfsdb`. **Moved code would drop out of
that check without any error.** Steps 5 and 6 must add the new packages to the
list.

`AGENTS.md` also needs updating at step 2, to say where new logic and its tests
belong.

## Risks

| Risk | What to do about it |
| --- | --- |
| Conflicts with open pull requests. 29 of the 92 open ones touch files in this plan | Agree timing with maintainers. Do step 5 when few trip status changes are open |
| A move changes behavior by accident | Keep moves free of other edits. Compare responses from the old and new builds for the same requests and time |
| The cache lives longer than before | Trips for location installs its cache for one part of the request only. A single builder widens that, so check this endpoint in step 4 |
| `git blame` is harder to follow | Separate move commits. `git blame -C` follows them |
| The work stops halfway | Every step stands alone. The worst case is some logic in packages and some still in `restapi` |

## Alternatives considered

**Leave it as it is.** This is reasonable if maintainers do not find this code
hard to change. It works and is well tested. The cost is that trip status,
references and handlers can keep growing into each other.

**One `transit` package instead of five.** This is much simpler, with no exports between
the parts. But it would be a 6,800-line package with the same internal tangle.
It is a fair fallback if `tripstatus` proves too hard to narrow.

**Only split the files, inside `restapi`.** Cheap, but it does not change what
can call what.

**Do step 4 and stop.** This gives explicit dependencies and removes the hidden
cache, with no exports and few moved tests. **If maintainers dislike the
number of packages, this is the best value.**

## Done when

- None of the five packages imports `net/http` or `internal/restapi`. A small
  test or lint rule keeps it that way.
- Endpoint tests pass with no changes to expected results, in both CGO and pure
  Go modes.
- The race detector covers the new packages.
- `tripstatus` exports clearly fewer than 52 names, and each one answers a
  question a handler would ask.

## Questions for maintainers

1. Is trip status or arrivals code painful to change today? If not, steps 4 to
   7 are hard to justify.
2. Would you accept step 1 as a trial, with no commitment to the rest?
3. Is there a good window for step 5, given the 20 open pull requests in those
   files?
4. Should this document move to the wiki? `docs/README.md` asks for new specs
   to go there.

`CONTRIBUTING.md` requires a triaged issue before any code change, so the next
action is to open one for step 1.

## Evidence

Measured at commit `0772cf13`. Open pull requests were counted on 23 December
2026.

- **Dependencies** come from Go's type checker, run over `restapi` with each
  declaration assigned to a package. The proposal used name matching, which
  overstated the tests affected: about 70 files, where the real number is 24.
- **Step 1 was tried** in a copy of the repository. Moving the projection code,
  the polyline functions and 19 of the tests took no logic changes. Two small test
  helpers had to be copied, because tests on both sides use them. `go vet`
  passed on the affected packages with both sets of build tags. The tests for
  `shapematch`, `restapi` and `cmd/api` passed with CGO. They were not run in
  pure Go mode.
- **Not tried:** steps 2 to 7. The dependency check shows they can compile
  without cycles. It says nothing about how the result feels to work with.
