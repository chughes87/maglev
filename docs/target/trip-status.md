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
    H["Handler or Finder"]:::caller -->|"Request"| C["Calculator"]:::public
    C -->|"creates"| T["Trip"]:::public
    T --> Q["Status, AtStop,<br/>Situations, Frequency,<br/>and others"]:::public
    Q --> I["Vehicle, delay, block,<br/>shape, date correction"]:::hidden
    C -. "shared cache" .- I

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
```

```go
calc := tripstatus.NewCalculator(api.GtfsManager, api.Clock)
trip, err := calc.Trip(ctx, tripstatus.Request{
	AgencyID: "X", TripID: "tA", Day: day, Location: loc, At: now,
})
status, err := trip.Status(ctx)
```

## Everything it exports

```go
package tripstatus

var ErrVehicleNotOnTrip = errors.New("vehicle is not on this trip")

type Calculator struct{ /* no exported fields */ }

func NewCalculator(manager *gtfs.Manager, clock clock.Clock) *Calculator

func (c *Calculator) Trip(ctx context.Context, r Request) (*Trip, error)
func (c *Calculator) Schedule(ctx context.Context, r Request) (*models.Schedule, error)
func (c *Calculator) RunningDate(ctx context.Context, tripID string, at time.Time, loc *time.Location) (servicedate.Date, error)
func (c *Calculator) ActiveTrip(ctx context.Context, tripID string, day servicedate.Date, at time.Time, loc *time.Location) (string, error)
func (c *Calculator) LocateVehicle(ctx context.Context, agencyID, vehicleID string) (tripAgencyID, tripID string, found bool)
func (c *Calculator) TripsInBounds(ctx context.Context, q BoundsQuery) ([]RunningTrip, error)

type Request struct {
	AgencyID, TripID string
	Day              servicedate.Date
	Location         *time.Location
	At               time.Time
	VehicleID        string // optional: the vehicle the client asked for
}

type BoundsQuery struct {
	Bounds utils.CoordinateBounds
	At     time.Time
}

type RunningTrip struct {
	TripID string
	Day    servicedate.Date
}

type Trip struct{ /* no exported fields */ }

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

## Calculator

Answers questions for one request, and holds that request's cache. Create one
per request. Everything that needs trip status in that request must share it,
including an `arrivals.Finder`, so that work on a block is done once.

| Method | Question |
| --- | --- |
| `Trip` | What is happening on this trip? Returns `ErrVehicleNotOnTrip` if `VehicleID` is set and that vehicle isn't running it |
| `Schedule` | What is this trip's timetable? |
| `RunningDate` | Which service day is this trip running on now? After midnight, this can be yesterday |
| `ActiveTrip` | Which trip is this trip's *block* on now? |
| `LocateVehicle` | Which trip is this vehicle on? |
| `TripsInBounds` | Which trips are inside this box now, tracked or not? |

## Trip

| Method | Answer | Notes |
| --- | --- | --- |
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

`Trip` returns `ErrVehicleNotOnTrip`, which handlers turn into a 404. Other
errors mean a lookup failed. Because work happens on demand, those can come from
`Status` and not only from `Trip`.

## Testing

Use `gtfstest.NewRabaManager`, or `gtfstest.NewManagerFromFiles` for a small
feed, with the manager's `Mock…` methods for live data. No HTTP is needed.
Static and live data must come from the same agency, or nothing matches.

## What doesn't belong here

Lists of arrivals at a stop (use [`arrivals`](arrivals.md)), and choosing what
an endpoint leaves out (use [the handler](handlers.md)). **Add a method to `Trip`
only if two callers need it.**
