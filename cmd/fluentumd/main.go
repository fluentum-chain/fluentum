package main

import (
	"fmt"
	"os"

	"github.com/fluentum-chain/fluentum/app"
	"github.com/fluentum-chain/fluentum/cmd/fluentumd/cmd"

	// Register the hybrid peer handshake (and PQ node identity) and shadow commit verifier.
	// Both stay off by default until enabled in config.toml.
	_ "github.com/fluentum-chain/fluentum/consensus/pqshadow"
	_ "github.com/fluentum-chain/fluentum/p2p/install"

	svrcmd "github.com/cosmos/cosmos-sdk/server/cmd"
)

func main() {
	rootCmd := cmd.NewRootCmd()
	if err := svrcmd.Execute(rootCmd, app.EnvPrefix, app.DefaultNodeHome); err != nil {
		_, _ = fmt.Fprintln(rootCmd.OutOrStderr(), err)
		os.Exit(1)
	}
}
