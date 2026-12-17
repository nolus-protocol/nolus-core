package app_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	cmtproto "github.com/cometbft/cometbft/proto/tendermint/types"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	"github.com/cosmos/cosmos-sdk/crypto/keys/mldsa65"
	kmultisig "github.com/cosmos/cosmos-sdk/crypto/keys/multisig"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	"github.com/cosmos/cosmos-sdk/crypto/types/multisig"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"

	"github.com/Nolus-Protocol/nolus-core/app"
	"github.com/Nolus-Protocol/nolus-core/testutil/simapp"
)

func TestAnteHandlerRejectsMlDsa65AccountKeys(t *testing.T) {
	tests := []struct {
		name     string
		signer   func(t *testing.T) txSigner
		simulate bool
		wantErr  error
	}{
		{name: "secp256k1 signer passes", signer: singleSigner(func() cryptotypes.PrivKey { return secp256k1.GenPrivKey() })},
		{name: "ed25519 signer passes", signer: singleSigner(func() cryptotypes.PrivKey { return ed25519.GenPrivKey() })},
		{name: "ml_dsa_65 signer is rejected", signer: mlDsa65Signer, wantErr: sdkerrors.ErrInvalidPubKey},
		{name: "ml_dsa_65 signer is rejected in simulation", signer: mlDsa65Signer, simulate: true, wantErr: sdkerrors.ErrInvalidPubKey},
		{name: "multisig with an ml_dsa_65 member is rejected", signer: mlDsa65MultisigSigner, wantErr: sdkerrors.ErrInvalidPubKey},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			nolusApp := simapp.New(t, true)
			_, err := nolusApp.Commit()
			require.NoError(t, err, "genesis block commits")
			ctx := nolusApp.NewNextBlockContext(cmtproto.Header{Height: nolusApp.LastBlockHeight() + 1, ChainID: nolusApp.ChainID()})
			ctx = ctx.WithConsensusParams(nolusApp.GetConsensusParams(ctx))

			signer := tc.signer(t)
			address := sdk.AccAddress(signer.pubKey.Address())
			account := nolusApp.AccountKeeper.NewAccountWithAddress(ctx, address)
			nolusApp.AccountKeeper.SetAccount(ctx, account)

			tx := signedSend(t, ctx, nolusApp, signer, account.GetAccountNumber())
			_, err = nolusApp.AnteHandler()(ctx, tx, tc.simulate)
			if tc.wantErr == nil {
				require.NoError(t, err, "the ante handler accepts the signer's key")
				return
			}
			require.ErrorIs(t, err, tc.wantErr, "the ante handler refuses the signer's key")
			require.ErrorContains(t, err, "ml_dsa_65 account keys are not accepted")
		})
	}
}

type txSigner struct {
	pubKey cryptotypes.PubKey
	sign   func(t *testing.T, ctx sdk.Context, txConfig client.TxConfig, builder client.TxBuilder, signerData authsigning.SignerData) signing.SignatureV2
}

func singleSigner(genPrivKey func() cryptotypes.PrivKey) func(t *testing.T) txSigner {
	return func(t *testing.T) txSigner {
		t.Helper()
		return directSigner(genPrivKey())
	}
}

func mlDsa65Signer(t *testing.T) txSigner {
	t.Helper()
	privKey, err := mldsa65.GenPrivKey()
	require.NoError(t, err, "an ml_dsa_65 key generates")
	return directSigner(&privKey)
}

func directSigner(privKey cryptotypes.PrivKey) txSigner {
	return txSigner{
		pubKey: privKey.PubKey(),
		sign: func(t *testing.T, ctx sdk.Context, txConfig client.TxConfig, builder client.TxBuilder, signerData authsigning.SignerData) signing.SignatureV2 {
			t.Helper()
			placeholder := signing.SignatureV2{
				PubKey: privKey.PubKey(),
				Data:   &signing.SingleSignatureData{SignMode: signing.SignMode_SIGN_MODE_DIRECT},
			}
			require.NoError(t, builder.SetSignatures(placeholder), "the signer info is set before signing")
			signBytes, err := authsigning.GetSignBytesAdapter(ctx, txConfig.SignModeHandler(), signing.SignMode_SIGN_MODE_DIRECT, signerData, builder.GetTx())
			require.NoError(t, err, "direct sign bytes build")
			signature, err := privKey.Sign(signBytes)
			require.NoError(t, err, "the key signs")
			return signing.SignatureV2{
				PubKey: privKey.PubKey(),
				Data:   &signing.SingleSignatureData{SignMode: signing.SignMode_SIGN_MODE_DIRECT, Signature: signature},
			}
		},
	}
}

func mlDsa65MultisigSigner(t *testing.T) txSigner {
	t.Helper()
	member, err := mldsa65.GenPrivKey()
	require.NoError(t, err, "an ml_dsa_65 key generates")
	members := []cryptotypes.PubKey{secp256k1.GenPrivKey().PubKey(), member.PubKey()}
	multisigKey := kmultisig.NewLegacyAminoPubKey(1, members) // only the ml_dsa_65 member signs

	return txSigner{
		pubKey: multisigKey,
		sign: func(t *testing.T, ctx sdk.Context, txConfig client.TxConfig, builder client.TxBuilder, signerData authsigning.SignerData) signing.SignatureV2 {
			t.Helper()
			signBytes, err := authsigning.GetSignBytesAdapter(ctx, txConfig.SignModeHandler(), signing.SignMode_SIGN_MODE_LEGACY_AMINO_JSON, signerData, builder.GetTx())
			require.NoError(t, err, "amino json sign bytes build")
			signature, err := member.Sign(signBytes)
			require.NoError(t, err, "the ml_dsa_65 member signs")

			multiSignature := multisig.NewMultisig(len(members))
			require.NoError(t, multisig.AddSignatureV2(multiSignature, signing.SignatureV2{
				PubKey: member.PubKey(),
				Data:   &signing.SingleSignatureData{SignMode: signing.SignMode_SIGN_MODE_LEGACY_AMINO_JSON, Signature: signature},
			}, members), "the member signature joins the multisig")
			return signing.SignatureV2{PubKey: multisigKey, Data: multiSignature}
		},
	}
}

func signedSend(t *testing.T, ctx sdk.Context, nolusApp *app.App, signer txSigner, accountNumber uint64) sdk.Tx {
	t.Helper()
	txConfig := nolusApp.GetTxConfig()
	from := sdk.AccAddress(signer.pubKey.Address())

	builder := txConfig.NewTxBuilder()
	require.NoError(t, builder.SetMsgs(banktypes.NewMsgSend(from, from, sdk.NewCoins(sdk.NewInt64Coin(sdk.DefaultBondDenom, 1)))), "msg is set")
	builder.SetGasLimit(1_000_000)

	signerData := authsigning.SignerData{
		Address:       from.String(),
		ChainID:       ctx.ChainID(),
		AccountNumber: accountNumber,
		PubKey:        signer.pubKey,
	}
	require.NoError(t, builder.SetSignatures(signer.sign(t, ctx, txConfig, builder, signerData)), "the signature is set")
	return builder.GetTx()
}
