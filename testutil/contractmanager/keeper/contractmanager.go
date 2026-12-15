package keeper

import (
	"testing"

	"cosmossdk.io/log"
	metrics2 "cosmossdk.io/store/metrics"
	db2 "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/runtime"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"

	"cosmossdk.io/store"
	storetypes "cosmossdk.io/store/types"
	tmproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"
	"github.com/stretchr/testify/require"

	"github.com/Nolus-Protocol/nolus-core/x/contractmanager/keeper"
	"github.com/Nolus-Protocol/nolus-core/x/contractmanager/types"
)

func ContractManagerKeeper(t testing.TB) (*keeper.Keeper, sdk.Context) {
	t.Helper()
	k, stateStore := newKeeper(t, false)
	return k, sdk.NewContext(stateStore, tmproto.Header{}, false, log.NewNopLogger())
}

// CommittedContractManagerKeeper returns a keeper whose IAVL store has its params committed as
// version 1, with the IAVL fast node index on or off.
func CommittedContractManagerKeeper(t testing.TB, disableFastNode bool) (*keeper.Keeper, storetypes.CommitMultiStore) {
	t.Helper()
	k, stateStore := newKeeper(t, disableFastNode)
	stateStore.Commit()
	return k, stateStore
}

func newKeeper(t testing.TB, disableFastNode bool) (*keeper.Keeper, storetypes.CommitMultiStore) {
	t.Helper()
	storeKey := storetypes.NewKVStoreKey(types.StoreKey)
	memStoreKey := storetypes.NewMemoryStoreKey(types.MemStoreKey)

	db := db2.NewMemDB()
	stateStore := store.NewCommitMultiStore(db, log.NewNopLogger(), metrics2.NewNoOpMetrics())
	stateStore.SetIAVLDisableFastNode(disableFastNode)
	stateStore.MountStoreWithDB(storeKey, storetypes.StoreTypeIAVL, db)
	stateStore.MountStoreWithDB(memStoreKey, storetypes.StoreTypeMemory, nil)
	require.NoError(t, stateStore.LoadLatestVersion())

	registry := codectypes.NewInterfaceRegistry()
	cdc := codec.NewProtoCodec(registry)

	k := keeper.NewKeeper(
		cdc,
		runtime.NewKVStoreService(storeKey),
		authtypes.NewModuleAddress(govtypes.ModuleName).String(),
	)

	ctx := sdk.NewContext(stateStore, tmproto.Header{}, false, log.NewNopLogger())

	// Initialize params
	err := k.SetParams(ctx, types.DefaultParams())
	require.NoError(t, err)

	return k, stateStore
}
