package keeper_test

import (
	"crypto/rand"
	"fmt"
	"strconv"
	"testing"

	"github.com/Nolus-Protocol/nolus-core/testutil/common/nullify"

	"github.com/Nolus-Protocol/nolus-core/testutil"

	channeltypes "github.com/cosmos/ibc-go/v11/modules/core/04-channel/types"

	"cosmossdk.io/log/v2"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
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
	k, ctx := keepertest.ContractManagerKeeper(t)
	items := createNFailure(k, ctx, 10, 4)
	flattenItems := flattenFailures(items)

	allFailures := k.GetAllFailures(ctx)

	require.ElementsMatch(t,
		nullify.Fill(flattenItems),
		nullify.Fill(allFailures),
	)
}

func TestGetAllFailuresAfterCommit(t *testing.T) {
	tests := []struct {
		name            string
		disableFastNode bool
	}{
		{name: "fast node enabled", disableFastNode: false},
		{name: "fast node disabled", disableFastNode: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			k, cms := keepertest.CommittedContractManagerKeeper(t, tc.disableFastNode)

			block := cms.CacheMultiStore()
			items := createNFailure(k, sdk.NewContext(block, cmtproto.Header{}, false, log.NewNopLogger()), 4, 3)
			block.Write()
			cms.Commit()

			allFailures := k.GetAllFailures(sdk.NewContext(cms.CacheMultiStore(), cmtproto.Header{}, false, log.NewNopLogger()))

			require.ElementsMatch(t,
				nullify.Fill(flattenFailures(items)),
				nullify.Fill(allFailures),
				"every committed failure is returned",
			)
		})
	}
}

func TestFailureIDsAcrossCommittedBlocks(t *testing.T) {
	tests := []struct {
		name            string
		disableFastNode bool
	}{
		{name: "fast node enabled", disableFastNode: false},
		{name: "fast node disabled", disableFastNode: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			const blocks = 4
			contractAddress := sdk.MustAccAddressFromBech32(testutil.TestOwnerAddress)
			k, cms := keepertest.CommittedContractManagerKeeper(t, tc.disableFastNode)

			want := func(id uint64) types.Failure {
				return types.Failure{
					Address:     contractAddress.String(),
					Id:          id,
					SudoPayload: []byte(fmt.Sprintf("payload-%d", id)),
					Error:       "test error",
				}
			}

			for b := uint64(0); b < blocks; b++ {
				block := cms.CacheMultiStore()
				txCtx, write := sdk.NewContext(block, cmtproto.Header{}, false, log.NewNopLogger()).CacheContext()
				failure := k.AddContractFailure(txCtx, contractAddress.String(), []byte(fmt.Sprintf("payload-%d", b)), "test error")
				require.Equal(t, want(b), failure, "failure id continues after the ids committed in earlier blocks")
				write()
				block.Write()
				cms.Commit()
			}

			ctx := sdk.NewContext(cms.CacheMultiStore(), cmtproto.Header{}, false, log.NewNopLogger())
			for id := uint64(0); id < blocks; id++ {
				failure, err := k.GetFailure(ctx, contractAddress, id)
				require.NoError(t, err, "failure %d is stored after its block commits", id)
				require.Equal(t, want(id), *failure, "each block's failure keeps its own id and payload")
			}
		})
	}
}

func TestAddGetFailure(t *testing.T) {
	// test adding and getting failure
	contractAddress := sdk.MustAccAddressFromBech32(testutil.TestOwnerAddress)
	k, ctx := keepertest.ContractManagerKeeper(t)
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
