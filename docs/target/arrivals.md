# Arrivals: `arrivals`

> **Target design.** This describes the finished work, and most of it is not
> built yet. See [what exists today](README.md#status).

[Architecture](README.md) › Arrivals

This package answers: **what is coming to this stop?**

## The idea

A `Finder` takes a query and returns a finished `Result`: arrivals that are
predicted, sorted and limited. Three endpoints use it.

```mermaid
flowchart TB
    L["arrivals-and-departures<br/>-for-location"]:::caller -->|"ForStops"| F
    M["arrivals-and-departures<br/>-for-stop"]:::caller -->|"ForStop"| F
    O["arrival-and-departure<br/>-for-stop"]:::caller -->|"ForCall"| F
    F["Finder"]:::public --> W["Find stop times<br/>in the window"]:::hidden
    W --> P["Predict each one"]:::hidden
    P --> S["Sort, then apply the limit"]:::hidden
    S --> X["Add full status to<br/>those that remain"]:::hidden
    X --> R["Result"]:::public
    P -->|"AtStop"| T["tripstatus.Trip"]:::other
    X -->|"Status"| T
    R -->|"AddTo"| RS["reference.Set"]:::other
    R -->|"AddTo"| SS["situation.Set"]:::other

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
    classDef other fill:#fef3c7,stroke:#b45309,color:#111
```

```go
finder := arrivals.NewFinder(api.GtfsManager, trips)
result, err := finder.ForStop(ctx, arrivals.StopQuery{
	StopID: "75403", AgencyID: "1", Location: loc, At: now,
	Window: arrivals.Window{Before: 5 * time.Minute, After: 35 * time.Minute},
})
result.AddTo(refs, alerts)
```

## Everything it exports

```go
package arrivals

var ErrNotFound = errors.New("no such arrival")

type Finder struct{ /* no exported fields */ }

func NewFinder(manager *gtfs.Manager, trips *tripstatus.Trips) *Finder

func (f *Finder) ForStop(ctx context.Context, q StopQuery) (*Result, error)
func (f *Finder) ForStops(ctx context.Context, q StopsQuery) (*Result, error)
func (f *Finder) ForCall(ctx context.Context, q CallQuery) (*Result, error)

func (f *Finder) StopAgencies(ctx context.Context, stopIDs []string) (map[string]string, error)
func (f *Finder) AddStopAlerts(ctx context.Context, alerts *situation.Set, stopIDs ...string) error
func (f *Finder) AddRouteAlerts(ctx context.Context, alerts *situation.Set, stopIDs ...string) error

type Window struct {
	Before, After                   time.Duration
	FrequencyBefore, FrequencyAfter time.Duration // for trips that run every N minutes
}

type StopQuery struct {
	StopID, AgencyID string
	Location         *time.Location
	At               time.Time
	Window           Window
	RouteTypes       []int // empty means all
}

type StopsQuery struct {
	StopIDs    []string // in the order used to break ties
	At         time.Time
	Window     Window
	RouteTypes []int
	Limit      int
}

type CallQuery struct {
	StopID, AgencyID, TripID string
	Day                      servicedate.Date
	Location                 *time.Location
	At                       time.Time
	VehicleID                string // optional
	Sequence                 *int   // optional: which visit, if the trip stops here twice
}

type Result struct {
	Arrivals []models.ArrivalAndDeparture
	Trimmed  bool // Limit dropped some
}

func (r *Result) AddTo(refs *reference.Set, alerts *situation.Set)
```

## Finder

Create one per request, with that request's `tripstatus.Trips`.

| Method | Use it for |
| --- | --- |
| `ForStop` | All arrivals at one stop |
| `ForStops` | Arrivals at many stops, soonest first, up to `Limit`. Each stop uses its own agency's time zone |
| `ForCall` | One trip at one stop. The result holds exactly one arrival |
| `StopAgencies` | The agency each stop is published under, by stop ID |
| `AddStopAlerts` | Alerts on the stops themselves |
| `AddRouteAlerts` | Alerts on routes that serve the stops, even if nothing is arriving |

No arrivals is a normal result for `ForStop` and `ForStops`, not an error.

**The limit is applied before the full status is built.** Predictions decide the
order, so every arrival gets one. A full status costs more, so only the arrivals
that are kept get one.

## Result

`Arrivals` is ready to publish. `AddTo` records everything those arrivals name.
Dropped arrivals add nothing, so `references` never lists something the response
doesn't mention.

### Entry alerts and arrival alerts

An entry's own `situationIds` covers its stops and routes, not the trips
arriving. `references` covers both. **Use one `Set` for each:**

```go
entryAlerts := situation.NewSet(api.GtfsManager) // the entry's situationIds
err = finder.AddStopAlerts(ctx, entryAlerts, stopID)
err = finder.AddRouteAlerts(ctx, entryAlerts, stopID)

allAlerts := situation.NewSet(api.GtfsManager) // everything in references
allAlerts.Merge(entryAlerts)
result.AddTo(refs, allAlerts)

entryIDs := entryAlerts.IDs()
references.Situations = allAlerts.References(ctx)
```

With a single `Set`, the entry's IDs would have to be read before calling
`AddTo`, and nothing would fail if they weren't.

## Errors

`ForCall` returns `ErrNotFound`, which becomes a 404, when:

- the trip doesn't run on that day, or is canceled
- the trip doesn't visit that stop
- `VehicleID` is set, and that vehicle isn't running the trip

Any other error means a lookup failed. If only an arrival's status can't be
built, the arrival is kept without one, and a warning is logged.

## Testing

Test the window, sorting and limit here, using `gtfstest` managers. Keep one or
two handler tests per endpoint for the JSON. The query budget tests in `restapi`
catch work that is repeated for each arrival.

## What doesn't belong here

How a delay is worked out (use [`tripstatus`](trip-status.md)), and finding
nearby stops (use [`gtfs.Manager`](data.md) from the handler).
