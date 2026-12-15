package keeper_test

import (
	"crypto/rand"
	"strconv"
	"testing"

	"github.com/Nolus-Protocol/nolus-core/testutil/common/nullify"

	"github.com/Nolus-Protocol/nolus-core/testutil"

	channeltypes "github.com/cosmos/ibc-go/v10/modules/core/04-channel/types"

	"github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/stretchr/testify/require"

	keepertest "github.com/Nolus-Protocol/nolus-core/testutil/contractmanager/keeper"
	"github.com/Nolus-Protocol/nolus-core/x/contractmanager/keeper"
	"github.com/Nolus-Protocol/nolus-core/x/contractmanager/types"
)

// Prevent strconv unused error
var _ = strconv.IntSize

func createNFailure(k *keeper.Keeper, ctx sdk.Context, addresses, failures int) [][]types.Failure {
	pubBz := make([]byte, ed25519.PubKeySize)
	pub := &ed25519.PubKey{Key: pubBz}

	items := make([][]types.Failure, addresses)
	for i := range items {
		items[i] = make([]types.Failure, failures)
		rand.Read(pub.Key) //nolint:errcheck
		acc := sdk.AccAddress(pub.Address())

		for c := range items[i] {
			p := channeltypes.Packet{
				Sequence:   0,
				SourcePort: "port-n",
			}
			items[i][c].Address = acc.String()
			items[i][c].Id = uint64(c)
			sudo, err := keeper.PrepareSudoCallbackMessage(p, nil)
			if err != nil {
				panic(err)
			}
			items[i][c].SudoPayload = sudo
			items[i][c].Error = "test error"
			k.AddContractFailure(ctx, items[i][c].Address, sudo, "test error")
		}
	}
	return items
}

func flattenFailures(items [][]types.Failure) []types.Failure {
	m := len(items)
	n := len(items[0])

	flattenItems := make([]types.Failure, m*n)
	for i, failures := range items {
		for c, failure := range failures {
			flattenItems[i*n+c] = failure
		}
	}

	return flattenItems
}

func TestGetAllFailures(t *testing.T) {
	k, ctx := keepertest.ContractManagerKeeper(t, nil)
	items := createNFailure(k, ctx, 10, 4)
	flattenItems := flattenFailures(items)

	allFailures := k.GetAllFailures(ctx)

	require.ElementsMatch(t,
		nullify.Fill(flattenItems),
		nullify.Fill(allFailures),
	)
}

func TestAddGetFailure(t *testing.T) {
	// test adding and getting failure
	contractAddress := sdk.MustAccAddressFromBech32(testutil.TestOwnerAddress)
	k, ctx := keepertest.ContractManagerKeeper(t, nil)
	failureID := k.GetNextFailureIDKey(ctx, contractAddress.String())
	sudoPayload := []byte("payload")
	k.AddContractFailure(ctx, contractAddress.String(), sudoPayload, "test error")
	failure, err := k.GetFailure(ctx, contractAddress, failureID)
	require.NoError(t, err)
	require.Equal(t, failureID, failure.Id)
	require.Equal(t, sudoPayload, failure.SudoPayload)
	require.Equal(t, "test error", failure.Error)

	// non-existent id
	_, err = k.GetFailure(ctx, contractAddress, failureID+1)
	require.Error(t, err)

	// non-existent contract address
	_, err = k.GetFailure(ctx, sdk.MustAccAddressFromBech32("nolus1f6cu6ypvpyh0p8d7pqnps2pduj87hda5t9v4mqrc8ra67xp28uwq4f4ysz"), failureID)
	require.Error(t, err)
}
