# Narrower interfaces: `reference` and `situation`

Part of [the overview](narrow-interfaces.md). Both packages exist on the fork's
`extract-reference` branch.

## `reference`

### Now

17 files in `restapi` use the package's 21 exported names. The names fall into
four groups:

| Group | Names |
| --- | --- |
| Steps of building stops | `BuildStopReferencesAndRouteIDsForStops`, `StopModelsByIDs`, `StopReferences`, `MissingParentStops`, `MissingParentStopsWithAgencies`, `MergeParentStopsIntoReferences` |
| Steps of building routes | `BuildRouteReferences`, `AppendTripRouteReferences`, `RouteReferenceForTrip`, `RouteReferencesForStops`, `MergeParentRouteReferences` |
| Steps of adding agencies | `AppendRouteAgencyReference`, `AgencyReferencesForStops`, `BuildAgencyReferences` |
| Conversions and types | `RouteFromStopRow`, `RouteReferenceFromStopRow`, `BuildStopModel`, `ParentStationID`, `StopRoute`, `Builder`, `NewBuilder` |

Seven of the 18 functions have a single caller. Six ways to build stops is a sign that
each was added for one handler.

### Proposed

A handler records what its response mentions. `Build` works out the rest.

```go
package reference

// Set collects what one response mentions and builds its references section.
// Use one per request.
type Set struct { /* no exported fields */ }

func NewSet(manager *gtfs.Manager, directions *gtfs.AdvancedDirectionCalculator) *Set

func (s *Set) AddAgency(ids ...string)
func (s *Set) AddRoute(ids ...string)
func (s *Set) AddTrip(ids ...string)

// AddStop records stops under the agency whose prefix the response gave them.
func (s *Set) AddStop(agencyID string, ids ...string)

// Build loads everything added, plus what those records mention in turn. If a
// lookup fails, it returns what it could build and the error.
func (s *Set) Build(ctx context.Context) (*models.ReferencesModel, error)
```

IDs are the database's own, without an agency prefix. Only `AddStop` takes an
agency, because a stop can be published under more than one. A route has one
agency, and a trip uses its route's, as issue #2103 suggested.

`Build` follows these links, so nothing it returns points at a missing record:

```mermaid
flowchart LR
    trip["Trip"] --> route["Route"]
    stop["Stop"] --> parent["Parent station"]
    parent --> route
    stop --> route
    route --> agency["Agency"]
```

### Before and after

The references part of `trip-details` goes from 62 lines to 18:

```go
refs := api.newReferences()
refs.AddAgency(agencyID)
if params.IncludeTrip {
    refs.AddTrip(trip.ID)
}
addMentioned(refs, status, stopTimes, scheduleLinkedTripIDs(schedule)...)
references, err = refs.Build(ctx)
```

`addMentioned` is a small `restapi` helper that adds the stops and trips named
by a status and schedule. Four endpoints share it.

### Where the other names go

- **Conversions move to `models`**, as `models.StopFromDatabase` and
  `models.RouteFromDatabase`, next to the existing `AgencyReferenceFromDatabase`.
  Thirteen handler files currently spell out the ten-argument
  `models.NewRoute` call themselves.
- **The steps become private**, or disappear.
- **Splitting IDs at every underscore disappears.** `BuildRouteReferences`
  receives combined IDs and tries each possible split to recover the route ID.
  `Set` is given the route ID, so it has nothing to guess.

### What the prototype found

I built `Set` in a throwaway copy and converted seven endpoints: `trip-details`,
`trip-for-vehicle`, `stops-for-route`, `trips-for-route`, `trips-for-location`,
and arrivals and departures for a stop and for a location.

- **Seven names were enough**, including for the arrivals endpoints, which had
  the most complicated code.
- **It fixed the missing agency** described in the overview, with no code
  written for that case.
- **Handler code got shorter:** 88 lines added and 213 removed, plus a
  217-line `Set` and helper. About 835 more lines of existing helpers would no
  longer have a use.
- **1,159 of 1,165 existing and new `restapi` tests passed.** Tests ran with CGO only.

The six failures are the decisions this change needs:

| Test failure | Cause | Suggestion |
| --- | --- | --- |
| Arrivals response differs from its saved copy | Arrivals leaves `tripShortName` empty in trip references. Other endpoints fill it in | Fill it in everywhere, after checking the wiki |
| Trip with an unknown route is left out (`trip-for-vehicle`) | That handler keeps such trips. Others drop them | Drop. No agency is known for its IDs |
| Stop route lookup fails, and `trips-for-route` returns 200 where the test expects 500 | See below | Decide one rule |
| Trip lookup fails, and an already loaded trip is lost (`trips-for-route`) | See below | Decide one rule |
| Query budget: 20 against a limit of 19 (`trip-for-vehicle`) | `Set` loads rows the handler already has | Reuse them. See below |
| Query budget: 34 against a limit of 31 (arrivals for a stop) | Same | Same |

**What should happen when a lookup fails?** Today it depends on the
endpoint, and `trips-for-route` does both: a failed stop lookup gives a 500, and
a failed trip lookup gives a 200 with trips missing. `Build` returns partial
results and an error so that either rule works, but one rule for all endpoints
would be simpler. I suggest failing the request, because clients can't tell
an incomplete response from a complete one.

**Extra queries.** `Set` could read through the existing per-request memo
(`Queries.Memo`), which currently handles single rows and would need batch
reads. That adds no exported names to `reference`. Raising the test limits by one
and three is the alternative.

### Differences to keep

These belong in the handler, not in options on `Set`:

- **Which trips to add.** With `includeTrip=false`, `trips-for-location` adds
  none, and `trips-for-route` still adds linked trips.
- **Fewer routes on a stop.** Arrivals for a location shows only the routes active
  that day. The handler filters the finished stops.
- **Duplicated trips.** `trips-for-route` publishes an ID made up by the
  real-time feed, so the handler adds the underlying trip itself.
- **Stops in the main list.** Endpoints such as `stops-for-agency` don't repeat
  listed stops in `references`. They add only the parent stations and routes.

One difference is probably a mistake: `stops-for-agency` and
`schedule-for-stop` use the stored stop direction, while the others also
calculate a missing one. Open pull request #2487 changes how directions work, so
settle this there.

## `situation`

This part is a sketch and has not been tried.

### Now

11 names, built around `Ref`: an alert paired with the ID it is published under.
Handlers move lists of `Ref` between functions and choose between two ways to
remove duplicates (`DedupeRefs` and `Collector`).

### Proposed

One type replaces the list, the collector and the functions between them:

```go
package situation

// Set is an ordered set of alerts, each under the ID it is published with.
type Set struct { /* no exported fields */ }

func NewSet(manager *gtfs.Manager) *Set

// Add records alerts and returns their published IDs, for an entry's
// situationIds.
func (s *Set) Add(alerts []gtfs.FeedAlert) []string

// Merge adds everything in other and returns other's IDs.
func (s *Set) Merge(other *Set) []string

func (s *Set) IDs() []string

// References builds the matching references.situations.
func (s *Set) References(ctx context.Context) []models.Situation

// Find returns a set holding the alert published under id, for the situation
// endpoint. It is empty if there is none.
func Find(manager *gtfs.Manager, id string) *Set
```

| Today | Becomes |
| --- | --- |
| `Ref`, `RefsFromAlerts` | Private |
| `Collector`, `NewCollector`, `DedupeRefs` | `Set`, `NewSet` |
| `Collector.Add`, `Collector.AddRefs`, `Collector.Refs` | `Add`, `Merge` |
| `IDsFromRefs` | `IDs` |
| `BuildReferences` | `References` |
| `AgencyIDForAlert` | Private, used by `Find` |

The package comment says an entry's IDs and the references "cannot drift apart".
Today that relies on callers passing the same list to two functions. With `Set`
both come from the same object.

**Check when building it:** trip status code can pass on an empty list, so
methods should work on a nil `*Set`. `Add` must also return each ID once, which
`Collector.Add` doesn't guarantee today.

`reference` should not import `situation`. Handlers set
`references.Situations = alerts.References(ctx)` in one line, and the packages
stay independent.
