# Handlers: `restapi`

> **Target design.** This describes the finished work, and most of it is not
> built yet. See [what exists today](README.md#status).

[Architecture](README.md) › Handlers

A handler turns an HTTP request into questions for the other packages, and their
answers into JSON. **It contains no transit logic.**

## What a handler does

```mermaid
flowchart LR
    P["1. Parse<br/>and validate"]:::h --> L["2. Load what<br/>was asked for"]:::h --> Q["3. Ask the<br/>logic packages"]:::h --> M["4. Say what the<br/>response mentions"]:::h --> S["5. Build references<br/>and send"]:::h
    P -.->|"bad parameter"| E4["400"]:::e
    L -.->|"no such record"| E404["404"]:::e
    Q -.->|"failed"| E500["500"]:::e

    classDef h fill:#dbeafe,stroke:#1d4ed8,color:#111
    classDef e fill:#fee2e2,stroke:#b91c1c,color:#111
```

## A complete example

This is the core of `trip-details`. Parsing is in `parseTripDetails`, which has
already written any 400 or 404 response when it returns `false`.

```go
func (api *RestAPI) tripDetailsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := gtfsdb.WithReadMemo(r.Context())
	calc := tripstatus.NewCalculator(api.GtfsManager, api.Clock)

	req, params, ok := api.parseTripDetails(ctx, w, r, calc)
	if !ok {
		return
	}

	trip, err := calc.Trip(ctx, req)
	if errors.Is(err, tripstatus.ErrVehicleNotOnTrip) {
		api.sendNotFound(w, r)
		return
	}
	if err != nil {
		api.serverErrorResponse(w, r, err)
		return
	}

	details, err := api.tripDetails(ctx, calc, trip, req, params)
	if err != nil {
		api.serverErrorResponse(w, r, err)
		return
	}

	references := models.NewEmptyReferences()
	if params.IncludeReferences {
		refs := reference.NewSet(api.GtfsManager, api.DirectionCalculator)
		refs.AddAgency(req.AgencyID)
		if params.IncludeTrip {
			refs.AddTrip(req.TripID)
		}
		addMentioned(refs, details.Status, details.Schedule)
		if references, err = refs.Build(ctx); err != nil {
			api.serverErrorResponse(w, r, err)
			return
		}
		references.Situations = trip.Situations(ctx).References(ctx)
	}
	api.sendResponse(w, r, models.NewEntryResponse(details, *references, api.Clock))
}
```

`tripDetails` fills in the entry:

```go
func (api *RestAPI) tripDetails(ctx context.Context, calc *tripstatus.Calculator, trip *tripstatus.Trip, req tripstatus.Request, params tripDetailsParams) (*models.TripDetails, error) {
	details := &models.TripDetails{
		TripID:       utils.FormCombinedID(req.AgencyID, req.TripID),
		ServiceDate:  models.NewModelTime(req.Day.Start(req.Location)),
		SituationIDs: trip.Situations(ctx).IDs(),
	}
	var err error
	if details.Frequency, err = trip.Frequency(ctx); err != nil {
		return nil, err
	}
	if params.IncludeStatus {
		if details.Status, err = trip.Status(ctx); err != nil {
			return nil, err
		}
		if details.Status.IsUntracked() {
			// This endpoint has no status for a trip that isn't running.
			running, err := trip.ScheduledNow(ctx)
			if err != nil {
				return nil, err
			}
			if !running {
				details.Status = nil
			}
		}
	}
	if params.IncludeSchedule {
		if details.Schedule, err = calc.Schedule(ctx, req); err != nil {
			logging.ForComponent(ctx, "http_server").Warn("leaving out schedule", "tripID", req.TripID, "error", err)
		}
	}
	return details, nil
}
```

`addMentioned` is a small helper shared by the trip endpoints. It adds the stops
and trips that a status and schedule name.

## Rules that belong here

When endpoints differ, the difference goes in the handler. The logic packages
don't have options for it. Examples:

- `trip-details` drops an untracked status if the trip isn't running, as above.
- With `includeTrip=false`, `trips-for-location` adds no trips to `references`,
  while `trips-for-route` still adds linked ones.
- `stops-for-agency` doesn't repeat its listed stops in `references`.

## Choosing the status code

| Situation | Response | Function |
| --- | --- | --- |
| A parameter is malformed | 400 | `validationErrorResponse` |
| The requested record doesn't exist | 404 | `dbErrorResponse` does this for a missing row |
| `tripstatus.ErrVehicleNotOnTrip`, `arrivals.ErrNotFound` | 404 | `sendNotFound` |
| Any other error | 500 | `serverErrorResponse` or `dbErrorResponse` |

## Adding an endpoint

1. Check that the wiki's
   [endpoint scope](https://github.com/OneBusAway/maglev/wiki/Maglev-1.0-Endpoint-Scope)
   lists it.
2. Add the route in `routes.go` and a `<name>_handler.go` file.
3. Parse with `internal/utils/api.go`, and validate with
   `internal/utils/validation.go`.
4. Use the packages in [the overview](README.md#the-parts) for the answer. If
   none can answer the question, add it to one of them, not to the handler.
5. Add everything the response names to a `reference.Set`.
6. Test with `createTestApi` and `callAPIHandler`.

## What doesn't belong here

Predictions, block or shape calculations, alert matching, and finding the
related records for `references`.
