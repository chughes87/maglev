# Trips: `tripstatus`

> **Target design.** `Describe`, `Find`, `Trip` and `Run` are prototyped for
> `trip-details`, and the rest is not built yet. See [what exists
> today](README.md#status).

[Architecture](README.md) › Trips

This package answers: **what does the API say about this trip, and where is its bus?**

## The idea

Each trip endpoint asks one question, and gets a finished entry with a list of what
the entry mentions.

```mermaid
flowchart LR
    A["trip-details"]:::caller -->|"Describe"| C
    B["trip-for-vehicle"]:::caller -->|"DescribeVehicle"| C
    D["trips-for-route"]:::caller -->|"DescribeRoute"| C
    E["trips-for-location"]:::caller -->|"DescribeLocation"| C
    F["arrivals"]:::caller -->|"Find"| C
    C["Trips"]:::public --> T["Trip<br/>the timetable"]:::public
    C --> R["Run<br/>the bus"]:::public
    T & R --> I["Private types"]:::hidden

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
```

```go
description, err := api.trips().Describe(ctx, tripstatus.Request{
	AgencyID: "X", TripID: "tA", Parts: tripstatus.Parts{Status: true},
})
// description.Entry, description.Mentions
```

## Everything it exports

```go
package tripstatus

var ErrNotFound = errors.New("not found")

// Each of these is an ErrNotFound.
var ErrAgencyNotFound, ErrTripNotFound, ErrNotInService, ErrVehicleNotOnTrip error

type Trips struct{ /* no exported fields */ }

func NewTrips(manager *gtfs.Manager, clock clock.Clock) *Trips

// For handlers.
func (ts *Trips) Describe(ctx context.Context, r Request) (*Description, error)
func (ts *Trips) DescribeVehicle(ctx context.Context, r VehicleRequest) (*Description, error)
func (ts *Trips) DescribeRoute(ctx context.Context, r RouteRequest) (*ListDescription, error)
func (ts *Trips) DescribeLocation(ctx context.Context, r LocationRequest) (*ListDescription, error)

// For other transit packages.
func (ts *Trips) Find(ctx context.Context, r Request) (*Trip, *Run, error)

type Description struct {
	Entry    *models.TripDetails
	Mentions *reference.Mentions
}

type ListDescription struct {
	Entries  []models.TripListEntry
	Mentions *reference.Mentions // everything that any entry mentions
}

// Parts says which optional parts the client wants.
type Parts struct {
	Status, Schedule bool
	Trip             bool // the trip itself, in the mentions
}

type Request struct {
	AgencyID, TripID  string            // the trip ID has no agency prefix
	Time, ServiceDate utils.RequestTime // optional
	VehicleID         string            // optional: must be running the trip
	Parts             Parts
}

type VehicleRequest struct {
	AgencyID, VehicleID string
	Time, ServiceDate   utils.RequestTime // optional
	Parts               Parts
}

type RouteRequest struct {
	AgencyID, RouteID string
	Time              utils.RequestTime // optional
	Parts             Parts
}

type LocationRequest struct {
	Location *gtfs.LocationParams
	Time     utils.RequestTime // optional
	Parts    Parts
}

type Trip struct{ /* no exported fields */ }

func (t *Trip) ID() string
func (t *Trip) PublishedID() string
func (t *Trip) ServiceStart() time.Time
func (t *Trip) Schedule(ctx context.Context) (*models.Schedule, *reference.Mentions, error)
func (t *Trip) Frequency(ctx context.Context) (*models.Frequency, error)
func (t *Trip) Alerts() situation.Alerts
func (t *Trip) ScheduledNow(ctx context.Context) (bool, error)

type Run struct{ /* no exported fields */ }

func (r *Run) StatusFor(ctx context.Context, trip *Trip) (*models.TripStatus, *reference.Mentions, error)
func (r *Run) AtStop(ctx context.Context, s Stop) (StopCall, error)
func (r *Run) Canceled(ctx context.Context) (bool, error)
func (r *Run) VehicleID(ctx context.Context) (string, error)

type Stop struct {
	StopID             string
	Sequence           int64 // stop_times.stop_sequence
	Arrival, Departure time.Time
}

type StopCall struct {
	Arrival, Departure time.Time // zero when Predicted is false
	Predicted          bool
	DistanceFromStop   float64
	StopsAway          int // negative once the vehicle has passed
	LastUpdate         time.Time
}
```

## Trips

`Trips` is the way into the package. Make one for each request, and don't share it. It
remembers the work done on each block, so that work happens once.

| Method | Question | When there is nothing to return |
| --- | --- | --- |
| `Describe` | What does the API say about this trip? | `ErrNotFound` |
| `DescribeVehicle` | The same, for the trip this vehicle is on | `ErrNotFound` |
| `DescribeRoute` | The same, for every trip running for a route | An empty list, even if the agency or route is unknown |
| `DescribeLocation` | The same, for every trip inside a box, tracked or not | An empty list |
| `Find` | Which trip is this, and which run of a bus serves it? | `ErrNotFound` |

**An entry and its mentions are made together.** The mentions cover only the parts that
are in the entry, so the references built from them can't disagree with it.

**Times are as the client wrote them,** in a [`utils.RequestTime`](handlers.md#times).
`Trips` reads them once it knows the agency, and so the time zone.

**Leave `ServiceDate` unset unless the client gave one.** `Trips` then works out which
day the trip is running on. After midnight, that can be yesterday. If it is set, the
trip must run on that day.

## Trip and Run

A **block** is the list of trips that one bus does in a row. The trip a client asks
about may not be the one its bus is on. At 8:40 the bus for the 9:00 trip may still be
finishing the 8:15, which can even be on another route.

| | `Trip` | `Run` |
| --- | --- | --- |
| It is | A trip in the timetable, on one service day | One bus working through its block that day |
| It knows | Stops, times, frequency and alerts | Position, delay, and which trip the bus is on now |
| It uses | The static feed, and the list of alerts | Live data, and the timetable of the whole block |

An entry takes its schedule, frequency and alerts from the `Trip`, and its status from
the `Run`.

### Trip

| Method | Answer |
| --- | --- |
| `ID` | Its ID in the timetable, with no agency prefix |
| `PublishedID` | Its ID as the API writes it, such as `X_tA` |
| `ServiceStart` | When its service day starts. Correct when clocks change |
| `Schedule` | Its timetable, and the stops and trips that mentions |
| `Frequency` | The frequency window that applies, or `nil` for an ordinary trip |
| `Alerts` | Alerts for the trip as a whole, not for one of its stops. This can't fail, because alerts are in memory |
| `ScheduledNow` | Whether the timetable has it running now. Ignores live data |

### Run

| Method | Answer |
| --- | --- |
| `StatusFor` | The status to publish in the entry for one trip, and the stops and trip that mentions. Never `nil` without an error. If nothing tracks the bus, `IsUntracked()` is true |
| `AtStop` | When the bus reaches one stop, and how far away it is. Cheaper than `StatusFor` |
| `Canceled` | Whether the trip is canceled. Arrivals leave canceled trips out |
| `VehicleID` | The ID to publish for the bus, or `""` |

**`StatusFor` takes the trip because a status isn't only about the bus.** Its alerts,
its agency prefixes, and usually its place in the block come from the trip that the
entry is for.

**The bus is looked up only when needed,** unless the client named one. A request that
doesn't want a status never pays for it.

The last three methods aren't built. Whether they also need the trip will show when
arrivals moves.

## Lists of trips

`DescribeRoute` and `DescribeLocation` haven't been tried. They are the real test of
the design:

- **The bus is now on another route.** The route's own trip is listed, so its ID,
  schedule and alerts are that `Trip`'s. Its status comes from the `Run`, which names
  the trip the bus is on now in `activeTripId`.
- **An extra run copies a scheduled trip.** The feed gives it an ID of its own, which
  isn't in the timetable. It uses the copied `Trip`, with its own `Run`. The entry has
  to show the extra run's ID, and nothing here carries that yet.
- **Several listed trips share a bus.** They should share one `Run`, so the work is
  done once and they can't disagree about where it is.
- **Hundreds of trips must not mean hundreds of queries.** Only the private `timetable`
  type reads the static feed, so that is where loading many trips at once belongs. The
  query budget tests in `restapi` check this.

## How the endpoints differ

These rules live in the `Describe` methods. `Trip` and `Run` have no options for them.

| Endpoint | Rule |
| --- | --- |
| `trip-details` | An untracked trip has no status unless `Trip.ScheduledNow` is true |
| `trips-for-route` | With `includeTrip=false`, the listed trips aren't mentioned, but trips named by a status or schedule are |
| `trips-for-location` | With `includeTrip=false`, no trips are mentioned, only their routes |

They also differ today in what happens when part of an entry can't be built:

| Endpoint | Status fails | Schedule fails |
| --- | --- | --- |
| `trip-details` | 500 | Left out |
| `trip-for-vehicle` | Left out | 500 |
| `trips-for-route` | Left out | 500 |
| `trips-for-location` | Left out | Loaded for all trips at once, not one by one |

There is no obvious reason for that. Keep it when moving the code, and raise it
separately. One rule for all four would let them share more.

## Inside

These private types do the work. Each answers one question, and they use each other in
one direction only:

| Type | Question |
| --- | --- |
| `timetable` | What does the static feed say about a trip? Nothing else here queries the database |
| `serviceDays` | Which service day is a trip on, and does it run then? |
| `blocks` | Which trips does one bus run in a row, and where should it be now? |
| `tripUpdates` | Which live updates belong to which bus, and are they too old? |
| `deviations` | How early or late is it? |
| `vehicles` | Which bus is running this trip? |
| `statusBuilder` | What status should be published? |

They keep the plain ID of each stop and trip they name, so nothing takes a published
ID apart to find out what to mention.

## How a delay is found

```mermaid
flowchart TB
    U{"Do trip updates cover<br/>any trip in the block?"} -->|"yes"| D["Use the delay from<br/>the block's updates"]
    U -->|"no"| Z["Delay is 0"]
    D --> P["Shift the timetable by the delay"]
    Z --> P
    P --> V{"Does the vehicle report<br/>a fresh position?"}
    V -->|"yes"| A["Use its position"]
    V -->|"no"| B["Use the shifted<br/>timetable's position"]
```

This is simplified. The whole *block*, meaning the trips one vehicle runs in a
day, is considered because a bus that is late on one trip is probably late on the
next.

## Errors

These say why there is nothing to return. Each counts as `ErrNotFound`, so a caller
that doesn't care why checks for that one with `errors.Is`:

| Error | Meaning |
| --- | --- |
| `ErrAgencyNotFound` | There is no such agency |
| `ErrTripNotFound` | The agency has no such trip |
| `ErrNotInService` | `ServiceDate` is set, and the trip doesn't run on it |
| `ErrVehicleNotOnTrip` | `VehicleID` is set, and that vehicle isn't running the trip |

Any other error means a lookup failed. **A failed lookup is never reported as an
answer**, such as "there is no bus". The prototype still
[breaks this rule](design-review.md#open) in places.

## Testing

Use `gtfstest.NewRabaManager`, or `gtfstest.NewManagerFromFiles` for a small feed, with
the manager's `Mock…` methods for live data. No HTTP is needed. Static and live data
must come from the same agency, or nothing matches.

The most useful check is that every ID in an entry has a record in the references built
from its mentions.

## What doesn't belong here

Lists of arrivals at a stop (use [`arrivals`](arrivals.md)), loading references (use
[`reference`](references.md)), status codes (use [the handler](handlers.md)), and
measuring along a shape (use [`shapematch`](shape-matching.md)).
