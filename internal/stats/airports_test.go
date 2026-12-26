package stats

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestLookupAirport(t *testing.T) {
	t.Parallel()

	airports, err := loadAirports()
	require.NoError(t, err)
	require.Greater(t, len(airports), 1000)

	airport, ok := LookupAirport("SEA")
	require.True(t, ok)
	require.Equal(t, "Seattle", airport.City)

	_, ok = LookupAirport("???")
	require.False(t, ok)
}

func TestAirportMapPosition(t *testing.T) {
	t.Parallel()

	x, y := Airport{Latitude: 84, Longitude: 0}.MapPosition()
	require.InDelta(t, 500, x, 0.01)
	require.InDelta(t, 0, y, 0.01)

	x, y = Airport{Latitude: 0, Longitude: -180}.MapPosition()
	require.InDelta(t, 0, x, 0.01)
	require.InDelta(t, 241.4, y, 0.1)
}
