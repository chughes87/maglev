# Narrower interfaces: before and after in diagrams

Part of [the overview](narrow-interfaces.md). Each pair shows the same work
before and after narrowing.

"Before" is the code on the `extract-reference` branch, where `reference` and
`situation` are already packages, and trip status and arrivals are still inside
`restapi`. "After" is the proposal. Only `reference.Set` has been prototyped.

**The proposal has changed since.** Handlers no longer create these objects
themselves. See [the target architecture](target/README.md) for the current design.

| Color | Meaning |
| --- | --- |
| Blue | A handler |
| Red | A step the caller must know about |
| Green | A type or method the caller uses instead |
| Gray | Hidden inside a package, or data |

## 1. The whole system

An arrow means "calls".

### Before

```mermaid
flowchart TB
    subgraph restapi["restapi"]
        H["Handlers"]:::handler
        A["Arrivals helpers"]:::step
        T["Trip status helpers"]:::step
    end
    R["reference<br/>21 exported names"]:::step
    S["situation<br/>11 exported names"]:::step
    D["gtfs.Manager and gtfsdb<br/>real-time and static data"]:::inside

    H --> A & T & R & S & D
    A --> T & R & S & D
    T --> S & D
    R --> D
    S --> D
    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef step fill:#fee2e2,stroke:#b91c1c,color:#111
    classDef narrow fill:#d1fae5,stroke:#047857,color:#111
    classDef inside fill:#f3f4f6,stroke:#6b7280,color:#111
```

### After

```mermaid
flowchart TB
    subgraph restapi["restapi"]
        H["Handlers"]:::handler
    end
    A["arrivals.Finder<br/>about 12 names"]:::narrow
    T["tripstatus.Trips<br/>about 20 names"]:::narrow
    R["reference.Set<br/>7 names"]:::narrow
    S["situation.Set<br/>7 names"]:::narrow
    D["gtfs.Manager and gtfsdb<br/>real-time and static data"]:::inside

    H --> A & T & R & S
    H -->|"look up the trip or stop<br/>that was asked for"| D
    A --> T & R & S & D
    T --> S & D
    R --> D
    S --> D
    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef step fill:#fee2e2,stroke:#b91c1c,color:#111
    classDef narrow fill:#d1fae5,stroke:#047857,color:#111
    classDef inside fill:#f3f4f6,stroke:#6b7280,color:#111
```

The boxes and most of the arrows stay the same. What changes is **how much the
caller must know to use each arrow**. The rest of this page looks at one
package at a time.

## 2. `reference`: looking up what a response mentions

### Before

Each handler picks its own steps.

```mermaid
flowchart LR
    TD["trip-details"]:::handler
    SR["stops-for-route"]:::handler
    VA["vehicles-for-agency"]:::handler

    S1["BuildStopReferences<br/>AndRouteIDsForStops"]:::step
    S2["BuildRouteReferences"]:::step
    S3["AppendTripRouteReferences"]:::step
    S4["AppendRouteAgencyReference"]:::step
    S5["MissingParentStops"]:::step
    S6["RouteReferenceFromStopRow"]:::step

    TD --> S1 & S2 & S3
    TD -.->|"forgotten: #2597"| S4
    SR --> S2 & S4 & S5
    VA --> S1 & S4 & S6
    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef step fill:#fee2e2,stroke:#b91c1c,color:#111
    classDef narrow fill:#d1fae5,stroke:#047857,color:#111
    classDef inside fill:#f3f4f6,stroke:#6b7280,color:#111
```

The dotted arrow is the missing-agency bug. Nothing tells the author of
`trip-details` that the step exists.

### After

Handlers add IDs. `Build` follows the links between records.

```mermaid
flowchart LR
    TD["trip-details"]:::handler
    SR["stops-for-route"]:::handler
    VA["vehicles-for-agency"]:::handler

    subgraph ref["reference.Set"]
        ADD["AddTrip, AddStop<br/>AddRoute, AddAgency"]:::narrow
        B["Build"]:::narrow
        TR["Trips"]:::inside
        ST["Stops"]:::inside
        RO["Routes"]:::inside
        AG["Agencies"]:::inside
        ADD --> B
        B --> TR & ST
        ST -->|"parent station"| ST
        TR -->|"its route"| RO
        ST -->|"routes serving it"| RO
        RO -->|"its agency"| AG
    end

    TD & SR & VA --> ADD
    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef step fill:#fee2e2,stroke:#b91c1c,color:#111
    classDef narrow fill:#d1fae5,stroke:#047857,color:#111
    classDef inside fill:#f3f4f6,stroke:#6b7280,color:#111
```

The "its agency" arrow now exists once, so no handler can forget it.

## 3. `situation`: finding alerts

This shows `arrivals-and-departures-for-stop`, simplified.

### Before

The handler carries a list of `Ref` between functions. The entry's IDs and the
alerts in `references` match only if it passes matching lists to both.

```mermaid
flowchart LR
    H["Handler"]:::handler
    C["Collector.Add"]:::step
    RF["Collector.Refs"]:::step
    I["IDsFromRefs"]:::step
    B["BuildReferences"]:::step
    E["entry.situationIds"]:::inside
    X["references.situations"]:::inside

    H -->|"alerts and<br/>first agency ID"| C
    C --> RF
    RF -->|"list of Ref"| I --> E
    RF -->|"list of Ref"| B --> X
    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef step fill:#fee2e2,stroke:#b91c1c,color:#111
    classDef narrow fill:#d1fae5,stroke:#047857,color:#111
    classDef inside fill:#f3f4f6,stroke:#6b7280,color:#111
```

### After

Both come from the same object.

```mermaid
flowchart LR
    H["Handler"]:::handler
    S["situation.Set"]:::narrow
    E["entry.situationIds"]:::inside
    X["references.situations"]:::inside

    H -->|"Add(alerts)"| S
    S -->|"IDs()"| E
    S -->|"References(ctx)"| X
    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef step fill:#fee2e2,stroke:#b91c1c,color:#111
    classDef narrow fill:#d1fae5,stroke:#047857,color:#111
    classDef inside fill:#f3f4f6,stroke:#6b7280,color:#111
```

## 4. `tripstatus`: where is this bus?

This shows `trip-details` when the client asks for status and schedule.

### Before

The handler runs the steps, in order, and carries results between them.

```mermaid
flowchart TB
    H["trip-details handler"]:::handler
    C["1. WithSnapshotCache<br/>skip it: slow"]:::step
    V["3. vehicleForTrip"]:::step
    F["2. GetFrequenciesForTrip"]:::step
    B["4. buildTripStatusForVehicle"]:::step
    D["5. startTripStatusAtServiceStart<br/>skip it: wrong date when clocks change"]:::step
    Q["6. BuildTripSchedule"]:::step
    S["7. tripSituationsFor"]:::step

    H --> C -->|"ctx"| V -->|"vehicle"| B
    C --> F -->|"frequencies"| B
    B -->|"status"| D --> Q --> S
    B -->|"extras"| S
    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef step fill:#fee2e2,stroke:#b91c1c,color:#111
    classDef narrow fill:#d1fae5,stroke:#047857,color:#111
    classDef inside fill:#f3f4f6,stroke:#6b7280,color:#111
```

### After

The handler asks a `Trip` questions, in any order.

```mermaid
flowchart LR
    H["trip-details handler"]:::handler

    subgraph ts["tripstatus"]
        C["Trips"]:::narrow
        T["Trip"]:::narrow
        Q1["Status"]:::narrow
        Q2["Situations"]:::narrow
        Q3["Schedule"]:::narrow
        P["Cache, vehicle, frequencies,<br/>date correction"]:::inside
        C -->|"creates"| T
        T --> Q1 & Q2 & Q3
        Q1 & Q2 & Q3 --> P
    end

    H -->|"Find(request)"| C
    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef step fill:#fee2e2,stroke:#b91c1c,color:#111
    classDef narrow fill:#d1fae5,stroke:#047857,color:#111
    classDef inside fill:#f3f4f6,stroke:#6b7280,color:#111
```

## 5. `arrivals`: what is coming to this stop?

### Before

Two endpoints fill in a shared accumulator, and the third has its own copy of
the logic.

```mermaid
flowchart TB
    L["arrivals-and-departures<br/>-for-location"]:::handler
    M["arrivals-and-departures<br/>-for-stop"]:::handler
    O["arrival-and-departure<br/>-for-stop"]:::handler

    FL["arrivalsForStops"]:::step
    FM["arrivalsForStop"]:::step
    FO["Its own prediction and<br/>reference code"]:::step
    ACC["arrivalsAccumulator<br/>routes, trips, stops, alerts"]:::step
    TR["Trim to maxCount"]:::step
    ACC2["Second accumulator<br/>only what was kept"]:::step
    BR["buildArrivalsReferences"]:::step

    L --> FL --> ACC
    M --> FM --> ACC
    ACC -->|"location"| TR --> ACC2 --> BR
    ACC -->|"stop"| BR
    O --> FO
    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef step fill:#fee2e2,stroke:#b91c1c,color:#111
    classDef narrow fill:#d1fae5,stroke:#047857,color:#111
    classDef inside fill:#f3f4f6,stroke:#6b7280,color:#111
```

### After

All three use one `Finder`. Trimming happens inside it, before anything is added
to `reference.Set`, so there is no second accumulator.

```mermaid
flowchart TB
    L["arrivals-and-departures<br/>-for-location"]:::handler
    M["arrivals-and-departures<br/>-for-stop"]:::handler
    O["arrival-and-departure<br/>-for-stop"]:::handler

    subgraph ar["arrivals"]
        F["Finder"]:::narrow
        P["Find, predict, sort, trim"]:::inside
        RES["Result"]:::narrow
        F --> P --> RES
    end
    R["reference.Set"]:::narrow
    S["situation.Set"]:::narrow
    T["tripstatus.Trip"]:::narrow

    L -->|"ForStops"| F
    M -->|"ForStop"| F
    O -->|"ForCall"| F
    P -->|"AtStop, Status"| T
    RES -->|"AddTo"| R & S
    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef step fill:#fee2e2,stroke:#b91c1c,color:#111
    classDef narrow fill:#d1fae5,stroke:#047857,color:#111
    classDef inside fill:#f3f4f6,stroke:#6b7280,color:#111
```

## 6. The objects at the end

An arrow means "creates or uses". Most of these objects live for one request.
`Manager` is the exception: it lives as long as the server.

```mermaid
classDiagram
    direction TB
    class Finder["arrivals.Finder"] {
        +ForStop(ctx, StopQuery) Result
        +ForStops(ctx, StopsQuery) Result
        +ForCall(ctx, CallQuery) Result
    }
    class Result["arrivals.Result"] {
        +Arrivals
        +Trimmed
        +AddTo(refs, alerts)
    }
    class Trips["tripstatus.Trips"] {
        +Find(ctx, Request) Trip
    }
    class Trip["tripstatus.Trip"] {
        +PublishedID() string
        +Canceled(ctx) bool
        +VehicleID() string
        +Status(ctx) TripStatus
        +Schedule(ctx) Schedule
        +Situations(ctx) Set
        +AtStop(ctx, Stop) StopCall
    }
    class RefSet["reference.Set"] {
        +AddAgency(ids)
        +AddRoute(ids)
        +AddTrip(ids)
        +AddStop(agencyID, ids)
        +Build(ctx) ReferencesModel
    }
    class SitSet["situation.Set"] {
        +Add(alerts) ids
        +Merge(other) ids
        +IDs() ids
        +References(ctx) Situations
    }
    class Manager["gtfs.Manager"]

    Finder --> Result
    Finder --> Trips
    Trips --> Trip
    Trip --> SitSet
    Result --> RefSet
    Result --> SitSet
    Trip --> Manager
    RefSet --> Manager
    SitSet --> Manager
```

Error returns are left out, and so are the functions for finding trips on a map,
which are listed in [the `tripstatus` document](narrow-interfaces-tripstatus.md#the-other-questions).
