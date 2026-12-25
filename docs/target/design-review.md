# Design review: objects and messages

> **Target design.** This records why the design changed, and what is still
> open. See [what exists today](README.md#status).

[Architecture](README.md) › Design review

The target design was reviewed from an object-oriented perspective. The review
borrows questions Sandi Metz asks in her books, but she had no part in it:

- Can you describe an object's job in one sentence, without "and"?
- Does its caller have to know something the object already knows?
- Do the same values keep traveling together?
- Does the caller have to remember an order?

## The result

**Handlers knew too much.** Each trip or arrivals handler created up to four
objects and had to connect them correctly. Now it asks one object one question.

```mermaid
flowchart LR
    subgraph before["Before"]
        direction LR
        H1["Handler"]:::handler --> A1["tripstatus"]:::old & B1["arrivals"]:::old & C1["reference"]:::old & D1["situation"]:::old
    end

    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef old fill:#fee2e2,stroke:#b91c1c,color:#111
```

```mermaid
flowchart LR
    subgraph after["After"]
        direction LR
        H2["Trip handlers"]:::handler --> T["tripdetails"]:::new
        H3["Arrivals handlers"]:::handler --> B2["arrivals"]:::new
        T & B2 --> A2["tripstatus"]:::new & C2["reference"]:::new & D2["situation"]:::new
    end

    classDef handler fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef new fill:#d1fae5,stroke:#047857,color:#111
```

The work of combining objects hasn't gone away. It has moved somewhere that can
be tested without HTTP, and where similar endpoints share it.

A single package for this, named something like `responses`, was considered and
rejected. A name that generic says where code sits and not what it knows, so
everything would end up in it.

## What changed

| Problem | Change |
| --- | --- |
| Handlers created and connected `Trips`, `Finder` and two kinds of `Set` | New package [`tripdetails`](trip-details.md). [`arrivals`](arrivals.md) returns finished `references` |
| Nothing could answer "what is running on this route?", so `trips-for-route` didn't fit the design | [`Trips.OnRoute`](trip-status.md#trips) |
| Callers split published IDs such as `X_s1` to get back `s1`, which `Trip` already knew | `Trip.AddStatusTo` and `Trip.AddScheduleTo` |
| `Canceled`, `AtStop` and `Situations` did lookups but couldn't report a failure, so a canceled bus could be listed as coming | They return an error |
| The handler passed a `Calculator`, a `Trip` and a `Request` together, because `Trip` couldn't give its own ID, service day or timetable | `Trip` has `ID`, `PublishedID`, `ServiceStart` and `Schedule` |
| `Calculator` created trips, built timetables, chose dates, located vehicles *and* searched maps | It is now `Trips`, a collection that finds trips |
| An entry's alert IDs had to be read before adding others, because one `Set` had two jobs | One `Set` for the entry, and one for `references` |
| `Finder.StopAgencies`, `AddStopAlerts` and `AddRouteAlerts` all took the same stop IDs | A private [group of stops](arrivals.md#groups-of-stops) inside `arrivals` |
| Finding one arrival returned a list of one | `ForCall` returns a single arrival |

`Trip.Active` was added in the first round and removed in the second. A listed
trip's `Status` already describes the trip its bus is on now, so no caller needs
to ask.

## Open

| Problem | Suggestion |
| --- | --- |
| `AgencyID` and `Location` appear together in `tripstatus.Request`, so one agency could be paired with another's time zone | One `Agency` value holding both. Decide when writing `tripstatus` |

## Considered and left alone

| Choice | Why it stays |
| --- | --- |
| Logic packages return `models` types | A second set of types would be duplication, with no need for it yet |
| `shapematch` is only functions | It has no state, so it doesn't need an object |
| Packages depend on the whole `gtfs.Manager` | Tests load real feeds, so nothing needs a substitute. Add a small interface when something does |
| Simple endpoints use `gtfsdb` and `reference.Set` directly | With one lookup, another layer would only pass the call along |
| IDs are strings | A typed ID isn't a priority now |
