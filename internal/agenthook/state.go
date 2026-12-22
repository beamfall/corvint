// SPDX-License-Identifier: Apache-2.0

package agenthook

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/Beamfall/corvint/internal/secretscreen"
)

// The bounds of one session's state (AGT-V1-022).
const (
	StateLifetime = 24 * time.Hour

	maxStatePaths     = 4096
	maxStatePathBytes = 1024
	maxStateBytes     = 1 << 20
	// stateReserveBytes is room past maxStateBytes that only nudge and
	// incomplete records use, so a full path list still gets its loop guard.
	stateReserveBytes = 1 << 16
	purgeBatch        = 512
	stateAppendTries  = 4
)

// stateOpened runs between the open and the write of an append. Only tests set it.
var stateOpened func()

const stateSuffix = ".jsonl"

var errStateRefused = errors.New("the session state is not a private regular file in the user cache directory")

// State is what one session remembers: the commit it started at, the paths its
// after-edit hook saw, and the tree states it already reported.
type State struct {
	Exists bool
	Start  string
	Paths  []string
	Nudged []string
	// Incomplete is set when an edited path could not be recorded.
	Incomplete bool
}

// stateRecord is one line of the state file. The file is append-only, so two
// hooks of one session that run at once cannot lose each other's record.
type stateRecord struct {
	Kind   string `json:"kind"`
	At     string `json:"at"`
	Commit string `json:"commit,omitempty"`
	Path   string `json:"path,omitempty"`
	Digest string `json:"digest,omitempty"`
	// ID is random. It tells the hook that wrote a nudge its own record from one
	// that another hook wrote at the same moment.
	ID string `json:"id,omitempty"`
}

// Store is the session state of one working tree.
type Store struct {
	directory string
	root      string
	now       func() time.Time
}

// OpenStore names the state directory under cache for the working tree at root.
// It creates nothing. A cache directory inside the repository is refused, because
// state there would show up in the working tree.
func OpenStore(cache, root string, now func() time.Time) (Store, error) {
	if !filepath.IsAbs(cache) {
		return Store{}, errStateRefused
	}
	if within(resolveExisting(root), resolveExisting(cache)) {
		return Store{}, errStateRefused
	}
	return Store{directory: filepath.Join(cache, "corvint", "agent-sessions"), root: root, now: now}, nil
}

// resolveExisting resolves the symlinks of the deepest existing ancestor of name.
func resolveExisting(name string) string {
	name = filepath.Clean(name)
	rest := ""
	for current := name; ; {
		if resolved, err := filepath.EvalSymlinks(current); err == nil {
			return filepath.Join(resolved, rest)
		}
		parent := filepath.Dir(current)
		if parent == current {
			return name
		}
		rest = filepath.Join(filepath.Base(current), rest)
		current = parent
	}
}

func within(root, name string) bool {
	relative, err := filepath.Rel(root, name)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// file is the state file of session. The working tree and the session ID reach
// the name only as digests, so a hostile ID cannot leave the directory.
func (s Store) file(session string) string {
	key := func(text string) string {
		sum := sha256.Sum256([]byte(text))
		return hex.EncodeToString(sum[:16])
	}
	return filepath.Join(s.directory, key(s.root)+"-"+key(session)+stateSuffix)
}

func private(info os.FileInfo) bool {
	return runtime.GOOS == "windows" || info.Mode().Perm()&0o077 == 0
}

// checkDirectory refuses a state directory that is a symlink or that others can
// read. absent reports that it does not exist yet.
func (s Store) checkDirectory() (absent bool, err error) {
	for _, name := range []string{filepath.Dir(s.directory), s.directory} {
		info, err := os.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			return true, nil
		}
		if err != nil {
			return false, err
		}
		if !info.IsDir() || name == s.directory && !private(info) {
			return false, errStateRefused
		}
	}
	return false, nil
}

// open opens the state file of session without following a symlink, or returns
// os.ErrNotExist when there is none or it has expired.
func (s Store) open(session string, flags int) (*os.File, os.FileInfo, error) {
	file, info, err := s.openAny(session, flags)
	if err == nil && s.expired(info) {
		return nil, nil, errors.Join(os.ErrNotExist, file.Close())
	}
	return file, info, err
}

// openAny is open for expired state too.
func (s Store) openAny(session string, flags int) (*os.File, os.FileInfo, error) {
	absent, err := s.checkDirectory()
	if err != nil {
		return nil, nil, err
	}
	if absent {
		return nil, nil, os.ErrNotExist
	}
	name := s.file(session)
	listed, err := os.Lstat(name)
	if err != nil {
		return nil, nil, err
	}
	if !listed.Mode().IsRegular() || !private(listed) {
		return nil, nil, errStateRefused
	}
	file, err := os.OpenFile(name, flags, 0) //nolint:gosec // G304: a digest-named file in the checked private state directory, compared with its Lstat below
	if err != nil {
		return nil, nil, err
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(listed, opened) {
		_ = file.Close()
		return nil, nil, errStateRefused
	}
	return file, opened, nil
}

func (s Store) expired(info os.FileInfo) bool {
	return s.now().Sub(info.ModTime()) > StateLifetime
}

// Load reads the state of session. No state, or expired state, is the zero State.
// A line that cannot be read is skipped: the state is a hint, and what it misses
// the diff against the start commit still shows.
func (s Store) Load(session string) (State, error) {
	state := State{Exists: true}
	started := false
	err := s.records(session, func(record stateRecord) {
		switch record.Kind {
		case "start":
			if !started && (record.Commit == "" || validObjectID(record.Commit)) {
				state.Start, started = record.Commit, true
			}
		case "path":
			if len(state.Paths) < maxStatePaths && storable(record.Path) && !slices.Contains(state.Paths, record.Path) {
				state.Paths = append(state.Paths, record.Path)
			}
		case "nudge":
			state.Nudged = append(state.Nudged, record.Digest)
		case "incomplete":
			state.Incomplete = true
		}
	})
	if errors.Is(err, os.ErrNotExist) {
		return State{}, nil
	}
	if err != nil {
		return State{}, err
	}
	return state, nil
}

// records calls visit for each readable line of the state file of session. A gap longer than
// StateLifetime starts the state over: what is before it had expired when Begin wrote again.
func (s Store) records(session string, visit func(stateRecord)) error {
	file, _, err := s.open(session, os.O_RDONLY)
	if err != nil {
		return err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxStateBytes+stateReserveBytes))
	if err != nil {
		return err
	}
	var live []stateRecord
	var last time.Time
	for line := range bytes.Lines(data) {
		var record stateRecord
		if json.Unmarshal(line, &record) != nil {
			continue
		}
		if at, err := time.Parse(time.RFC3339, record.At); err == nil {
			if !last.IsZero() && at.Sub(last) > StateLifetime {
				live = nil
			}
			last = at
		}
		live = append(live, record)
	}
	for _, record := range live {
		visit(record)
	}
	return nil
}

// Begin gives session a state that starts at commit, which is empty when no
// commit is known. State that is already there is kept, unless fresh asks for a
// new one (a forked session, AGT-V1-022).
//
// Hooks of one session run at once, so the file is created only where there is none, expired
// state is started over by a record after it, and Load takes the first start record. Only two
// cases replace the file: a fork, and expired state with no room left, whose replacement is
// marked incomplete because another hook may have started it over already.
func (s Store) Begin(session, commit string, fresh bool) error {
	if !fresh {
		file, _, err := s.open(session, os.O_RDONLY)
		if err == nil {
			return file.Close()
		}
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	if err := os.MkdirAll(s.directory, 0o700); err != nil {
		return err
	}
	if absent, err := s.checkDirectory(); err != nil || absent {
		return errors.Join(errStateRefused, err)
	}
	start := encodeRecord(stateRecord{Kind: "start", At: s.stamp(), Commit: commit})
	if !fresh {
		file, err := os.OpenFile(s.file(session), os.O_WRONLY|os.O_APPEND|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			var info os.FileInfo
			file, info, err = s.openAny(session, os.O_WRONLY|os.O_APPEND)
			if err == nil && info.Size()+int64(len(start)) > maxStateBytes {
				incomplete := encodeRecord(stateRecord{Kind: "incomplete", At: s.stamp()})
				return errors.Join(file.Close(), s.replace(session, slices.Concat(start, incomplete)))
			}
		}
		if err != nil {
			return err
		}
		_, err = file.Write(start)
		return errors.Join(err, file.Close())
	}
	return s.replace(session, start)
}

// replace puts a state file that holds data in the place of the one session has.
func (s Store) replace(session string, data []byte) error {
	temporary, err := os.CreateTemp(s.directory, "new-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temporary.Name())
	_, err = temporary.Write(data)
	if err = errors.Join(err, temporary.Close()); err != nil {
		return err
	}
	return os.Rename(temporary.Name(), s.file(session))
}

func (s Store) stamp() string { return s.now().UTC().Format(time.RFC3339) }

// encodeRecord starts with a newline as well as ending with one, so a record
// after a torn write is still a line of its own.
func encodeRecord(record stateRecord) []byte {
	encoded, _ := json.Marshal(record)
	return slices.Concat([]byte("\n"), encoded, []byte("\n"))
}

// append writes records in one write. It refuses to grow the file past limit. Records that
// went to a file another hook replaced meanwhile are written again to the new one.
func (s Store) append(session string, limit int64, records ...stateRecord) error {
	var data []byte
	for _, record := range records {
		data = append(data, encodeRecord(record)...)
	}
	for range stateAppendTries {
		file, info, err := s.open(session, os.O_WRONLY|os.O_APPEND)
		if err != nil {
			return err
		}
		if info.Size()+int64(len(data)) > limit {
			_ = file.Close()
			return errors.New("the session state is full")
		}
		if stateOpened != nil {
			stateOpened()
		}
		_, err = file.Write(data)
		if err = errors.Join(err, file.Close()); err != nil {
			return err
		}
		if current, err := os.Lstat(s.file(session)); err == nil && os.SameFile(info, current) {
			return nil
		}
	}
	return errors.New("the session state was replaced during every write")
}

// storable reports whether a path may be kept: bounded, and not shaped like a
// secret (AGT-V1-022).
func storable(path string) bool {
	return path != "" && len(path) <= maxStatePathBytes && !secretscreen.MatchString(path)
}

// Record adds the edited paths. A path that may not or can no longer be kept marks the
// state incomplete instead, so the end-of-turn report does not claim to be exact.
func (s Store) Record(session string, paths []string, incomplete bool) error {
	state, err := s.Load(session)
	if err != nil {
		return err
	}
	if !state.Exists {
		if err := s.Begin(session, "", false); err != nil {
			return err
		}
	}
	var records []stateRecord
	for _, path := range paths {
		switch {
		case slices.Contains(state.Paths, path):
		case len(state.Paths) >= maxStatePaths || !storable(path):
			incomplete = true
		default:
			state.Paths = append(state.Paths, path)
			records = append(records, stateRecord{Kind: "path", At: s.stamp(), Path: path})
		}
	}
	if len(records) != 0 && s.append(session, maxStateBytes, records...) != nil {
		incomplete = true
	}
	if incomplete && !state.Incomplete {
		return s.append(session, maxStateBytes+stateReserveBytes, stateRecord{Kind: "incomplete", At: s.stamp()})
	}
	return nil
}

// Reserve claims the one report of the tree state digest. It is written before the
// report, so a hook that dies between the two stays silent instead of nudging twice.
// When two hooks of one session run at once, for example because the hook is
// registered twice, the first record in the file wins.
func (s Store) Reserve(session, digest string) (bool, error) {
	mine := rand.Text()
	if err := s.append(session, maxStateBytes+stateReserveBytes, stateRecord{Kind: "nudge", At: s.stamp(), Digest: digest, ID: mine}); err != nil {
		return false, err
	}
	won := false
	found := false
	err := s.records(session, func(record stateRecord) {
		if !found && record.Kind == "nudge" && record.Digest == digest {
			found, won = true, record.ID == mine
		}
	})
	return won, err
}

// Purge removes expired state of every session but this one until ctx ends. Another hook of
// this session may be writing to its file, and Begin starts that over. It ignores failures:
// it is housekeeping, not a guarantee.
func (s Store) Purge(ctx context.Context, session string) {
	if absent, err := s.checkDirectory(); err != nil || absent {
		return
	}
	directory, err := os.Open(s.directory)
	if err != nil {
		return
	}
	defer directory.Close()
	own := filepath.Base(s.file(session))
	for ctx.Err() == nil {
		entries, err := directory.ReadDir(purgeBatch)
		for _, entry := range entries {
			name := entry.Name()
			if name == own || !strings.HasSuffix(name, stateSuffix) && !strings.HasSuffix(name, ".tmp") {
				continue
			}
			if info, err := entry.Info(); err == nil && info.Mode().IsRegular() && s.expired(info) {
				_ = os.Remove(filepath.Join(s.directory, name))
			}
		}
		if err != nil {
			return
		}
	}
}

func validObjectID(value string) bool {
	if len(value) != 40 && len(value) != 64 {
		return false
	}
	return strings.Trim(value, "0123456789abcdef") == ""
}
