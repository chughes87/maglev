# Handlers: `restapi`

> **Target design.** This describes the finished work, and most of it is not
> built yet. See [what exists today](README.md#status).

[Architecture](README.md) › Handlers

A handler turns an HTTP request into **one question**, and the answer into JSON.
It knows about HTTP. It doesn't know how the answer is put together.

## What a handler does

```mermaid
flowchart LR
    P["1. Parse<br/>and validate"]:::h --> Q["2. Ask one<br/>question"]:::h --> S["3. Send JSON"]:::h
    P -.->|"bad parameter"| E4["400"]:::e
    Q -.->|"not found"| E404["404"]:::e
    Q -.->|"failed"| E500["500"]:::e

    classDef h fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef e fill:#fee2e2,stroke:#b91c1c,color:#111
```

## A complete example

This is all of `trips-for-route`:

```go
func (api *RestAPI) tripsForRouteHandler(w http.ResponseWriter, r *http.Request) {
	respondWithReferences(api, w, r, api.parseTripsForRoute, api.trips().DescribeRoute, api.listResponse)
}
```

`api.trips()` makes a new [`Trips`](trip-status.md#trips) for this request, so the handler
doesn't need to know what one is made from. The prototype has this shape for
`trip-details`.

## The shared pattern

`respondWithReferences` does what every endpoint with references has in common. The
handler passes in the three parts that differ:

| Part | Its job | Example |
| --- | --- | --- |
| `parse` | Reads the request. If it is bad, sends a 400 and returns `false` | `api.parseTripsForRoute` |
| `ask` | Answers the question, with a [`reference.Described`](references.md#described) | `api.trips().DescribeRoute` |
| `wrap` | Puts the answer and its references in a response | `api.entryResponse`, `api.listResponse` |

Between `ask` and `wrap`, it builds the references. If the client doesn't want them, the
section is empty and nothing is loaded. If a lookup fails, the response is a 500.

**It has no options.** An endpoint that doesn't fit calls the steps itself:
`buildReferences`, then `sendResponse`. Arrivals will probably need to, because it narrows
each stop's `routeIds` after the references are built.

**Why the logic packages don't build references.** They belong to the whole response. A
list of trips has one `references` section, and its trips share stops and routes. So
each entry only says what it mentions, and the details are loaded once, at the end.

## Who to ask

| Endpoints | Ask |
| --- | --- |
| `trip-details`, `trip-for-vehicle`, `trips-for-route`, `trips-for-location` | `api.trips()`, a new [`tripstatus.Trips`](trip-status.md) |
| `arrivals-and-departures-for-stop`, `arrivals-and-departures-for-location`, `arrival-and-departure-for-stop` | `api.Arrivals`, an [`arrivals.Assembler`](arrivals.md) |
| Endpoints that publish records as they are, such as `stop`, `route` and `stops-for-route` | `gtfsdb` for the records. Fill in a [`reference.Mentions`](references.md#mentions) |

`RestAPI` creates the `arrivals.Assembler` once, when the server starts.

**Simple endpoints don't need a package.** With one lookup and one
`reference.Mentions`, there is nothing to coordinate, and another layer would only
pass the call along. If such a handler starts to combine several objects, move
that work out.

## Times

A client can send a time as a local date and time, with no time zone. The zone is
the agency's, and a handler doesn't know the agency's zone without looking it up.
So the work is split:

1. **The handler checks the format** and returns a 400 if it is wrong. The result
   is a `utils.RequestTime`.
2. **The package it asks resolves it**, with `In(loc, now)`, once it knows the
   agency. If the client sent no time, `In` returns `now`.

Rules about what a client may write stay in the handler. For example, some
endpoints treat `time=0` as "not sent", but `arrivals-and-departures-for-stop`
treats it as 1970.

## Choosing the status code

`lookupErrorResponse` does this for every handler that asks one of these packages:

| Error | Response |
| --- | --- |
| `tripstatus.ErrNotFound`, `arrivals.ErrNotFound` | 404 |
| The client went away | The existing canceled response |
| Anything else | 500 |

Handlers use `validationErrorResponse` for a malformed parameter. Those that
query `gtfsdb` directly use `dbErrorResponse`.

Some choices are only about the response, and stay here. An example is
`emptyReturnsNotFound`, which turns an empty result into a 404.

## Adding an endpoint

1. Check that the wiki's
   [endpoint scope](https://github.com/OneBusAway/maglev/wiki/Maglev-1.0-Endpoint-Scope)
   lists it.
2. Add the route in `routes.go` and a `<name>_handler.go` file.
3. Parse with `internal/utils/api.go`, and validate with
   `internal/utils/validation.go`.
4. Ask one of the packages above. If none can answer the question, add a method to
   the one it belongs in.
5. Test parsing, the status code and the JSON with `createTestApi` and
   `callAPIHandler`. Test the answer itself in its own package.

## What doesn't belong here

Filling in a trip or an arrival, combining alerts, loading references, or anything that
needs a time zone.
