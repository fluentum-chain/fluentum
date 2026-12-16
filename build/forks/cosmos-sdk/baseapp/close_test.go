package baseapp_test

import (
	"testing"

	"cosmossdk.io/log/v2"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/stretchr/testify/require"

	"github.com/cosmos/cosmos-sdk/baseapp"
)

// closeCounter counts DB closes. Pebble panics on a second close, so a
// second call would fail this test inside the wrapped DB.
type closeCounter struct {
	dbm.DB
	closes int
}

func (c *closeCounter) Close() error {
	c.closes++
	return c.DB.Close()
}

func TestClosePebbleTwice(t *testing.T) {
	raw, err := dbm.NewDB("application", dbm.PebbleDBBackend, t.TempDir())
	require.NoError(t, err)

	db := &closeCounter{DB: raw}
	app := baseapp.NewBaseApp(t.Name(), log.NewNopLogger(), db, nil)

	require.NoError(t, app.Close())
	require.NoError(t, app.Close())
	require.Equal(t, 1, db.closes)
}
