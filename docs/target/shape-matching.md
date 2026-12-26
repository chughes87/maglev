# Shape matching: `shapematch`

> **Target design.** This describes the finished work, and most of it is not
> built yet. See [what exists today](README.md#status).

[Architecture](README.md) › Shape matching

This package answers: **what is where along this line?** It is geometry only. It
runs no queries and reads no live data.

## The idea

A trip's *shape* is a line on a map, stored as a list of points. Stops and buses are
usually near that line and not exactly on it. To say "the bus is 400 m from the
stop", each needs a distance along the line.

A `Shape` holds the points, and how far along the line each one is. Ask it
questions, and it walks the points for you.

```mermaid
flowchart LR
    T["tripstatus"]:::caller -->|"New"| S["Shape"]:::public
    S --> Q["Nearest, PositionAt,<br/>StopDistances,<br/>and others"]:::public
    Q --> I["Points, distances,<br/>stop matching"]:::hidden

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
```

## Everything it exports

```go
package shapematch

type Shape struct{ /* no exported fields */ }

func New(points []gtfs.ShapePoint) *Shape

func (s *Shape) IsLine() bool
func (s *Shape) Length() float64
func (s *Shape) PositionAt(distance float64) (*models.Location, float64)
func (s *Shape) Nearest(position models.Location) (place models.Location, distance float64, ok bool)
func (s *Shape) HeadingNear(position models.Location) float64
func (s *Shape) StopDistances(stopIDs []string, stopByID map[string]gtfsdb.Stop) []float64
func (s *Shape) GapTo(next *Shape) float64

func StraightStopDistances(stopIDs []string, stopByID map[string]gtfsdb.Stop) ([]float64, float64)
func Between(from, to models.Location, ratio float64) (models.Location, float64)
```

Distances are in metres. A heading is in degrees, where 0 is east and 90 is north.

## Shape

It never changes, so the trips in a block that follow one line share one `Shape`.

| Method | Question |
| --- | --- |
| `IsLine` | Does it have the two points that make a line? |
| `Length` | How long is it? |
| `PositionAt` | What place is this far along, and which way does the line head there? |
| `Nearest` | What is the closest place on the line, and how far along is it? Reports false beyond 200 m, when the bus is probably off its route |
| `HeadingNear` | Which way does the line head closest to here? |
| `StopDistances` | How far along is each stop, in visiting order? |
| `GapTo` | How far is it from the end of this shape to the start of the next? |

**A missing shape is not an error.** Some trips have none. Every method has an answer
for that, even on a `nil` `Shape`, so callers don't have to check first.

### Matching stops

The nearest point isn't always right for a stop. If a line passes the same corner
twice, the nearest point may belong to the wrong visit. `StopDistances` therefore
matches the stops together, so that distances never go backward along the trip.

## Trips with no shape

| Function | Question |
| --- | --- |
| `StraightStopDistances` | How far along is each stop, going straight from stop to stop, and what is the total? |
| `Between` | What place is partway between these two, and what is the heading? |

## Testing

Tests need no feed or manager. Pass in points and stops, and check distances.
Useful cases are loops, routes that go out and back on one street, and lines that
cross 180° longitude.

## What doesn't belong here

Anything that knows about vehicles, delays or times. "Where should the bus be at
8:15?" is a question for [`tripstatus`](trip-status.md), which works out the
distance and then asks the `Shape` what is there.
