// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Reasons that the miss proof does not stand.
const (
	reasonMiss             = "confirmed-miss"
	reasonProofMissing     = "fault-proof-missing"
	reasonProofRefused     = "fault-proof-refused"
	reasonProofNotZeroMiss = "fault-proof-not-zero-miss"
	reasonProofOther       = "fault-proof-other-repository"
	reasonProofUnbound     = "fault-proof-build-unbound"
	reasonProofStale       = "fault-proof-build-stale"

	proofZeroMiss = "ZERO_MISS"
	proofMiss     = "MISS"
)

// proofFiles are the inputs of `fault-harness verdict`. The verdict is always
// recomputed from them; a verdict document is not an accepted input.
type proofFiles struct {
	Binary, Preregistration, Hash, Set, Seal, Results, Record string
}

// faultProof is the recomputed FIH-V1 verdict.
type faultProof struct {
	Status string `json:"status"`
	// Reason is set when the proof does not stand.
	Reason                string   `json:"reason,omitempty"`
	Detail                string   `json:"detail,omitempty"`
	PreregistrationSHA256 string   `json:"preregistrationSha256,omitempty"`
	FaultSetSHA256        string   `json:"faultSetSha256,omitempty"`
	Granularity           string   `json:"granularity,omitempty"`
	Misses                []string `json:"misses"`
	// ExcludedTests of SuiteTests is the baseline with the largest share of
	// quarantined and unrunnable tests (NMS-V1-006).
	ExcludedTests int `json:"excludedTests"`
	SuiteTests    int `json:"suiteTests"`
}

// recomputeProof runs `fault-harness verdict` on the files and binds its
// verdict to the bar's runner and repository and to the measured commit.
func recomputeProof(ctx context.Context, files proofFiles, entry barRunner, commit string) faultProof {
	proof := faultProof{Status: statusNotRun, Misses: []string{}}
	broken := func(reason, detail string) faultProof {
		proof.Reason, proof.Detail = reason, detail
		return proof
	}
	for _, name := range []string{files.Preregistration, files.Hash, files.Set, files.Seal, files.Results, files.Record} {
		if name == "" {
			return broken(reasonProofMissing, "the six fault-proof files are not all named")
		}
		if info, err := os.Stat(name); err != nil || !info.Mode().IsRegular() {
			return broken(reasonProofMissing, name+" is not a readable file")
		}
	}
	dir, err := os.MkdirTemp("", "narrowing-measure-")
	if err != nil {
		return broken(reasonProofRefused, err.Error())
	}
	defer os.RemoveAll(dir)
	out := filepath.Join(dir, "verdict.json")
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, files.Binary, "verdict", "--preregistration", files.Preregistration, "--hash", files.Hash, //nolint:gosec // G204: the harness and its input files are the ones the operator names, started without a shell
		"--set", files.Set, "--seal", files.Seal, "--results", files.Results, "--record", files.Record, "--out", out)
	command.WaitDelay = 5 * time.Second
	printed, runErr := command.CombinedOutput()
	// Exit 1 is also the answer of a verdict that is not zero-miss, so the
	// written verdict decides, not the exit code.
	var exit *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exit) {
		return broken(reasonProofRefused, runErr.Error())
	}
	data, err := readInput(out)
	if err != nil {
		line, _, _ := strings.Cut(string(bytes.TrimSpace(printed)), "\n")
		return broken(reasonProofRefused, "fault-harness verdict: "+line)
	}
	type section struct {
		Misses []struct {
			Case  string `json:"case"`
			Fault string `json:"fault"`
			Test  string `json:"test"`
		} `json:"misses"`
	}
	var verdict struct {
		Profile, Runner, Status, Granularity string
		PreregistrationSHA256                string `json:"preregistrationSha256"`
		FaultSetSHA256                       string `json:"faultSetSha256"`
		Reasons                              []string
		Code, NonCode                        section
		Baselines                            []struct {
			Suite                   int
			Quarantined, Unrunnable []string
		}
	}
	if err := json.Unmarshal(data, &verdict); err != nil || verdict.Profile != "fault-harness-verdict/1" {
		return broken(reasonProofRefused, "fault-harness wrote no fault-harness-verdict/1")
	}
	proof.Status, proof.Granularity = verdict.Status, verdict.Granularity
	proof.PreregistrationSHA256, proof.FaultSetSHA256 = verdict.PreregistrationSHA256, verdict.FaultSetSHA256
	for _, part := range []section{verdict.Code, verdict.NonCode} {
		for _, miss := range part.Misses {
			proof.Misses = append(proof.Misses, miss.Case+" "+miss.Fault+" "+miss.Test)
		}
	}
	for _, baseline := range verdict.Baselines {
		excluded := len(baseline.Quarantined) + len(baseline.Unrunnable)
		if proof.SuiteTests == 0 || excluded*proof.SuiteTests > proof.ExcludedTests*baseline.Suite {
			proof.ExcludedTests, proof.SuiteTests = excluded, baseline.Suite
		}
	}
	prereg, err := readInput(files.Preregistration)
	var pinned struct {
		Repository struct{ SHA string }
	}
	if err != nil || json.Unmarshal(prereg, &pinned) != nil || digest(prereg) != verdict.PreregistrationSHA256 {
		return broken(reasonProofRefused, "the pre-registration is not the one the verdict used")
	}
	if verdict.Runner != entry.Runner || pinned.Repository.SHA != entry.PinSHA {
		return broken(reasonProofOther, "the proof is for "+verdict.Runner+" at "+pinned.Repository.SHA)
	}
	if proof.Status == proofMiss || len(proof.Misses) != 0 {
		return broken(reasonMiss, strings.Join(verdict.Reasons, "; "))
	}
	if proof.Status != proofZeroMiss {
		return broken(reasonProofNotZeroMiss, proof.Status+": "+strings.Join(verdict.Reasons, "; "))
	}
	// A proof taken with another Corvint build says nothing about this one.
	record, err := readInput(files.Record)
	var build struct {
		CorvintCommit string `json:"corvintCommit"`
	}
	switch {
	case err != nil || json.Unmarshal(record, &build) != nil || build.CorvintCommit == "":
		return broken(reasonProofUnbound, "the run record does not name the Corvint commit that computed the plans")
	case build.CorvintCommit != commit:
		return broken(reasonProofStale, "the plans were computed by "+build.CorvintCommit)
	}
	return proof
}
