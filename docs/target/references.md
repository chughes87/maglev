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

Say what your response mentions, in a `Mentions`. A `Builder` then finds the records,
and everything those records name in turn.

```mermaid
flowchart LR
    H["tripstatus, arrivals,<br/>or a simple handler"]:::caller -->|"AddTrip, AddStop,<br/>AddRoute, AddAgency,<br/>AddSituations"| S["Mentions"]:::public
    S -->|"Build"| B["Builder"]:::public
    B --> T["Trips"]:::hidden & ST["Stops"]:::hidden
    B --> AL["Situations"]:::hidden
    ST -->|"parent station"| ST
    T -->|"its route"| R["Routes"]:::hidden
    ST -->|"routes serving it"| R
    R -->|"its agency"| A["Agencies"]:::hidden

    classDef caller fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef public fill:#d1fae5,stroke:#047857,color:#111
    classDef hidden fill:#f3f4f6,stroke:#6b7280,color:#111
```

```go
var mentions reference.Mentions
mentions.AddTrip("tA")
mentions.AddStop("X", "s1", "s2")
references, err := api.references().Build(ctx, &mentions)
```

Here the caller never mentions a route or agency, and `references` still
contains the trip's route, the routes serving both stops, and all their agencies.

**Why there are two types.** A package such as `tripstatus` can say what an entry
mentions without a database, and without knowing how references are loaded. Most
handlers don't call `Build` either:
[`respondWithReferences`](handlers.md#the-shared-pattern) does.

## Everything it exports

```go
package reference

type Mentions struct{ /* no exported fields. The zero value is ready to use */ }

func (m *Mentions) AddAgency(ids ...string)
func (m *Mentions) AddRoute(ids ...string)
func (m *Mentions) AddTrip(ids ...string)
func (m *Mentions) AddStop(agencyID string, ids ...string)
func (m *Mentions) AddSituations(refs ...situation.Ref)
func (m *Mentions) Merge(other *Mentions)

type Described[T any] struct {
	Body     T
	Mentions *Mentions
}

type Builder struct{ /* no exported fields */ }

func NewBuilder(manager *gtfs.Manager, directions *gtfs.AdvancedDirectionCalculator) *Builder

func (b *Builder) Build(ctx context.Context, mentions *Mentions) (*models.ReferencesModel, error)
```

## Mentions

Records what one response, or one entry of it, mentions. It never touches the database.

| Method | Notes |
| --- | --- |
| `AddAgency`, `AddRoute`, `AddTrip` | Take IDs with no agency prefix. A route's agency, and so a trip's, is looked up later |
| `AddStop` | Takes the agency whose prefix the response uses, because the same stop can be published under more than one |
| `AddSituations` | Takes alerts from [`situation.Alerts`](situations.md#alerts) |
| `Merge` | Adds everything in another `Mentions`. A list uses it to gather what its entries mention |

## Described

An answer (`Body`) with its `Mentions`. The mentions cover just what is in the body, so
the two are only correct together. `Described[T]` works for any kind of body: one
entry, or a list.

## Builder

`Build` loads the details in batches, however many IDs were added. It doesn't change the
`Mentions` it is given. A `Builder` remembers nothing between calls, so requests can
share one.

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

`Build` fills in `references.situations` too. Mention each entry's alerts where the
entry is built:

```go
entry.SituationIDs = alerts.IDs()
mentions.AddSituations(alerts...)
```

The [`situation`](situations.md) package decides each alert's ID and builds its
record. `Build` publishes them, so no caller can forget to.

## Changing what an endpoint includes

- **Something is missing.** Add its ID where the entry is built. If a *link* is missing,
  such as from a stop to its routes, fix `Build`, which fixes every endpoint.
- **Something is extra.** Don't mention it. Don't add an option to `Build`.

## Testing

The most useful test uses two agencies that share a stop. Check that every ID in
the response has a matching record in `references`.

## What doesn't belong here

Turning one database row into a response model. Those functions, such as
`models.RouteFromDatabase`, are in `models`.
