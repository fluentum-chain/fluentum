package cmd

import (
	"testing"

	serverconfig "github.com/cosmos/cosmos-sdk/server/config"
)

func TestDefaultListenersAreLoopback(t *testing.T) {
	cmt := initCometBFTConfig()
	if !listensOnLoopback(cmt.RPC.ListenAddress) {
		t.Fatalf("rpc listen address %q is not loopback", cmt.RPC.ListenAddress)
	}
	if !listensOnLoopback(cmt.RPC.PprofListenAddress) {
		t.Fatalf("pprof listen address %q is not loopback", cmt.RPC.PprofListenAddress)
	}
	if !listensOnLoopback(cmt.P2P.ListenAddress) {
		t.Fatalf("p2p listen address %q is not loopback", cmt.P2P.ListenAddress)
	}
	if cmt.Instrumentation.Prometheus {
		t.Fatal("prometheus is enabled in the default config")
	}
	if !listensOnLoopback(cmt.Instrumentation.PrometheusListenAddr) {
		t.Fatalf("prometheus listen address %q is not loopback", cmt.Instrumentation.PrometheusListenAddr)
	}
	if cmt.P2P.ListenAddress == "tcp://0.0.0.0:26656" {
		t.Fatal("p2p listens on every interface")
	}

	_, raw := initAppConfig()
	cfg, ok := raw.(*serverconfig.Config)
	if !ok {
		t.Fatalf("app config type %T", raw)
	}
	if cfg.API.Enable {
		t.Fatal("rest api is enabled in the default config")
	}
	if !listensOnLoopback(cfg.API.Address) {
		t.Fatalf("api address %q is not loopback", cfg.API.Address)
	}
	if !listensOnLoopback(cfg.GRPC.Address) {
		t.Fatalf("grpc address %q is not loopback", cfg.GRPC.Address)
	}
	if cfg.GRPCWeb.Enable {
		t.Fatal("grpc-web is enabled in the default config")
	}
	if cfg.BlockExecutor != serverconfig.BlockExecutorSequential {
		t.Fatalf("block executor %q", cfg.BlockExecutor)
	}
	if cfg.MinGasPrices != "0uflumx" {
		t.Fatalf("min gas prices %q", cfg.MinGasPrices)
	}
	if cfg.AppDBBackend != "pebbledb" {
		t.Fatalf("app db backend %q", cfg.AppDBBackend)
	}
}
