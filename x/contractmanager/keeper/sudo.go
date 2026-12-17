package keeper

/*
Wasm contracts have the special entrypoint called sudo. The main purpose of the entrypoint is to be called from a trusted cosmos module, e.g. via a governance process.
We use the entrypoint to send back an ibc acknowledgement for an ibc transaction.
*/

import (
	"encoding/json"
	"fmt"

	channeltypes "github.com/cosmos/ibc-go/v11/modules/core/04-channel/types"

	"github.com/Nolus-Protocol/nolus-core/x/contractmanager/types"
)

func PrepareSudoCallbackMessage(request channeltypes.Packet, ack *channeltypes.Acknowledgement) ([]byte, error) {
	m := types.MessageSudoCallback{}
	if ack != nil && ack.GetError() == "" { //nolint:gocritic //
		m.Response = &types.ResponseSudoPayload{
			Data:    ack.GetResult(),
			Request: request,
		}
	} else if ack != nil {
		m.Error = &types.ErrorSudoPayload{
			Request: request,
			Details: ack.GetError(),
		}
	} else {
		m.Timeout = &types.TimeoutPayload{Request: request}
	}
	data, err := json.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal MessageSudoCallback: %v", err)
	}
	return data, nil
}

func PrepareOpenAckCallbackMessage(details types.OpenAckDetails) ([]byte, error) {
	x := types.MessageOnChanOpenAck{
		OpenAck: details,
	}
	m, err := json.Marshal(x)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal MessageOnChanOpenAck: %v", err)
	}
	return m, nil
}
