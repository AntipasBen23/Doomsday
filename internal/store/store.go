// Package store keeps messages in an append only log with one JSON record per line.
//
// A Log is not safe for concurrent use. The chat room serialises access.
package store

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Keep is the number of messages retained.
const Keep = 5000

const (
	formatVersion = 1
	maxLine       = 64 << 10 // far above the largest record we write
	maxSeq        = 1 << 53  // the largest integer a browser holds exactly
)

// Message is one confirmed chat message.
type Message struct {
	Seq  uint64 `json:"seq"`
	ID   string `json:"id"`
	Name string `json:"name"`
	Text string `json:"text"`
	At   int64  `json:"at"`
}

type header struct {
	Log string `json:"log"`
	V   int    `json:"v"`
}

// ErrBroken reports that the state on disk is unknown, so writes are refused.
var ErrBroken = errors.New("the log could not be saved safely; restart Doomsday")

type file interface {
	io.Writer
	io.Seeker
	Sync() error
	Truncate(int64) error
	Close() error
}

// Log is an open message log.
type Log struct {
	path   string
	f      file
	held   io.Closer // keeps other processes off the log
	id     string
	size   int64 // bytes of complete records on disk
	lines  int   // message lines on disk
	seq    uint64
	keep   int
	msgs   []Message
	byID   map[string]uint64
	broken bool
}

// Open loads the log at path, creating it if needed, and removes any torn tail.
func Open(path string) (*Log, error) { return open(path, Keep) }

func open(path string, keep int) (_ *Log, err error) {
	// Two writers would overwrite each other, so lock before touching anything.
	held, err := lock(path + ".lock")
	if err != nil {
		return nil, fmt.Errorf("%s is already in use; is Doomsday already running? (%w)", path, err)
	}
	defer func() {
		if err != nil {
			held.Close()
		}
	}()
	// A leftover temporary file means compaction stopped before the rename.
	if err := os.Remove(path + ".tmp"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	l := &Log{path: path, f: f, held: held, keep: keep, byID: map[string]uint64{}}
	if err := l.load(f); err != nil {
		f.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return l, nil
}

func (l *Log) load(f *os.File) error {
	r := bufio.NewReaderSize(f, maxLine)
	for first := true; ; {
		line, n, err := readLine(r)
		if err == io.EOF {
			break // anything left in line is torn and was never confirmed
		}
		if err != nil {
			return err
		}
		l.size += n
		if first {
			var h header
			if json.Unmarshal(line, &h) != nil || !validID(h.Log) {
				return errors.New("not a Doomsday log; move the file aside to start a new one")
			}
			if h.V != formatVersion {
				return fmt.Errorf("log format %d is not supported by this version", h.V)
			}
			l.id, first = h.Log, false
			continue
		}
		l.lines++
		var m Message
		if json.Unmarshal(bytes.TrimSpace(line), &m) != nil || m.ID == "" || m.Seq <= l.seq || m.Seq >= maxSeq {
			continue // damaged record; leave it in place
		}
		l.add(m)
	}

	end, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	// Refuse to truncate a file that has content but no header of ours.
	if l.id == "" && end > 0 {
		head := make([]byte, min(end, 8))
		if _, err := f.ReadAt(head, 0); err != nil {
			return err
		}
		if !bytes.HasPrefix([]byte(`{"log":"`), head) {
			return errors.New("not a Doomsday log; move the file aside to start a new one")
		}
	}
	if end != l.size {
		if err := f.Truncate(l.size); err != nil {
			return err
		}
		if err := f.Sync(); err != nil {
			return err
		}
	}
	if _, err := f.Seek(l.size, io.SeekStart); err != nil {
		return err
	}
	if l.id == "" {
		return l.create()
	}
	return nil
}

// readLine returns the next line and its length on disk. A line too long to be
// ours is consumed but returned empty, so it is skipped without being held.
func readLine(r *bufio.Reader) (line []byte, n int64, err error) {
	long := false
	for {
		chunk, err := r.ReadSlice('\n')
		n += int64(len(chunk))
		if err == bufio.ErrBufferFull {
			long = true
			continue
		}
		if long {
			chunk = nil
		}
		return chunk, n, err
	}
}

func validID(id string) bool {
	return len(id) == 32 && strings.Trim(id, "0123456789abcdef") == ""
}

func (l *Log) create() error {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	l.id = hex.EncodeToString(b)
	if err := l.write(header{Log: l.id, V: formatVersion}); err != nil {
		return err
	}
	return syncDir(filepath.Dir(l.path))
}

// ID identifies this log across restarts.
func (l *Log) ID() string { return l.id }

// Seq returns the sequence number for a message ID, if it is retained.
func (l *Log) Seq(id string) (uint64, bool) {
	seq, ok := l.byID[id]
	return seq, ok
}

// LastSeq is the highest sequence number assigned.
func (l *Log) LastSeq() uint64 { return l.seq }

// Messages returns retained messages, oldest first. The caller must not modify it.
func (l *Log) Messages() []Message { return l.msgs }

// Append assigns the next sequence number and returns once the message is synced.
func (l *Log) Append(m Message) (Message, error) {
	if l.broken {
		return Message{}, ErrBroken
	}
	m.Seq = l.seq + 1
	if m.Seq >= maxSeq {
		return Message{}, errors.New("the log has no sequence numbers left; start a new one")
	}
	if err := l.write(m); err != nil {
		return Message{}, err
	}
	l.lines++
	l.add(m)
	if l.lines >= 2*l.keep {
		// The message is already durable, so a failed compaction is not its failure.
		// A failure that leaves the log unusable is recorded in l.broken.
		_ = l.compact()
	}
	return m, nil
}

// Close releases the file.
func (l *Log) Close() error { return errors.Join(l.f.Close(), l.held.Close()) }

func (l *Log) add(m Message) {
	l.seq = m.Seq
	l.msgs = append(l.msgs, m)
	l.byID[m.ID] = m.Seq
	if len(l.msgs) > l.keep {
		delete(l.byID, l.msgs[0].ID)
		l.msgs = l.msgs[1:]
	}
}

func (l *Log) write(v any) error {
	line, err := encode(v)
	if err != nil {
		return err
	}
	if _, err := l.f.Write(line); err != nil {
		l.rollback()
		return err
	}
	if err := l.f.Sync(); err != nil {
		// After a failed sync the kernel may have dropped the data.
		l.rollback()
		l.broken = true
		return err
	}
	l.size += int64(len(line))
	return nil
}

// rollback removes a partial record so the next append starts on a clean line.
func (l *Log) rollback() {
	if l.f.Truncate(l.size) != nil {
		l.broken = true
		return
	}
	if _, err := l.f.Seek(l.size, io.SeekStart); err != nil {
		l.broken = true
		return
	}
	if l.f.Sync() != nil {
		l.broken = true
	}
}

func encode(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// compact rewrites the log with only the retained messages.
func (l *Log) compact() error {
	var buf bytes.Buffer
	line, err := encode(header{Log: l.id, V: formatVersion})
	if err != nil {
		return err
	}
	buf.Write(line)
	for _, m := range l.msgs {
		if line, err = encode(m); err != nil {
			return err
		}
		buf.Write(line)
	}

	tmp := l.path + ".tmp"
	if err := writeSynced(tmp, buf.Bytes()); err != nil {
		os.Remove(tmp)
		return err
	}
	// Windows cannot rename over an open file.
	if err := l.f.Close(); err != nil {
		l.broken = true
		return err
	}
	renameErr := replace(tmp, l.path)
	f, err := os.OpenFile(l.path, os.O_RDWR, 0o600)
	if err != nil {
		l.broken = true
		return err
	}
	l.f = f
	if renameErr == nil {
		l.size, l.lines = int64(buf.Len()), len(l.msgs)
		if err := syncDir(filepath.Dir(l.path)); err != nil {
			l.broken = true
			return err
		}
	} else {
		os.Remove(tmp)
	}
	if _, err := f.Seek(l.size, io.SeekStart); err != nil {
		l.broken = true
		return err
	}
	return renameErr
}

func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// syncDir makes a new or renamed directory entry durable. Windows has no equivalent.
func syncDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}
