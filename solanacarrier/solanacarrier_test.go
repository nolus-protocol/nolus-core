package solanacarrier_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"testing"

	signingv1beta1 "cosmossdk.io/api/cosmos/tx/signing/v1beta1"
	errorsmod "cosmossdk.io/errors"
	"cosmossdk.io/math"
	wasmtypes "github.com/CosmWasm/wasmd/x/wasm/types"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	sdked25519 "github.com/cosmos/cosmos-sdk/crypto/keys/ed25519"
	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	authsigning "github.com/cosmos/cosmos-sdk/x/auth/signing"
	authtx "github.com/cosmos/cosmos-sdk/x/auth/tx"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	txsigning "github.com/cosmos/cosmos-sdk/x/tx/signing"
	"github.com/cosmos/cosmos-sdk/x/tx/signing/aminojson"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/anypb"

	"github.com/Nolus-Protocol/nolus-core/app"
	"github.com/Nolus-Protocol/nolus-core/solanacarrier"
)

// Carrier captured 2026-08-25 from Phantom + Ledger. Phantom injected two
// ComputeBudget instructions before signing, so the chain sees four instructions
// where the client built two; see .claude/spike/fixtures-solflare-ocms.md. The
// capture predates both the fee-payer parameter and the instruction allowlist:
// its fee payer is 48ab05fd… and it pairs the memo with a System transfer, so it
// now serves only as a negative fixture.
const (
	phantomPubKeyHex = "54a18bb661d66d5a01e0fa06f3588ec0b12c81c3cc39263748fa2e9ff99acf4a"

	phantomCarrierMessageHex = "0200030548ab05fd4f9c5a20ee631f7f45e8ac8ecf133b2ab59b247b452b6ea5dd5bf94854a18bb661d66d5a01e0fa06f3588ec0b12c81c3cc39263748fa2e9ff99acf4a00000000000000000000000000000000000000000000000000000000000000000306466fe5211732ffecadba72c39be7bc8ce5bbc5f7126b2c439b3a40000000054a535a992921064d24e87160da387c7c35b5ddbc92bb81e41fa8404105448dd3266180b58ab52ad71ace42190f053f25dd7e4b74dba3a6c07aa8f7ec52201c04030009031cd604000000000003000502529c0300020201010c020000000000000000000000040101ef037b226163636f756e745f6e756d626572223a22313834343637222c22636861696e5f6964223a226e6f6c75732d31222c22666565223a7b22616d6f756e74223a5b7b22616d6f756e74223a2233303030222c2264656e6f6d223a22756e6c73227d5d2c22676173223a22353030303030227d2c226d656d6f223a22222c226d736773223a5b7b2274797065223a227761736d2f4d736745786563757465436f6e7472616374222c2276616c7565223a7b22636f6e7472616374223a226e6f6c757331776e36323573346a636d766b30737a706c3835726a35617a6b6663367375797666373571367672646473636a6470687476653873356767343266222c2266756e6473223a5b7b22616d6f756e74223a22313530303030303030222c2264656e6f6d223a226962632f46344237433146314537423143423031384545304642413539394130413438413030383131433044314442314542434538324430423034423445343045344545227d5d2c226d7367223a7b226f70656e5f6c65617365223a7b2263757272656e6379223a22534f4c222c226d61785f6c7464223a3630307d7d2c2273656e646572223a226e6f6c7573313064303779323635676d6d757674347a30773961773838306a6e73723730306a766a7236356b227d7d5d2c2273657175656e6365223a223432227d"
)

// The Nolus transaction the carrier's memo is bound to.
const (
	fixtureChainID       = "nolus-1"
	fixtureAccountNumber = 184467
	fixtureSequence      = 42
	fixtureSender        = "nolus10d07y265gmmuvt4z0w9aw880jnsr700jvjr65k"
	fixtureContract      = "nolus1wn625s4jcmvk0szpl85rj5azkfc6suyvf75q6vrddscjdphtve8s5gg42f"
	fixtureFundsDenom    = "ibc/F4B7C1F1E7B1CB018EE0FBA599A0A48A00811C0D1DB1EBCE82D0B04B4E40E4EE"
	fixtureFundsAmount   = 150000000
	fixtureExecuteMsg    = `{"open_lease":{"currency":"SOL","max_ltd":600}}`
	fixtureFeeDenom      = "unls"
	fixtureFeeAmount     = 3000
	fixtureGasLimit      = 500000
)

// maxCarriedLen is the Solana packet cap the carried message must fit in.
const maxCarriedLen = 1232

const defaultInstructionCap = 4

type fixedParams solanacarrier.Params

func (f fixedParams) GetParams(_ context.Context) (solanacarrier.Params, error) {
	return solanacarrier.Params(f), nil
}

type failingParams struct {
	err error
}

func (f failingParams) GetParams(_ context.Context) (solanacarrier.Params, error) {
	return solanacarrier.Params{}, f.err
}

func paramsWith(allowed ...solanacarrier.AllowedProgram) fixedParams {
	params := solanacarrier.DefaultParams()
	params.AllowedPrograms = allowed
	return fixedParams(params)
}

func allowed(programID []byte, maxInstructions uint32) solanacarrier.AllowedProgram {
	return solanacarrier.AllowedProgram{ProgramId: programID, MaxInstructions: maxInstructions}
}

func mustDecodeHex(t *testing.T, s string) []byte {
	t.Helper()
	bz, err := hex.DecodeString(s)
	require.NoError(t, err)
	return bz
}

func ed25519PubKeyFromHex(t *testing.T, s string) cryptotypes.PubKey {
	t.Helper()
	return &sdked25519.PubKey{Key: mustDecodeHex(t, s)}
}

func newAminoHandler(t *testing.T) *aminojson.SignModeHandler {
	t.Helper()
	encodingConfig := app.MakeEncodingConfig(app.ModuleBasics)
	signingOpts, err := authtx.NewDefaultSigningOptions()
	require.NoError(t, err)
	signingOpts.FileResolver = encodingConfig.InterfaceRegistry

	return aminojson.NewSignModeHandler(aminojson.SignModeHandlerOptions{
		FileResolver: signingOpts.FileResolver,
		TypeResolver: signingOpts.TypeResolver,
	})
}

func newHandlerWithSource(t *testing.T, source solanacarrier.ParamsSource) *solanacarrier.SignModeHandler {
	t.Helper()
	return solanacarrier.NewSignModeHandler(solanacarrier.SignModeHandlerOptions{
		AminoJsonSignModeHandler: newAminoHandler(t),
		ParamsSource:             source,
	})
}

func newHandler(t *testing.T) *solanacarrier.SignModeHandler {
	t.Helper()
	return newHandlerWithSource(t, fixedParams(solanacarrier.DefaultParams()))
}

func leaseOpenMsg() sdk.Msg {
	return &wasmtypes.MsgExecuteContract{
		Sender:   fixtureSender,
		Contract: fixtureContract,
		Msg:      []byte(fixtureExecuteMsg),
		Funds:    sdk.NewCoins(sdk.NewCoin(fixtureFundsDenom, math.NewInt(fixtureFundsAmount))),
	}
}

func txDataWithExtensions(t *testing.T, extensions ...*codectypes.Any) txsigning.TxData {
	t.Helper()
	builder, ok := app.MakeEncodingConfig(app.ModuleBasics).TxConfig.NewTxBuilder().(authtx.ExtensionOptionsTxBuilder)
	require.True(t, ok, "tx builder must accept non-critical extension options")

	require.NoError(t, builder.SetMsgs(leaseOpenMsg()))
	builder.SetFeeAmount(sdk.NewCoins(sdk.NewInt64Coin(fixtureFeeDenom, fixtureFeeAmount)))
	builder.SetGasLimit(fixtureGasLimit)
	builder.SetMemo("")
	builder.SetNonCriticalExtensionOptions(extensions...)

	adaptable, ok := builder.GetTx().(authsigning.V2AdaptableTx)
	require.True(t, ok, "tx builder must produce a tx carrying x/tx signing data")
	return adaptable.GetSigningTxData()
}

func carrierExtension(t *testing.T, message []byte) *codectypes.Any {
	t.Helper()
	extension, err := codectypes.NewAnyWithValue(&solanacarrier.SolanaCarrier{Message: message})
	require.NoError(t, err)
	return extension
}

func foreignExtension(t *testing.T) *codectypes.Any {
	t.Helper()
	extension, err := codectypes.NewAnyWithValue(&banktypes.MsgSend{
		FromAddress: fixtureSender,
		ToAddress:   fixtureSender,
		Amount:      sdk.NewCoins(sdk.NewInt64Coin(fixtureFeeDenom, 1)),
	})
	require.NoError(t, err)
	return extension
}

func signerDataFor(t *testing.T, pubKey cryptotypes.PubKey) txsigning.SignerData {
	t.Helper()
	anyPubKey, err := codectypes.NewAnyWithValue(pubKey)
	require.NoError(t, err)

	return txsigning.SignerData{
		ChainID:       fixtureChainID,
		AccountNumber: fixtureAccountNumber,
		Sequence:      fixtureSequence,
		Address:       fixtureSender,
		PubKey:        &anypb.Any{TypeUrl: anyPubKey.TypeUrl, Value: anyPubKey.Value},
	}
}

// boundAminoJSON is the payload the carrier's memo instruction must reproduce
// byte for byte: the amino JSON of the transaction with the carrier stripped.
func boundAminoJSON(t *testing.T) []byte {
	t.Helper()
	content, err := newAminoHandler(t).GetSignBytes(
		context.Background(),
		signerDataFor(t, ed25519PubKeyFromHex(t, phantomPubKeyHex)),
		txDataWithExtensions(t),
	)
	require.NoError(t, err)
	return content
}

func signBytesForWithSource(t *testing.T, source solanacarrier.ParamsSource, pubKey cryptotypes.PubKey, extensions ...*codectypes.Any) ([]byte, error) {
	t.Helper()
	return newHandlerWithSource(t, source).GetSignBytes(
		context.Background(),
		signerDataFor(t, pubKey),
		txDataWithExtensions(t, extensions...),
	)
}

func signBytesFor(t *testing.T, pubKey cryptotypes.PubKey, extensions ...*codectypes.Any) ([]byte, error) {
	t.Helper()
	return signBytesForWithSource(t, fixedParams(solanacarrier.DefaultParams()), pubKey, extensions...)
}

func TestModeIsSolanaTxCarrier(t *testing.T) {
	require.Equal(t, signingv1beta1.SignMode_SIGN_MODE_SOLANA_TX_CARRIER, newHandler(t).Mode())
}

func TestGetSignBytesAcceptsHandBuiltCarrierMessage(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)
	carried := carrierMessage(signerKey, boundAminoJSON(t)).encode()

	got, err := signBytesFor(t, ed25519PubKeyFromHex(t, phantomPubKeyHex), carrierExtension(t, carried))
	require.NoError(t, err)
	require.Equal(t, carried, got)
}

func TestGetSignBytesAcceptsAllowlistedInstructionLayouts(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)

	tests := []struct {
		name         string
		instructions func(memo []byte) []testInstruction
	}{
		{
			name: "memo alone",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{memoInstruction(memo)}
			},
		},
		{
			name: "one compute budget before the memo",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{computeBudgetInstruction(0x03, 0x09, 0x00), memoInstruction(memo)}
			},
		},
		{
			name: "one compute budget after the memo",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{memoInstruction(memo), computeBudgetInstruction(0x02, 0x52, 0x9c)}
			},
		},
		{
			name: "compute budget on both sides of the memo",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{
					computeBudgetInstruction(0x03, 0x09, 0x00),
					memoInstruction(memo),
					computeBudgetInstruction(0x02, 0x52, 0x9c),
				}
			},
		},
		{
			name: "three compute budget instructions before the memo",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{
					computeBudgetInstruction(0x01),
					computeBudgetInstruction(0x02),
					computeBudgetInstruction(0x03),
					memoInstruction(memo),
				}
			},
		},
		{
			name: "three compute budget instructions after the memo",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{
					memoInstruction(memo),
					computeBudgetInstruction(0x01),
					computeBudgetInstruction(0x02),
					computeBudgetInstruction(0x03),
				}
			},
		},
		{
			name: "four compute budget instructions around the memo",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{
					computeBudgetInstruction(0x01),
					computeBudgetInstruction(0x02),
					memoInstruction(memo),
					computeBudgetInstruction(0x03),
					computeBudgetInstruction(0x04),
				}
			},
		},
		{
			name: "one lighthouse instruction after the memo",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{memoInstruction(memo), lighthouseInstruction(0x06, 0x05)}
			},
		},
		{
			name: "solflare layout: compute budget, memo, compute budget, lighthouse",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{
					computeBudgetInstruction(0x02, 0x88, 0x56, 0x03, 0x00),
					memoInstruction(memo),
					computeBudgetInstruction(0x03, 0xa0, 0x86, 0x01, 0x00, 0x00, 0x00, 0x00, 0x00),
					lighthouseInstruction(0x06, 0x05, 0x03),
				}
			},
		},
		{
			name: "four compute budget and four lighthouse instructions",
			instructions: func(memo []byte) []testInstruction {
				instructions := []testInstruction{memoInstruction(memo)}
				for i := 0; i < defaultInstructionCap; i++ {
					instructions = append(instructions, computeBudgetInstruction(byte(i)), lighthouseInstruction(byte(i)))
				}
				return instructions
			},
		},
		{
			name: "four compute budget instructions before the memo",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{
					computeBudgetInstruction(0x01),
					computeBudgetInstruction(0x02),
					computeBudgetInstruction(0x03),
					computeBudgetInstruction(0x04),
					memoInstruction(memo),
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			carried := buildMessage(paramFeePayerKey, signerKey, tc.instructions(boundAminoJSON(t))...).encode()

			got, err := signBytesFor(t, ed25519PubKeyFromHex(t, phantomPubKeyHex), carrierExtension(t, carried))
			require.NoError(t, err)
			require.Equal(t, carried, got)
		})
	}
}

func TestGetSignBytesRejectsInstructionsOutsideTheAllowlist(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)

	tests := []struct {
		name         string
		contains     string
		instructions func(memo []byte) []testInstruction
	}{
		{
			name:     "system transfer alongside the memo",
			contains: "allowlist",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{systemTransferInstruction(), memoInstruction(memo)}
			},
		},
		{
			name:     "unknown program alongside the memo",
			contains: "allowlist",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{memoInstruction(memo), unknownProgramInstruction([]byte{0x01})}
			},
		},
		{
			name:     "one compute budget instruction past the cap",
			contains: "allowlist",
			instructions: func(memo []byte) []testInstruction {
				instructions := []testInstruction{memoInstruction(memo)}
				for i := 0; i <= defaultInstructionCap; i++ {
					instructions = append(instructions, computeBudgetInstruction(byte(i)))
				}
				return instructions
			},
		},
		{
			name:     "one lighthouse instruction past the cap",
			contains: "allowlist",
			instructions: func(memo []byte) []testInstruction {
				instructions := []testInstruction{memoInstruction(memo)}
				for i := 0; i <= defaultInstructionCap; i++ {
					instructions = append(instructions, lighthouseInstruction(byte(i)))
				}
				return instructions
			},
		},
		{
			name:     "a second memo carrying other data",
			contains: "exactly one memo",
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{memoInstruction(memo), memoInstruction([]byte("not the bound payload"))}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			carried := buildMessage(paramFeePayerKey, signerKey, tc.instructions(boundAminoJSON(t))...).encode()

			_, err := signBytesFor(t, ed25519PubKeyFromHex(t, phantomPubKeyHex), carrierExtension(t, carried))
			require.ErrorContains(t, err, tc.contains)
		})
	}
}

func TestGetSignBytesRejectsFeePayerOtherThanTheParameter(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)
	carried := buildMessage(captureFeePayerKey, signerKey, memoInstruction(boundAminoJSON(t))).encode()

	_, err := signBytesFor(t, ed25519PubKeyFromHex(t, phantomPubKeyHex), carrierExtension(t, carried))
	require.ErrorContains(t, err, "fee payer")
}

func TestGetSignBytesRejectsPhantomLedgerCapture(t *testing.T) {
	carried := mustDecodeHex(t, phantomCarrierMessageHex)

	captureFeePayerParams := solanacarrier.DefaultParams()
	captureFeePayerParams.FeePayer = captureFeePayerKey

	tests := []struct {
		name   string
		source solanacarrier.ParamsSource
	}{
		{
			name:   "params serve the parameter's sentinel",
			source: fixedParams(solanacarrier.DefaultParams()),
		},
		{
			name:   "params serve the capture's own fee payer",
			source: fixedParams(captureFeePayerParams),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := signBytesForWithSource(t, tc.source, ed25519PubKeyFromHex(t, phantomPubKeyHex), carrierExtension(t, carried))
			require.Error(t, err, "the capture pairs its memo with a System transfer and pins a fee payer the parameter does not name")
		})
	}
}

func TestGetSignBytesRequiresAParamsSource(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)
	carried := carrierMessage(signerKey, boundAminoJSON(t)).encode()

	_, err := signBytesForWithSource(t, nil, ed25519PubKeyFromHex(t, phantomPubKeyHex), carrierExtension(t, carried))
	require.ErrorContains(t, err, "params source")
}

func TestGetSignBytesPropagatesParamsSourceFailure(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)
	carried := carrierMessage(signerKey, boundAminoJSON(t)).encode()
	sourceErr := errors.New("module params are unreadable")

	_, err := signBytesForWithSource(t, failingParams{err: sourceErr}, ed25519PubKeyFromHex(t, phantomPubKeyHex), carrierExtension(t, carried))
	require.ErrorContains(t, err, "module params are unreadable")
	require.ErrorIs(t, err, sourceErr)
	require.ErrorIs(t, err, sdkerrors.ErrLogic)

	codespace, code, _ := errorsmod.ABCIInfo(err, false)
	require.Equal(t, sdkerrors.ErrLogic.ABCICode(), code)
	require.Equal(t, sdkerrors.ErrLogic.Codespace(), codespace)
}

func TestGetSignBytesReadsTheAllowlistFromParams(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)

	tests := []struct {
		name         string
		source       fixedParams
		instructions func(memo []byte) []testInstruction
		contains     string
	}{
		{
			name:   "lighthouse carrier under the default params",
			source: fixedParams(solanacarrier.DefaultParams()),
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{computeBudgetInstruction(0x02), memoInstruction(memo), lighthouseInstruction(0x06)}
			},
		},
		{
			name:   "lighthouse carrier once lighthouse is removed",
			source: paramsWith(allowed(computeBudgetProgramKey, 4)),
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{computeBudgetInstruction(0x02), memoInstruction(memo), lighthouseInstruction(0x06)}
			},
			contains: "instruction 2 invokes a program outside the allowlist",
		},
		{
			name:   "memo alone under an empty allowlist",
			source: paramsWith(),
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{memoInstruction(memo)}
			},
		},
		{
			name:   "compute budget under an empty allowlist",
			source: paramsWith(),
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{computeBudgetInstruction(0x02), memoInstruction(memo)}
			},
			contains: "instruction 0 invokes a program outside the allowlist",
		},
		{
			name:   "five compute budget instructions under a raised cap",
			source: paramsWith(allowed(computeBudgetProgramKey, 5)),
			instructions: func(memo []byte) []testInstruction {
				instructions := []testInstruction{memoInstruction(memo)}
				for i := 0; i < 5; i++ {
					instructions = append(instructions, computeBudgetInstruction(byte(i)))
				}
				return instructions
			},
		},
		{
			name: "two lighthouse instructions under a cap of one",
			source: paramsWith(
				allowed(computeBudgetProgramKey, 4),
				allowed(lighthouseProgramKey, 1),
			),
			instructions: func(memo []byte) []testInstruction {
				return []testInstruction{memoInstruction(memo), lighthouseInstruction(0x01), lighthouseInstruction(0x02)}
			},
			contains: "allowlist tolerates at most 1 instructions of program L2TExMFKdjpN9kozasaurPirfHy9P8sbXoAN1qA3S95, found 2",
		},
		{
			name:   "five compute budget instructions under the default cap",
			source: fixedParams(solanacarrier.DefaultParams()),
			instructions: func(memo []byte) []testInstruction {
				instructions := []testInstruction{memoInstruction(memo)}
				for i := 0; i < 5; i++ {
					instructions = append(instructions, computeBudgetInstruction(byte(i)))
				}
				return instructions
			},
			contains: "allowlist tolerates at most 4 instructions of program ComputeBudget111111111111111111111111111111, found 5",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			carried := buildMessage(paramFeePayerKey, signerKey, tc.instructions(boundAminoJSON(t))...).encode()

			got, err := signBytesForWithSource(t, tc.source, ed25519PubKeyFromHex(t, phantomPubKeyHex), carrierExtension(t, carried))
			if tc.contains != "" {
				require.ErrorContains(t, err, tc.contains)
				return
			}
			require.NoError(t, err)
			require.Equal(t, carried, got)
		})
	}
}

func TestGetSignBytesReportsOverCapProgramsInParamsOrder(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)
	instructions := []testInstruction{memoInstruction(boundAminoJSON(t))}
	for i := 0; i <= defaultInstructionCap; i++ {
		instructions = append(instructions, lighthouseInstruction(byte(i)))
	}
	for i := 0; i <= defaultInstructionCap; i++ {
		instructions = append(instructions, computeBudgetInstruction(byte(i)))
	}
	carried := buildMessage(paramFeePayerKey, signerKey, instructions...).encode()

	_, err := signBytesFor(t, ed25519PubKeyFromHex(t, phantomPubKeyHex), carrierExtension(t, carried))
	require.ErrorContains(t, err, "program ComputeBudget111111111111111111111111111111")
}

func TestGetSignBytesAcceptsMessageAtPacketCap(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)
	carried := padToLength(t, carrierMessage(signerKey, boundAminoJSON(t)), maxCarriedLen).encode()
	require.Len(t, carried, maxCarriedLen)

	got, err := signBytesFor(t, ed25519PubKeyFromHex(t, phantomPubKeyHex), carrierExtension(t, carried))
	require.NoError(t, err)
	require.Equal(t, carried, got)
}

func TestGetSignBytesRejectsInvalidCarriedMessage(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)

	tests := []struct {
		name    string
		carried func(t *testing.T) []byte
	}{
		{
			name: "memo json differs by one byte",
			carried: func(t *testing.T) []byte {
				t.Helper()
				tampered := bytes.Replace(boundAminoJSON(t), []byte(`"sequence":"42"`), []byte(`"sequence":"43"`), 1)
				require.NotEqual(t, boundAminoJSON(t), tampered, "the tamper must actually change the memo")
				return carrierMessage(signerKey, tampered).encode()
			},
		},
		{
			name: "no memo instruction",
			carried: func(t *testing.T) []byte {
				t.Helper()
				message := carrierMessage(signerKey, boundAminoJSON(t))
				message.instructions = message.instructions[:len(message.instructions)-1]
				return message.encode()
			},
		},
		{
			name: "two matching memo instructions",
			carried: func(t *testing.T) []byte {
				t.Helper()
				message := carrierMessage(signerKey, boundAminoJSON(t))
				message.instructions = append(message.instructions, message.instructions[len(message.instructions)-1])
				return message.encode()
			},
		},
		{
			name: "signer not among required signers",
			carried: func(t *testing.T) []byte {
				t.Helper()
				message := carrierMessage(signerKey, boundAminoJSON(t))
				message.numRequiredSignatures = 1
				return message.encode()
			},
		},
		{
			name: "signer key absent from the message",
			carried: func(t *testing.T) []byte {
				t.Helper()
				message := carrierMessage(bytes.Repeat([]byte{0x11}, 32), boundAminoJSON(t))
				return message.encode()
			},
		},
		{
			name: "message one byte past the packet cap",
			carried: func(t *testing.T) []byte {
				t.Helper()
				return padToLength(t, carrierMessage(signerKey, boundAminoJSON(t)), maxCarriedLen+1).encode()
			},
		},
		{
			name: "versioned message header",
			carried: func(t *testing.T) []byte {
				t.Helper()
				return append([]byte{0x80}, carrierMessage(signerKey, boundAminoJSON(t)).encode()...)
			},
		},
		{
			name: "truncated message",
			carried: func(t *testing.T) []byte {
				t.Helper()
				encoded := carrierMessage(signerKey, boundAminoJSON(t)).encode()
				return encoded[:len(encoded)-1]
			},
		},
		{
			name: "trailing bytes after the last instruction",
			carried: func(t *testing.T) []byte {
				t.Helper()
				return append(carrierMessage(signerKey, boundAminoJSON(t)).encode(), 0x00)
			},
		},
		{
			name: "garbage bytes",
			carried: func(t *testing.T) []byte {
				t.Helper()
				return []byte{0xde, 0xad, 0xbe, 0xef}
			},
		},
		{
			name: "empty message",
			carried: func(t *testing.T) []byte {
				t.Helper()
				return nil
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := signBytesFor(t, ed25519PubKeyFromHex(t, phantomPubKeyHex), carrierExtension(t, tc.carried(t)))
			require.Error(t, err)
		})
	}
}

func TestGetSignBytesRejectsInvalidCarrierExtensions(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)

	tests := []struct {
		name       string
		extensions func(t *testing.T) []*codectypes.Any
	}{
		{
			name: "no carrier extension",
			extensions: func(t *testing.T) []*codectypes.Any {
				t.Helper()
				return nil
			},
		},
		{
			name: "two carrier extensions",
			extensions: func(t *testing.T) []*codectypes.Any {
				t.Helper()
				carried := carrierMessage(signerKey, boundAminoJSON(t)).encode()
				return []*codectypes.Any{carrierExtension(t, carried), carrierExtension(t, carried)}
			},
		},
		{
			name: "foreign extension alongside the carrier",
			extensions: func(t *testing.T) []*codectypes.Any {
				t.Helper()
				carried := carrierMessage(signerKey, boundAminoJSON(t)).encode()
				return []*codectypes.Any{carrierExtension(t, carried), foreignExtension(t)}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := signBytesFor(t, ed25519PubKeyFromHex(t, phantomPubKeyHex), tc.extensions(t)...)
			require.Error(t, err)
		})
	}
}

func TestGetSignBytesRejectsNonEd25519PubKey(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)
	carried := carrierMessage(signerKey, boundAminoJSON(t)).encode()

	_, err := signBytesFor(t, secp256k1.GenPrivKey().PubKey(), carrierExtension(t, carried))
	require.Error(t, err, "required signers hold 32-byte ed25519 keys; other key types cannot match one")
}

func TestGetSignBytesRejectsSignerWhoseKeyIsNotInTheMessage(t *testing.T) {
	signerKey := mustDecodeHex(t, phantomPubKeyHex)
	carried := carrierMessage(signerKey, boundAminoJSON(t)).encode()

	_, err := signBytesFor(t, sdked25519.GenPrivKey().PubKey(), carrierExtension(t, carried))
	require.Error(t, err, "a signer absent from the carried message's required signers must be rejected")
}
