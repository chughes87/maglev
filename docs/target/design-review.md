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
objects and had to connect them correctly. Now it asks one object one question, and
a shared function builds the references and sends the answer.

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
        H2["Trip handlers"]:::handler --> T["tripstatus"]:::new
        H3["Arrivals handlers"]:::handler --> B2["arrivals"]:::new
        H2 & H3 --> S["respondWith<br/>References"]:::new
        B2 --> T
        S --> C2["reference"]:::new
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

This was the first round. Some of these names have changed since: see [What a closer
look changed](#what-a-closer-look-changed).

| Problem | Change |
| --- | --- |
| Handlers created and connected `Trips`, a `Finder`, the references and the alerts | A new package, `tripdetails`, which was [later removed](#what-a-closer-look-changed) |
| Nothing could answer "what is running on this route?", so `trips-for-route` didn't fit the design | `Trips.OnRoute`, which is now part of [`Trips.DescribeRoute`](trip-status.md#trips) |
| Callers split published IDs such as `X_s1` to get back `s1`, which `Trip` already knew | `Trip.AddStatusTo` and `Trip.AddScheduleTo` |
| `Canceled`, `AtStop` and `Situations` did lookups but couldn't report a failure, so a canceled bus could be listed as coming | They return an error, except `Situations`, which [turned out](#what-the-prototype-changed) not to need one |
| The handler passed a `Calculator`, a `Trip` and a `Request` together, because `Trip` couldn't give its own ID, service day or timetable | `Trip` has `ID`, `PublishedID`, `ServiceStart` and `Schedule` |
| `Calculator` created trips, built timetables, chose dates, located vehicles *and* searched maps | It is now `Trips`, a collection that finds trips |
| An entry's alert IDs had to be read before adding others, because one collection had two jobs | Each entry has its own list, and `reference.Collector` gathers them all |
| `Finder.StopAgencies`, `AddStopAlerts` and `AddRouteAlerts` all took the same stop IDs | A private [group of stops](arrivals.md#groups-of-stops) inside `arrivals` |
| Finding one arrival returned a list of one | `ForCall` returns a single arrival |

`Trip.Active` was added in the first round and removed in the second. A listed
trip's `Status` already describes the trip its bus is on now, so no caller needs
to ask.

## What the prototype changed

Building `trip-details` showed where the design was wrong. Some of the names here were
[changed again later](#what-a-closer-look-changed):

| The design said | The prototype showed |
| --- | --- |
| `Trips.Find` has one error for "nothing here" | It needs three: no such trip, not running that day, and the vehicle isn't on this trip |
| Nothing about who checks the calendar | `Find` does, when `Day` is set. `trip-details` and the single arrival both need it |
| `Trip.Situations` can fail | It can't. `Find` has loaded all it needs, and alerts are in memory |
| `Trip.VehicleID` takes no context | It has to look the vehicle up, so it takes one and can fail |
| Whoever uses `reference` and `situation` joins them | `reference.Collector` publishes alerts, so no caller can forget to |
| A list needs a second collection of alerts for `references` | It doesn't. `reference.Collector` removes the duplicates |
| `reference` and `situation` each have a type called `Set` | The name hid that they do different jobs. `reference.Collector` gathers what a response mentions, and `situation.Alerts` is only a list |

It also led to a review of the boundaries between packages, which moved four rules
to the package that owns the subject:

| Problem | Change |
| --- | --- |
| `tripstatus` walked a shape's points itself, with small steps from `shapematch` | [`Shape`](shape-matching.md) answers whole questions |
| `AddStatusTo` split published IDs to find plain ones, which fails if an agency ID contains an underscore | `tripstatus` keeps the plain IDs as it builds each answer |
| `Trip` built its own set of alerts | [`situation.ForTrip`](situations.md#alerts) |
| Each package loaded an agency's time zone for itself | [`servicedate.AgencyLocation`](data.md#supporting-packages) |

A review of the prototype then led to three more changes:

| Problem | Change |
| --- | --- |
| `Finder` did much more than find. It decided what to leave out, built the entry and collected its references | It is now `Assembler`, in both `tripdetails` and `arrivals`. `tripstatus` does the finding |
| An agency's ID and time zone were passed separately, so one agency could be paired with another's zone | One value holds both |
| `Trips` had 84 methods, so nothing inside `tripstatus` had a boundary | [Private types](trip-status.md#inside) that each answer one question |

## What a closer look changed

A diagram of one request showed `Assembler` asking `Trip` for each part and carrying
every result to `Collector`. Fixing that changed most of the design. It is built, for
`trip-details`:

| Problem | Change |
| --- | --- |
| `Assembler` asked for a trip, then for each part of it, then handed over what each part named | [`Trips.Describe`](trip-status.md#trips) returns the finished entry and what it mentions |
| `Collector` both recorded what a response mentions and loaded the details | [`Mentions`](references.md#mentions) records, and [`Builder`](references.md#builder) loads |
| References belong to the whole response, but each package built its own | [`respondWithReferences`](handlers.md#the-shared-pattern) builds them, once |
| That left `Assembler` with nothing to do | The `tripdetails` package is gone |
| `Trip` was both a trip in the timetable and the bus serving it, which can be on another trip | [`Trip` and `Run`](trip-status.md#trip-and-run) |
| Six types in `tripstatus` queried the database, so loading many trips at once had no home | Only `timetable` does |
| `Trips` returned four errors, and each caller had to know all of them | Each one is an `ErrNotFound` |

## Open

| Problem | Suggestion |
| --- | --- |
| The vehicle and block lookups don't return errors, so a failed lookup can look like "not found". The original code has the same bug | Return the errors, so the response is a 500 |
| Some service days are midnight timestamps, which are wrong on days when clocks skip midnight. The original code has the same bug | Use `servicedate.Date` throughout |
| `tripstatus` now returns whole entries, so its name says too little | Consider `trips`, once `trips-for-route` has moved |
| Handlers split the ID in the URL at its first underscore, so an agency ID that contains one always gets a 404 | Match the start of the ID against known agencies. This affects every endpoint, so raise it separately |

## Considered and left alone

| Choice | Why it stays |
| --- | --- |
| Logic packages return `models` types | A second set of types would be duplication, with no need for it yet |
| Packages depend on the whole `gtfs.Manager` | Tests load real feeds, so nothing needs a substitute. Add a small interface when something does |
| Simple endpoints use `gtfsdb` and `reference` directly | With one lookup, another layer would only pass the call along |
| IDs are strings | A typed ID isn't a priority now |
