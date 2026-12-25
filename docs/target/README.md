# Maglev transit logic: architecture

> **Target design.** These pages describe Maglev as it would be when the work is
> finished. Most of it is not built yet. See [Status](#status).

Maglev answers questions about buses over HTTP. HTTP handling lives in one
package, and each kind of question has its own package behind it.

## The whole picture

An arrow means "uses". Numbers match the table below.

```mermaid
flowchart TB
    client["Client"]

    subgraph http["HTTP"]
        restapi["1. restapi<br/>Handlers"]:::handler
    end

    subgraph logic["Transit logic: no HTTP"]
        arrivals["2. arrivals<br/>What is coming to this stop?"]:::logic
        tripstatus["3. tripstatus<br/>Where is this bus,<br/>and how late?"]:::logic
        situation["4. situation<br/>Which alerts apply?"]:::logic
        reference["5. reference<br/>What does this<br/>response mention?"]:::logic
        shapematch["6. shapematch<br/>Where are stops<br/>along a line?"]:::logic
    end

    subgraph data["Data"]
        gtfs["7. gtfs.Manager<br/>Live vehicles, delays, alerts"]:::data
        gtfsdb["7. gtfsdb<br/>Timetable, in SQLite"]:::data
    end

    client --> restapi
    restapi --> arrivals & tripstatus & situation & reference
    arrivals --> tripstatus & situation & reference
    tripstatus --> situation & shapematch
    situation & reference --> data
    arrivals & tripstatus --> data

    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef logic fill:#d1fae5,stroke:#047857,color:#111
    classDef data fill:#f3f4f6,stroke:#6b7280,color:#111
```

One arrow is left out to keep this readable: handlers also load the record the
client asked for from `gtfsdb`.

## The objects

How the objects relate. Each one's page is linked in the table below.

```mermaid
flowchart TB
    API["RestAPI<br/>(handlers)"]:::handler

    subgraph request["Created for each request"]
        Finder["arrivals.Finder"]:::logic
        Result["arrivals.Result"]:::logic
        Trips["tripstatus.Trips"]:::logic
        Trip["tripstatus.Trip"]:::logic
        Refs["reference.Set"]:::logic
        Alerts["situation.Set"]:::logic
    end

    Manager["gtfs.Manager<br/>(one for the whole server)"]:::data
    Queries["gtfsdb.Queries"]:::data

    API -->|"creates"| Finder & Trips & Refs & Alerts
    Finder -->|"returns"| Result
    Finder -->|"uses"| Trips
    Trips -->|"returns"| Trip
    Trip -->|"returns"| Alerts
    Result -->|"adds to"| Refs & Alerts
    request ----> Manager
    Manager -->|"holds"| Queries

    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef logic fill:#d1fae5,stroke:#047857,color:#111
    classDef data fill:#f3f4f6,stroke:#6b7280,color:#111
```

The arrow from the large box means that the objects in it read from
`gtfs.Manager`. `Result` is the exception: it only holds what `Finder` found.
`shapematch` isn't shown because it has functions but no objects.

## The parts

| | Package | Objects | What it does |
| --- | --- | --- | --- |
| 1 | [`restapi`](handlers.md) | `RestAPI` and its handlers | Reads the request, asks the other packages, chooses the status code, writes JSON |
| 2 | [`arrivals`](arrivals.md) | [`Finder`](arrivals.md#finder), [`Result`](arrivals.md#result) | Finds, predicts, sorts and limits arrivals |
| 3 | [`tripstatus`](trip-status.md) | [`Trips`](trip-status.md#trips), [`Trip`](trip-status.md#trip) | Works out a vehicle's position, delay and next stop |
| 4 | [`situation`](situations.md) | [`Set`](situations.md#set) | Collects alerts and publishes them |
| 5 | [`reference`](references.md) | [`Set`](references.md#set) | Looks up every stop, route, trip and agency a response names |
| 6 | [`shapematch`](shape-matching.md) | Functions only | Places stops along a route's line |
| 7 | [`gtfs` and `gtfsdb`](data.md) | `Manager`, `Queries` | Hold the live and scheduled data |

## Rules that hold everywhere

1. **Dependencies run one way.** Logic packages never import `restapi` or
   `net/http`. A test enforces this.
2. **Packages export answers, not steps.** If callers must always do B after A,
   one function does both.
3. **Logic returns errors, and handlers choose the status code.**
4. **IDs passed between packages have no agency prefix.** `tA`, not `X_tA`.
   Prefixes are added when a response model is built.
5. **Most objects live for one request.** Create a `Trips`, `Finder` or
   either `Set` in the handler and let it go at the end. None is safe to share
   between goroutines. Only `gtfs.Manager` lives as long as the server.

## One request, start to finish

`GET /api/where/arrivals-and-departures-for-stop/1_75403.json`

```mermaid
sequenceDiagram
    participant H as Handler
    participant F as arrivals.Finder
    participant T as tripstatus.Trip
    participant E as Entry alerts<br/>(situation.Set)
    participant A as All alerts<br/>(situation.Set)
    participant R as reference.Set

    H->>H: Check the ID and parameters
    H->>F: ForStop(query)
    F->>F: Load stop times in the window
    loop Each arrival
        F->>T: AtStop, Status
        T-->>F: Predicted times, position
    end
    F-->>H: Result
    H->>F: AddStopAlerts, AddRouteAlerts
    F->>E: Alerts for the stop itself
    H->>A: Merge the entry alerts
    H->>F: Result.AddTo(refs, alerts)
    F->>R: Stops, routes and trips mentioned
    F->>A: Alerts on each arrival
    H->>E: IDs, for the entry
    H->>A: References
    H->>R: Build
    R-->>H: References
    H->>H: Send JSON
```

## Which page do I need?

| I want to | Read |
| --- | --- |
| Add or change an endpoint | [Handlers](handlers.md) |
| Fix a wrong position, delay or next stop | [Trip status](trip-status.md) |
| Fix a wrong or missing arrival | [Arrivals](arrivals.md) |
| Fix something missing from `references` | [References](references.md) |
| Fix a missing or misnamed alert | [Situations](situations.md) |
| Fix a stop placed wrongly along a route | [Shape matching](shape-matching.md) |
| Add a query or read live data | [Data](data.md) |

## Status

*Delete this section, and the note at the top of each page, when the work is
done.*

| Part | Today |
| --- | --- |
| `reference` | A package on the fork, in the older 21-name form. `Set` is prototyped, not merged |
| `situation` | A package on the fork, in the older 11-name form. `Set` is a sketch |
| `tripstatus`, `arrivals` | Still inside `restapi`. A sketch |
| `shapematch` | Still inside `restapi`. The move was tried in a throwaway copy |
| `gtfs`, `gtfsdb` | Exist as described |

### Decided while writing these pages

The [earlier sketches](../narrow-interfaces.md) left gaps that finished
documentation can't. These choices fill them, and are open to change:

| Choice | Why |
| --- | --- |
| `Trip.Frequency` | `trip-details` and `trip-for-vehicle` publish a frequency even when the client doesn't ask for status |
| `Trip.ScheduledNow` | `trip-details` drops the status of an untracked trip that isn't scheduled to be running. `trip-for-vehicle` doesn't, so the handler decides and `Trip` only supplies the fact |
| `Finder.StopAgencies`, `AddStopAlerts`, `AddRouteAlerts` | The location endpoint publishes stop IDs and stop alerts even when nothing is arriving |
| `arrivals.ErrNotFound` | One arrival can be missing for several reasons, all of which give a 404 |
| Fail the request if a reference lookup fails | Clients can't tell an incomplete response from a complete one. **Some endpoints change behavior**, so maintainers need to agree |

That makes 22 names in `tripstatus` and 15 in `arrivals`. The sketches
estimated about 20 and about 12.

An [object-oriented review](design-review.md) then changed `tripstatus` and how
arrivals collect alerts. It also lists suggestions that are still open.

### Not settled

- **`vehicles-for-agency`** builds its own status on purpose and doesn't fit
  `Trip`. It keeps its own code until issue #2028 is resolved.
- **One snapshot per request** (#2543) and **a typed ID** (#2544) are separate
  proposals. Either would change some signatures here.
