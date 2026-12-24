# Architecture improvement proposal

**Status:** draft for discussion. Nothing here has been implemented.

This proposal builds on [architecture.md](architecture.md), which describes how
Maglev works today. Measurements are from commit `a4af817d` and leave out
tests unless they say otherwise.

## Summary

Maglev's foundations are sound and should stay: the single process, SQLite
with `sqlc`, the standard library router, and the lock-free real-time
snapshot. The problem is where the transit logic lives. Most of it is inside
the HTTP package, and the shared vocabulary (IDs, distances, service days) is
plain strings and numbers handled by a `utils` package.

I recommend four changes, in this order:

| | Change | Why | Size | Risk |
| --- | --- | --- | --- | --- |
| 1 | Replace `utils` with packages named for what they do | Clear names, no import cycles; makes change 3 tidier | Small | Low |
| 2 | Give each request one fixed real-time snapshot | One response can currently mix data from two polls | Medium | Low to medium |
| 3 | Move transit logic out of `restapi` | Makes it possible to understand, test and reuse it without HTTP | Large | Medium |
| 4 | Add an ID type | Lets the compiler catch mixed-up IDs | Medium, gradual | Low |

If only one thing gets done, do change 1. It is cheap and useful by itself.
Change 3 has the largest benefit, and the largest cost.

## What the code shows

**`utils` is several packages in one.** Its 12 files cover IDs, service-day
arithmetic, geometry, polylines, request parsing, validation, route sorting,
stop ordering and query batching. It imports `gtfsdb` and `models`, so neither
of those can use it. It also contains a second compass implementation
(`direction.go`) that only its own tests call; the code in use is in
`internal/compass`.

**`restapi` is two layers in one.** About 8,150 of its 21,431 lines are in
files that never mention an HTTP request or response. They calculate things
such as where a bus is on its block. Because these functions are methods on
`RestAPI`, they can reach every dependency, and nothing marks the boundary.
Some handlers are also very long:

| Handler | Lines |
| --- | --- |
| `arrivalAndDepartureForStopHandler` | 509 |
| `tripsForRouteHandler` | 447 |
| `vehiclesForAgencyHandler` | 347 |
| `scheduleForRouteHandler` | 330 |

**A request can see two versions of the live data.** Each `Manager` method
loads the current snapshot for itself. If a poll finishes while a request is
running, later calls get newer data than earlier ones. `GetVehicleForTrip`
loads the snapshot twice in a single call, and `blockTripUpdates` loads it once
per trip in a block. I found this by reading the code. I have not seen it cause
a wrong response, and the chance on any one request is small.

**IDs are untyped.** `restapi` calls `utils.FormCombinedID` in 165 places.
Whether a string holds `75403` or `1_75403` is recorded only in variable names
and comments. `candidateRouteIDs` tries every possible split of a route ID to
cope. The newer `consolidation` package already has a better answer, a
`StopID` struct with separate agency and code fields.

**Feed state is spread over many maps.** `Manager` has 17 maps keyed by feed
ID. Clearing one feed means updating 13 of them correctly, in
`clearFeedData`.

## Target structure

### Today

```mermaid
flowchart TD
    subgraph restapi["restapi: 21,431 lines"]
        handlers["Handlers and middleware"]
        logic["Trip status, arrivals,<br/>references, shape matching"]
        handlers <--> logic
    end
    gtfs["gtfs"]
    utils["utils"]
    models["models"]
    gtfsdb["gtfsdb"]

    restapi --> gtfs
    restapi --> utils
    restapi --> models
    restapi --> gtfsdb
    gtfs --> utils
    gtfs --> models
    gtfs --> gtfsdb
    utils --> models
    utils --> gtfsdb
    models --> gtfsdb

    classDef watch fill:#fde8c8,stroke:#b45309,color:#111
    class logic,utils watch
```

### Proposed

```mermaid
flowchart TD
    subgraph http["HTTP layer"]
        restapi["restapi<br/>about 13,000 lines"]
    end
    subgraph domain["Transit logic: no HTTP"]
        arrivals["arrivals"]
        references["references"]
        tripstatus["tripstatus"]
        situations["situations"]
        shapematch["shapematch"]
    end
    subgraph data["Data"]
        gtfs["gtfs"]
        gtfsdb["gtfsdb"]
    end
    subgraph vocab["Vocabulary: imports no other layer"]
        entityid["entityid"]
        geo["geo"]
        servicedate["servicedate"]
    end

    restapi --> arrivals
    restapi --> references
    restapi --> tripstatus
    arrivals --> references
    arrivals --> tripstatus
    arrivals --> situations
    tripstatus --> situations
    tripstatus --> shapematch
    domain --> data
    domain --> vocab
    gtfs --> gtfsdb
    data --> vocab

    classDef new fill:#d1fae5,stroke:#047857,color:#111
    class arrivals,references,tripstatus,situations,shapematch,entityid,geo new
```

Green marks new packages. `models` is left out to keep the diagram readable: it
stays as it is, and the domain packages keep returning its types. A few direct
arrows from `restapi` to lower layers are also left out.

Dependencies point one way, down. The compiler enforces that, because Go
rejects import cycles.

## Change 1: replace `utils`

Each function moves to where a reader would look for it. No behavior changes.

```mermaid
flowchart LR
    subgraph before["internal/utils"]
        ids["ID functions<br/>in api.go"]
        time["Service-day functions<br/>in api.go"]
        geom["geometry.go, polyline.go,<br/>latitude and longitude checks"]
        parse["Parameter parsing and<br/>validation, http.go"]
        sorting["sort.go, stop_order.go,<br/>filters.go, string_utils.go"]
        batch["batches.go"]
        wheel["Wheelchair mapping<br/>in api.go"]
        dir["direction.go"]
    end

    ids --> entityid["entityid (new)"]
    geom --> geo["geo (new)"]
    time --> servicedate["servicedate"]
    parse --> restapi["restapi"]
    sorting --> restapi
    batch --> gtfsdb["gtfsdb"]
    wheel --> models["models"]
    dir --> del["Delete: unused"]

    classDef new fill:#d1fae5,stroke:#047857,color:#111
    classDef gone fill:#fee2e2,stroke:#b91c1c,color:#111
    class entityid,geo new
    class del gone
```

Details to settle:

- `ContainsLetterOrDigit` is used by both `gtfs` and `restapi`, so it moves to
  `gtfs`.
- `MapValues` could become standard library calls, but
  `slices.Collect(maps.Values(m))` returns nil for an empty map, which can turn
  a JSON `[]` into `null`. Keep the current function as an unexported helper in
  `restapi`.
- The search radius constants that `gtfs` reads from `models` move to `gtfs`.
  Then `gtfs` no longer depends on the JSON types.
- `AGENTS.md` tells contributors to add parsing functions to
  `internal/utils/api.go` and `validation.go`. **That rule has to change in the
  same pull request.**

**Done when** `internal/utils` no longer exists and all tests pass with no
changes to expected results.

## Change 2: one snapshot per request

```mermaid
sequenceDiagram
    participant H as Request
    participant M as Manager
    participant P as Poller

    rect rgb(254, 226, 226)
    Note over H,P: Today
    H->>M: GetTripUpdatesForTrip
    M-->>H: From snapshot 1
    P->>M: Publish snapshot 2
    H->>M: GetVehicleForTrip
    M-->>H: From snapshot 2
    end

    rect rgb(209, 250, 229)
    Note over H,P: Proposed
    H->>M: Realtime
    M-->>H: Snapshot 1
    P->>M: Publish snapshot 2
    H->>H: Trip updates from snapshot 1
    H->>H: Vehicle from snapshot 1
    end
```

The immutable snapshot already exists as the unexported type
`mergedRealtime`. The change is to export it as `gtfs.Snapshot`, move the read
methods onto it, and have each request load it once:

```go
rt := api.GtfsManager.Realtime() // *gtfs.Snapshot, never changes
updates := rt.TripUpdatesForTrip(tripID)
vehicle, err := rt.VehicleByID(agencyID, vehicleID)
```

Existing `Manager` methods can call the snapshot during the transition, so
handlers can move one at a time. An old snapshot stays in memory until the last
request using it finishes.

A natural follow-up, internal to `gtfs`, is to replace the per-feed maps with
one struct:

```go
type feedState struct {
    trips    []gtfs.Trip
    vehicles []gtfs.Vehicle
    alerts   []gtfs.Alert
    // ... agencies, timestamps, retained vehicles
}

feeds map[string]*feedState // replaces 16 maps
```

`feedAgencyFilter` stays separate because it is read-only configuration.
Clearing a feed must still keep the few values that `clearFeedData` keeps on
purpose, such as the last applied vehicle timestamp.

**Done when** a test publishes a new snapshot partway through a request and the
response uses only the first one.

## Change 3: move transit logic out of `restapi`

The detailed design is in
[design-extract-transit-logic.md](design-extract-transit-logic.md). It is newer
than this section and replaces it where they differ.

| New package | Comes from | Lines | Test files that mention its functions |
| --- | --- | --- | --- |
| `shapematch` | `stop_projection*.go` | 711 | 1 |
| `situations` | alert code in `reference_utils.go`, `situation_reference_helpers.go` | part of 1,297 | 8 |
| `tripstatus` | `trips_helper.go`, `scheduled_block_helper.go`, `trip_updates_helper.go`, `trip_update_vehicle.go`, `vehicles_helper.go`, two small files | 5,075 | 12 |
| `references` | the rest of `reference_utils.go` | part of 1,297 | 3 |
| `arrivals` | `arrivals_core.go` | 1,646 | 5 |

The table is in the order I would do the work. Test counts come from Go's
type checker. 24 of the 123 test files are affected in all.

### Is it feasible?

I checked which names each group of files uses from the others. The split is
workable, but not by moving whole files. These links would cause import cycles
and need fixing first:

- Trip status and references use each other. The shared part is alert handling,
  which is why `situations` is its own package. Without it, references needs
  neither of the other two.
- `references` uses `extractBareEntityID` from `arrivals_core.go`. It belongs in
  `entityid`.
- `shapematch` uses `wrapLongitude` from the trip status code. It belongs in
  `geo`.
- The logic also uses a few helpers in handler files, such as
  `loadAgencyLocation`, `parentStationID`, `getPredictedTimes` and
  `shapePointsByShapeIDs`. Each moves down with the code that needs it.

### What the code would look like

The logic now hangs off `RestAPI`, and its caches travel in the request
context. It would become an ordinary struct, created for each request, that
lists exactly what it needs:

```go
// package tripstatus
type Builder struct {
    queries  *gtfsdb.Queries
    realtime *gtfs.Snapshot
    clock    clock.Clock
    cache    *snapshotCache // was carried in context
}

func (b *Builder) Status(ctx context.Context, in Input) (*models.TripStatus, *Extras, error)
```

A handler is then left with HTTP work:

```mermaid
flowchart LR
    subgraph handler["restapi handler"]
        p["Parse and<br/>validate"] --> dom["Call domain<br/>package"] --> w["Write JSON<br/>or error"]
    end
    dom --> domain["arrivals, tripstatus,<br/>references"]
    domain --> snap["Real-time<br/>snapshot"]
    domain --> db[("SQLite")]
```

The longest handlers get shorter as part of this. Avoid rewriting them
separately first.

**Done when** no package under the domain layer imports `net/http`, and the
endpoint tests pass without changes to expected results.

### The cost

This is the change to think hardest about:

- 24 of the 123 `restapi` test files use code that would move.
  Tests that go through an endpoint keep working. Tests that call an internal
  function have to move with it.
- These are among the most frequently edited files in the project, so open
  pull requests will conflict. Move one package at a time, in moves that change
  no behavior, and agree the timing with maintainers.

## Change 4: an ID type

```go
// package entityid
type ID struct {
    Agency string
    Code   string
}

func Parse(s string) (ID, error)  // "1_75403" to {1, 75403}
func (id ID) String() string      // back to "1_75403"
```

Go structs like this can be compared and used as map keys. Convert at the
edges: parse when a request arrives, and format when JSON is written.

```mermaid
flowchart LR
    url["URL<br/>1_75403"] -->|"Parse"| id["entityid.ID<br/>Agency 1, Code 75403"]
    id -->|"id.Code"| db[("Database")]
    id -->|"id.String"| json["JSON<br/>1_75403"]
```

Two behaviors to preserve: `FormCombinedID` returns an empty string if either
part is empty, and parsing splits at the first underscore. An agency ID that
itself contains an underscore stays ambiguous, because that is a limit of the
API's ID format.

Adopt this gradually, in new packages first. Converting all 165 calls in one
pull request is not worth the disruption.

## Suggested order

```mermaid
flowchart LR
    c0["Cleanup"] --> c1["1. Replace utils"]
    c1 --> s1["3a. shapematch<br/>and situations"]
    c2["2. Snapshot<br/>per request"] --> s2["3b. tripstatus"]
    s1 --> s2
    s2 --> s3["3c. references<br/>and arrivals"]
    c1 --> c4["4. ID type<br/>gradual"]
```

Changes 1 and 2 are independent and can go in either order. It is safe to stop
after any box: each step is an improvement alone.

**Cleanup** covers small things found along the way:

- Delete `internal/utils/direction.go` and its tests.
- `gtfs_manager_mock.go` adds `Mock...` methods to the production `Manager`, and
  `internal/models/test_helpers.go` imports `testing`. Move them to test-only
  packages. The mocks use private fields, so do that part after change 2.
- Rename `internal/restapi/test_helper.go` to end in `_test.go`, so that it is
  left out of production builds.
- Comments in `gtfs_manager.go` tell callers to hold `manager.RLock()`, which
  no longer exists.

## What I would leave alone

- **No repository interfaces over the database.** `sqlc` already provides a
  typed layer, and tests use real SQLite. Wrapping the 53 queries `restapi`
  uses would add code and hide nothing useful.
- **No dependency injection framework.** The wiring in `cmd/api/app.go` is
  short and readable.
- **No separate database, domain and JSON versions of every type.** Mapping
  between three sets of structs would cost more than it saves. Reconsider if the
  API ever needs a second version.
- **No split into several services.** The config already has a `role` setting
  (`all`, `ingester`, `server`) that has no effect yet. A clearer line between
  ingestion and requests would help that work, but it is a separate decision.
- **No move of `gtfsdb` into `internal/`.** It would touch many files for little
  benefit.

## Before starting

`CONTRIBUTING.md` requires a triaged issue before any code change, and one
focused pull request per issue. The first step is to open an issue for change
1 and ask maintainers whether they agree with the direction of change 3.

Questions for maintainers:

1. Is there appetite for change 3, given the open pull requests it would
   affect?
2. Is mixing two real-time polls in one response worth fixing on its own, ahead
   of the restructuring?
3. Should these documents move to the wiki? `docs/README.md` asks for new specs
   to go there.
