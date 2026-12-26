# Arrivals: `arrivals`

> **Target design.** This describes the finished work, and most of it is not
> built yet. See [what exists today](README.md#status).

[Architecture](README.md) › Arrivals

This package answers: **what is coming to this stop?** It returns arrivals that
are predicted, sorted and limited, and what they mention.

**This page is the least certain.** `arrivals` hasn't been prototyped. It has been changed
only as far as the rest of the design needs.

## The idea

Each arrivals endpoint asks one question, and gets everything it will publish.

```mermaid
flowchart TB
    L["arrivals-and-departures<br/>-for-location"]:::caller -->|"ForLocation"| F
    M["arrivals-and-departures<br/>-for-stop"]:::caller -->|"ForStop"| F
    O["arrival-and-departure<br/>-for-stop"]:::caller -->|"ForCall"| F
    F["Assembler"]:::public --> W["Find stop times<br/>in the window"]:::hidden
    W --> P["Predict each one"]:::hidden
    P --> S["Sort, then apply the limit"]:::hidden
    S --> X["Add full status to<br/>those that remain"]:::hidden
    X --> R["Collect alerts and<br/>what is mentioned"]:::hidden
    P & X --> T["tripstatus<br/>Trip and Run"]:::other
    R --> RS["reference.Mentions"]:::other
    R --> SS["situation.Alerts"]:::other

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
    classDef other fill:#fef3c7,stroke:#b45309,color:#111
```

```go
result, err := api.Arrivals.ForStop(ctx, arrivals.StopQuery{
	AgencyID: "1", StopID: "75403",
	Window: arrivals.Window{Before: 5 * time.Minute, After: 35 * time.Minute},
})
```

## Everything it exports

```go
package arrivals

var ErrNotFound = errors.New("no such arrival")

type Assembler struct{ /* no exported fields */ }

func NewAssembler(manager *gtfs.Manager, clock clock.Clock) *Assembler

func (a *Assembler) ForStop(ctx context.Context, q StopQuery) (*StopArrivals, error)
func (a *Assembler) ForLocation(ctx context.Context, q LocationQuery) (*LocationArrivals, error)
func (a *Assembler) ForCall(ctx context.Context, q CallQuery) (*Call, error)

type Window struct {
	Before, After                   time.Duration
	FrequencyBefore, FrequencyAfter time.Duration // for trips that run every N minutes
}

type StopQuery struct {
	AgencyID, StopID string
	Time             utils.RequestTime // optional
	Window           Window
}

type LocationQuery struct {
	Location   *gtfs.LocationParams
	Time       utils.RequestTime // optional
	Window     Window
	RouteTypes []int // empty means all
	MaxCount   int
}

type CallQuery struct {
	AgencyID, StopID     string
	TripAgencyID, TripID string
	ServiceDate          utils.RequestTime
	Time                 utils.RequestTime // optional
	VehicleID            string            // optional
	Sequence             *int              // optional: which visit, if the trip stops here twice
}

type StopArrivals struct {
	Arrivals      []models.ArrivalAndDeparture
	NearbyStopIDs []string
	SituationIDs  []string
	Mentions      *reference.Mentions
}

type LocationArrivals struct {
	Arrivals      []models.ArrivalAndDeparture
	StopIDs       []string
	NearbyStops   []models.StopWithDistance
	SituationIDs  []string
	LimitExceeded bool
	Mentions      *reference.Mentions
}

type Call struct {
	Arrival  *models.ArrivalAndDeparture
	Mentions *reference.Mentions
}
```

## Assembler

There is one for the whole server, and it is safe to use from many requests at
once. Each call creates its own `tripstatus.Trips`, and calls
[`Trips.Find`](trip-status.md#trips) for each arrival. The handler builds the references
from `Mentions`, as [every handler does](handlers.md#sending-the-answer).

| Method | Use it for |
| --- | --- |
| `ForStop` | All arrivals at one stop |
| `ForLocation` | Arrivals at every stop in a box, soonest first. Each stop uses its own agency's time zone |
| `ForCall` | One trip at one stop |

No arrivals is a normal result for `ForStop` and `ForLocation`, not an error.

**The limit is applied before the full status is built.** Predictions decide the
order, so every arrival gets one. A full status costs more, so only the arrivals
that are kept get one.

**`Mentions` covers only what is kept.** Dropped arrivals add nothing to it.

## Inside

### Entry alerts and arrival alerts

An entry's own `situationIds` covers its stops and routes, not the trips
arriving. `references` covers both. So the
entry has a list of alerts of its own, as each arrival does, and they all go to the
one `reference.Mentions`:

```go
situationIDs := entryAlerts.IDs() // stops and routes only

mentions.AddSituations(entryAlerts...) // everything in references
mentions.AddSituations(arrivalAlerts...)
```

### Each stop's routes

Today, arrivals narrow the `routeIds` of each stop after the references are built. The
shared helper that builds them has no place for that. This is
[not settled](README.md#not-settled).

### Groups of stops

A private type holds the stops being asked about, nearest first, and the agency
each is published under. It exists because the location endpoint uses the group
in two ways: **alerts on stops cover every stop found, but alerts on routes cover
only the stops kept after the limit.** The lists of stops, nearby stops and
arrivals are each limited separately.

Today that is a list of stops passed around with a `stopAgencyIndex`.

## Errors

`ForCall` returns `ErrNotFound` when:

- the stop, its agency or the trip doesn't exist
- the trip doesn't run on that day, or is canceled
- the trip doesn't visit that stop, or belongs to a different agency
- `VehicleID` is set, and that vehicle isn't running the trip

`ForStop` returns it when the stop or its agency doesn't exist. `ForLocation`
never does.

Any other error means a lookup failed. If only an arrival's status can't be
built, the arrival is kept without one, and a warning is logged.

## Testing

Test the window, sorting, limit and mentions here, using `gtfstest` managers.
Keep one or two handler tests per endpoint for the JSON. The query budget tests in
`restapi` catch work that is repeated for each arrival.

## What doesn't belong here

How a delay is worked out (use [`tripstatus`](trip-status.md)), and
`emptyReturnsNotFound` (use [the handler](handlers.md)).
