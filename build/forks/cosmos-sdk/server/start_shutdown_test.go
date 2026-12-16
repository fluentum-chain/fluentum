package server

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Shutdown used to call Application.Close from the CometBFT node cleanup
// and again from startApp. Pebble panics on the second database close.
// start.go must contain that call once.
func TestStartClosesApplicationOnce(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	body, err := os.ReadFile(filepath.Join(filepath.Dir(file), "start.go"))
	if err != nil {
		t.Fatal(err)
	}
	n := strings.Count(string(body), "app.Close()")
	if n != 1 {
		t.Fatalf("start.go calls app.Close() %d times; the start path must close the application once", n)
	}
}
