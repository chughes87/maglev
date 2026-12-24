# Narrower interfaces: overview

**Status:** draft for discussion. The `reference` part was tried in a throwaway
copy. The rest is a sketch.

Moving code out of `restapi` (see
[the extraction design](design-extract-transit-logic.md)) made its dependencies
visible, but it also turned many private helpers into exported names. This
document explains why there are so many and how to have fewer. Details are in:

- [`reference` and `situation`](narrow-interfaces-references.md), which are
  already extracted
- [`tripstatus` and `arrivals`](narrow-interfaces-tripstatus.md), which are not

For pictures first, see
[before and after in diagrams](narrow-interfaces-diagrams.md).
For documentation written as if the work were finished, see
[the target architecture](target/README.md).

## Summary

| Package | Exported names now | Proposed | Confidence |
| --- | --- | --- | --- |
| `reference` | 21 | 7 | Prototyped on 7 endpoints |
| `situation` | 11 | 7 | Sketch, based on every call site |
| `tripstatus` | 56 after a plain move | about 20 | Sketch |
| `arrivals` | 21, plus 28 struct fields | about 12 | Sketch |

**Recommendation:** start with `reference`. It affects the most endpoints, it
is the only part already tried, and it would fix a type of bug that keeps being
reported.

## Why there are so many names

The names are a symptom. **The packages export steps, and each handler puts the
steps together itself.** To build a `references` section today, a handler has
to:

1. Build the stops.
2. Find their parent stations, and add those.
3. Add the routes that serve all of them.
4. Add the routes of any trips.
5. Add the agency of every route.

Each step is an exported function, and leaving one out causes no error. The
response just names something it doesn't include.

```mermaid
flowchart LR
    subgraph now["Now: every handler knows the steps"]
        direction LR
        h1["trip-details"] --> s1["stops"] & s2["routes"] & s3["trip routes"]
        h2["stops-for-route"] --> s4["parents"] & s2 & s5["agencies"]
        h3["vehicles-for-agency"] --> s1 & s5
    end
```

```mermaid
flowchart LR
    subgraph then["Proposed: handlers say what they mentioned"]
        direction LR
        a1["trip-details"] --> set["reference.Set"]
        a2["stops-for-route"] --> set
        a3["vehicles-for-agency"] --> set
        set --> r["Complete references"]
    end
```

### This already causes bugs

These upstream issues are all about references that were left out or given the
wrong agency, each in one handler's copy of the steps:

| Issue | Endpoint | Problem | State |
| --- | --- | --- | --- |
| #1095 | stop | Parent station's routes and agencies missing | Closed |
| #1368 | search-stop | Parent route's agency missing | Closed |
| #2212 | arrival-and-departure-for-stop | Agencies missing | Closed |
| #2171 | block | Routes given the wrong agency | Closed |
| #2332 | block | Agencies missing, wrong route IDs | Open |
| #2029 | trip-details | Trip fields given the wrong agency | Open |
| #1734 | vehicles-for-agency | Trip fields missing | Open |

**There is at least one more.** `trip-details` lists every route that serves the
trip's stops, but not those routes' agencies. If agency B also serves one of
agency A's stops, the response contains route `B_rB` with `agencyId: "B"`, and
no agency B. `trip-for-vehicle` has the same gap. Both are reported in #2597.

## Rules for a narrow interface

1. **Export answers, not steps.** If callers always do B after A, make one
   function that does both.
2. **Don't ask for what the package can look up.** Every caller in
   `restapi` passes `api.GtfsManager.FirstStaticAgencyID()` to
   `situation`. The package can get that itself.
3. **Don't return parts for the caller to finish.** Database rows returned so
   that the caller can "also add the routes" are an unfinished job.
4. **Make call order irrelevant.** If something must happen first, do it inside.
5. **Keep different rules in the handler.** When endpoints really do differ,
   the handler should choose what to add. The package shouldn't gain a flag.

A useful test: **could someone use the package correctly after reading only its
exported names?**

These rules are about how much a caller must know, not the count itself. One
function with twelve options would score well on the count and be worse.

### Go interfaces are not the answer here

In Go, an `interface` type lists methods that a caller needs. It is useful when
there are several implementations. Here there is one of each, so adding an
interface would leave the same names and add a second list to maintain. "Narrow
interface" in these documents means fewer exported names.

## Order of work

```mermaid
flowchart LR
    a["1. Add reference.Set,<br/>convert 7 endpoints"] --> b["2. Convert the rest,<br/>unexport the steps"]
    b --> c["3. situation.Set"]
    c --> d["4. Trip status API,<br/>still in restapi"]
    d --> e["5. Move to tripstatus<br/>and arrivals"]

    classDef tried fill:#d1fae5,stroke:#047857,color:#111
    class a tried
```

Green has been tried.

**Steps 4 and 5 change the extraction plan.** That plan moves `tripstatus`
first and narrows it last. Narrowing first is better: exported names that never
exist don't have to be removed, and the change is reviewed as a normal diff,
not as part of a large move.

## Before starting

- **These are behavior changes, not pure moves.** They make endpoints agree, so
  some responses change. The
  [differences are listed](narrow-interfaces-references.md#what-the-prototype-found),
  and each needs a check against the wiki.
- **Finish the extraction first.** Step 1 builds on fork pull requests #2 and
  #3. Someone has offered to take upstream issue #2545, so agree on
  who does what.
- **It needs its own upstream issue.** `CONTRIBUTING.md` requires a triaged one
  before a pull request.

## Evidence

Measured on `bd2b559a`. Names were counted with Go's type checker for
`tripstatus` and `arrivals`, and by searching call sites for `reference` and
`situation`. The count of 56 for `tripstatus` replaces the extraction design's
52, because it assigns a few helpers differently. It leaves out names that only
tests use.
