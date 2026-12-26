# Situations: `situation`

> **Target design.** This describes the finished work, and most of it is not
> built yet. See [what exists today](README.md#status).

[Architecture](README.md) › Situations

This package answers: **which alerts apply?** The API calls a service alert a
*situation*.

## The idea

An alert appears twice in a response: its ID on the entry, and its details in
`references`. Both come from the same list, so they always match.

```mermaid
flowchart LR
    M["gtfs.Manager"]:::hidden -->|"alerts"| S["Alerts"]:::public
    H["tripstatus<br/>or arrivals"]:::caller -->|"ForTrip, New"| S
    S -->|"IDs"| E["entry.situationIds"]:::hidden
    S --> RS["reference.Collector"]:::caller
    RS --> R["references.situations"]:::hidden

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
```

```go
alerts := situation.ForTrip(manager, tripID, routeID, agencyID)

entry.SituationIDs = alerts.IDs()
refs.AddSituations(alerts...) // refs is the response's reference.Collector
```

## Everything it exports

```go
package situation

// Alerts is a list of alerts, each under the ID it is published with.
type Alerts []Ref

type Ref struct {
	ID    string
	Alert gtfs.FeedAlert
}

func New(manager *gtfs.Manager, alerts []gtfs.FeedAlert) Alerts
func ForTrip(manager *gtfs.Manager, tripID, routeID, agencyID string) Alerts
func Find(manager *gtfs.Manager, id string) Alerts
func Join(lists ...Alerts) Alerts

func (a Alerts) IDs() []string

func BuildReferences(ctx context.Context, manager *gtfs.Manager, refs []Ref) []models.Situation
```

Only [`reference.Collector`](references.md) calls `BuildReferences`.

## Alerts

A plain list, with no repeats when it comes from one of these functions:

| Function | Returns |
| --- | --- |
| `New` | The alerts from any `gtfs.Manager` lookup, such as `GetAlertsForStop` |
| `ForTrip` | The alerts for a trip as a whole: its own, its route's and its agency's. That rule lives here, and [`Trip.Situations`](trip-status.md#trip) uses it |
| `Find` | One alert, by its published ID |
| `Join` | Several lists as one new list |

**When a response has many entries**, each has its own list. Give them all to the
response's one `reference.Collector`, which publishes each alert once:

```go
for _, trip := range running {
	alerts := trip.Situations(ctx)
	entry.SituationIDs = alerts.IDs()
	refs.AddSituations(alerts...)
}
```

`Join` is for one entry whose alerts come from two places. An arrival has its trip's
alerts and also those for its stop.

`Find` looks up one alert by its published ID, for the `situation` endpoint. The
list it returns is empty if there is no such alert.

### Guarantees

- Each alert appears once in a list.
- With no alerts, `IDs` is an empty list and not `nil`, so the JSON is `[]`.

## How an alert gets its ID

IDs are published as `{agency}_{alertID}`. This package works out the agency from the
alert and its feed. Callers never supply it.

## Errors

There are none to handle. If a lookup for an alert's affected stops or routes
fails, the package logs a warning and publishes the alert without the agency
details it couldn't confirm.

## What doesn't belong here

Searching for alerts by stop, route or trip ID. That is a question for
[`gtfs.Manager`](data.md), which indexes them.
