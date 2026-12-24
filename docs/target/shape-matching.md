# Shape matching: `shapematch`

> **Target design.** This describes the finished work, and most of it is not
> built yet. See [what exists today](README.md#status).

[Architecture](README.md) › Shape matching

This package answers: **where are the stops along this line?** It is geometry
only. It runs no queries, reads no live data and keeps no state.

## The idea

A route's *shape* is a line on a map. Its stops are usually near that line and not
exactly on it. To say "the bus is 400 m from the stop", each stop needs a
distance along the line.

```mermaid
flowchart LR
    A["Shape:<br/>a list of points"]:::hidden --> F["Stop projection"]:::public
    B["Stops,<br/>in visiting order"]:::hidden --> F
    F --> C["Distance of each stop<br/>along the shape"]:::hidden

    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
```

The nearest point isn't always right. If a line passes the same corner twice,
the nearest point may belong to the wrong visit. The stops are therefore matched
together, so that distances never go backward along the trip.

## What it exports

Five functions, all used by [`tripstatus`](trip-status.md). Their exported names
aren't chosen yet, so this lists what each one answers:

| Question | Function today |
| --- | --- |
| How far along the shape is each stop, in order? | `projectStopsInSequence` |
| How far along the shape is each of its points? | `preCalculateCumulativeDistances` |
| Where on this segment is the nearest point to the stop? | `distanceToLineSegment` |
| How far along the shape is a point partway through a segment? | `interpolateDistance` |
| What is this longitude, kept between -180° and 180°? | `wrapLongitude` |

## Testing

Tests need no feed or manager. Pass in points and stops, and check distances.
Useful cases are loops, routes that go out and back on one street, and lines that
cross 180° longitude.

## What doesn't belong here

Anything that knows about vehicles, delays or times.
