package main

import (
	"fmt"
	"os"

	"github.com/fluentum-chain/fluentum/app"
	"github.com/fluentum-chain/fluentum/cmd/fluentumd/cmd"

	// Register the hybrid peer handshake. The default config stays classical.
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
