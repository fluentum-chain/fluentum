package cmd

import (
	"strings"

	cmtcfg "github.com/cometbft/cometbft/config"

	"github.com/fluentum-chain/fluentum/app"

	serverconfig "github.com/cosmos/cosmos-sdk/server/config"
)

// initCometBFTConfig returns CometBFT defaults with listeners bound to
// localhost. Public exposure is a later, explicit configuration change.
func initCometBFTConfig() *cmtcfg.Config {
	cfg := cmtcfg.DefaultConfig()
	cfg.RPC.ListenAddress = "tcp://127.0.0.1:26657"
	cfg.RPC.PprofListenAddress = "127.0.0.1:6060"
	cfg.P2P.ListenAddress = "tcp://127.0.0.1:26656"
	cfg.Instrumentation.Prometheus = false
	cfg.Instrumentation.PrometheusListenAddr = "127.0.0.1:26660"
	return cfg
}

// initAppConfig returns the application config. REST is disabled. gRPC
// listens on localhost. Block execution stays sequential.
func initAppConfig() (string, interface{}) {
	srvCfg := serverconfig.DefaultConfig()
	srvCfg.MinGasPrices = "0" + app.BaseDenom
	srvCfg.API.Enable = false
	srvCfg.API.Address = "tcp://127.0.0.1:1317"
	srvCfg.GRPC.Enable = true
	srvCfg.GRPC.Address = "127.0.0.1:9090"
	srvCfg.GRPCWeb.Enable = false
	// Telemetry stays at the SDK default, which is disabled. The field is
	// deprecated in favour of OpenTelemetry and is not set here.
	srvCfg.BlockExecutor = serverconfig.BlockExecutorSequential
	// goleveldb's iterator makes IAVL report "version does not exist" after
	// the first commit on store/v2, so a node cannot serve queries or restart.
	// Pebble is the backend that loads those versions.
	srvCfg.AppDBBackend = "pebbledb"
	return serverconfig.DefaultConfigTemplate, srvCfg
}

func listensOnLoopback(addr string) bool {
	return strings.Contains(addr, "127.0.0.1") || strings.Contains(addr, "localhost")
}
