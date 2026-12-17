package app

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"cosmossdk.io/log/v2"
	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/server/api"
	"github.com/cosmos/cosmos-sdk/server/config"
)

func TestGatewayRoutesOnlyTheRequestMethod(t *testing.T) {
	testApp, _ := CreateTestApp(true, t.TempDir())
	apiSvr := api.New(client.Context{InterfaceRegistry: testApp.InterfaceRegistry()}, log.NewNopLogger(), nil)
	testApp.RegisterAPIRoutes(apiSvr, config.APIConfig{})

	const getRoute = "/cosmos/base/tendermint/v1beta1/node_info"
	serve := func(req *http.Request) int {
		rec := httptest.NewRecorder()
		apiSvr.GRPCGatewayRouter.ServeHTTP(rec, req)
		return rec.Code
	}
	formPost := func(override string) *http.Request {
		req := httptest.NewRequest(http.MethodPost, getRoute, strings.NewReader(""))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if override != "" {
			req.Header.Set("X-HTTP-Method-Override", override)
		}
		return req
	}

	require.NotEqual(t, http.StatusNotImplemented, serve(httptest.NewRequest(http.MethodGet, getRoute, nil)),
		"a GET must still reach the GET route")
	require.Equal(t, http.StatusNotImplemented, serve(formPost(http.MethodGet)),
		"the override header must not turn a POST into a GET")
	require.Equal(t, http.StatusNotImplemented, serve(formPost("")),
		"a form-encoded POST must not fall back to the GET route")
}
