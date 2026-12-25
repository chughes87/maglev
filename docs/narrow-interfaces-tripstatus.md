# Narrower interfaces: `tripstatus` and `arrivals`

Part of [the overview](narrow-interfaces.md).

**This is a sketch.** Neither package exists yet, and none of this has been
tried. It is based on which names each caller uses and on reading those calls.
Expect the details to change.

**Some already have.** `Calculator` is now `Trips`, several of its methods moved to
`Trip`, and `arrivals` returns finished references. See the target pages for
[`tripstatus`](target/trip-status.md) and [`arrivals`](target/arrivals.md), and [the design review](target/design-review.md) for why.

## Why `tripstatus` would export 56 names

| Group | Names | Used by |
| --- | --- | --- |
| Not about trip status: service days, frequencies, directions | 12 | Various |
| Building a status in steps | 11 | All callers |
| One stop on one trip: prediction, distance, stops away | 9 | Arrivals, and the single-arrival handler |
| Which trips are running, or inside a box | 7 | Trips for location, trips for route |
| Which vehicle is on this trip | 6 | Trip details, trip for vehicle, arrivals |
| Alerts for a trip, and what `vehicles-for-agency` works out itself | 6 | Mostly vehicles for agency |
| Schedules | 3 | Trip details, trip for vehicle, trips for location |
| Installing the cache | 2 | 8 handlers |

The first group should simply not move to `tripstatus`. The rest show two
problems.

### Problem 1: callers must do things in the right order

Getting a correct status takes this sequence:

```go
ctx := WithSnapshotCache(ctx, newSnapshotCache())                       // or it is slow
vehicle := api.vehicleForTrip(ctx, tripID, serviceDate)
status, extras, err := api.buildTripStatusForVehicle(ctx, ..., vehicle, ...)
startTripStatusAtServiceStart(status, freqMap, tripID, serviceStart, now) // or the date is wrong
```

Every caller that publishes the status's date follows the build with
`startTripStatusAtServiceStart`. That is seven places: five in handlers for
trips, one in the single-arrival handler and one in arrivals. The remaining
caller, `vehicles-for-agency`, copies selected fields and doesn't use the date.
A new caller that forgets it gets a status that looks right and has the wrong
`serviceDate` on days when the clocks change.

### Problem 2: two callers assemble the same thing

The arrivals code and the single-arrival handler each work out one stop's arrival
from the same eight helpers. They are separate copies, so they can disagree.

## Proposed `tripstatus`

Export one idea: **a trip on one service day, as seen at one moment.** Callers
ask it questions, in any order. It works out each answer when first asked and
remembers it.

```go
package tripstatus

// Calculator answers questions about trips for one request. It holds the
// request's cache.
type Calculator struct { /* no exported fields */ }

func NewCalculator(manager *gtfs.Manager, clock clock.Clock) *Calculator

type Request struct {
    AgencyID, TripID string
    Day              servicedate.Date
    Location         *time.Location
    At               time.Time
    VehicleID        string // optional: the vehicle the client asked for
}

// Trip finds the vehicle on the trip. It returns ErrVehicleNotOnTrip if
// VehicleID is set and that vehicle isn't running the trip.
func (c *Calculator) Trip(ctx context.Context, r Request) (*Trip, error)

func (t *Trip) Canceled(ctx context.Context) bool
func (t *Trip) VehicleID() string
func (t *Trip) Status(ctx context.Context) (*models.TripStatus, error)
func (t *Trip) Situations(ctx context.Context) *situation.Set
func (t *Trip) AtStop(ctx context.Context, s Stop) StopCall
```

`StopCall` holds the predicted times, the distance from the stop and the number
of stops away.

A handler then needs three lines, and none of them can be forgotten:

```go
trips := tripstatus.NewCalculator(api.GtfsManager, api.Clock)
trip, err := trips.Trip(ctx, tripstatus.Request{...})
status, err := trip.Status(ctx)
```

### Why answers are worked out on demand

Arrivals for a location depends on it. It predicts times for every arrival in the
box, sorts them, keeps the first `maxCount`, and builds the full status only for
those. Today that needs `prepareTripStatus`, `completeTripStatus` and the type
between them. With `Trip`, the code calls `AtStop` on all of them and `Status` on
the ones it keeps.

```mermaid
sequenceDiagram
    participant A as arrivals
    participant T as Trip

    loop Every arrival in the box
        A->>T: AtStop
        T->>T: Find vehicle and delay
        T-->>A: Predicted times
    end
    A->>A: Sort, keep the first maxCount
    loop Kept arrivals only
        A->>T: Status
        T->>T: Reuse vehicle and delay
        T-->>A: Full status
    end
```

### The other questions

| Function | Answers | Replaces |
| --- | --- | --- |
| `TripsInBounds(ctx, BoundsQuery)` | Which trips are inside this box now? | 7 names used only by trips for location |
| `ActiveTrip(ctx, tripID, day, at)` | Which trip is this trip's block running now? | Direct use of block snapshots |
| `LocateVehicle(ctx, agencyID, vehicleID)` | Which trip is this vehicle on? | `tripUpdateVehicleTrip`, `isTripUpdateVehicle` |
| `RunningDate(ctx, tripID, at, location)` | Which service day is it running on? | `tripUpdateVehicleServiceDate` |
| `Schedule(ctx, ...)` | What is this trip's timetable? | `BuildTripSchedule` and two helpers |

With the types above, that comes to about 20 names.

`TripsInBounds` moves roughly 400 lines of trip selection out of
`trips_for_location_handler.go`. That code decides where buses are, so it
belongs with trip status anyway.

### `vehicles-for-agency` doesn't fit

This handler builds its own status and copies nine fields from the shared one. Its
comments say several differences are deliberate, such as reporting
`blockTripSequence` as -1 when unknown. It needs one or two names that nobody
else does. **Leave it until last**, and don't add options to `Trip` for it. Issue
#2028 and pull request #1763 may remove some of the differences.

## Proposed `arrivals`

Handlers pass in an accumulator, then read and change its fields. After a plain
move, that would mean exporting 21 names and 28 fields. The location handler goes furthest. After trimming
to `maxCount`, it builds a second accumulator that holds only what the
remaining arrivals mention. That takes 188 lines, mostly to turn combined IDs back
into database rows.

`reference.Set` removes the need. After trimming, `arrivals` adds what is left:

```go
package arrivals

type Finder struct { /* no exported fields */ }

func NewFinder(manager *gtfs.Manager, trips *tripstatus.Calculator) *Finder

func (f *Finder) ForStop(ctx context.Context, q StopQuery) (*Result, error)
func (f *Finder) ForStops(ctx context.Context, q StopsQuery) (*Result, error)
func (f *Finder) ForCall(ctx context.Context, q CallQuery) (*Result, error) // one trip at one stop

type Result struct {
    Arrivals []models.ArrivalAndDeparture // sorted
    Trimmed  bool                         // StopsQuery.Limit dropped some
}

// AddTo records everything the arrivals mention.
func (r *Result) AddTo(refs *reference.Set, alerts *situation.Set)
```

- **Trimming moves inside**, as `StopsQuery.Limit`. Handlers no longer see
  unfinished arrivals.
- **`ForCall` replaces the second copy** in the single-arrival handler.
- **A few names remain** for finding each stop's agency and the alerts on a stop.
  About 12 in total.

## Risks

| Risk | What to do about it |
| --- | --- |
| The two copies of single-arrival logic already differ | List the differences and check each against the wiki before merging them. Do this in its own pull request |
| Working things out on demand hides when queries run | The query budget tests already cover this for arrivals. Add one for each converted endpoint |
| Errors appear later, from `Status` and not `Trip` | Keep today's rule per endpoint: `trip-details` returns 500, others log and leave the status out |
| `Trip` grows until it is as wide as before | A new method must be needed by two callers, or replace something |
| Many open pull requests touch these files | 20 when last counted. Agree on timing with maintainers |

## First step

Add `Calculator` and `Trip` **inside `restapi`**, wrapping the existing functions
without changing them. Then convert `trip-details` and `trip-for-vehicle`, whose
code is nearly the same. If those two read better, continue. If not, little has
been spent.

Tests are the main cost later on. `BuildTripStatus` is called directly in 8 test
files. They can stay as they are while the old functions remain underneath.
