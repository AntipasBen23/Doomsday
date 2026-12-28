package main

import (
	"bufio"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestKilledProgramKeepsConfirmedMessages kills the real binary at random
// moments and checks that every message it confirmed is still there.
func TestKilledProgramKeepsConfirmedMessages(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and kills the program")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "doomsday")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	free, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := free.Addr().(*net.TCPAddr).Port
	free.Close()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	client := &http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}}

	start := func() *exec.Cmd {
		cmd := exec.Command(bin, "-host", "127.0.0.1", "-port", fmt.Sprint(port), "-data", filepath.Join(dir, "log"))
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { cmd.Process.Kill() })
		for range 200 {
			if res, err := client.Get(base + "/"); err == nil {
				res.Body.Close()
				return cmd
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("program did not start")
		return nil
	}

	var confirmed []string
	sent := 0
	for range 8 {
		cmd := start()
		killed := make(chan struct{})
		time.AfterFunc(time.Duration(rand.IntN(100))*time.Millisecond, func() {
			cmd.Process.Kill()
			cmd.Wait()
			close(killed)
		})
		for range 20 { // the rate limit per restart
			sent++
			id := fmt.Sprintf("%032x", sent)
			res, err := client.Post(base+"/messages", "application/json",
				strings.NewReader(`{"id":"`+id+`","name":"Ada","text":"hi"}`))
			if err != nil {
				break
			}
			if res.StatusCode == http.StatusOK {
				confirmed = append(confirmed, id)
			}
			io.Copy(io.Discard, res.Body)
			res.Body.Close()
		}
		<-killed
	}

	start()
	stream := &http.Client{Timeout: 3 * time.Second}
	res, err := stream.Get(base + "/events")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	missing := map[string]bool{}
	for _, id := range confirmed {
		missing[id] = true
	}
	lines := bufio.NewScanner(res.Body)
	for len(missing) > 0 && lines.Scan() {
		if _, rest, ok := strings.Cut(lines.Text(), `"id":"`); ok {
			delete(missing, rest[:32])
		}
	}
	t.Logf("%d messages confirmed", len(confirmed))
	if len(missing) > 0 {
		t.Fatalf("%d confirmed messages were lost", len(missing))
	}
}
