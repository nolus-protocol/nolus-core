package app

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"

	"cosmossdk.io/collections"
	"cosmossdk.io/log/v2"
	sdkmath "cosmossdk.io/math"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/cosmos-sdk/store/v2/rootmulti"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	"github.com/cosmos/cosmos-sdk/x/feegrant"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	"github.com/Nolus-Protocol/nolus-core/app/params"
	v0100 "github.com/Nolus-Protocol/nolus-core/app/upgrades/v0100"
	minttypes "github.com/Nolus-Protocol/nolus-core/x/mint/types"
)

func TestV0100IsRegisteredWithoutStoreUpgrades(t *testing.T) {
	require.Equal(t, "v0.10.0", v0100.UpgradeName, "the on-chain plan name must be v0.10.0")
	require.Equal(t, storetypes.StoreUpgrades{Added: []string{}, Deleted: []string{}}, v0100.Upgrade.StoreUpgrades,
		"v0.10.0 adds no store and leaves the x/params store data orphaned")

	names := make([]string, 0, len(Upgrades))
	for _, u := range Upgrades {
		names = append(names, u.UpgradeName)
	}
	require.Contains(t, names, v0100.UpgradeName, "v0.10.0 must be registered in the Upgrades list")

	testApp, _ := CreateTestApp(true, t.TempDir())
	require.True(t, testApp.UpgradeKeeper.HasHandler(v0100.UpgradeName),
		"the upgrade keeper must hold a handler for v0.10.0")
}

func TestV0100StoreLoaderLeavesTheParamsStoreOutOfTheAppHash(t *testing.T) {
	db := dbm.NewMemDB()
	paramsKey := storetypes.NewKVStoreKey("params")
	bankKey := storetypes.NewKVStoreKey("bank")
	key, value := []byte("k"), []byte("v")

	v090Store := rootmulti.NewStore(db, log.NewNopLogger())
	v090Store.MountStoreWithDB(paramsKey, storetypes.StoreTypeIAVL, nil)
	v090Store.MountStoreWithDB(bankKey, storetypes.StoreTypeIAVL, nil)
	require.NoError(t, v090Store.LoadLatestVersion(), "the v0.9.0 stores load")
	v090Store.GetKVStore(paramsKey).Set(key, value)
	v090Store.GetKVStore(bankKey).Set(key, value)
	lastV090 := v090Store.Commit()

	upgraded := rootmulti.NewStore(db, log.NewNopLogger())
	upgraded.MountStoreWithDB(bankKey, storetypes.StoreTypeIAVL, nil)
	loader := upgradetypes.UpgradeStoreLoader(lastV090.Version+1, &v0100.Upgrade.StoreUpgrades)
	require.NoError(t, loader(upgraded), "v0.10.0 loads the v0.9.0 stores at the upgrade height")
	upgradeHeight := upgraded.Commit()

	info, err := upgraded.GetCommitInfo(upgradeHeight.Version)
	require.NoError(t, err, "the upgrade height has a commit info")
	stores := make([]string, 0, len(info.StoreInfos))
	for _, si := range info.StoreInfos {
		stores = append(stores, si.Name)
	}
	require.Equal(t, []string{"bank"}, stores, "the params store is no longer part of the app hash")

	restarted := rootmulti.NewStore(db, log.NewNopLogger())
	restarted.MountStoreWithDB(bankKey, storetypes.StoreTypeIAVL, nil)
	require.NoError(t, restarted.LoadLatestVersion(), "the node restarts after the upgrade height")
	require.Equal(t, value, restarted.GetKVStore(bankKey).Get(key), "the kept stores keep their data")
}

func TestV0100UpgradeHandlerMigratesV090State(t *testing.T) {
	poolAddr := authtypes.NewModuleAddress(stakingtypes.KeyRotationFeePoolName)

	tests := []struct {
		name        string
		poolAccount func() sdk.AccountI
	}{
		{name: "no account at the key rotation fee pool address"},
		{
			name: "the key rotation fee pool module account already exists",
			poolAccount: func() sdk.AccountI {
				return authtypes.NewEmptyModuleAccount(stakingtypes.KeyRotationFeePoolName, authtypes.Burner)
			},
		},
		{
			name: "an ordinary account holds the key rotation fee pool address",
			poolAccount: func() sdk.AccountI {
				return authtypes.NewBaseAccountWithAddress(poolAddr)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			testApp, ctx := CreateTestApp(true, t.TempDir())
			fromVM := writeV090State(t, testApp, ctx)
			if tc.poolAccount != nil {
				testApp.AccountKeeper.SetAccount(ctx, testApp.AccountKeeper.NewAccount(ctx, tc.poolAccount()))
			}

			handler := v0100.CreateUpgradeHandler(testApp.mm, testApp.configurator, &testApp.AppKeepers, testApp.appCodec)
			vm, err := handler(ctx, upgradetypes.Plan{Name: v0100.UpgradeName}, fromVM)

			require.NoError(t, err, "the v0.10.0 handler succeeds")
			require.Equal(t, testApp.mm.GetVersionMap(), vm, "every module ends at its current consensus version and the removed modules drop out")
			require.Equal(t, map[string]uint64{"auth": 7, "staking": 6, "feegrant": 3},
				map[string]uint64{"auth": vm["auth"], "staking": vm["staking"], "feegrant": vm["feegrant"]},
				"auth, staking and feegrant reach their v0.55 consensus versions")

			stakingParams, err := testApp.StakingKeeper.GetParams(ctx)
			require.NoError(t, err, "the migrated staking params decode")
			require.Equal(t, sdk.NewCoin(params.DefaultBondDenom, sdkmath.NewInt(1_000_000)), stakingParams.KeyRotationFee,
				"the key rotation fee is 1 NLS")

			authParams, err := testApp.AccountKeeper.Params.Get(ctx)
			require.NoError(t, err, "the migrated auth params decode")
			require.Equal(t, uint64(750), authParams.SigVerifyCostMlDsa65, "ML-DSA-65 signature verification gets the upstream cost")

			hasAccountNumber, err := (collections.Item[uint64])(testApp.AccountKeeper.AccountNumber).Has(ctx)
			require.NoError(t, err, "the account number item reads")
			require.False(t, hasAccountNumber, "the global account number is removed")

			queue := ctx.KVStore(testApp.GetKey(feegrant.StoreKey))
			wantQueueValue, err := collections.BoolValue.Encode(true)
			require.NoError(t, err, "the queue marker encodes")
			require.Equal(t, wantQueueValue, queue.Get(feegrantQueueKey), "the empty feegrant expiry entry is rewritten")

			pool := testApp.AccountKeeper.GetAccount(ctx, poolAddr)
			if tc.poolAccount == nil {
				require.Nil(t, pool, "the key rotation fee pool is created on first use, not by the upgrade")
				return
			}
			poolModule, isModule := pool.(sdk.ModuleAccountI)
			require.True(t, isModule, "the key rotation fee pool is a module account")
			require.Equal(t, []string{authtypes.Burner}, poolModule.GetPermissions(), "the key rotation fee pool can burn")
		})
	}
}

func TestV0100UpgradeSurvivesASendToTheKeyRotationFeePoolAddress(t *testing.T) {
	testApp, ctx := CreateTestApp(true, t.TempDir())
	fromVM := writeV090State(t, testApp, ctx)

	poolAddr := authtypes.NewModuleAddress(stakingtypes.KeyRotationFeePoolName)
	dust := sdk.NewCoins(sdk.NewCoin(params.DefaultBondDenom, sdkmath.NewInt(1)))
	require.NoError(t, testApp.BankKeeper.MintCoins(ctx, minttypes.ModuleName, dust), "the dust is minted")
	require.NoError(t, testApp.BankKeeper.SendCoins(ctx, authtypes.NewModuleAddress(minttypes.ModuleName), poolAddr, dust),
		"a v0.9.0 send to the not yet blocked pool address succeeds")
	squatted := testApp.AccountKeeper.GetAccount(ctx, poolAddr)
	require.NotNil(t, squatted, "the send creates an account at the pool address")
	_, isModule := squatted.(sdk.ModuleAccountI)
	require.False(t, isModule, "the send leaves an ordinary account at the pool address")

	handler := v0100.CreateUpgradeHandler(testApp.mm, testApp.configurator, &testApp.AppKeepers, testApp.appCodec)
	_, err := handler(ctx, upgradetypes.Plan{Name: v0100.UpgradeName}, fromVM)
	require.NoError(t, err, "a send to the pool address before the upgrade must not halt the chain at the upgrade height")

	pool, isModule := testApp.AccountKeeper.GetAccount(ctx, poolAddr).(sdk.ModuleAccountI)
	require.True(t, isModule, "the ordinary account at the pool address becomes the key rotation fee pool module account")
	require.Equal(t, stakingtypes.KeyRotationFeePoolName, pool.GetName(), "the module account is the key rotation fee pool")
	require.Equal(t, []string{authtypes.Burner}, pool.GetPermissions(), "the key rotation fee pool can burn")
	require.Equal(t, squatted.GetAccountNumber(), pool.GetAccountNumber(), "the account keeps its account number")
	require.Equal(t, dust, testApp.BankKeeper.GetAllBalances(ctx, poolAddr), "the balance stays at the pool address")
}

var feegrantQueueKey = []byte{0x01, 0xAA}

func writeV090State(t *testing.T, a *App, ctx sdk.Context) module.VersionMap {
	t.Helper()

	stakingParams := stakingtypes.DefaultParams()
	stakingParams.BondDenom = params.DefaultBondDenom
	bz, err := a.appCodec.Marshal(&stakingParams)
	require.NoError(t, err, "the staking params encode")
	ctx.KVStore(a.GetKey(stakingtypes.StoreKey)).Set(stakingtypes.ParamsKey, withoutField(t, bz, 7))

	authParams := authtypes.DefaultParams()
	authParams.SigVerifyCostMlDsa65 = 0
	require.NoError(t, a.AccountKeeper.Params.Set(ctx, authParams), "the auth params are stored without the ML-DSA-65 cost")
	require.NoError(t, a.AccountKeeper.AccountNumber.Set(ctx, 42), "the global account number is stored")

	ctx.KVStore(a.GetKey(feegrant.StoreKey)).Set(feegrantQueueKey, []byte{})

	vm := a.mm.GetVersionMap()
	vm["auth"], vm["staking"], vm["feegrant"] = 5, 5, 2
	vm["params"], vm["capability"], vm["crisis"], vm["interchainqueries"] = 1, 1, 2, 2
	return vm
}

func withoutField(t *testing.T, bz []byte, field protowire.Number) []byte {
	t.Helper()
	out := make([]byte, 0, len(bz))
	for len(bz) > 0 {
		num, typ, n := protowire.ConsumeTag(bz)
		require.GreaterOrEqual(t, n, 0, "the tag decodes")
		m := protowire.ConsumeFieldValue(num, typ, bz[n:])
		require.GreaterOrEqual(t, m, 0, "the field value decodes")
		if num != field {
			out = append(out, bz[:n+m]...)
		}
		bz = bz[n+m:]
	}
	return out
}
