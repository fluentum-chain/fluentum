package cmd

import (
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/flags"
	"github.com/cosmos/cosmos-sdk/client/tx"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/tx/signing"

	purepqkeys "github.com/fluentum-chain/fluentum/crypto/keys/purepq"
	"github.com/fluentum-chain/fluentum/crypto/purepq"
	"github.com/fluentum-chain/fluentum/x/pqbind"
)

const (
	flagPQFrom         = "pq-from"
	flagAccountNumber  = "bind-account-number"
	flagSequence       = "bind-sequence"
	flagOfflineAccount = "bind-offline"
)

func pqBindCommand() *cobra.Command {
	cmd := pqBindTxCommand()
	cmd.Use = "pq-bind"
	return cmd
}

func pqBindTxCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pq-bind",
		Short: "Bind a pure_ml_dsa_65 key to an existing secp256k1 account",
		Long: `Build and sign the optional dual-signed account binding message.

The current account key (--from, secp256k1) signs both the binding payload
and the outer transaction. The new pure ML-DSA-65 key (--pq-from) signs
the same payload. Binding is opt-in. The secp256k1 key stays on the
account after the bind.`,
		Args: cobra.NoArgs,
		RunE: runPQBind,
	}
	cmd.Flags().String(flagPQFrom, "", "keyring name of the pure_ml_dsa_65 key to bind")
	cmd.Flags().Uint64(flagAccountNumber, 0, "account number (required with --offline)")
	cmd.Flags().Uint64(flagSequence, 0, "account sequence (required with --offline)")
	cmd.Flags().Bool(flagOfflineAccount, false, "do not query the chain; use --account-number and --sequence")
	flags.AddTxFlagsToCmd(cmd)
	_ = cmd.MarkFlagRequired(flagPQFrom)
	return cmd
}

func runPQBind(cmd *cobra.Command, _ []string) error {
	clientCtx, err := client.GetClientTxContext(cmd)
	if err != nil {
		return err
	}
	from := clientCtx.GetFromName()
	if from == "" {
		from = clientCtx.From
	}
	if from == "" {
		return fmt.Errorf("--from is required")
	}
	pqFrom, err := cmd.Flags().GetString(flagPQFrom)
	if err != nil {
		return err
	}
	classical, err := clientCtx.Keyring.Key(from)
	if err != nil {
		return err
	}
	classicalPub, err := classical.GetPubKey()
	if err != nil {
		return err
	}
	if classicalPub == nil || classicalPub.Type() != "secp256k1" {
		return fmt.Errorf("--from must be a secp256k1 account key")
	}
	pqRecord, err := clientCtx.Keyring.Key(pqFrom)
	if err != nil {
		return err
	}
	pqPubKey, err := pqRecord.GetPubKey()
	if err != nil {
		return err
	}
	pqPub, ok := pqPubKey.(*purepqkeys.PubKey)
	if !ok || pqPubKey.Type() != purepq.KeyType {
		return fmt.Errorf("--pq-from must be a %s key", purepq.KeyType)
	}

	account := sdk.AccAddress(classicalPub.Address())
	chainID := clientCtx.ChainID
	if chainID == "" {
		chainID, _ = cmd.Flags().GetString(flags.FlagChainID)
	}
	if chainID == "" {
		return fmt.Errorf("--chain-id is required")
	}

	offline, _ := cmd.Flags().GetBool(flagOfflineAccount)
	var accountNumber, sequence uint64
	if offline {
		accountNumber, err = cmd.Flags().GetUint64(flagAccountNumber)
		if err != nil {
			return err
		}
		sequence, err = cmd.Flags().GetUint64(flagSequence)
		if err != nil {
			return err
		}
	} else {
		if clientCtx.AccountRetriever == nil {
			return fmt.Errorf("account retriever is not configured")
		}
		accountNumber, sequence, err = clientCtx.AccountRetriever.GetAccountNumberSequence(clientCtx, account)
		if err != nil {
			return err
		}
	}

	signBytes, err := pqbind.SignBytes(chainID, accountNumber, sequence, account, classicalPub.Type(), classicalPub.Bytes(), pqPub.Bytes())
	if err != nil {
		return err
	}
	classicalSig, _, err := clientCtx.Keyring.Sign(from, signBytes, signing.SignMode_SIGN_MODE_DIRECT)
	if err != nil {
		return err
	}
	pqSig, _, err := clientCtx.Keyring.Sign(pqFrom, signBytes, signing.SignMode_SIGN_MODE_DIRECT)
	if err != nil {
		return err
	}

	msg := &pqbind.MsgBindAccountPQKey{
		Account:            account.String(),
		ChainID:            chainID,
		AccountNumber:      accountNumber,
		Sequence:           sequence,
		PQPubKey:           append([]byte(nil), pqPub.Bytes()...),
		ClassicalSignature: classicalSig,
		PQSignature:        pqSig,
	}
	return tx.GenerateOrBroadcastTxCLI(clientCtx, cmd.Flags(), msg)
}

func addAlgoAlias(cmd *cobra.Command) {
	if cmd.Flags().Lookup("algo") == nil && cmd.Flags().Lookup(flags.FlagKeyType) != nil {
		cmd.Flags().SetNormalizeFunc(func(_ *pflag.FlagSet, name string) pflag.NormalizedName {
			if name == "algo" {
				name = flags.FlagKeyType
			}
			return pflag.NormalizedName(name)
		})
	}
	for _, child := range cmd.Commands() {
		addAlgoAlias(child)
	}
}

func init() {
	// keys.Commands is constructed later; aliasing is applied from initRootCmd.
}
