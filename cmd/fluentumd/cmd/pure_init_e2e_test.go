package cmd

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestInitPureConsensusProducesBlocks(t *testing.T) {
	if testing.Short() {
		t.Skip("single-node start is skipped in short mode")
	}
	bin := filepath.Join(t.TempDir(), "fluentumd")
	build := exec.Command("go", "build", "-o", bin, "github.com/fluentum-chain/fluentum/cmd/fluentumd")
	build.Env = os.Environ()
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build fluentumd: %v\n%s", err, out)
	}

	home := t.TempDir()
	rpcPort := freePort(t)
	p2pPort := freePort(t)
	grpcPort := freePort(t)
	pprofPort := freePort(t)

	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command(bin, args...)
		cmd.Env = os.Environ()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}

	run("init", "pure-node", "--chain-id", "fluentum-pure-1", "--home", home, "--consensus-key-algo", "pure_ml_dsa_65")
	run("keys", "add", "val", "--keyring-backend", "test", "--home", home, "--output", "json")
	addrOut, err := exec.Command(bin, "keys", "show", "val", "--address", "--keyring-backend", "test", "--home", home).CombinedOutput()
	if err != nil {
		t.Fatalf("keys show: %v\n%s", err, addrOut)
	}
	addr := string(bytesTrim(addrOut))
	run("genesis", "add-genesis-account", addr, "2000000000000uflumx", "--home", home)
	run("genesis", "gentx", "val", "1000000000000uflumx", "--chain-id", "fluentum-pure-1", "--keyring-backend", "test", "--home", home)
	run("genesis", "collect-gentxs", "--home", home)

	rewriteListen(t, home, rpcPort, p2pPort, grpcPort, pprofPort)

	keyPath := filepath.Join(home, "config", "priv_validator_key.json")
	raw, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if !containsAll(string(raw), "pure_ml_dsa_65") && !containsAll(string(raw), "PrivKeyPureMlDsa65") {
		t.Fatalf("priv validator key is not pure: %s", raw)
	}

	logPath := filepath.Join(home, "node.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	node := exec.Command(bin, "start", "--home", home, "--minimum-gas-prices", "0uflumx")
	node.Stdout = logFile
	node.Stderr = logFile
	if err := node.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = node.Process.Signal(os.Interrupt)
		_, _ = node.Process.Wait()
	}()

	deadline := time.Now().Add(90 * time.Second)
	var height int
	for time.Now().Before(deadline) {
		height = rpcHeight(rpcPort)
		if height >= 2 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if height < 2 {
		logBytes, _ := os.ReadFile(logPath)
		t.Fatalf("node did not produce blocks, height=%d\n%s", height, tail(logBytes, 3000))
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func rewriteListen(t *testing.T, home string, rpc, p2p, grpc, pprof int) {
	t.Helper()
	cfg := filepath.Join(home, "config", "config.toml")
	text, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s := string(text)
	s = replaceOnce(s, `laddr = "tcp://127.0.0.1:26657"`, fmt.Sprintf(`laddr = "tcp://127.0.0.1:%d"`, rpc))
	s = replaceOnce(s, `laddr = "tcp://127.0.0.1:26656"`, fmt.Sprintf(`laddr = "tcp://127.0.0.1:%d"`, p2p))
	s = replaceOnce(s, `proxy_app = "tcp://127.0.0.1:26658"`, fmt.Sprintf(`proxy_app = "tcp://127.0.0.1:%d"`, freePort(t)))
	s = replaceOnce(s, `pprof_laddr = "127.0.0.1:6060"`, fmt.Sprintf(`pprof_laddr = "127.0.0.1:%d"`, pprof))
	s = replaceOnce(s, `timeout_commit = "5s"`, `timeout_commit = "200ms"`)
	if err := os.WriteFile(cfg, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(home, "config", "app.toml")
	atext, err := os.ReadFile(app)
	if err != nil {
		t.Fatal(err)
	}
	as := string(atext)
	as = replaceOnce(as, `address = "127.0.0.1:9090"`, fmt.Sprintf(`address = "127.0.0.1:%d"`, grpc))
	as = replaceOnce(as, `address = "localhost:9090"`, fmt.Sprintf(`address = "127.0.0.1:%d"`, grpc))
	if err := os.WriteFile(app, []byte(as), 0o600); err != nil {
		t.Fatal(err)
	}
}

func rpcHeight(port int) int {
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/status", port))
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	var body struct {
		Result struct {
			SyncInfo struct {
				LatestBlockHeight string `json:"latest_block_height"`
			} `json:"sync_info"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return 0
	}
	var h int
	fmt.Sscanf(body.Result.SyncInfo.LatestBlockHeight, "%d", &h)
	return h
}

func replaceOnce(s, old, new string) string {
	if i := indexOf(s, old); i >= 0 {
		return s[:i] + new + s[i+len(old):]
	}
	return s
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func containsAll(s, sub string) bool { return indexOf(s, sub) >= 0 }

func bytesTrim(b []byte) []byte {
	i, j := 0, len(b)
	for i < j && (b[i] == ' ' || b[i] == '\n' || b[i] == '\r' || b[i] == '\t') {
		i++
	}
	for j > i && (b[j-1] == ' ' || b[j-1] == '\n' || b[j-1] == '\r' || b[j-1] == '\t') {
		j--
	}
	return b[i:j]
}

func tail(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[len(b)-n:])
}
