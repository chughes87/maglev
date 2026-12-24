# References: `reference`

> **Target design.** This describes the finished work, and most of it is not
> built yet. See [what exists today](README.md#status).

[Architecture](README.md) › References

This package answers: **what does this response mention?** Every response has a
`references` section describing each stop, route, trip and agency it names.

## The idea

Add the IDs your response names. `Build` finds the records, and everything those
records name in turn.

```mermaid
flowchart LR
    H["Handler"]:::caller -->|"AddTrip, AddStop,<br/>AddRoute, AddAgency"| S["Set"]:::public
    S -->|"Build"| T["Trips"]:::hidden & ST["Stops"]:::hidden
    ST -->|"parent station"| ST
    T -->|"its route"| R["Routes"]:::hidden
    ST -->|"routes serving it"| R
    R -->|"its agency"| A["Agencies"]:::hidden

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
```

```go
refs := reference.NewSet(api.GtfsManager, api.DirectionCalculator)
refs.AddTrip("tA")
refs.AddStop("X", "s1", "s2")
references, err := refs.Build(ctx)
```

Here the handler never mentions a route or agency, and `references` still
contains the trip's route, the routes serving both stops, and all their agencies.

## Everything it exports

```go
package reference

type Set struct{ /* no exported fields */ }

func NewSet(manager *gtfs.Manager, directions *gtfs.AdvancedDirectionCalculator) *Set

func (s *Set) AddAgency(ids ...string)
func (s *Set) AddRoute(ids ...string)
func (s *Set) AddTrip(ids ...string)
func (s *Set) AddStop(agencyID string, ids ...string)

func (s *Set) Build(ctx context.Context) (*models.ReferencesModel, error)
```

## Set

Create one per response, and call `Build` once, at the end.

| Method | Notes |
| --- | --- |
| `AddAgency`, `AddRoute`, `AddTrip` | A route's agency, and so a trip's, is looked up |
| `AddStop` | Takes the agency whose prefix the response uses, because the same stop can be published under more than one |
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

`references.situations` comes from the [`situation`](situations.md) package. The
two packages don't depend on each other, so the handler joins them:

```go
references.Situations = alerts.References(ctx)
```

## Changing what an endpoint includes

- **Something is missing.** Add its ID in the handler. If a *link* is missing,
  such as from a stop to its routes, fix `Build`, which fixes every endpoint.
- **Something is extra.** Don't add it, or filter the built result in the handler.
  Don't add an option to `Set`.

## Testing

The most useful test uses two agencies that share a stop. Check that every ID in
the response has a matching record in `references`.

## What doesn't belong here

Turning one database row into a response model. Those functions, such as
`models.RouteFromDatabase`, are in `models`.
