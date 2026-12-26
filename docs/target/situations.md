# Situations: `situation`

> **Target design.** This describes the finished work, and most of it is not
> built yet. See [what exists today](README.md#status).

[Architecture](README.md) › Situations

This package answers: **which alerts apply?** The API calls a service alert a
*situation*.

## The idea

An alert appears twice in a response: its ID on the entry, and its details in
`references`. Both come from the same `Set`, so they always match.

```mermaid
flowchart LR
    M["gtfs.Manager"]:::hidden -->|"alerts"| S["Set"]:::public
    H["tripstatus<br/>or arrivals"]:::caller -->|"ForTrip, Add"| S
    S -->|"IDs"| E["entry.situationIds"]:::hidden
    S -->|"Refs"| RS["reference.Set"]:::caller
    RS --> R["references.situations"]:::hidden

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
```

```go
alerts := situation.NewSet(api.GtfsManager)
alerts.Add(api.GtfsManager.GetAlertsForStop(stopID, agencyID))

entry.SituationIDs = alerts.IDs()
refs.AddSituations(alerts.Refs()...) // refs is the response's reference.Set
```

## Everything it exports

```go
package situation

type Set struct{ /* no exported fields */ }

func NewSet(manager *gtfs.Manager) *Set
func ForTrip(manager *gtfs.Manager, tripID, routeID, agencyID string) *Set
func Find(manager *gtfs.Manager, id string) *Set

func (s *Set) Add(alerts []gtfs.FeedAlert) []string
func (s *Set) Merge(other *Set) []string
func (s *Set) IDs() []string
func (s *Set) Refs() []Ref

// Ref is an alert with the ID it is published under.
type Ref struct {
	ID    string
	Alert gtfs.FeedAlert
}

func BuildReferences(ctx context.Context, manager *gtfs.Manager, refs []Ref) []models.Situation
```

Only [`reference.Set`](references.md) calls `BuildReferences`.

## Set

An ordered set of alerts, each with the ID it is published under.

| Method | Notes |
| --- | --- |
| `Add` | Returns the IDs of the alerts passed in, including any already in the set |
| `Merge` | The same, for everything in another `Set` |
| `IDs` | All IDs, in the order added |
| `Refs` | Every alert with its ID, in the same order. Pass these to `reference.Set` |

**When a list has many entries**, each has its own `Set`. Give them all to the
response's one `reference.Set`, which publishes each alert once:

```go
for _, trip := range running {
	alerts := trip.Situations(ctx)
	entry.SituationIDs = alerts.IDs()
	refs.AddSituations(alerts.Refs()...)
}
```

`Merge` is for one entry whose alerts come from two places. An arrival has its
trip's alerts and also those for its stop. A `Trip` shares its `Set`, so merge that
into a new one instead of adding to it.

`ForTrip` returns the alerts for a trip as a whole: its own, its route's and its
agency's. That rule lives here, and [`Trip.Situations`](trip-status.md#trip) uses it.

`Find` looks up one alert by its published ID, for the `situation` endpoint. The
set it returns is empty if there is no such alert.

### Guarantees

- `IDs` and `Refs` cover the same alerts.
- Each alert appears once, and each returned list contains an ID once.
- With no alerts, `IDs` is an empty list and not `nil`, so the JSON is `[]`.
- A `nil` `*Set` behaves like an empty one when read or merged.

## How an alert gets its ID

IDs are published as `{agency}_{alertID}`. `Set` works out the agency from the
alert and its feed. Callers never supply it.

## Errors

There are none to handle. If a lookup for an alert's affected stops or routes
fails, the package logs a warning and publishes the alert without the agency
details it couldn't confirm.

## What doesn't belong here

Searching for alerts by stop, route or trip ID. That is a question for
[`gtfs.Manager`](data.md), which indexes them.
