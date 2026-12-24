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
    H["Handler or Finder"]:::caller -->|"Request"| C["Trips"]:::public
    C -->|"creates"| T["Trip"]:::public
    T --> Q["Status, Schedule,<br/>AtStop, Situations,<br/>and others"]:::public
    Q --> I["Vehicle, delay, block,<br/>shape, date correction"]:::hidden
    C -. "shared cache" .- I

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
```

```go
trips := tripstatus.NewTrips(api.GtfsManager, api.Clock)
trip, err := trips.Find(ctx, tripstatus.Request{
	AgencyID: "X", TripID: "tA", Location: loc, At: now,
})
status, err := trip.Status(ctx)
```

## Everything it exports

```go
package tripstatus

var ErrVehicleNotOnTrip = errors.New("vehicle is not on this trip")

type Trips struct{ /* no exported fields */ }

func NewTrips(manager *gtfs.Manager, clock clock.Clock) *Trips

func (ts *Trips) Find(ctx context.Context, r Request) (*Trip, error)
func (ts *Trips) InBounds(ctx context.Context, bounds utils.CoordinateBounds, at time.Time) ([]*Trip, error)
func (ts *Trips) LocateVehicle(ctx context.Context, agencyID, vehicleID string) (tripAgencyID, tripID string, found bool)

type Request struct {
	AgencyID, TripID string
	Location         *time.Location
	At               time.Time
	Day              servicedate.Date // optional: found from At if not set
	VehicleID        string           // optional: the vehicle the client asked for
}

type Trip struct{ /* no exported fields */ }

func (t *Trip) ID() string
func (t *Trip) PublishedID() string
func (t *Trip) ServiceStart() time.Time
func (t *Trip) Active(ctx context.Context) (*Trip, error)
func (t *Trip) Schedule(ctx context.Context) (*models.Schedule, error)
func (t *Trip) Canceled(ctx context.Context) bool
func (t *Trip) VehicleID() string
func (t *Trip) Status(ctx context.Context) (*models.TripStatus, error)
func (t *Trip) AtStop(ctx context.Context, s Stop) StopCall
func (t *Trip) Situations(ctx context.Context) *situation.Set
func (t *Trip) Frequency(ctx context.Context) (*models.Frequency, error)
func (t *Trip) ScheduledNow(ctx context.Context) (bool, error)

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

Finds trips for one request, and holds that request's cache. Create one per
request. Everything that needs trip status in that request must share it,
including an `arrivals.Finder`, so that work on a block is done once.

| Method | Question |
| --- | --- |
| `Find` | What is happening on this trip? Returns `ErrVehicleNotOnTrip` if `VehicleID` is set and that vehicle isn't running it |
| `InBounds` | Which trips are inside this box now, tracked or not? |
| `LocateVehicle` | Which trip is this vehicle on? |

**Leave `Day` unset unless the client gave a service date.** `Find` then works
out which day the trip is running on. After midnight, that can be yesterday.

**Why `LocateVehicle` returns IDs and not a `Trip`.** A `Trip` needs a time. The
time in the request can only be read in the agency's time zone, and the agency
isn't known until the vehicle's trip is. So `trip-for-vehicle` locates the
vehicle, reads the time, and then calls `Find`.

## Trip

| Method | Answer | Notes |
| --- | --- | --- |
| `ID` | Its ID with no agency prefix | For `reference.Set` and queries |
| `PublishedID` | Its ID as the API writes it, such as `X_tA` | For response models |
| `ServiceStart` | When its service day starts | For `serviceDate`. Correct when clocks change |
| `Active` | The trip its *block* is on now | The same trip if the block is on this one, or if that can't be determined |
| `Schedule` | Its timetable | |
| `Canceled` | Whether the trip is canceled | Arrivals leave canceled trips out |
| `VehicleID` | The ID to publish for its vehicle, or `""` | Already has its agency prefix |
| `Status` | Position, delay, next stop and the rest | Never `nil` without an error. An untracked trip gets a status for which `IsUntracked()` is true |
| `AtStop` | When it reaches one stop, and how far away it is | Cheaper than `Status` |
| `Situations` | Alerts for the trip as a whole | Not alerts for one of its stops |
| `Frequency` | The frequency window that applies | `nil` for an ordinary trip |
| `ScheduledNow` | Whether the timetable has it running now | Ignores live data |

### Guarantees

- **Order doesn't matter.** Calling `AtStop` before or after `Status` gives the
  same answers.
- **Answers agree.** They all use the same vehicle and the same delay.
- **Dates are correct when clocks change.** `Status` already has its service
  date adjusted.
- **Results are shared.** Asking again returns the same value, so don't modify it.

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

`Find` returns `ErrVehicleNotOnTrip`, which handlers turn into a 404. Other
errors mean a lookup failed. Because work happens on demand, those can come from
`Status` and not only from `Find`.

## Testing

Use `gtfstest.NewRabaManager`, or `gtfstest.NewManagerFromFiles` for a small
feed, with the manager's `Mock…` methods for live data. No HTTP is needed.
Static and live data must come from the same agency, or nothing matches.

## What doesn't belong here

Lists of arrivals at a stop (use [`arrivals`](arrivals.md)), and choosing what
an endpoint leaves out (use [the handler](handlers.md)). **Add a method to `Trip`
only if two callers need it.**
