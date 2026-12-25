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
    M["gtfs.Manager<br/>GetAlertsForStop<br/>and others"]:::hidden -->|"alerts"| H["tripdetails<br/>or arrivals"]:::caller
    H -->|"Add"| S["Set"]:::public
    S -->|"IDs"| E["entry.situationIds"]:::hidden
    S -->|"References"| R["references.situations"]:::hidden

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
```

```go
alerts := situation.NewSet(api.GtfsManager)
alerts.Add(api.GtfsManager.GetAlertsForStop(stopID, agencyID))

entry.SituationIDs = alerts.IDs()
references.Situations = alerts.References(ctx)
```

## Everything it exports

```go
package situation

type Set struct{ /* no exported fields */ }

func NewSet(manager *gtfs.Manager) *Set
func Find(manager *gtfs.Manager, id string) *Set

func (s *Set) Add(alerts []gtfs.FeedAlert) []string
func (s *Set) Merge(other *Set) []string
func (s *Set) IDs() []string
func (s *Set) References(ctx context.Context) []models.Situation
```

## Set

An ordered set of alerts, each with the ID it is published under.

| Method | Notes |
| --- | --- |
| `Add` | Returns the IDs of the alerts passed in, including any already in the set |
| `Merge` | The same, for everything in another `Set` |
| `IDs` | All IDs, in the order added |
| `References` | The full records, in the same order |

**When a list has many entries**, each needs its own `situationIds`, but they
share one `references` section. Use one `Set` and the IDs that `Merge` returns:

```go
for _, trip := range running {
	situations, err := trip.Situations(ctx)
	if err != nil {
		return err
	}
	entry.SituationIDs = alerts.Merge(situations)
}
references.Situations = alerts.References(ctx)
```

`Find` looks up one alert by its published ID, for the `situation` endpoint. The
set it returns is empty if there is no such alert.

### Guarantees

- `IDs` and `References` cover the same alerts.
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

Deciding *which* alerts match a stop, route or trip. That is a question for
[`gtfs.Manager`](data.md), which indexes them.
