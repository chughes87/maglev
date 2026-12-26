# References: `reference`

> **Target design.** This describes the finished work, and most of it is not
> built yet. See [what exists today](README.md#status).

[Architecture](README.md) › References

This package answers: **what does this response mention?** It builds the
`references` section of a response.

## Why responses have a `references` section

**To avoid repeating details.** If 20 arrivals at a stop are on route 40, sending
the route's name, color and agency with each one would repeat them 20 times.
Instead, each arrival carries an ID, and `references` has the details once:

```json
{
  "entry": {
    "arrivalsAndDepartures": [
      { "routeId": "1_40", "tripId": "1_tA" },
      { "routeId": "1_40", "tripId": "1_tB" }
    ]
  },
  "references": {
    "routes":   [{ "id": "1_40", "shortName": "40", "agencyId": "1" }],
    "trips":    [{ "id": "1_tA", "routeId": "1_40" }, { "id": "1_tB", "routeId": "1_40" }],
    "agencies": [{ "id": "1", "name": "Metro Transit" }]
  }
}
```

This is simplified. Real responses have more fields.

It works like footnotes. To show "40 – Metro Transit", an app looks up `1_40` in
`routes`, then `1` in `agencies`, without making another request.

The section is part of the OneBusAway API, and existing apps rely on it, so
Maglev has to produce it.

## Why it needs a package

**The footnotes lead to each other.** A trip names a route, and a route names an
agency. If one is missing, the app has an ID it can't look up.

When each handler follows those links itself, some miss one. In
[#2597](https://github.com/OneBusAway/maglev/issues/2597), `trip-details` left out
agencies. With this package, the caller says only "I mentioned trip `tA`", and the
route and agency are added for it.

## The idea

Add the IDs your response names. `Build` finds the records, and everything those
records name in turn.

```mermaid
flowchart LR
    H["tripdetails, arrivals,<br/>or a simple handler"]:::caller -->|"AddTrip, AddStop,<br/>AddRoute, AddAgency,<br/>AddSituations"| S["Collector"]:::public
    S -->|"Build"| T["Trips"]:::hidden & ST["Stops"]:::hidden
    S -->|"Build"| AL["Situations"]:::hidden
    ST -->|"parent station"| ST
    T -->|"its route"| R["Routes"]:::hidden
    ST -->|"routes serving it"| R
    R -->|"its agency"| A["Agencies"]:::hidden

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
```

```go
refs := reference.NewCollector(api.GtfsManager, api.DirectionCalculator)
refs.AddTrip("tA")
refs.AddStop("X", "s1", "s2")
references, err := refs.Build(ctx)
```

Here the caller never mentions a route or agency, and `references` still
contains the trip's route, the routes serving both stops, and all their agencies.

## Everything it exports

```go
package reference

type Collector struct{ /* no exported fields */ }

func NewCollector(manager *gtfs.Manager, directions *gtfs.AdvancedDirectionCalculator) *Collector

func (c *Collector) AddAgency(ids ...string)
func (c *Collector) AddRoute(ids ...string)
func (c *Collector) AddTrip(ids ...string)
func (c *Collector) AddStop(agencyID string, ids ...string)
func (c *Collector) AddSituations(refs ...situation.Ref)

func (c *Collector) Build(ctx context.Context) (*models.ReferencesModel, error)
```

## Collector

Create one per response, and call `Build` once, at the end.

| Method | Notes |
| --- | --- |
| `AddAgency`, `AddRoute`, `AddTrip` | A route's agency, and so a trip's, is looked up |
| `AddStop` | Takes the agency whose prefix the response uses, because the same stop can be published under more than one |
| `AddSituations` | Takes alerts from [`situation.Alerts`](situations.md#alerts) |
| `Build` | Loads in batches, however many IDs were added |

### Guarantees

- **Nothing is left dangling.** If a stop lists route `B_rB`, that route and
  agency `B` are present too.
- **No duplicates.** Adding an ID twice, or an empty ID, is harmless.
- **Trips and stops keep the order they were added in.**
- **Call order doesn't affect which records are included.**

A trip whose route isn't in the timetable is left out, with a warning in the log.
Without the route, there is no agency for its ID.

## Errors

If a lookup fails, `Build` returns the error and whatever it could build. **Treat
the error as a 500.** Clients can't tell an incomplete section from a complete
one.

## Situations

`Build` fills in `references.situations` too. Add each entry's alerts where the
entry is built:

```go
entry.SituationIDs = alerts.IDs()
refs.AddSituations(alerts...)
```

The [`situation`](situations.md) package decides each alert's ID and builds its
record. `Collector` only gathers them, so that no caller can forget to publish them.

## Changing what an endpoint includes

- **Something is missing.** Add its ID where the entry is built. If a *link* is missing,
  such as from a stop to its routes, fix `Build`, which fixes every endpoint.
- **Something is extra.** Don't add it, or filter the built result there.
  Don't add an option to `Collector`.

## Testing

The most useful test uses two agencies that share a stop. Check that every ID in
the response has a matching record in `references`.

## What doesn't belong here

Turning one database row into a response model. Those functions, such as
`models.RouteFromDatabase`, are in `models`.
