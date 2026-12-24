// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// maxInputBytes bounds every JSON file a person hands the tool.
const maxInputBytes = 16 << 20

// maxLogBytes bounds the history of a repository or directory.
const maxLogBytes = 64 << 20

// errGitOutputTooLarge refuses Git output over the caller's bound.
var errGitOutputTooLarge = errors.New("the output is larger than its bound")

var (
	hexSHA1   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	hexSHA256 = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// refusal is a typed refusal: nothing was measured.
type refusal struct{ Code, Detail string }

func (r *refusal) Error() string { return r.Code + ": " + r.Detail }

func refuse(code, format string, args ...any) error {
	return &refusal{Code: code, Detail: fmt.Sprintf(format, args...)}
}

func refusalCode(err error) string {
	var r *refusal
	if errors.As(err, &r) {
		return r.Code
	}
	return ""
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// readInput reads one regular file of at most maxInputBytes.
func readInput(name string) ([]byte, error) {
	info, err := os.Stat(name) //nolint:gosec // G703: the caller's own input path, only read
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	file, err := os.Open(name) //nolint:gosec // G304: an input file the operator names, regular and read within maxInputBytes
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxInputBytes+1))
	if err == nil && len(data) > maxInputBytes {
		err = fmt.Errorf("%s exceeds %d bytes", name, maxInputBytes)
	}
	return data, err
}

// decodeStrict refuses unknown members and trailing data.
func decodeStrict(data []byte, v any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(v); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("trailing data")
	}
	return nil
}

// boundedOutput keeps the first limit bytes written to it.
type boundedOutput struct {
	kept  bytes.Buffer
	limit int
	over  bool
}

func (o *boundedOutput) Write(data []byte) (int, error) {
	room := min(len(data), o.limit-o.kept.Len())
	o.over = o.over || room < len(data)
	_, _ = o.kept.Write(data[:room])
	return len(data), nil
}

// git runs one read-only Git command in dir and returns at most limit bytes:
// no hooks, no replacement objects and no prompt can change or hold up what it
// reads, and a path argument is a name, never a pattern.
func git(ctx context.Context, dir string, limit int, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "git", append([]string{"--literal-pathspecs", "-c", "core.hooksPath=/dev/null", "-C", dir}, args...)...) //nolint:gosec // G204: a fixed git program without a shell; every path argument follows --literal-pathspecs
	command.Env = append(os.Environ(), "GIT_NO_REPLACE_OBJECTS=1", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	command.WaitDelay = 5 * time.Second
	stdout, stderr := boundedOutput{limit: limit}, boundedOutput{limit: 64 << 10}
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		return nil, fmt.Errorf("git %s: %v: %s", args[0], err, bytes.TrimSpace(stderr.kept.Bytes()))
	}
	if stdout.over {
		return nil, fmt.Errorf("git %s: %w: %d bytes", args[0], errGitOutputTooLarge, limit)
	}
	return stdout.kept.Bytes(), nil
}

// fullHistory refuses a shallow clone, whose missing history would shorten a
// PR list or hide an earlier version of a frozen file.
func fullHistory(ctx context.Context, dir string) error {
	shallow, err := git(ctx, dir, maxInputBytes, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(shallow)) != "false" {
		return refuse("history-shallow", "%s is a shallow clone; its history cannot be read whole", dir)
	}
	return nil
}

// committed refuses a file whose bytes differ from the ones HEAD holds.
func committed(ctx context.Context, name string, data []byte) error {
	head, err := git(ctx, filepath.Dir(name), maxInputBytes, "show", "HEAD:./"+filepath.Base(name))
	if err != nil {
		return refuse("file-not-committed", "%s: %v", name, err)
	}
	if !bytes.Equal(head, data) {
		return refuse("file-not-committed", "%s differs from the version HEAD holds", name)
	}
	return nil
}

// writeReport writes v as indented JSON to out, or to w when out is empty.
func writeReport(w io.Writer, out string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if out == "" {
		_, err = w.Write(data)
		return err
	}
	return os.WriteFile(out, data, 0o600) //nolint:gosec // G703: the caller's own --out path
}
