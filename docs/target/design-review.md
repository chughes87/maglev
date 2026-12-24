# Design review: objects and messages

> **Target design.** This records why the design changed, and what is still
> open. See [what exists today](README.md#status).

[Architecture](README.md) › Design review

This reviews the target design from an object-oriented perspective. It borrows
questions Sandi Metz asks in her books, but she had no part in it. For each
object:

- Can you describe its job in one sentence, without "and"?
- Does its caller have to know something the object already knows?
- Do the same values keep traveling together?
- Does the caller have to remember an order?

**The main finding:** objects knew things they made the handler say for them.

## Adopted

| | Problem | Change |
| --- | --- | --- |
| 1 | The handler passed a `Calculator`, a `Trip` and a `Request` together, because `Trip` couldn't give its own ID, service day or timetable | `Trip` gained `ID`, `PublishedID`, `ServiceStart` and `Schedule` |
| 2 | `Calculator` created trips, built timetables, chose dates, located vehicles *and* searched maps | It is now `Trips`, a collection that finds trips |
| 3 | An entry's alert IDs had to be read before `AddTo`, because one `Set` had two jobs | Use two `Set`s and the existing `Merge` |

### What moved

```mermaid
flowchart LR
    subgraph before["Before: Calculator"]
        direction TB
        a["Trip"]:::old
        b["Schedule"]:::old
        c["RunningDate"]:::old
        d["ActiveTrip"]:::old
        e["TripsInBounds"]:::old
        f["LocateVehicle"]:::old
    end
    subgraph trips["After: Trips"]
        direction TB
        g["Find"]:::new
        h["InBounds"]:::new
        i["LocateVehicle"]:::new
    end
    subgraph trip["After: Trip"]
        direction TB
        j["Schedule"]:::new
        k["Active"]:::new
    end
    a --> g
    c -->|"now inside"| g
    e -->|"returns Trips,<br/>not IDs"| h
    f --> i
    b --> j
    d --> k

    classDef old fill:#fee2e2,stroke:#b91c1c,color:#111
    classDef new fill:#d1fae5,stroke:#047857,color:#111
```

### What it does to a handler

```go
// before
TripID:      utils.FormCombinedID(req.AgencyID, req.TripID),
ServiceDate: models.NewModelTime(req.Day.Start(req.Location)),
details.Schedule, err = calc.Schedule(ctx, req)

// after
TripID:      trip.PublishedID(),
ServiceDate: models.NewModelTime(trip.ServiceStart()),
details.Schedule, err = trip.Schedule(ctx)
```

`tripstatus` still exports 22 names. The gain is that handlers know less, not
that the package is smaller.

`LocateVehicle` stays separate for a reason. See
[Trips](trip-status.md#trips).

## Open

None of these is in the design yet.

| | Problem | Suggestion | When to decide |
| --- | --- | --- | --- |
| 4 | `StopAgencies`, `AddStopAlerts` and `AddRouteAlerts` are on `Finder`, but aren't about arrivals. All three take stop IDs | An object for a group of stops | After checking how the stop endpoints would use it. The object is a guess |
| 5 | `AgencyID` and `Location` appear together in `Request`, `StopQuery` and `CallQuery` | One `Agency` value holding both, so one agency can't be paired with another's time zone | When writing `tripstatus` |
| 6 | `ForCall` returns a `Result` that always holds one arrival, so callers write `result.Arrivals[0]` | Return a single arrival that has its own `AddTo` | When writing `arrivals` |

## Considered and left alone

| Choice | Why it stays |
| --- | --- |
| Logic packages return `models` types | A second set of types would be duplication, with no need for it yet |
| `shapematch` is only functions | It has no state, so it doesn't need an object |
| Packages depend on the whole `gtfs.Manager` | Tests load real feeds, so nothing needs a substitute. Add a small interface when something does |
| Endpoint differences are `if` statements in handlers | One `if` in one handler is easier to follow than an option on a shared object |
