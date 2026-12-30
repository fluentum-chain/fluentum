package cmd

import (
	"encoding/json"
	"errors"
	"fmt"

	"cosmossdk.io/log/v2"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/fluentum-chain/fluentum/app"
	"github.com/fluentum-chain/fluentum/crypto/hybrid"
	"github.com/fluentum-chain/fluentum/crypto/purepq"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/debug"
	"github.com/cosmos/cosmos-sdk/client/keys"
	"github.com/cosmos/cosmos-sdk/client/pruning"
	"github.com/cosmos/cosmos-sdk/client/rpc"
	"github.com/cosmos/cosmos-sdk/client/snapshot"
	"github.com/cosmos/cosmos-sdk/crypto/hd"
	"github.com/cosmos/cosmos-sdk/server"
	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	authcmd "github.com/cosmos/cosmos-sdk/x/auth/client/cli"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	genutilcli "github.com/cosmos/cosmos-sdk/x/genutil/client/cli"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
)

func initRootCmd(rootCmd *cobra.Command, txConfig client.TxConfig, basicManager module.BasicManager) {
	sdk.GetConfig().Seal()

	initCmd := genutilcli.InitCmd(basicManager, app.DefaultNodeHome)
	consensusAlgo := initCmd.Flags().Lookup(genutilcli.FlagConsensusKeyAlgo)
	if consensusAlgo == nil {
		panic("consensus key algorithm flag is missing")
	}
	consensusAlgo.DefValue = hybrid.KeyType
	if err := consensusAlgo.Value.Set(hybrid.KeyType); err != nil {
		panic(err)
	}
	initCmd.PreRunE = rejectUnknownConsensus

	keysCmd := keys.Commands()
	setDefaultAccountKeyType(keysCmd)
	addAlgoAlias(keysCmd)

	rootCmd.AddCommand(
		initCmd,
		NewTestnetCmd(basicManager, banktypes.GenesisBalancesIterator{}),
		debug.Cmd(),
		pruning.Cmd(newApp, app.DefaultNodeHome),
		snapshot.Cmd(newApp),
	)

	server.AddCommandsWithStartCmdOptions(rootCmd, app.DefaultNodeHome, newApp, appExport, server.StartCmdOptions{})

	rootCmd.AddCommand(
		server.StatusCommand(),
		genesisCommand(txConfig, basicManager),
		queryCommand(),
		txCommand(),
		keysCmd,
		pqBindCommand(),
	)
}

func rejectUnknownConsensus(cmd *cobra.Command, _ []string) error {
	algo, err := cmd.Flags().GetString(genutilcli.FlagConsensusKeyAlgo)
	if err != nil {
		return err
	}
	switch algo {
	case hybrid.KeyType, purepq.KeyType:
		return nil
	default:
		return fmt.Errorf("consensus key algorithm %q is rejected; use %s or %s", algo, hybrid.KeyType, purepq.KeyType)
	}
}

func rejectNonHybridConsensus(cmd *cobra.Command, args []string) error {
	return rejectUnknownConsensus(cmd, args)
}

// setDefaultAccountKeyType makes new software keys secp256k1 unless the
// operator passes --key-type hybrid_ed25519_ml_dsa_65. It does not rewrite
// a key that is already in the keyring.
func setDefaultAccountKeyType(cmd *cobra.Command) {
	if flag := cmd.Flags().Lookup("key-type"); flag != nil {
		flag.DefValue = string(hd.Secp256k1Type)
		_ = flag.Value.Set(string(hd.Secp256k1Type))
		flag.Usage = "signing algorithm for a new key (secp256k1, hybrid_ed25519_ml_dsa_65, or pure_ml_dsa_65)"
	}
	for _, child := range cmd.Commands() {
		setDefaultAccountKeyType(child)
	}
}

func genesisCommand(txConfig client.TxConfig, basicManager module.BasicManager) *cobra.Command {
	cmd := genutilcli.Commands(txConfig, basicManager, app.DefaultNodeHome)
	validate, _, err := cmd.Find([]string{"validate"})
	if err != nil || validate == nil || validate.RunE == nil {
		panic("genesis validate command is missing")
	}
	inner := validate.RunE
	validate.RunE = func(cmd *cobra.Command, args []string) error {
		if err := inner(cmd, args); err != nil {
			return err
		}
		return validateGenesisAccounts(cmd, args)
	}
	return cmd
}

func validateGenesisAccounts(cmd *cobra.Command, args []string) error {
	serverCtx := server.GetServerContextFromCmd(cmd)
	clientCtx := client.GetClientContextFromCmd(cmd)
	genesis := serverCtx.Config.GenesisFile()
	if len(args) == 1 {
		genesis = args[0]
	}
	appGenesis, err := genutiltypes.AppGenesisFromFile(genesis)
	if err != nil {
		return err
	}
	var genState map[string]json.RawMessage
	if err := json.Unmarshal(appGenesis.AppState, &genState); err != nil {
		return err
	}
	return app.ValidateGenesisAccounts(clientCtx.Codec, genState)
}

func queryCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:                        "query",
		Aliases:                    []string{"q"},
		Short:                      "Querying subcommands",
		DisableFlagParsing:         false,
		SuggestionsMinimumDistance: 2,
		RunE:                       client.ValidateCmd,
	}
	cmd.AddCommand(
		rpc.WaitTxCmd(),
		server.QueryBlockCmd(),
		authcmd.QueryTxsByEventsCmd(),
		server.QueryBlocksCmd(),
		authcmd.QueryTxCmd(),
		server.QueryBlockResultsCmd(),
	)
	return cmd
}

func txCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:                        "tx",
		Short:                      "Transactions subcommands",
		DisableFlagParsing:         false,
		SuggestionsMinimumDistance: 2,
		RunE:                       client.ValidateCmd,
	}
	cmd.AddCommand(
		authcmd.GetSignCommand(),
		authcmd.GetSignBatchCommand(),
		authcmd.GetMultiSignCommand(),
		authcmd.GetMultiSignBatchCmd(),
		authcmd.GetValidateSignaturesCommand(),
		authcmd.GetBroadcastCommand(),
		authcmd.GetEncodeCommand(),
		authcmd.GetDecodeCommand(),
		authcmd.GetSimulateCmd(),
		pqBindTxCommand(),
	)
	return cmd
}

func newApp(logger log.Logger, db dbm.DB, appOpts servertypes.AppOptions) servertypes.Application {
	return app.NewFluentumApp(logger, db, true, appOpts, server.DefaultBaseappOptions(appOpts)...)
}

func appExport(
	logger log.Logger,
	db dbm.DB,
	height int64,
	forZeroHeight bool,
	jailAllowedAddrs []string,
	appOpts servertypes.AppOptions,
	modulesToExport []string,
) (servertypes.ExportedApp, error) {
	viperAppOpts, ok := appOpts.(*viper.Viper)
	if !ok {
		return servertypes.ExportedApp{}, errors.New("appOpts is not viper.Viper")
	}
	viperAppOpts.Set(server.FlagInvCheckPeriod, 1)

	var fluApp *app.FluentumApp
	if height != -1 {
		fluApp = app.NewFluentumApp(logger, db, false, viperAppOpts)
		if err := fluApp.LoadHeight(height); err != nil {
			return servertypes.ExportedApp{}, err
		}
	} else {
		fluApp = app.NewFluentumApp(logger, db, true, viperAppOpts)
	}
	return fluApp.ExportAppStateAndValidators(forZeroHeight, jailAllowedAddrs, modulesToExport)
}
