# Trip details: `tripdetails`

> **Target design.** This describes the finished work, and most of it is not
> built yet. See [what exists today](README.md#status).

[Architecture](README.md) › Trip details

This package answers: **what does the API say about these trips?** It returns
finished entries, each with a trip's status, schedule and alerts, and the
`references` that go with them.

It doesn't work out where a bus is. [`tripstatus`](trip-status.md) does that, and
this package puts the answers together.

## The idea

Each trip endpoint asks one question, and gets everything it will publish.

```mermaid
flowchart LR
    A["trip-details"]:::handler -->|"ForTrip"| F
    B["trip-for-vehicle"]:::handler -->|"ForVehicle"| F
    C["trips-for-route"]:::handler -->|"ForRoute"| F
    D["trips-for-location"]:::handler -->|"ForLocation"| F
    F["tripdetails.Assembler"]:::public --> T["tripstatus"]:::other
    F --> R["reference.Collector"]:::other
    T -->|"alerts"| S["situation.Alerts"]:::other

    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef other fill:#fef3c7,stroke:#b45309,color:#111
```

## Everything it exports

```go
package tripdetails

var ErrNotFound = errors.New("no such trip")

type Assembler struct{ /* no exported fields */ }

func NewAssembler(manager *gtfs.Manager, directions *gtfs.AdvancedDirectionCalculator, clock clock.Clock) *Assembler

func (a *Assembler) ForTrip(ctx context.Context, q TripQuery) (*models.TripDetails, *models.ReferencesModel, error)
func (a *Assembler) ForVehicle(ctx context.Context, q VehicleQuery) (*models.TripDetails, *models.ReferencesModel, error)
func (a *Assembler) ForRoute(ctx context.Context, q RouteQuery) ([]models.TripListEntry, *models.ReferencesModel, error)
func (a *Assembler) ForLocation(ctx context.Context, q LocationQuery) ([]models.TripListEntry, *models.ReferencesModel, error)

// Include says which optional parts the client asked for.
type Include struct {
	Status, Schedule, Trip, References bool
}

type TripQuery struct {
	AgencyID, TripID  string
	VehicleID         string            // optional: must be running the trip
	ServiceDate, Time utils.RequestTime // optional
	Include           Include
}

type VehicleQuery struct {
	AgencyID, VehicleID string
	ServiceDate, Time   utils.RequestTime // optional
	Include             Include
}

type RouteQuery struct {
	AgencyID, RouteID string
	Time              utils.RequestTime // optional
	Include           Include
}

type LocationQuery struct {
	Location *gtfs.LocationParams
	Time     utils.RequestTime // optional
	Include  Include
}
```

## Assembler

There is one for the whole server, and it is safe to use from many requests at
once. It keeps nothing between calls: each call creates its own
`tripstatus.Trips` and `reference.Collector`.

| Method | Returns | When there is nothing to return |
| --- | --- | --- |
| `ForTrip` | One trip | `ErrNotFound` |
| `ForVehicle` | The trip a vehicle is on | `ErrNotFound` |
| `ForRoute` | Every trip running for a route | An empty list, even if the agency or route is unknown |
| `ForLocation` | Every trip inside a box | An empty list |

`references` is never `nil` without an error. If `Include.References` is false,
it is empty.

### Times

A query carries the time as the client wrote it, in a
[`utils.RequestTime`](handlers.md#times). `Assembler` turns it into an actual time
once it knows the agency, and so the time zone.

## A complete example

This is all of `trips-for-route` except its helpers. Today it is a handler of
about 450 lines, because it also finds the trips itself.

```go
func (a *Assembler) ForRoute(ctx context.Context, q RouteQuery) ([]models.TripListEntry, *models.ReferencesModel, error) {
	ctx = gtfsdb.WithReadMemo(ctx)
	entries := []models.TripListEntry{}
	references := models.NewEmptyReferences()

	trips := tripstatus.NewTrips(a.manager, a.clock)
	agency, err := trips.Agency(ctx, q.AgencyID)
	if errors.Is(err, tripstatus.ErrAgencyNotFound) {
		return entries, references, nil // an unknown agency has no trips
	}
	if err != nil {
		return nil, nil, err
	}

	at := q.Time.In(agency.Location(), a.clock.Now())
	running, err := trips.OnRoute(ctx, agency, q.RouteID, at)
	if err != nil {
		return nil, nil, err
	}

	refs := reference.NewCollector(a.manager, a.directions)
	for _, trip := range running {
		entry, err := listEntry(ctx, trip, q.Include, refs)
		if err != nil {
			return nil, nil, err
		}
		entries = append(entries, entry)
		if q.Include.Trip {
			refs.AddTrip(trip.ID())
		}
	}

	if q.Include.References {
		if references, err = refs.Build(ctx); err != nil {
			return nil, nil, err
		}
	}
	return entries, references, nil
}
```

`ForLocation` builds its entries with the same helper:

```go
func listEntry(ctx context.Context, trip *tripstatus.Trip, include Include, refs *reference.Collector) (entry models.TripListEntry, err error) {
	entry.TripId = trip.PublishedID()
	entry.ServiceDate = trip.ServiceStart().UnixMilli()

	alerts := trip.Situations(ctx)
	entry.SituationIds = alerts.IDs()
	refs.AddSituations(alerts...)

	if entry.Frequency, err = trip.Frequency(ctx); err != nil {
		return entry, err
	}
	if include.Schedule {
		if entry.Schedule, err = trip.Schedule(ctx); err != nil {
			return entry, err
		}
		if err = trip.AddScheduleTo(ctx, refs); err != nil {
			return entry, err
		}
	}
	if include.Status {
		status, err := trip.Status(ctx)
		if err != nil {
			// One bad status shouldn't lose the whole list.
			logging.ForComponent(ctx, "tripdetails").Warn("leaving out status", "tripID", trip.ID(), "error", err)
			return entry, nil
		}
		entry.Status = status
		if err := trip.AddStatusTo(ctx, refs); err != nil {
			return entry, err
		}
	}
	return entry, nil
}
```

## How the endpoints differ

These differences are deliberate, and this package is where they live.
`tripstatus` and `reference` have no options for them.

| Endpoint | Rule |
| --- | --- |
| `trip-details` | If the client names a service date and the trip doesn't run then, it isn't found. `Trips.Find` checks this |
| `trip-details` | An untracked trip has no status unless `Trip.ScheduledNow` is true |
| `trips-for-route` | With `includeTrip=false`, the listed trips are left out of `references`, but trips named by a status or schedule stay |
| `trips-for-location` | With `includeTrip=false`, `references.trips` is empty. The trips' routes stay, so clear the list after `Build` |

They also differ today in what happens when part of an entry can't be built:

| Endpoint | Status fails | Schedule fails |
| --- | --- | --- |
| `trip-details` | 500 | Left out |
| `trip-for-vehicle` | Left out | 500 |
| `trips-for-route` | Left out | 500 |
| `trips-for-location` | Left out | Loaded for all trips at once, not one by one |

There is no obvious reason for that. Keep it when moving the code, and raise it
separately.

## Errors

`ErrNotFound` means the requested trip or vehicle doesn't exist, the trip doesn't
run on the day asked for, or the vehicle isn't running the trip. It covers
[all four errors](trip-status.md#errors) from `tripstatus`, so handlers check for
only one. Any other error means a lookup failed.

## Testing

Call `Assembler` directly and check the entries and `references` together. No HTTP
is needed. The most useful check is that every ID in an entry has a record in
`references`.

## What doesn't belong here

Working out a position or delay (use [`tripstatus`](trip-status.md)), arrivals at
a stop (use [`arrivals`](arrivals.md)), and status codes (use
[the handler](handlers.md)).
