package slot

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func claim(t *testing.T, base, want string) *Slot {
	t.Helper()
	s, err := Claim(base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Release)
	if got := filepath.Base(s.Dir); got != want {
		t.Fatalf("got slot %s, want %s", got, want)
	}
	return s
}

func TestClaimsLowestFreeSlot(t *testing.T) {
	base := t.TempDir()
	first := claim(t, base, "0")
	second := claim(t, base, "1")
	claim(t, base, "2")
	first.Release()
	claim(t, base, "0")
	second.Release()
	claim(t, base, "1")
	claim(t, base, "3")
}

func TestCrashFreesSlot(t *testing.T) {
	if base := os.Getenv("ARII_SLOT_TEST"); base != "" {
		s, err := Claim(base)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Println(filepath.Base(s.Dir))
		select {}
	}

	base := t.TempDir()
	cmd := exec.Command(os.Args[0], "-test.run=^TestCrashFreesSlot$")
	cmd.Env = append(os.Environ(), "ARII_SLOT_TEST="+base)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	killed := false
	kill := func() {
		if !killed {
			killed = true
			cmd.Process.Kill()
			cmd.Wait()
		}
	}
	t.Cleanup(kill)
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || line != "0\n" {
		t.Fatalf("the other process claimed %q, %v", line, err)
	}
	claim(t, base, "1")
	kill()
	claim(t, base, "0")
}
