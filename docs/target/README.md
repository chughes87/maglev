# Maglev transit logic: architecture

> **Target design.** These pages describe Maglev as it would be when the work is
> finished. Most of it is not built yet. See [Status](#status).

Maglev answers questions about buses over HTTP. A handler deals with HTTP and asks
one question. The packages behind it work out the answer.

## The objects

How the objects relate. Each one's page is linked in the table below.

```mermaid
flowchart TB
    API["restapi handlers<br/>respondWithReferences"]:::handler

    subgraph request["Created for each request"]
        Trips["tripstatus.Trips"]:::answer
        Trip["tripstatus.Trip"]:::logic
        Run["tripstatus.Run"]:::logic
        Mentions["reference.Mentions"]:::logic
        Alerts["situation.Alerts"]:::logic
        Shape["shapematch.Shape"]:::logic
    end

    subgraph server["Can be shared by every request"]
        Arrivals["arrivals.Assembler<br/>(not redesigned yet)"]:::answer
        Builder["reference.Builder"]:::logic
        Data["gtfs.Manager<br/>and gtfsdb"]:::data
    end

    API -->|"1. asks"| Trips & Arrivals
    API -->|"2. builds references with"| Builder
    Arrivals -->|"creates"| Trips
    Trips & Arrivals -->|"return"| Mentions
    Trips -->|"finds"| Trip & Run
    Trip -->|"returns"| Alerts
    Trip & Run -->|"measure with"| Shape
    Builder -->|"loads"| Mentions
    Trips & Arrivals & Builder -->|"read"| Data

    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef answer fill:#fef3c7,stroke:#b45309,color:#111
    classDef logic fill:#d1fae5,stroke:#047857,color:#111
    classDef data fill:#f3f4f6,stroke:#6b7280,color:#111
```

Yellow objects give whole answers, and green ones give parts of an answer. Handlers for
simple endpoints read the data and fill in a `reference.Mentions` themselves.

## The parts

| Package | Objects | What it does |
| --- | --- | --- |
| [`restapi`](handlers.md) | `RestAPI` and its handlers | Reads the request, asks one question, chooses the status code, writes JSON |
| [`tripstatus`](trip-status.md) | [`Trips`](trip-status.md#trips), [`Trip` and `Run`](trip-status.md#trip-and-run) | Returns finished trip entries and what they mention. Works out where a bus is and how late |
| [`arrivals`](arrivals.md) | [`Assembler`](arrivals.md#assembler) | Returns finished arrivals and what they mention |
| [`situation`](situations.md) | [`Alerts`](situations.md#alerts) | Decides which ID each alert is published under |
| [`reference`](references.md) | [`Mentions`](references.md#mentions), [`Builder`](references.md#builder) | Records what a response mentions, then loads the details |
| [`shapematch`](shape-matching.md) | [`Shape`](shape-matching.md#shape) | Says what is where along a trip's line |
| [`gtfs` and `gtfsdb`](data.md) | `Manager`, `Queries` | Hold the live and scheduled data |

## Rules that hold everywhere

1. **Dependencies run one way.** Logic packages never import `restapi` or
   `net/http`. A test enforces this.
2. **Handlers ask one question.** A [shared
   function](handlers.md#the-shared-pattern) builds the references and sends the answer.
   Handlers don't look at what the entry mentions.
3. **Packages export answers, not steps.** If callers must always do B after A,
   one function does both.
4. **Logic returns errors, and handlers choose the status code.**
5. **IDs passed between packages have no agency prefix.** `tA`, not `X_tA`.
   Prefixes are added when a response model is built, and never taken off again. An
   agency ID can contain an underscore, so `{agency}_{id}` can't be split reliably.
6. **An entry and its mentions are made together,** and travel together. References
   belong to the whole response, so they are built once, at the end.
7. **Only `gtfs.Manager`, `reference.Builder` and `arrivals.Assembler` can be shared
   between requests.** A `Trips`, `Trip`, `Run` or `Mentions` belongs to one request,
   and isn't safe to share between goroutines.

## One request, start to finish

`GET /api/where/trip-details/1_12345.json`

```mermaid
sequenceDiagram
    participant H as respondWithReferences
    participant P as parseTripDetails
    participant S as tripstatus.Trips
    participant R as reference.Builder

    H->>P: request
    P-->>H: question
    H->>S: Describe(question)
    S-->>H: entry and mentions
    H->>R: Build(mentions)
    R-->>H: references
    H->>H: send the response
```

The other trip endpoints work the same way, with a different question. Arrivals handlers
ask `arrivals.Assembler`.

## Which page do I need?

| I want to | Read |
| --- | --- |
| Add or change an endpoint | [Handlers](handlers.md) |
| Change what a trip endpoint returns | [Trips](trip-status.md#how-the-endpoints-differ) |
| Fix a wrong position, delay or next stop | [Trips](trip-status.md) |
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
| `reference` | A package on the fork, in the older 21-name form. `Mentions` and `Builder.Build` are prototyped, and seven endpoints use them |
| `situation` | A package on the fork, in the older 11-name form. `Alerts` is prototyped |
| `tripstatus` | Prototyped for `trip-details`: `Describe`, `Find`, `Trip`, and `Run.StatusFor`. The other `Describe` methods, `AtStop`, `Canceled` and `VehicleID` aren't built |
| `respondWithReferences` | Prototyped. Only `trip-details` uses it. `listResponse` isn't built |
| `arrivals` | Still inside `restapi`. A sketch |
| `utils.RequestTime` | Prototyped. Other handlers still pass the text around, or parse it twice |
| `models.TripListEntry` | New. Replaces two identical types, `TripsForRouteListEntry` and `TripsForLocationListEntry` |
| `shapematch` | Prototyped, with `Shape`. `restapi` still has its own copy |
| `gtfs`, `gtfsdb` | Exist as described |

The prototype is on the fork's [`prototype-trip-details`](https://github.com/chughes87/maglev/tree/prototype-trip-details) branch, with
[its own docs](https://github.com/chughes87/maglev/tree/prototype-trip-details/docs/prototype). It isn't merged.
[What it changed here](design-review.md#what-the-prototype-changed) is listed in the
design review.

### Decided while writing these pages

The [earlier sketches](../narrow-interfaces.md) left gaps that finished
documentation can't. These choices fill them, and are open to change:

| Choice | Why |
| --- | --- |
| `Trip.Frequency` | `trip-details` and `trip-for-vehicle` publish a frequency even when the client doesn't ask for status |
| `Trip.ScheduledNow` | `trip-details` drops the status of an untracked trip that isn't scheduled to be running. `trip-for-vehicle` doesn't, so each `Describe` method decides and `Trip` only supplies the fact |
| `ErrNotFound` in `tripstatus` and `arrivals` | A trip or arrival can be missing for several reasons, all of which give a 404 |
| One schedule type | `models.TripsSchedule` and `models.Schedule` produce the same JSON, so `Trip.Schedule` returns `models.Schedule` for every endpoint |
| Fail the request if a reference lookup fails | Clients can't tell an incomplete response from a complete one. **Some endpoints change behavior**, so maintainers need to agree |

An [object-oriented review](design-review.md) then moved the work of combining
objects out of the handlers. That page lists what changed and why.

### Not settled

- **`vehicles-for-agency`** builds its own status on purpose and doesn't fit
  `Trip`. It keeps its own code until issue #2028 is resolved.
- **Schedules.** Three functions build them today: `BuildTripSchedule`,
  `buildScheduleForTrip` and `buildScheduleFromMemory`. Compare how they behave
  before merging them.
- **[Lists of trips](trip-status.md#lists-of-trips)** are the hardest part to build,
  and haven't been tried. Try them next, with `trips-for-route`.
- **`arrivals`** hasn't been prototyped or reviewed since `tripdetails` was removed. Its
  `Assembler` may not be needed either.
- **Whether `respondWithReferences` fits more than `trip-details`.** `trips-for-route`
  will show. If it needs an option, use the separate steps instead.
