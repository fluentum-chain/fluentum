package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	cmtconfig "github.com/cometbft/cometbft/config"
	cmttypes "github.com/cometbft/cometbft/types"
	cmttime "github.com/cometbft/cometbft/types/time"
	"github.com/spf13/cobra"

	"cosmossdk.io/math"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"
	"github.com/cosmos/cosmos-sdk/crypto/hd"
	"github.com/cosmos/cosmos-sdk/crypto/keyring"
	cryptotypes "github.com/cosmos/cosmos-sdk/crypto/types"
	"github.com/cosmos/cosmos-sdk/server"
	srvconfig "github.com/cosmos/cosmos-sdk/server/config"
	"github.com/cosmos/cosmos-sdk/testutil"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	"github.com/cosmos/cosmos-sdk/version"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	"github.com/cosmos/cosmos-sdk/x/genutil"
	genutilcli "github.com/cosmos/cosmos-sdk/x/genutil/client/cli"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	"github.com/fluentum-chain/fluentum/app"
	"github.com/fluentum-chain/fluentum/crypto/hybrid"
)

const (
	flagNumValidators     = "validator-count"
	flagOutputDir         = "output-dir"
	flagNodeDirPrefix     = "node-dir-prefix"
	flagNodeDaemonHome    = "node-daemon-home"
	flagStartingIPAddress = "starting-ip-address"
	flagSingleHost        = "single-host"
	flagStakingDenom      = "staking-denom"
	flagCommitTimeout     = "commit-timeout"
)

// NewTestnetCmd initializes files for a multi-validator local testnet.
// It does not start processes and it does not print mnemonics or private keys.
// The layout follows the Cosmos SDK simapp `testnet init-files` command
// (Apache-2.0). The in-process `testnet start` subcommand is not included.
func NewTestnetCmd(mm module.BasicManager, genBalIterator banktypes.GenesisBalancesIterator) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "testnet",
		Short: "Initialize files for a local multi-validator testnet",
	}
	cmd.AddCommand(testnetInitFilesCmd(mm, genBalIterator))
	return cmd
}

func testnetInitFilesCmd(mm module.BasicManager, genBalIterator banktypes.GenesisBalancesIterator) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init-files",
		Short: "Write per-validator homes, genesis, and gentxs for a local testnet",
		Long: fmt.Sprintf(`Write one directory per validator with a genesis file, a
consensus key, a keyring, and a signed gentx.

Private keys stay in the output directory. This command does not print them.

Example:
  %s testnet init-files --chain-id fluentum-local-4 --validator-count 4 --single-host --output-dir build/devnet/testnet
`, version.AppName),
		RunE: func(cmd *cobra.Command, _ []string) error {
			clientCtx, err := client.GetClientQueryContext(cmd)
			if err != nil {
				return err
			}
			serverCtx := server.GetServerContextFromCmd(cmd)
			return initTestnetFiles(clientCtx, cmd, serverCtx.Config, mm, genBalIterator)
		},
	}

	cmd.Flags().IntP(flagNumValidators, "v", 4, "number of validators")
	cmd.Flags().StringP(flagOutputDir, "o", filepath.Join("build", "devnet", "testnet"), "directory for the validator homes")
	cmd.Flags().String(flags.FlagChainID, "", "chain id (required)")
	cmd.Flags().String(flagNodeDirPrefix, "node", "prefix for validator directories (node0, node1, ...)")
	cmd.Flags().String(flagNodeDaemonHome, "fluentum", "home directory name inside each validator directory")
	cmd.Flags().String(flagStartingIPAddress, "192.168.10.2", "first peer IP when --single-host is false")
	cmd.Flags().Bool(flagSingleHost, false, "run every validator on 127.0.0.1 with distinct ports")
	cmd.Flags().String(server.FlagMinGasPrices, "0"+app.BaseDenom, "minimum gas prices written to app.toml")
	cmd.Flags().String(flags.FlagKeyringBackend, flags.DefaultKeyringBackend, "keyring backend (use test for a local devnet)")
	cmd.Flags().String(flags.FlagKeyType, string(hd.Secp256k1Type), "account key algorithm (secp256k1, hybrid_ed25519_ml_dsa_65, or pure_ml_dsa_65)")
	cmd.Flags().String(genutilcli.FlagConsensusKeyAlgo, hybrid.KeyType, "consensus key algorithm")
	cmd.PreRunE = rejectUnknownConsensus
	cmd.Flags().String(flagStakingDenom, sdk.DefaultBondDenom, "bond denomination")
	cmd.Flags().Duration(flagCommitTimeout, time.Second, "consensus timeout_commit")
	return cmd
}

type testnetArgs struct {
	algo              string
	consensusKeyAlgo  string
	chainID           string
	keyringBackend    string
	minGasPrices      string
	nodeDaemonHome    string
	nodeDirPrefix     string
	numValidators     int
	outputDir         string
	startingIPAddress string
	singleHost        bool
	bondDenom         string
	timeoutCommit     time.Duration
}

func initTestnetFiles(
	clientCtx client.Context,
	cmd *cobra.Command,
	nodeConfig *cmtconfig.Config,
	mm module.BasicManager,
	genBalIterator banktypes.GenesisBalancesIterator,
) error {
	args, err := readTestnetArgs(cmd)
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(args.outputDir); statErr == nil {
		return fmt.Errorf("output directory %s already exists; remove it before re-initializing", args.outputDir)
	} else if !os.IsNotExist(statErr) {
		return statErr
	}

	nodeConfig.Consensus.TimeoutCommit = args.timeoutCommit
	nodeConfig.P2P.AddrBookStrict = false
	nodeConfig.P2P.AllowDuplicateIP = true
	nodeConfig.P2P.PexReactor = false
	nodeConfig.Instrumentation.Prometheus = false
	nodeConfig.TxIndex.Indexer = "kv"

	const (
		rpcPortStart  = 26657
		p2pPortStart  = 16656
		grpcPortStart = 9090
		pprofStart    = 6060
	)

	nodeIDs := make([]string, args.numValidators)
	valPubKeys := make([]cryptotypes.PubKey, args.numValidators)
	genFiles := make([]string, args.numValidators)
	var genAccounts []authtypes.GenesisAccount
	var genBalances []banktypes.Balance

	inBuf := bufio.NewReader(cmd.InOrStdin())
	gentxsDir := filepath.Join(args.outputDir, "gentxs")

	for i := 0; i < args.numValidators; i++ {
		ip, p2pPort, err := peerEndpoint(args, i, p2pPortStart)
		if err != nil {
			_ = os.RemoveAll(args.outputDir)
			return err
		}
		rpcPort := rpcPortStart
		grpcPort := grpcPortStart
		pprofPort := pprofStart
		if args.singleHost {
			rpcPort += i
			grpcPort += i
			pprofPort += i
		}

		nodeDirName := fmt.Sprintf("%s%d", args.nodeDirPrefix, i)
		nodeDir := filepath.Join(args.outputDir, nodeDirName, args.nodeDaemonHome)
		nodeConfig.SetRoot(nodeDir)
		nodeConfig.Moniker = nodeDirName
		nodeConfig.RPC.ListenAddress = fmt.Sprintf("tcp://127.0.0.1:%d", rpcPort)
		nodeConfig.RPC.PprofListenAddress = fmt.Sprintf("127.0.0.1:%d", pprofPort)
		nodeConfig.P2P.ListenAddress = fmt.Sprintf("tcp://127.0.0.1:%d", p2pPort)
		nodeConfig.Instrumentation.PrometheusListenAddr = ""

		if err := os.MkdirAll(filepath.Join(nodeDir, "config"), 0o700); err != nil {
			_ = os.RemoveAll(args.outputDir)
			return err
		}

		nodeIDs[i], valPubKeys[i], err = genutil.InitializeNodeValidatorFilesFromMnemonicWithKeyType(nodeConfig, "", args.consensusKeyAlgo)
		if err != nil {
			_ = os.RemoveAll(args.outputDir)
			return err
		}
		genFiles[i] = nodeConfig.GenesisFile()

		kb, err := keyring.New(sdk.KeyringServiceName(), args.keyringBackend, nodeDir, inBuf, clientCtx.Codec, clientCtx.KeyringOptions...)
		if err != nil {
			_ = os.RemoveAll(args.outputDir)
			return err
		}
		keyringAlgos, _ := kb.SupportedAlgorithms()
		algo, err := keyring.NewSigningAlgoFromString(args.algo, keyringAlgos)
		if err != nil {
			_ = os.RemoveAll(args.outputDir)
			return err
		}
		// The mnemonic is returned so the key can be stored in the keyring.
		// It is discarded here and is not written to a second file.
		addr, _, err := testutil.GenerateSaveCoinKey(kb, nodeDirName, "", true, algo)
		if err != nil {
			_ = os.RemoveAll(args.outputDir)
			return err
		}

		accTokens := sdk.TokensFromConsensusPower(1000, sdk.DefaultPowerReduction)
		coins := sdk.NewCoins(sdk.NewCoin(args.bondDenom, accTokens))
		genBalances = append(genBalances, banktypes.Balance{Address: addr.String(), Coins: coins})
		genAccounts = append(genAccounts, authtypes.NewBaseAccount(addr, nil, 0, 0))

		valTokens := sdk.TokensFromConsensusPower(100, sdk.DefaultPowerReduction)
		createValMsg, err := stakingtypes.NewMsgCreateValidator(
			sdk.ValAddress(addr).String(),
			valPubKeys[i],
			sdk.NewCoin(args.bondDenom, valTokens),
			stakingtypes.NewDescription(nodeDirName, "", "", "", ""),
			stakingtypes.NewCommissionRates(math.LegacyNewDecWithPrec(1, 1), math.LegacyNewDecWithPrec(2, 1), math.LegacyNewDecWithPrec(1, 2)),
			math.OneInt(),
		)
		if err != nil {
			_ = os.RemoveAll(args.outputDir)
			return err
		}

		memo := fmt.Sprintf("%s@%s:%d", nodeIDs[i], ip, p2pPort)
		txBuilder := clientCtx.TxConfig.NewTxBuilder()
		if err := txBuilder.SetMsgs(createValMsg); err != nil {
			_ = os.RemoveAll(args.outputDir)
			return err
		}
		txBuilder.SetMemo(memo)
		txFactory := tx.Factory{}.
			WithChainID(args.chainID).
			WithMemo(memo).
			WithKeybase(kb).
			WithTxConfig(clientCtx.TxConfig)
		if err := tx.Sign(cmd.Context(), txFactory, nodeDirName, txBuilder, true); err != nil {
			_ = os.RemoveAll(args.outputDir)
			return err
		}
		txBz, err := clientCtx.TxConfig.TxJSONEncoder()(txBuilder.GetTx())
		if err != nil {
			_ = os.RemoveAll(args.outputDir)
			return err
		}
		if err := write0600(filepath.Join(gentxsDir, nodeDirName+".json"), txBz); err != nil {
			_ = os.RemoveAll(args.outputDir)
			return err
		}

		appConfig := srvconfig.DefaultConfig()
		appConfig.MinGasPrices = args.minGasPrices
		appConfig.AppDBBackend = "goleveldb"
		appConfig.API.Enable = false
		appConfig.API.Address = "tcp://127.0.0.1:1317"
		appConfig.GRPC.Enable = true
		appConfig.GRPC.Address = fmt.Sprintf("127.0.0.1:%d", grpcPort)
		appConfig.GRPCWeb.Enable = false
		appConfig.Telemetry.Enabled = false //nolint:staticcheck // SDK field is deprecated; leaving it off is the Phase 0 default.
		srvconfig.SetConfigTemplate(srvconfig.DefaultConfigTemplate)
		srvconfig.WriteConfigFile(filepath.Join(nodeDir, "config", "app.toml"), appConfig)
	}

	if err := initGenFiles(clientCtx, mm, args, genAccounts, genBalances, genFiles); err != nil {
		_ = os.RemoveAll(args.outputDir)
		return err
	}
	if err := collectGenFiles(clientCtx, nodeConfig, args, nodeIDs, valPubKeys, genBalIterator, gentxsDir); err != nil {
		_ = os.RemoveAll(args.outputDir)
		return err
	}

	cmd.PrintErrf("initialized %d validator directories under %s\n", args.numValidators, args.outputDir)
	return nil
}

func readTestnetArgs(cmd *cobra.Command) (testnetArgs, error) {
	var args testnetArgs
	var err error
	if args.chainID, err = cmd.Flags().GetString(flags.FlagChainID); err != nil {
		return args, err
	}
	if args.chainID == "" {
		return args, fmt.Errorf("--%s is required", flags.FlagChainID)
	}
	if args.outputDir, err = cmd.Flags().GetString(flagOutputDir); err != nil {
		return args, err
	}
	if args.numValidators, err = cmd.Flags().GetInt(flagNumValidators); err != nil {
		return args, err
	}
	if args.numValidators < 1 {
		return args, fmt.Errorf("--%s must be at least 1", flagNumValidators)
	}
	if args.nodeDirPrefix, err = cmd.Flags().GetString(flagNodeDirPrefix); err != nil {
		return args, err
	}
	if args.nodeDaemonHome, err = cmd.Flags().GetString(flagNodeDaemonHome); err != nil {
		return args, err
	}
	if args.startingIPAddress, err = cmd.Flags().GetString(flagStartingIPAddress); err != nil {
		return args, err
	}
	if args.singleHost, err = cmd.Flags().GetBool(flagSingleHost); err != nil {
		return args, err
	}
	if args.minGasPrices, err = cmd.Flags().GetString(server.FlagMinGasPrices); err != nil {
		return args, err
	}
	if args.keyringBackend, err = cmd.Flags().GetString(flags.FlagKeyringBackend); err != nil {
		return args, err
	}
	if args.algo, err = cmd.Flags().GetString(flags.FlagKeyType); err != nil {
		return args, err
	}
	if args.consensusKeyAlgo, err = cmd.Flags().GetString(genutilcli.FlagConsensusKeyAlgo); err != nil {
		return args, err
	}
	if args.bondDenom, err = cmd.Flags().GetString(flagStakingDenom); err != nil {
		return args, err
	}
	if args.bondDenom == "" {
		args.bondDenom = app.BaseDenom
	}
	if args.timeoutCommit, err = cmd.Flags().GetDuration(flagCommitTimeout); err != nil {
		return args, err
	}
	return args, nil
}

func peerEndpoint(args testnetArgs, i, p2pPortStart int) (string, int, error) {
	if args.singleHost {
		return "127.0.0.1", p2pPortStart + i, nil
	}
	ip, err := calculateIP(args.startingIPAddress, i)
	if err != nil {
		return "", 0, err
	}
	return ip, p2pPortStart, nil
}

func calculateIP(ip string, i int) (string, error) {
	ipv4 := net.ParseIP(ip).To4()
	if ipv4 == nil {
		return "", fmt.Errorf("%s: not an IPv4 address", ip)
	}
	for j := 0; j < i; j++ {
		ipv4[3]++
	}
	return ipv4.String(), nil
}

func initGenFiles(
	clientCtx client.Context,
	mm module.BasicManager,
	args testnetArgs,
	genAccounts []authtypes.GenesisAccount,
	genBalances []banktypes.Balance,
	genFiles []string,
) error {
	appGenState := mm.DefaultGenesis(clientCtx.Codec)

	var authGenState authtypes.GenesisState
	clientCtx.Codec.MustUnmarshalJSON(appGenState[authtypes.ModuleName], &authGenState)
	accounts, err := authtypes.PackAccounts(genAccounts)
	if err != nil {
		return err
	}
	authGenState.Accounts = accounts
	appGenState[authtypes.ModuleName] = clientCtx.Codec.MustMarshalJSON(&authGenState)

	var bankGenState banktypes.GenesisState
	clientCtx.Codec.MustUnmarshalJSON(appGenState[banktypes.ModuleName], &bankGenState)
	bankGenState.Balances = banktypes.SanitizeGenesisBalances(genBalances)
	for _, bal := range bankGenState.Balances {
		bankGenState.Supply = bankGenState.Supply.Add(bal.Coins...)
	}
	appGenState[banktypes.ModuleName] = clientCtx.Codec.MustMarshalJSON(&bankGenState)

	appGenStateJSON, err := json.MarshalIndent(appGenState, "", "  ")
	if err != nil {
		return err
	}

	appGenesis := genutiltypes.NewAppGenesisWithVersion(args.chainID, appGenStateJSON)
	appGenesis.Consensus.Params = cmttypes.DefaultConsensusParams()
	// Consensus stays the hybrid scheme. Account keys are selected
	// separately and default to secp256k1.
	appGenesis.Consensus.Params.Validator.PubKeyTypes = []string{args.consensusKeyAlgo}

	for _, genFile := range genFiles {
		if err := appGenesis.SaveAs(genFile); err != nil {
			return err
		}
	}
	return nil
}

func collectGenFiles(
	clientCtx client.Context,
	nodeConfig *cmtconfig.Config,
	args testnetArgs,
	nodeIDs []string,
	valPubKeys []cryptotypes.PubKey,
	genBalIterator banktypes.GenesisBalancesIterator,
	gentxsDir string,
) error {
	var appState json.RawMessage
	genTime := cmttime.Now()

	for i := 0; i < args.numValidators; i++ {
		_, p2pPort, err := peerEndpoint(args, i, 16656)
		if err != nil {
			return err
		}
		rpcPort := 26657
		pprofPort := 6060
		if args.singleHost {
			rpcPort += i
			pprofPort += i
		}
		nodeDirName := fmt.Sprintf("%s%d", args.nodeDirPrefix, i)
		nodeDir := filepath.Join(args.outputDir, nodeDirName, args.nodeDaemonHome)
		nodeConfig.SetRoot(nodeDir)
		nodeConfig.Moniker = nodeDirName
		nodeConfig.RPC.ListenAddress = fmt.Sprintf("tcp://127.0.0.1:%d", rpcPort)
		nodeConfig.RPC.PprofListenAddress = fmt.Sprintf("127.0.0.1:%d", pprofPort)
		nodeConfig.P2P.ListenAddress = fmt.Sprintf("tcp://127.0.0.1:%d", p2pPort)
		nodeConfig.P2P.AddrBookStrict = false
		nodeConfig.P2P.AllowDuplicateIP = true
		nodeConfig.P2P.PexReactor = false
		nodeConfig.Consensus.TimeoutCommit = args.timeoutCommit

		initCfg := genutiltypes.NewInitConfig(args.chainID, gentxsDir, nodeIDs[i], valPubKeys[i])
		appGenesis, err := genutiltypes.AppGenesisFromFile(nodeConfig.GenesisFile())
		if err != nil {
			return err
		}
		nodeAppState, err := genutil.GenAppStateFromConfig(
			clientCtx.Codec,
			clientCtx.TxConfig,
			nodeConfig,
			initCfg,
			appGenesis,
			genBalIterator,
			genutiltypes.DefaultMessageValidator,
			clientCtx.TxConfig.SigningContext().ValidatorAddressCodec(),
		)
		if err != nil {
			return err
		}
		if appState == nil {
			appState = nodeAppState
		}
		appGenesis.AppState = appState
		if appGenesis.Consensus != nil {
			appGenesis.Consensus.Validators = nil
		}
		if err := genutil.ExportGenesisFileWithTime(nodeConfig.GenesisFile(), appGenesis, genTime); err != nil {
			return err
		}
	}
	return nil
}

func write0600(path string, contents []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, contents, 0o600)
}
