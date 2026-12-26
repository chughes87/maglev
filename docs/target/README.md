# Maglev transit logic: architecture

> **Target design.** These pages describe Maglev as it would be when the work is
> finished. Most of it is not built yet. See [Status](#status).

Maglev answers questions about buses over HTTP. A handler deals with HTTP and asks
one question. The packages behind it work out the answer.

## The whole picture

An arrow means "uses". Numbers match the table below.

```mermaid
flowchart TB
    client["Client"]

    subgraph http["HTTP"]
        restapi["1. restapi<br/>Handlers"]:::handler
    end

    subgraph answers["Whole answers"]
        tripdetails["2. tripdetails"]:::answer
        arrivals["3. arrivals"]:::answer
    end

    subgraph parts["Parts of an answer"]
        tripstatus["4. tripstatus"]:::logic
        situation["5. situation"]:::logic
        reference["6. reference"]:::logic
        shapematch["7. shapematch"]:::logic
    end

    subgraph data["Data"]
        gtfs["8. gtfs.Manager"]:::data
        gtfsdb["8. gtfsdb"]:::data
    end

    client --> restapi
    restapi --> tripdetails & arrivals
    restapi -->|"simple endpoints"| reference
    tripdetails & arrivals --> tripstatus & reference
    arrivals --> situation
    tripstatus --> situation & reference & shapematch
    reference --> situation
    situation & reference --> data

    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef answer fill:#fef3c7,stroke:#b45309,color:#111
    classDef logic fill:#d1fae5,stroke:#047857,color:#111
    classDef data fill:#f3f4f6,stroke:#6b7280,color:#111
```

To keep this readable, some arrows to the data are left out. `tripdetails`,
`arrivals`, `tripstatus` and the simple handlers also read it.

## The objects

How the objects relate. Each one's page is linked in the table below.

```mermaid
flowchart TB
    API["RestAPI<br/>(handlers)"]:::handler

    subgraph server["One for the whole server"]
        Details["tripdetails.Assembler"]:::answer
        Arrivals["arrivals.Assembler"]:::answer
    end

    subgraph request["Created for each request"]
        Trips["tripstatus.Trips"]:::logic
        Trip["tripstatus.Trip"]:::logic
        Refs["reference.Collector"]:::logic
        Alerts["situation.Alerts"]:::logic
        Shape["shapematch.Shape"]:::logic
    end

    API -->|"asks"| Details & Arrivals
    Details & Arrivals -->|"create"| Trips & Refs
    Trips -->|"returns"| Trip
    Trip -->|"adds to"| Refs
    Trip -->|"returns"| Alerts
    Trip -->|"measures with"| Shape
    Refs -->|"publishes"| Alerts

    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef answer fill:#fef3c7,stroke:#b45309,color:#111
    classDef logic fill:#d1fae5,stroke:#047857,color:#111
```

Handlers for simple endpoints create a `reference.Collector` themselves. Everything
here except `Shape` and `Alerts` reads from the one `gtfs.Manager`, which holds the
`gtfsdb.Queries`.

## The parts

| | Package | Objects | What it does |
| --- | --- | --- | --- |
| 1 | [`restapi`](handlers.md) | `RestAPI` and its handlers | Reads the request, asks one question, chooses the status code, writes JSON |
| 2 | [`tripdetails`](trip-details.md) | [`Assembler`](trip-details.md#assembler) | Returns finished trip entries and their references |
| 3 | [`arrivals`](arrivals.md) | [`Assembler`](arrivals.md#assembler) | Returns finished arrivals and their references |
| 4 | [`tripstatus`](trip-status.md) | [`Trips`](trip-status.md#trips), [`Trip`](trip-status.md#trip) | Works out a vehicle's position, delay and next stop |
| 5 | [`situation`](situations.md) | [`Alerts`](situations.md#alerts) | Decides which ID each alert is published under |
| 6 | [`reference`](references.md) | [`Collector`](references.md#collector) | Looks up every stop, route, trip and agency a response names, and publishes its alerts |
| 7 | [`shapematch`](shape-matching.md) | [`Shape`](shape-matching.md#shape) | Says what is where along a trip's line |
| 8 | [`gtfs` and `gtfsdb`](data.md) | `Manager`, `Queries` | Hold the live and scheduled data |

## Rules that hold everywhere

1. **Dependencies run one way.** Logic packages never import `restapi` or
   `net/http`. A test enforces this.
2. **Handlers ask one question.** They don't create or connect the objects behind
   the answer.
3. **Packages export answers, not steps.** If callers must always do B after A,
   one function does both.
4. **Logic returns errors, and handlers choose the status code.**
5. **IDs passed between packages have no agency prefix.** `tA`, not `X_tA`.
   Prefixes are added when a response model is built, and never taken off again. An
   agency ID can contain an underscore, so `{agency}_{id}` can't be split reliably.
6. **Only three objects are shared between requests:** `gtfs.Manager` and the two
   `Assembler`s. A `Trips`, `Trip` or `Collector` belongs to one request, and isn't safe to
   share between goroutines.

## One request, start to finish

`GET /api/where/arrivals-and-departures-for-stop/1_75403.json`

```mermaid
sequenceDiagram
    participant H as Handler
    participant F as arrivals.Assembler
    participant T as tripstatus.Trip
    participant S as situation.Alerts
    participant R as reference.Collector

    H->>H: Check the ID and parameters
    H->>F: ForStop(query)
    F->>F: Load stop times in the window
    loop Each arrival
        F->>T: AtStop, Status
        T-->>F: Predicted times, position
        F->>T: AddStatusTo
        T->>R: Stops and trip it names
        F->>S: Alerts for the arrival
    end
    F->>S: Alerts for the stop and its routes
    F->>R: AddSituations
    F->>R: Build
    R-->>F: References
    F-->>H: Arrivals and references
    H->>H: Send JSON
```

## Which page do I need?

| I want to | Read |
| --- | --- |
| Add or change an endpoint | [Handlers](handlers.md) |
| Change what a trip endpoint returns | [Trip details](trip-details.md) |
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
| `reference` | A package on the fork, in the older 21-name form. `Collector` is prototyped |
| `situation` | A package on the fork, in the older 11-name form. `Alerts` is prototyped |
| `tripdetails` | Prototyped for `trip-details` only: `ForTrip` works |
| `tripstatus` | Prototyped as far as `ForTrip` needs. `OnRoute`, `InBounds`, `LocateVehicle`, `AtStop`, `Canceled` and `VehicleID` aren't built |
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
| `Trip.ScheduledNow` | `trip-details` drops the status of an untracked trip that isn't scheduled to be running. `trip-for-vehicle` doesn't, so `tripdetails` decides and `Trip` only supplies the fact |
| `ErrNotFound` in `tripdetails` and `arrivals` | A trip or arrival can be missing for several reasons, all of which give a 404 |
| One schedule type | `models.TripsSchedule` and `models.Schedule` produce the same JSON, so `Trip.Schedule` returns `models.Schedule` for every endpoint |
| Fail the request if a reference lookup fails | Clients can't tell an incomplete response from a complete one. **Some endpoints change behavior**, so maintainers need to agree |

That makes 26 names in `tripstatus`, 12 in `arrivals` and 12 in `tripdetails`.

An [object-oriented review](design-review.md) then moved the work of combining
objects out of the handlers. That page lists what changed and why.

### Not settled

- **`vehicles-for-agency`** builds its own status on purpose and doesn't fit
  `Trip`. It keeps its own code until issue #2028 is resolved.
- **Schedules.** Three functions build them today: `BuildTripSchedule`,
  `buildScheduleForTrip` and `buildScheduleFromMemory`. Compare how they behave
  before merging them.
- **[Loading lists in batches](trip-status.md#lists-load-in-batches)** behind a
  `Trip` is the hardest part to build, and hasn't been tried. Try it next, with
  `trips-for-route`.
