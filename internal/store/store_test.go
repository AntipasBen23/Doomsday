package store

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustOpen(t *testing.T, path string, keep int) *Log {
	t.Helper()
	l, err := open(path, keep)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func mustAppend(t *testing.T, l *Log, id string) Message {
	t.Helper()
	m, err := l.Append(Message{ID: id, Name: "Ada", Text: "hi"})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestReopenKeepsMessagesAndIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	l := mustOpen(t, path, Keep)
	want := mustAppend(t, l, "a")
	id := l.ID()
	l.Close()

	l = mustOpen(t, path, Keep)
	defer l.Close()
	if l.ID() != id || len(l.Messages()) != 1 || l.Messages()[0] != want {
		t.Fatalf("got %q %v", l.ID(), l.Messages())
	}
}

func TestAppendAfterTornTailSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	l := mustOpen(t, path, Keep)
	mustAppend(t, l, "a")
	l.Close()

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(f, `{"seq":2,"id":"tor`)
	f.Close()

	l = mustOpen(t, path, Keep)
	mustAppend(t, l, "b")
	l.Close()

	l = mustOpen(t, path, Keep)
	defer l.Close()
	if got := l.Messages(); len(got) != 2 || got[1].ID != "b" || got[1].Seq != 2 {
		t.Fatalf("got %v", got)
	}
}

func TestTornHeaderStartsAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(path, []byte(`{"log":"ab`), 0o600); err != nil {
		t.Fatal(err)
	}
	l := mustOpen(t, path, Keep)
	defer l.Close()
	mustAppend(t, l, "a")
}

func TestForeignFileIsLeftAlone(t *testing.T) {
	for _, content := range []string{"shopping list", "shopping list\n"} {
		path := filepath.Join(t.TempDir(), "log")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Open(path); err == nil {
			t.Fatal("expected an error")
		}
		if got, _ := os.ReadFile(path); string(got) != content {
			t.Fatalf("file changed to %q", got)
		}
	}
}

func TestCompactionKeepsSequenceAndIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	l := mustOpen(t, path, 3)
	for i := range 20 {
		mustAppend(t, l, fmt.Sprint(i))
	}
	id := l.ID()
	if l.lines >= 6 {
		t.Fatalf("file was not compacted: %d lines", l.lines)
	}
	l.Close()

	l = mustOpen(t, path, 3)
	defer l.Close()
	if l.ID() != id || l.LastSeq() != 20 {
		t.Fatalf("id %q seq %d", l.ID(), l.LastSeq())
	}
	if got := l.Messages(); len(got) != 3 || got[0].Seq != 18 {
		t.Fatalf("got %v", got)
	}
	if _, ok := l.Seq("0"); ok {
		t.Fatal("expired id is still known")
	}
}

type failingFile struct {
	file
	failWrite, failSync bool
}

func (f *failingFile) Write(p []byte) (int, error) {
	if f.failWrite {
		n, _ := f.file.Write(p[:len(p)/2])
		return n, errors.New("disk full")
	}
	return f.file.Write(p)
}

func (f *failingFile) Sync() error {
	if f.failSync {
		f.failSync = false
		return errors.New("sync failed")
	}
	return f.file.Sync()
}

func TestFailedWriteLeavesACleanLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	l := mustOpen(t, path, Keep)
	ff := &failingFile{file: l.f, failWrite: true}
	l.f = ff
	if _, err := l.Append(Message{ID: "a"}); err == nil {
		t.Fatal("expected an error")
	}
	ff.failWrite = false
	mustAppend(t, l, "b")
	l.Close()

	l = mustOpen(t, path, Keep)
	defer l.Close()
	if got := l.Messages(); len(got) != 1 || got[0].ID != "b" {
		t.Fatalf("got %v", got)
	}
}

func TestFailedSyncStopsWrites(t *testing.T) {
	l := mustOpen(t, filepath.Join(t.TempDir(), "log"), Keep)
	defer l.Close()
	l.f = &failingFile{file: l.f, failSync: true}
	if _, err := l.Append(Message{ID: "a"}); err == nil {
		t.Fatal("expected an error")
	}
	if _, err := l.Append(Message{ID: "b"}); !errors.Is(err, ErrBroken) {
		t.Fatalf("got %v", err)
	}
}

func FuzzOpen(f *testing.F) {
	f.Add([]byte("{\"log\":\"ab\",\"v\":1}\n{\"seq\":1,\"id\":\"a\"}\n{\"se"))
	f.Add([]byte("junk"))
	f.Fuzz(func(t *testing.T, data []byte) {
		path := filepath.Join(t.TempDir(), "log")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		l, err := Open(path)
		if err != nil {
			return
		}
		if l.LastSeq() == ^uint64(0) {
			l.Close()
			return
		}
		m := mustAppend(t, l, "fuzz-probe")
		l.Close()
		l = mustOpen(t, path, Keep)
		defer l.Close()
		if seq, ok := l.Seq("fuzz-probe"); !ok || seq != m.Seq {
			t.Fatal("confirmed message lost after reopening")
		}
	})
}

func TestSecondWriterIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	l := mustOpen(t, path, Keep)
	mustAppend(t, l, "a")
	if second, err := Open(path); err == nil {
		second.Close()
		t.Fatal("a second writer opened the log")
	}
	l.Close()
	mustOpen(t, path, Keep).Close()
}

func TestHostileRecordsAreIgnored(t *testing.T) {
	head := `{"log":"0123456789abcdef0123456789abcdef","v":1}` + "\n"
	path := filepath.Join(t.TempDir(), "log")
	content := head +
		`{"seq":18446744073709551615,"id":"max"}` + "\n" +
		`{"seq":1,"id":"huge","text":"` + strings.Repeat("x", 1<<20) + `"}` + "\n" +
		`{"seq":1,"id":"good"}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	l := mustOpen(t, path, Keep)
	defer l.Close()
	if got := l.Messages(); len(got) != 1 || got[0].ID != "good" {
		t.Fatalf("got %d messages", len(got))
	}
	if m := mustAppend(t, l, "next"); m.Seq != 2 {
		t.Fatalf("seq %d", m.Seq)
	}
}

func TestForgedLogIDIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(path, []byte(`{"log":"a\ndata: x","v":1}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(path); err == nil {
		t.Fatal("expected an error")
	}
}

func TestLastSequenceNumberIsNeverUsed(t *testing.T) {
	l := mustOpen(t, filepath.Join(t.TempDir(), "log"), Keep)
	defer l.Close()
	l.seq = maxSeq - 1
	if _, err := l.Append(Message{ID: "a"}); err == nil {
		t.Fatal("expected an error")
	}
}
