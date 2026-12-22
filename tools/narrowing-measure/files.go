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
	info, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	file, err := os.Open(name)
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

// git runs one read-only Git command in dir: no hooks, no replacement objects
// and no prompt can change or hold up what it reads.
func git(ctx context.Context, dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "git", append([]string{"-c", "core.hooksPath=/dev/null", "-C", dir}, args...)...)
	command.Env = append(os.Environ(), "GIT_NO_REPLACE_OBJECTS=1", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	command.WaitDelay = 5 * time.Second
	var stderr bytes.Buffer
	command.Stderr = &stderr
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %v: %s", args[0], err, bytes.TrimSpace(stderr.Bytes()))
	}
	return output, nil
}

// fullHistory refuses a shallow clone, whose missing history would shorten a
// PR list or hide an earlier version of a frozen file.
func fullHistory(ctx context.Context, dir string) error {
	shallow, err := git(ctx, dir, "rev-parse", "--is-shallow-repository")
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
	head, err := git(ctx, filepath.Dir(name), "show", "HEAD:./"+filepath.Base(name))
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
	return os.WriteFile(out, data, 0o600)
}
