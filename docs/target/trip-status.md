# Trip status: `tripstatus`

> **Target design.** This describes the finished work, and most of it is not
> built yet. See [what exists today](README.md#status).

[Architecture](README.md) › Trip status

This package answers: **where is this bus, and how late is it?**

## The idea

A `Trip` is one trip, on one service day, seen at one moment. You ask it
questions. It works out each answer when first asked, and remembers it.

```mermaid
flowchart LR
    H["tripdetails<br/>or arrivals"]:::caller -->|"Request"| C["Trips"]:::public
    C -->|"creates"| T["Trip"]:::public
    T --> Q["Status, Schedule,<br/>AtStop, Situations,<br/>and others"]:::public
    Q --> I["Vehicle, delay, block,<br/>shape, date correction"]:::hidden
    C -. "shared cache" .- I

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
```

```go
trips := tripstatus.NewTrips(manager, clock)
agency, err := trips.Agency(ctx, "X")
trip, err := trips.Find(ctx, tripstatus.Request{
	Agency: agency, TripID: "tA", At: now,
})
status, err := trip.Status(ctx)
```

## Everything it exports

```go
package tripstatus

var (
	ErrAgencyNotFound   = errors.New("no such agency")
	ErrTripNotFound     = errors.New("no such trip")
	ErrNotInService     = errors.New("trip does not run on this day")
	ErrVehicleNotOnTrip = errors.New("vehicle is not on this trip")
)

type Trips struct{ /* no exported fields */ }

func NewTrips(manager *gtfs.Manager, clock clock.Clock) *Trips

func (ts *Trips) Agency(ctx context.Context, id string) (Agency, error)
func (ts *Trips) Find(ctx context.Context, r Request) (*Trip, error)
func (ts *Trips) OnRoute(ctx context.Context, agency Agency, routeID string, at time.Time) ([]*Trip, error)
func (ts *Trips) InBounds(ctx context.Context, location *gtfs.LocationParams, at time.Time) ([]*Trip, error)
func (ts *Trips) LocateVehicle(ctx context.Context, agencyID, vehicleID string) (tripAgencyID, tripID string, found bool)

type Agency struct{ /* an ID and its time zone. No exported fields */ }

func (a Agency) Location() *time.Location

type Request struct {
	Agency    Agency // from Trips.Agency
	TripID    string // no agency prefix
	At        time.Time
	Day       servicedate.Date // optional: found from At if not set, or else the trip must run on it
	VehicleID string           // optional: the vehicle the client asked for
}

type Trip struct{ /* no exported fields */ }

func (t *Trip) ID() string
func (t *Trip) PublishedID() string
func (t *Trip) ServiceStart() time.Time
func (t *Trip) Schedule(ctx context.Context) (*models.Schedule, error)
func (t *Trip) Canceled(ctx context.Context) (bool, error)
func (t *Trip) VehicleID(ctx context.Context) (string, error)
func (t *Trip) Status(ctx context.Context) (*models.TripStatus, error)
func (t *Trip) AtStop(ctx context.Context, s Stop) (StopCall, error)
func (t *Trip) Situations(ctx context.Context) situation.Alerts
func (t *Trip) Frequency(ctx context.Context) (*models.Frequency, error)
func (t *Trip) ScheduledNow(ctx context.Context) (bool, error)
func (t *Trip) AddStatusTo(ctx context.Context, refs *reference.Collector) error
func (t *Trip) AddScheduleTo(ctx context.Context, refs *reference.Collector) error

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

Finds trips for one request, and holds that request's cache. `tripdetails` and
`arrivals` each create one per request and use it for everything, so that work on a
block is done once.

| Method | Question |
| --- | --- |
| `Agency` | Which agency is this, and what is its time zone? The two always travel together, so they can't be mismatched |
| `Find` | What is happening on this trip? See [Errors](#errors) for when there is no answer |
| `OnRoute` | Which trips are running for this route now? See [below](#trips-on-a-route) |
| `InBounds` | Which trips are inside this box now, tracked or not? |
| `LocateVehicle` | Which trip is this vehicle on? |

**Leave `Day` unset unless the client gave a service date.** `Find` then works
out which day the trip is running on. After midnight, that can be yesterday. If
`Day` is set, `Find` checks the calendar, and the trip must run on that day.

**Why `LocateVehicle` returns IDs and not a `Trip`.** A `Trip` needs a time. The
time in the request can only be read in the agency's time zone, and the agency
isn't known until the vehicle's trip is. So `tripdetails` locates the vehicle,
reads the time, and then calls `Find`.

### Trips on a route

`OnRoute` covers two cases where a trip isn't simply one row of the timetable.
`Trip` handles both, so callers don't have to know about them.

- **The bus is now on another route.** One bus can serve several routes in a day.
  The route's own trip is listed, so its ID, schedule and alerts are that trip's.
  Its `Status` describes the trip the bus is on now, and names it in
  `activeTripId`.
- **An extra run copies a scheduled trip.** The feed gives it an ID of its own,
  which isn't in the timetable. `PublishedID` returns the extra run's ID, and `ID`
  returns the ID of the trip it copies.

### Lists load in batches

`OnRoute` and `InBounds` can return hundreds of trips, so asking each one for its
schedule must not run a query per trip. The trips from one call stay linked: the
first time any of them needs stop times, frequencies or shapes, those are loaded
for all of them. Callers don't have to prepare anything. The query budget tests in
`restapi` check this.

## Trip

| Method | Answer | Notes |
| --- | --- | --- |
| `ID` | Its ID in the timetable, with no agency prefix | For `reference.Collector` and queries |
| `PublishedID` | Its ID as the API writes it, such as `X_tA` | For response models |
| `ServiceStart` | When its service day starts | For `serviceDate`. Correct when clocks change |
| `Schedule` | Its timetable | |
| `Canceled` | Whether the trip is canceled | Arrivals leave canceled trips out |
| `VehicleID` | The ID to publish for its vehicle, or `""` | Already has its agency prefix |
| `Status` | Position, delay, next stop and the rest | Never `nil` without an error. An untracked trip gets a status for which `IsUntracked()` is true |
| `AtStop` | When it reaches one stop, and how far away it is | Cheaper than `Status` |
| `Situations` | Alerts for the trip as a whole | Not alerts for one of its stops. This can't fail, because alerts are in memory |
| `Frequency` | The frequency window that applies | `nil` for an ordinary trip |
| `ScheduledNow` | Whether the timetable has it running now | Ignores live data |
| `AddStatusTo` | Adds the stops and trip that its status names to a `reference.Collector` | Call it only if the status is published |
| `AddScheduleTo` | The same, for its schedule | Call it only if the schedule is published |

### Guarantees

- **Order doesn't matter.** Calling `AtStop` before or after `Status` gives the
  same answers.
- **Answers agree.** They all use the same vehicle and the same delay.
- **Dates are correct when clocks change.** `Status` already has its service
  date adjusted.
- **What it names is known exactly.** `AddStatusTo` and `AddScheduleTo` use plain
  IDs that were kept when the answer was built. They don't take published IDs apart.
- **Results are shared.** Asking again returns the same value, so don't modify it.

## Inside

`Trips` finds a trip and connects these private types. Each answers one question, and
uses only those above it:

| Type | Question |
| --- | --- |
| `serviceDays` | Which service day is a trip on, and does it run then? |
| `timetable` | What does the static feed say about a trip? |
| `blocks` | Which trips does one bus run in a row, and where should it be now? |
| `tripUpdates` | Which live updates belong to which bus, and are they too old? |
| `deviations` | How early or late is it? |
| `vehicles` | Which bus is running this trip? |
| `statusBuilder` | What status should be published? |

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

`Agency` returns the first of these, and `Find` the others, when there is nothing to
return:

| Error | Meaning |
| --- | --- |
| `ErrAgencyNotFound` | There is no such agency |
| `ErrTripNotFound` | The agency has no such trip |
| `ErrNotInService` | `Day` is set, and the trip doesn't run on it |
| `ErrVehicleNotOnTrip` | `VehicleID` is set, and that vehicle isn't running the trip |

`tripdetails` and `arrivals` turn all four into their own `ErrNotFound`. Other
errors mean a lookup failed. Because work happens on demand, those can come from
`Status` and not only from `Find`.

**A failed lookup is never reported as an answer**, such as "not canceled".

## Testing

Use `gtfstest.NewRabaManager`, or `gtfstest.NewManagerFromFiles` for a small
feed, with the manager's `Mock…` methods for live data. No HTTP is needed.
Static and live data must come from the same agency, or nothing matches.

## What doesn't belong here

Lists of arrivals at a stop (use [`arrivals`](arrivals.md)), choosing what an
endpoint leaves out (use [`tripdetails`](trip-details.md)), and measuring along a
shape (use [`shapematch`](shape-matching.md)). **Add a method to `Trip`
only if two callers need it**, or if it needs something only `Trip` knows.
