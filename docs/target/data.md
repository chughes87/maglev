# Data: `gtfs` and `gtfsdb`

> **Mostly existing code.** This work hardly changes these packages. See
> [what exists today](README.md#status).

[Architecture](README.md) › Data

These packages answer: **what do the feeds say?** They hold facts. The packages
above them draw conclusions.

## Two kinds of data

```mermaid
flowchart LR
    Z["Static GTFS<br/>zip files"]:::ext -->|"import"| DB["gtfsdb<br/>SQLite"]:::data
    F["GTFS-RT feeds"]:::ext -->|"poll"| M["gtfs.Manager<br/>in-memory snapshot"]:::data
    M -->|"holds"| DB
    DB --> L["Transit logic<br/>and handlers"]:::logic
    M --> L

    classDef ext fill:#fef3c7,stroke:#b45309,color:#111
    classDef data fill:#f3f4f6,stroke:#6b7280,color:#111
    classDef logic fill:#d1fae5,stroke:#047857,color:#111
```

| | Timetable | Live |
| --- | --- | --- |
| Where | SQLite, through `gtfsdb` | Memory, through `gtfs.Manager` |
| Contains | Agencies, routes, trips, stops, stop times, shapes | Vehicle positions, delays, alerts |
| Changes | When a new feed is imported | On every poll |
| Read with | `manager.GtfsDB.Queries` | Methods on `Manager` |

## Manager

There is one for the whole server, and it is safe to use from many requests at
once. Common methods:

| Question | Method |
| --- | --- |
| Which vehicle is on this trip? | `GetVehicleForTrip` |
| What delays are reported for it? | `GetTripUpdatesForTrip` |
| Which alerts name this stop or route? | `GetAlertsForStop`, `GetAlertsForRoute` |
| Which alerts name this trip, its route or its agency? | `GetAlertsByIDs`. Use [`situation.ForTrip`](situations.md#alerts), which calls it |
| Which stops are near here? | `GetStopsForLocation` |

**Never modify anything it returns.** Requests share the same snapshot.

`GetVehicleForTrip` returns what the feed says. To decide whether that vehicle
is really running the trip, use a [`tripstatus.Trip`](trip-status.md).

## Queries

sqlc generates `gtfsdb.Queries` from `gtfsdb/query.sql`. To add a query, edit
that file and run `make models`. Don't edit the generated files.

`gtfsdb.WithReadMemo(ctx)` lets one request reuse single-row lookups. `tripdetails`
and `arrivals` turn it on, and code reads through it with `Queries.Memo(ctx)`.

## Three things to know

- **IDs here have no agency prefix.** The API's `1_75403` is `75403` in the
  database.
- **Times count from the start of the service day**, and can pass 24 hours. Get
  the start from `servicedate.Date.Start`, which is noon minus 12 hours. It
  differs from midnight on days when clocks change.
- **Optional columns** are read with `internal/nulls`.

## Supporting packages

| Package | Contains |
| --- | --- |
| `models` | The JSON types, and functions that make them from database rows. Includes how wheelchair access is written |
| `servicedate` | Service days, and `AgencyLocation`, which loads an agency's time zone |
| `utils` | ID handling, request parsing and validation |
| `gtfstest` | Loaded managers for tests |
