package main

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// parseCanonicalInt64 parses a strictly canonical non-negative base-10 integer
// ("0" or [1-9][0-9]*) within [0, math.MaxInt64]. Rejects leading zeros ("08",
// "010", "007"), whitespace, signs, non-digits, and int64 overflow.
func parseCanonicalInt64(raw string) (int64, error) {
	if raw == "" {
		return 0, errors.New("empty integer")
	}
	if raw == "0" {
		return 0, nil
	}
	if raw[0] < '1' || raw[0] > '9' {
		return 0, fmt.Errorf("non-canonical integer %q (leading zero, sign, or invalid character)", raw)
	}
	for i := 1; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, fmt.Errorf("non-canonical integer %q (invalid character)", raw)
		}
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("integer %q out of int64 range: %w", raw, err)
	}
	return v, nil
}

type parsedState struct {
	Height    int64
	Round     int32
	Step      int8
	Signature []byte
	SignBytes []byte
	RawBytes  []byte
}

func parseJSONCanonicalInt64(raw json.RawMessage, field string) (int64, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return 0, fmt.Errorf("missing %s", field)
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return 0, fmt.Errorf("invalid %s string: %w", field, err)
		}
		return parseCanonicalInt64(s)
	}
	return parseCanonicalInt64(string(trimmed))
}

func parseStateFile(path string) (*parsedState, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("state file %q must not be a symlink", path)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("state file %q is not a regular file", path)
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Nlink > 1 {
		return nil, fmt.Errorf("state file %q has %d hardlinks (must be 1)", path, st.Nlink)
	}

	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, fmt.Errorf("open state file %q: %w", path, err)
	}
	f := os.NewFile(uintptr(fd), path)
	data, readErr := io.ReadAll(f)
	closeErr := f.Close()
	if readErr != nil {
		return nil, fmt.Errorf("read state file %q: %w", path, readErr)
	}
	if closeErr != nil {
		return nil, closeErr
	}

	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawMap); err != nil {
		return nil, fmt.Errorf("invalid JSON in state file %q: %w", path, err)
	}
	if rawMap == nil {
		return nil, fmt.Errorf("null JSON object in state file %q", path)
	}

	hRaw, ok := rawMap["height"]
	if !ok {
		return nil, fmt.Errorf("state file %q missing required field \"height\"", path)
	}
	rRaw, ok := rawMap["round"]
	if !ok {
		return nil, fmt.Errorf("state file %q missing required field \"round\"", path)
	}
	sRaw, ok := rawMap["step"]
	if !ok {
		return nil, fmt.Errorf("state file %q missing required field \"step\"", path)
	}

	h, err := parseJSONCanonicalInt64(hRaw, "height")
	if err != nil {
		return nil, fmt.Errorf("state file %q: %w", path, err)
	}
	r64, err := parseJSONCanonicalInt64(rRaw, "round")
	if err != nil {
		return nil, fmt.Errorf("state file %q: %w", path, err)
	}
	if r64 > math.MaxInt32 {
		return nil, fmt.Errorf("state file %q round %d exceeds int32", path, r64)
	}
	st64, err := parseJSONCanonicalInt64(sRaw, "step")
	if err != nil {
		return nil, fmt.Errorf("state file %q: %w", path, err)
	}
	if st64 > 3 {
		return nil, fmt.Errorf("state file %q step %d out of range [0,3]", path, st64)
	}

	ps := &parsedState{
		Height:   h,
		Round:    int32(r64),
		Step:     int8(st64),
		RawBytes: data,
	}

	if sigRaw, ok := rawMap["signature"]; ok && len(bytes.TrimSpace(sigRaw)) > 0 && string(bytes.TrimSpace(sigRaw)) != "null" {
		var sigStr string
		if err := json.Unmarshal(sigRaw, &sigStr); err != nil {
			return nil, fmt.Errorf("state file %q invalid signature field: %w", path, err)
		}
		if sigStr != "" {
			bz, err := base64.StdEncoding.DecodeString(sigStr)
			if err != nil {
				return nil, fmt.Errorf("state file %q invalid base64 signature: %w", path, err)
			}
			ps.Signature = bz
		}
	}
	if sbRaw, ok := rawMap["signbytes"]; ok && len(bytes.TrimSpace(sbRaw)) > 0 && string(bytes.TrimSpace(sbRaw)) != "null" {
		var sbStr string
		if err := json.Unmarshal(sbRaw, &sbStr); err != nil {
			return nil, fmt.Errorf("state file %q invalid signbytes field: %w", path, err)
		}
		if sbStr != "" {
			bz, err := hex.DecodeString(sbStr)
			if err != nil {
				return nil, fmt.Errorf("state file %q invalid hex signbytes: %w", path, err)
			}
			ps.SignBytes = bz
		}
	}

	return ps, nil
}

// compareHRS returns -1 if a < b, 0 if a == b, +1 if a > b.
func compareHRS(a, b *parsedState) int {
	if a.Height != b.Height {
		if a.Height < b.Height {
			return -1
		}
		return 1
	}
	if a.Round != b.Round {
		if a.Round < b.Round {
			return -1
		}
		return 1
	}
	if a.Step != b.Step {
		if a.Step < b.Step {
			return -1
		}
		return 1
	}
	return 0
}

// writeFileDurable writes data to target atomically with O_SYNC + fsync(file) +
// rename + fsync(parentDir), returning any error.
func writeFileDurable(target string, data []byte) error {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".priv_validator_state.tmp.*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, target); err != nil {
		return err
	}
	cleanup = false

	dirF, err := os.Open(dir)
	if err != nil {
		return err
	}
	syncErr := dirF.Sync()
	closeErr := dirF.Close()
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

// lockStateForEdit acquires the signer's key lock (if keyFile != "") and the
// canonical state lock file (rejecting symlinks via O_NOFOLLOW) so state
// restore/advance cannot race a running signer.
func lockStateForEdit(keyFile, target string) (*signerLocks, error) {
	if err := rejectSymlinkTarget(target); err != nil {
		return nil, err
	}
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return nil, fmt.Errorf("create target dir: %w", err)
	}
	realParent, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return nil, fmt.Errorf("resolve parent dir %q: %w", parent, err)
	}
	lockPath := filepath.Join(realParent, filepath.Base(target)+".lock")

	var keyFD *os.File
	if keyFile != "" {
		var err error
		keyFD, err = openAndLockKeyFile(keyFile)
		if err != nil {
			return nil, err
		}
	}

	stateFD, err := openAndLockStateLockFile(lockPath)
	if err != nil {
		if keyFD != nil {
			_ = syscall.Flock(int(keyFD.Fd()), syscall.LOCK_UN)
			_ = keyFD.Close()
		}
		return nil, err
	}
	return &signerLocks{keyFD: keyFD, stateFD: stateFD, lockPath: lockPath}, nil
}

// rejectSymlinkTarget fails closed if target is a symlink (including a dangling symlink).
func rejectSymlinkTarget(target string) error {
	info, err := os.Lstat(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("lstat %q: %w", target, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("target %q must not be a symlink (including dangling symlinks)", target)
	}
	return nil
}

func stateRestore(backupPath, targetPath, keyFile, minHeightRaw string) error {
	var minH int64
	if minHeightRaw != "" {
		var err error
		minH, err = parseCanonicalInt64(minHeightRaw)
		if err != nil {
			return fmt.Errorf("invalid --min-height: %w", err)
		}
	}

	locks, err := lockStateForEdit(keyFile, targetPath)
	if err != nil {
		return err
	}
	defer locks.Close()

	bak, err := parseStateFile(backupPath)
	if err != nil {
		return fmt.Errorf("parse backup state: %w", err)
	}

	// Check existing target (if present, including dangling symlink check already done).
	if _, err := os.Lstat(targetPath); err == nil {
		existing, err := parseStateFile(targetPath)
		if err != nil {
			return fmt.Errorf("parse existing target state: %w", err)
		}
		cmp := compareHRS(bak, existing)
		if cmp < 0 {
			return fmt.Errorf("refusing to roll back priv_validator_state from (%d,%d,%d) to older backup (%d,%d,%d)",
				existing.Height, existing.Round, existing.Step, bak.Height, bak.Round, bak.Step)
		}
		if cmp == 0 {
			if !bytes.Equal(bak.SignBytes, existing.SignBytes) || !bytes.Equal(bak.Signature, existing.Signature) {
				return fmt.Errorf("refusing equal-HRS (%d,%d,%d) restore with differing signbytes or signature",
					bak.Height, bak.Round, bak.Step)
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("lstat target %q: %w", targetPath, err)
	}

	if minH > 0 && bak.Height < minH {
		return fmt.Errorf("refusing to restore backup state height %d below required --min-height %d", bak.Height, minH)
	}

	if err := writeFileDurable(targetPath, bak.RawBytes); err != nil {
		return fmt.Errorf("write restored state: %w", err)
	}
	fmt.Printf("restore_state_ok target=%s height=%d round=%d step=%d min_height=%d\n",
		targetPath, bak.Height, bak.Round, bak.Step, minH)
	return nil
}

func stateAdvance(targetPath, keyFile, minHeightRaw string) error {
	if minHeightRaw == "" {
		return errors.New("--min-height is required for state advance")
	}
	minH, err := parseCanonicalInt64(minHeightRaw)
	if err != nil {
		return fmt.Errorf("invalid --min-height: %w", err)
	}

	locks, err := lockStateForEdit(keyFile, targetPath)
	if err != nil {
		return err
	}
	defer locks.Close()

	if _, err := os.Lstat(targetPath); err == nil {
		existing, err := parseStateFile(targetPath)
		if err != nil {
			return fmt.Errorf("parse existing target state: %w", err)
		}
		if minH <= existing.Height {
			return fmt.Errorf("refusing to advance-state from existing (%d,%d,%d) to (%d,0,3): target height must be strictly greater than existing height %d",
				existing.Height, existing.Round, existing.Step, minH, existing.Height)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("lstat target %q: %w", targetPath, err)
	}

	payload := fmt.Sprintf("{\n  \"height\": \"%d\",\n  \"round\": 0,\n  \"step\": 3\n}\n", minH)
	if err := writeFileDurable(targetPath, []byte(payload)); err != nil {
		return fmt.Errorf("write advanced state: %w", err)
	}
	fmt.Printf("advance_state_ok target=%s height=%d round=0 step=3\n", targetPath, minH)
	return nil
}

func runStateSubcommand(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: fluentum-remote-signer state <restore|advance> [flags]")
	}
	sub := args[0]
	fs := flag.NewFlagSet("state "+sub, flag.ContinueOnError)
	switch sub {
	case "restore":
		var backupPath, targetPath, keyFile, minHeight string
		fs.StringVar(&backupPath, "backup", "", "path to backup priv_validator_state.json")
		fs.StringVar(&targetPath, "target", "", "path to destination priv_validator_state.json")
		fs.StringVar(&keyFile, "key-file", "", "optional path to priv_validator_key.json to also flock during edit")
		fs.StringVar(&minHeight, "min-height", "", "optional minimum required height (strict canonical base-10 integer)")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if strings.TrimSpace(backupPath) == "" || strings.TrimSpace(targetPath) == "" {
			return errors.New("state restore requires --backup and --target")
		}
		return stateRestore(backupPath, targetPath, keyFile, minHeight)

	case "advance":
		var targetPath, keyFile, minHeight string
		fs.StringVar(&targetPath, "target", "", "path to destination priv_validator_state.json")
		fs.StringVar(&keyFile, "key-file", "", "optional path to priv_validator_key.json to also flock during edit")
		fs.StringVar(&minHeight, "min-height", "", "required target height (strict canonical base-10 integer, strictly greater than existing height)")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if strings.TrimSpace(targetPath) == "" {
			return errors.New("state advance requires --target")
		}
		return stateAdvance(targetPath, keyFile, minHeight)

	default:
		return fmt.Errorf("unknown state subcommand %q (expected restore or advance)", sub)
	}
}
