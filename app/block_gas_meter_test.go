package app_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	abci "github.com/cometbft/cometbft/abci/types"
	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

	"github.com/Nolus-Protocol/nolus-core/app"
	"github.com/Nolus-Protocol/nolus-core/testutil/simapp"
)

const blockMaxGas = 1_000

func TestFinalizeBlockRejectsTxsOnceBlockMaxGasIsSpent(t *testing.T) {
	nolusApp := simapp.New(t, true)

	_, err := nolusApp.Commit()
	require.NoError(t, err, "genesis block commits")

	height := nolusApp.LastBlockHeight() + 1
	ctx := nolusApp.NewNextBlockContext(cmtproto.Header{Height: height})
	consensusParams := nolusApp.GetConsensusParams(ctx)
	consensusParams.Block.MaxGas = blockMaxGas
	require.NoError(t, nolusApp.StoreConsensusParams(ctx, consensusParams), "consensus params with a small block max gas are stored")

	txBytes := gasLimitedTx(t, nolusApp)
	res, err := nolusApp.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: height,
		Time:   time.Now(),
		Txs:    [][]byte{txBytes, txBytes},
	})
	require.NoError(t, err, "the block finalizes")
	require.Len(t, res.TxResults, 2, "one result per tx")

	spender := res.TxResults[0]
	require.GreaterOrEqual(t, spender.GasUsed, int64(blockMaxGas), "the first tx spends the whole block gas")

	rejected := res.TxResults[1]
	require.Equal(t, sdkerrors.ErrOutOfGas.ABCICode(), rejected.Code, "the second tx fails with out of gas")
	require.Contains(t, rejected.Log, "no block gas left to run tx", "the second tx is refused by the block gas meter")
}

// gasLimitedTx returns a tx whose gas limit equals the block max gas and whose size alone costs more than that.
func gasLimitedTx(t *testing.T, nolusApp *app.App) []byte {
	t.Helper()
	txConfig := nolusApp.GetTxConfig()
	sender := secp256k1.GenPrivKey()
	from := sdk.AccAddress(sender.PubKey().Address())
	to := sdk.AccAddress(secp256k1.GenPrivKey().PubKey().Address())

	builder := txConfig.NewTxBuilder()
	require.NoError(t, builder.SetMsgs(banktypes.NewMsgSend(from, to, sdk.NewCoins(sdk.NewInt64Coin(sdk.DefaultBondDenom, 1)))), "msg is set")
	builder.SetGasLimit(blockMaxGas)
	require.NoError(t, builder.SetSignatures(signing.SignatureV2{
		PubKey:   sender.PubKey(),
		Data:     &signing.SingleSignatureData{SignMode: signing.SignMode_SIGN_MODE_DIRECT, Signature: make([]byte, 64)},
		Sequence: 0,
	}), "a placeholder signature is set")

	txBytes, err := txConfig.TxEncoder()(builder.GetTx())
	require.NoError(t, err, "tx encodes")
	require.Greater(t, 10*len(txBytes), blockMaxGas, "tx size gas alone exceeds the block max gas")
	return txBytes
}
