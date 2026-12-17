package app_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Nolus-Protocol/nolus-core/testutil/simapp"
)

func TestZeroHeightExportKeepsTheValidatorSet(t *testing.T) {
	nolusApp := simapp.New(t, true)
	_, err := nolusApp.Commit()
	require.NoError(t, err, "genesis block commits")

	exported, err := nolusApp.ExportAppStateAndValidators(true, nil, nil)
	require.NoError(t, err, "zero-height export succeeds")
	// Partial comparison: ConsensusParams and the content of AppState and Validators are deliberately not asserted.
	require.Equal(t, int64(0), exported.Height, "zero-height export restarts at height 0")
	require.Len(t, exported.Validators, 1, "the single genesis validator is exported")
	require.NotEmpty(t, exported.AppState, "app state is exported")
}
