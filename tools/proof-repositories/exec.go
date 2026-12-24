// SPDX-License-Identifier: Apache-2.0
package main

// The process and strict-JSON plumbing below follows tools/fault-harness, so
// both release-evidence tools contain, neutralise and bound Git the same way.

import (
	"bytes"
	"cmp"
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
	"reflect"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Beamfall/corvint/internal/groupreap"
)

const (
	outputLimit = 32 << 20
	fileLimit   = 8 << 20
	// A shallow fetch of the largest proof repository is hundreds of megabytes.
	gitTimeout = 15 * time.Minute
)

var (
	hexSHA1   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	hexSHA256 = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// refusal is a named, expected "no": the input was read and does not qualify.
type refusal struct{ Code, Detail string }

func (r *refusal) Error() string { return r.Code + ": " + r.Detail }

func refuse(code, format string, args ...any) error {
	return &refusal{Code: code, Detail: fmt.Sprintf(format, args...)}
}

// capture is a bounded synchronized sink shared by stdout and stderr.
type capture struct {
	mu       sync.Mutex
	body     []byte
	overflow bool
}

func (b *capture) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	if space := outputLimit - len(b.body); n > space {
		b.overflow = true
		p = p[:space]
	}
	b.body = append(b.body, p...)
	return n, nil
}

// gitRaw runs Git in root with no ambient configuration, hooks or prompts. A
// timeout, an unproved cleanup or an output overflow is an error.
func gitRaw(ctx context.Context, root string, args ...string) ([]byte, error) {
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, gitTimeout)
	defer cancel()
	argv := append([]string{
		"-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false",
		"-c", "user.name=Proof Repositories", "-c", "user.email=proof-repositories@invalid",
		// Git prints this hint for any graft file, also for the empty one below.
		"-c", "advice.graftFileDeprecated=false",
	}, args...)
	c := exec.Command("git", argv...) //nolint:gosec // G204: a fixed git program without a shell, hooks, prompts or ambient GIT_ variables
	c.Dir = root
	// An ambient Git pointer must not redirect an operation to another index.
	for _, v := range os.Environ() {
		if key, _, _ := strings.Cut(v, "="); !strings.HasPrefix(key, "GIT_") && key != "LC_ALL" {
			c.Env = append(c.Env, v)
		}
	}
	c.Env = append(c.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_TERMINAL_PROMPT=0", "LC_ALL=C",
		// A local replace ref or graft must not change the history that is read.
		"GIT_NO_REPLACE_OBJECTS=1", "GIT_GRAFT_FILE="+os.DevNull)
	var out capture
	c.Stdout, c.Stderr = &out, &out
	c.WaitDelay = 5 * time.Second
	owner, err := groupreap.Start(c)
	if err != nil {
		return nil, err
	}
	select {
	case <-owner.Exited():
	case <-ctx.Done():
		owner.Stop()
	}
	retirement, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	result := owner.Finish(retirement.Done())
	err = result.WaitErr
	switch {
	case result.State != groupreap.Released:
		err = fmt.Errorf("process cleanup unproved: state %s: %v", result.State, result.Err)
	case parent.Err() != nil:
		err = parent.Err()
	case ctx.Err() != nil:
		err = fmt.Errorf("timed out after %s", gitTimeout)
	case out.overflow:
		err = errors.New("output exceeded 32 MiB")
	}
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], err, bytes.TrimSpace(out.body[:min(len(out.body), 2000)]))
	}
	return out.body, nil
}

func git(ctx context.Context, root string, args ...string) (string, error) {
	out, err := gitRaw(ctx, root, args...)
	return strings.TrimSpace(string(out)), err
}

func sha(body []byte) string { h := sha256.Sum256(body); return hex.EncodeToString(h[:]) }

func boundedRead(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // G304: a record file the operator names, read within a byte limit
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return boundedReadAll(f, path)
}

func boundedReadAll(r io.Reader, name string) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, fileLimit+1))
	if len(b) > fileLimit {
		return nil, fmt.Errorf("%s: input too large", name)
	}
	return b, err
}

// decodeStrict decodes exactly one JSON value with no unknown fields.
func decodeStrict(body []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		return errors.New("trailing data")
	}
	return nil
}

// readStrict reads one strict JSON file and returns its bytes.
func readStrict(path string, v any) ([]byte, error) {
	body, err := boundedRead(path)
	if err != nil {
		return nil, err
	}
	if err := decodeStrict(body, v); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return body, nil
}

// readEvidence reads a strict JSON file that must state every field.
func readEvidence(path string, v any) error {
	body, err := readStrict(path, v)
	if err != nil {
		return err
	}
	return requireFields(path, body, v)
}

// requireFields refuses JSON that leaves out a field of v or sets it to null.
// Go decodes both to the zero value, so an absent list of missed tests would
// read as "none missed". Only fields tagged omitempty may be absent.
func requireFields(name string, body []byte, v any) error {
	var raw any
	if err := json.Unmarshal(body, &raw); err != nil {
		return err
	}
	if at := absentField(raw, reflect.TypeOf(v).Elem(), ""); at != "" {
		return refuse("evidence-missing", "%s: %s is absent or null", name, at)
	}
	return nil
}

// absentField returns the path of the first field that raw does not state.
func absentField(raw any, t reflect.Type, at string) string {
	if raw == nil {
		return cmp.Or(at, "the document")
	}
	switch t.Kind() {
	case reflect.Pointer:
		return absentField(raw, t.Elem(), at)
	case reflect.Slice:
		items, _ := raw.([]any)
		for i, item := range items {
			if missing := absentField(item, t.Elem(), fmt.Sprintf("%s[%d]", at, i)); missing != "" {
				return missing
			}
		}
	case reflect.Struct:
		object, _ := raw.(map[string]any)
		for i := range t.NumField() {
			f := t.Field(i)
			if f.Anonymous {
				if missing := absentField(raw, f.Type, at); missing != "" {
					return missing
				}
				continue
			}
			key, options, _ := strings.Cut(f.Tag.Get("json"), ",")
			value := object[key]
			if value == nil && options == "omitempty" {
				continue
			}
			if missing := absentField(value, f.Type, strings.TrimPrefix(at+"."+key, ".")); missing != "" {
				return missing
			}
		}
	}
	return ""
}

func hashPath(path string) string { return path + ".sha256" }

// reader returns a file's bytes, from disk or from a commit.
type reader func(path string) ([]byte, error)

// readHashFile reads the digest of a file in sha256sum format.
func readHashFile(read reader, path string) (string, error) {
	body, err := read(path)
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(body))
	if len(fields) == 0 || !hexSHA256.MatchString(fields[0]) {
		return "", fmt.Errorf("%s holds no SHA-256 digest", path)
	}
	return fields[0], nil
}

// writeHashFile writes path's digest beside it, in sha256sum format.
func writeHashFile(path string) error {
	body, err := boundedRead(path)
	if err != nil {
		return err
	}
	return os.WriteFile(hashPath(path), []byte(sha(body)+"  "+filepath.Base(path)+"\n"), 0o644) //nolint:gosec // G306: a public digest committed beside its record
}

// readHashed reads a strict JSON file that a committed hash file must match.
func readHashed(path, unhashed, mismatch string, v any) ([]byte, error) {
	return readHashedFrom(boundedRead, path, unhashed, mismatch, v)
}

func readHashedFrom(read reader, path, unhashed, mismatch string, v any) ([]byte, error) {
	want, err := readHashFile(read, hashPath(path))
	if err != nil {
		return nil, refuse(unhashed, "%v", err)
	}
	body, err := read(path)
	if err != nil {
		return nil, err
	}
	if got := sha(body); got != want {
		return nil, refuse(mismatch, "%s is %s, its hash file says %s", path, got, want)
	}
	if err := decodeStrict(body, v); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return body, nil
}

// createJSON writes v to a file that must not exist yet.
func createJSON(path, existsCode string, v any) error {
	body, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) //nolint:gosec // G304: a new public record at the path the operator names; O_EXCL never overwrites
	if errors.Is(err, os.ErrExist) {
		return refuse(existsCode, "%s exists", path)
	}
	if err != nil {
		return err
	}
	_, err = f.Write(append(body, '\n'))
	return errors.Join(err, f.Close())
}
