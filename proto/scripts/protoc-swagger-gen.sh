#!/usr/bin/env bash

set -euxo pipefail

mkdir -p tmp_deps

#copy the proto modules of the deps whose query services the app serves
declare -A deps=(
    [cosmos-sdk]="github.com/cosmos/cosmos-sdk"
    [wasmd]="github.com/CosmWasm/wasmd"
    [ibc-go]="github.com/cosmos/ibc-go/v11"
)

for name in "${!deps[@]}"
do
    go mod download ${deps[$name]}
    path=$(go list -f '{{ .Dir }}' -m ${deps[$name]})
    cp -r $path/proto tmp_deps/$name
done

# the query services with grpc-gateway routes registered in App.RegisterAPIRoutes;
# keep in sync with ModuleBasics in app/modules.go
declare -a query_files=(
    "proto/nolus/mint/v1beta1/query.proto"
    "proto/nolus/tax/v2/query.proto"
    "proto/nolus/solanacarrier/v1/query.proto"
    "proto/nolus/interchaintxs/v1/query.proto"
    "proto/nolus/feerefunder/query.proto"
    "proto/nolus/contractmanager/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/auth/v1beta1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/authz/v1beta1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/bank/v1beta1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/base/node/v1beta1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/base/tendermint/v1beta1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/consensus/v1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/distribution/v1beta1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/evidence/v1beta1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/feegrant/v1beta1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/gov/v1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/gov/v1beta1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/slashing/v1beta1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/staking/v1beta1/query.proto"
    "tmp_deps/cosmos-sdk/cosmos/tx/v1beta1/service.proto"
    "tmp_deps/cosmos-sdk/cosmos/upgrade/v1beta1/query.proto"
    "tmp_deps/wasmd/cosmwasm/wasm/v1/query.proto"
    "tmp_deps/ibc-go/ibc/applications/interchain_accounts/controller/v1/query.proto"
    "tmp_deps/ibc-go/ibc/applications/interchain_accounts/host/v1/query.proto"
    "tmp_deps/ibc-go/ibc/applications/transfer/v1/query.proto"
    "tmp_deps/ibc-go/ibc/core/channel/v1/query.proto"
    "tmp_deps/ibc-go/ibc/core/channel/v2/query.proto"
    "tmp_deps/ibc-go/ibc/core/client/v1/query.proto"
    "tmp_deps/ibc-go/ibc/core/connection/v1/query.proto"
)

for query_file in "${query_files[@]}"; do
  buf generate --template proto/buf.gen.swagger.yaml $query_file
done

# Fix circular definition in cosmos by just removing them
jq 'del(.definitions["cosmos.tx.v1beta1.ModeInfo.Multi"].properties.mode_infos.items["$ref"])' ./tmp-swagger-gen/cosmos/tx/v1beta1/service.swagger.json > ./tmp-swagger-gen/cosmos/tx/v1beta1/fixed_service.swagger.json
rm -rf ./tmp-swagger-gen/cosmos/tx/v1beta1/service.swagger.json

# Convert all *.swagger.json files into a single folder _all
files=$(find ./tmp-swagger-gen -name '*.swagger.json' -print0 | xargs -0)
mkdir -p ./tmp-swagger-gen/_all
counter=0
for f in $files; do
  echo "[+] $f"

  # check gaia first before cosmos
  if [[ "$f" =~ "router" ]]; then
    cp $f ./tmp-swagger-gen/_all/pfm-$counter.json
  elif [[ "$f" =~ "cosmwasm" ]]; then
    cp $f ./tmp-swagger-gen/_all/cosmwasm-$counter.json
  elif [[ "$f" =~ "osmosis" ]]; then
    cp $f ./tmp-swagger-gen/_all/osmosis-$counter.json
  elif [[ "$f" =~ "juno" ]]; then
    cp $f ./tmp-swagger-gen/_all/juno-$counter.json
  elif [[ "$f" =~ "cosmos" ]]; then
    cp $f ./tmp-swagger-gen/_all/cosmos-$counter.json
  else
    cp $f ./tmp-swagger-gen/_all/other-$counter.json
  fi

  counter=$(expr $counter + 1)
done

# merges all the above into FINAL.json
python3 ./scripts/swagger_merger.py

# Makes a swagger temp file with reference pointers
swagger-combine ./tmp-swagger-gen/FINAL.json -o ./tmp-swagger-gen/tmp_swagger.yaml -f yaml --continueOnConflictingPaths true --includeDefinitions true

# extends out the *ref instances to their full value
swagger-merger --input ./tmp-swagger-gen/tmp_swagger.yaml -o ./docs/swagger/swagger.yaml

rm -rf tmp-swagger-gen
rm -rf tmp_deps
