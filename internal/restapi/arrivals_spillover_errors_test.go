package restapi

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"maglev.onebusaway.org/gtfsdb"
	"maglev.onebusaway.org/internal/utils"
)

// firstMatchFailureDB fails only the first run of the selected query. Arrivals
// read service days in ascending order, so for a per-day query that is
// yesterday's run, and today's still succeeds.
type firstMatchFailureDB struct {
	gtfsdb.DBTX
	queryMatch string
	failWith   error
	matches    int
}

func (db *firstMatchFailureDB) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	if strings.Contains(query, db.queryMatch) {
		db.matches++
		if db.matches == 1 {
			return nil, db.failWith
		}
	}
	return db.DBTX.QueryContext(ctx, query, args...)
}

const activeServicesQuery = "-- name: GetActiveServiceIDsForDate :many"

// spilloverEndpoints are the two arrivals endpoints, each with the query it uses
// to read one service day's stop times.
func spilloverEndpoints() []struct{ name, url, stopTimesQuery string } {
	window := url.Values{"minutesBefore": {"60"}, "minutesAfter": {"240"}}
	return []struct{ name, url, stopTimesQuery string }{
		{
			name:           "for-stop",
			url:            arrivalsAndDeparturesURL(utils.FormCombinedID(loopAgencyID, loopStopHubID), window),
			stopTimesQuery: "-- name: GetStopTimesForStopInWindow :many",
		},
		{
			name:           "for-location",
			url:            arrivalsForLocationURL(loopFixtureCenter, window),
			stopTimesQuery: "-- name: GetStopTimesForStopsInWindow :many",
		},
	}
}

// TestArrivalsSpilloverServiceLookupTimeout checks that a timeout while reading
// yesterday's active services fails the request on both endpoints. Skipping the
// day would return a 200 that may be missing arrivals.
func TestArrivalsSpilloverServiceLookupTimeout(t *testing.T) {
	for _, endpoint := range spilloverEndpoints() {
		t.Run(endpoint.name, func(t *testing.T) {
			api := createTestApiWithLoopTripData(t)
			failingDB := &firstMatchFailureDB{
				DBTX:       api.GtfsManager.GtfsDB.DB,
				queryMatch: activeServicesQuery,
				failWith:   context.DeadlineExceeded,
			}
			api.GtfsManager.GtfsDB.Queries = gtfsdb.New(failingDB)

			resp, failed := callAPIHandler[EntryResponse[stopTimesErrorEntry]](t, api, endpoint.url)
			require.Positive(t, failingDB.matches, "the service lookup must run")
			assert.Equal(t, http.StatusGatewayTimeout, resp.StatusCode)
			assert.Equal(t, http.StatusGatewayTimeout, failed.Code)
			assert.Empty(t, failed.Data.Entry.ArrivalsAndDepartures)
		})
	}
}

// TestArrivalsSpilloverStopTimesTimeout checks that a timeout while reading
// yesterday's stop times fails the request, although other errors on that day
// are skipped.
func TestArrivalsSpilloverStopTimesTimeout(t *testing.T) {
	for _, endpoint := range spilloverEndpoints() {
		t.Run(endpoint.name, func(t *testing.T) {
			api := createTestApiWithLoopTripData(t)
			failingDB := &firstMatchFailureDB{
				DBTX:       api.GtfsManager.GtfsDB.DB,
				queryMatch: endpoint.stopTimesQuery,
				failWith:   context.DeadlineExceeded,
			}
			api.GtfsManager.GtfsDB.Queries = gtfsdb.New(failingDB)

			resp, _ := callAPIHandler[EntryResponse[stopTimesErrorEntry]](t, api, endpoint.url)
			assert.Equal(t, http.StatusGatewayTimeout, resp.StatusCode)
			assert.Equal(t, 1, failingDB.matches, "the request must stop at yesterday's failure")
		})
	}
}

// TestArrivalsSpilloverDatabaseErrorIsSkipped checks that a database error on
// yesterday's service day, in either per-day query, still returns today's
// arrivals.
func TestArrivalsSpilloverDatabaseErrorIsSkipped(t *testing.T) {
	for _, endpoint := range spilloverEndpoints() {
		for _, query := range []struct{ name, match string }{
			{"active-services", activeServicesQuery},
			{"stop-times", endpoint.stopTimesQuery},
		} {
			t.Run(endpoint.name+"/"+query.name, func(t *testing.T) {
				api := createTestApiWithLoopTripData(t)
				resp, healthy := callAPIHandler[EntryResponse[stopTimesErrorEntry]](t, api, endpoint.url)
				require.Equal(t, http.StatusOK, resp.StatusCode)
				require.NotEmpty(t, healthy.Data.Entry.ArrivalsAndDepartures)

				failingDB := &firstMatchFailureDB{
					DBTX:       api.GtfsManager.GtfsDB.DB,
					queryMatch: query.match,
					failWith:   errors.New("injected spillover-day failure"),
				}
				api.GtfsManager.GtfsDB.Queries = gtfsdb.New(failingDB)

				resp, partial := callAPIHandler[EntryResponse[stopTimesErrorEntry]](t, api, endpoint.url)
				require.Greater(t, failingDB.matches, 1, "today's query must run after yesterday's fails")
				assert.Equal(t, http.StatusOK, resp.StatusCode)
				assert.Equal(t, healthy.Data.Entry.ArrivalsAndDepartures, partial.Data.Entry.ArrivalsAndDepartures)
			})
		}
	}
}
