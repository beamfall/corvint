// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	listProfile = "narrowing-replay-source/0"
	// drawProfile is the held-out draw record of tools/proof-repositories.
	drawProfile = "proof-repositories-draw/1"

	// modeWindow is the 12 months before the pinned commit (NMS-V1-005);
	// modeHeldOut the 50 most recent merged PRs of a drawn repository
	// (NMS-V1-010).
	modeWindow  = "window"
	modeHeldOut = "held-out"

	minimumWindow  = 100
	corvintCount   = 200
	heldOutCount   = 50
	reasonTooSmall = "replay-source-too-small"
)

var (
	squashNumber = regexp.MustCompile(`\(#([1-9][0-9]*)\)$`)
	mergeNumber  = regexp.MustCompile(`^Merge pull request #([1-9][0-9]*)\b`)
)

type pullRequest struct {
	Number   int    `json:"number"`
	BaseSHA  string `json:"baseSha"`
	HeadSHA  string `json:"headSha"`
	MergedAt string `json:"mergedAt"`
}

// replayList is one repository's frozen PR list.
type replayList struct {
	Profile    string `json:"profile"`
	Mode       string `json:"mode"`
	Repository string `json:"repository"`
	PinSHA     string `json:"pinSha"`
	From       string `json:"from,omitempty"`
	To         string `json:"to"`
	// Status is OK, or INVALID with a Reason when too few PRs were found.
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
	// Found is the number of merged PRs before the newest ones were kept.
	Found int `json:"found"`
	// Unnumbered counts first-parent commits in the window that name no PR,
	// so a repository that rebases its PRs shows as one and not as silence.
	Unnumbered   int           `json:"unnumbered"`
	PullRequests []pullRequest `json:"pullRequests"`
}

type listRequest struct {
	Root, Repository, Pin, Mode string
	// Limit keeps the newest Limit PRs; zero keeps all.
	Limit int
}

// buildList reads the merged PRs of the pinned commit's first-parent history,
// newest first. It is offline: a merge or squash commit names its PR in its
// subject, its head is that commit and its base the commit's first parent.
func buildList(ctx context.Context, request listRequest) (replayList, error) {
	list := replayList{Profile: listProfile, Mode: request.Mode, Repository: request.Repository, PinSHA: request.Pin, Status: "OK", PullRequests: []pullRequest{}}
	if err := fullHistory(ctx, request.Root); err != nil {
		return list, err
	}
	output, err := git(ctx, request.Root, maxLogBytes, "log", "--first-parent", "--format=%H%x00%P%x00%cI%x00%s", request.Pin)
	if err != nil {
		return list, err
	}
	var from, to time.Time
	seen := map[int]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		fields := strings.SplitN(line, "\x00", 4)
		if len(fields) != 4 {
			return list, refuse("history-unreadable", "git log printed %q", line)
		}
		when, err := time.Parse(time.RFC3339, fields[2])
		if err != nil {
			return list, refuse("history-unreadable", "commit %s: %v", fields[0], err)
		}
		if to.IsZero() {
			to = when.UTC()
			list.To = to.Format(time.RFC3339)
			if request.Mode == modeWindow {
				from = to.AddDate(-1, 0, 0)
				list.From = from.Format(time.RFC3339)
			}
		}
		// Commit dates can go backwards in history, so every commit is read
		// and none ends the walk.
		if when.Before(from) || when.After(to) {
			continue
		}
		parents := strings.Fields(fields[1])
		number := pullNumber(fields[3])
		if number == 0 || len(parents) == 0 {
			list.Unnumbered++
			continue
		}
		if seen[number] {
			continue
		}
		seen[number] = true
		list.PullRequests = append(list.PullRequests, pullRequest{Number: number, BaseSHA: parents[0], HeadSHA: fields[0], MergedAt: when.UTC().Format(time.RFC3339)})
	}
	list.Found = len(list.PullRequests)
	minimum := map[string]int{modeWindow: minimumWindow, modeHeldOut: heldOutCount}[request.Mode]
	if list.Found < minimum {
		list.Status, list.Reason = statusInvalid, reasonTooSmall
	}
	limit := request.Limit
	if request.Mode == modeHeldOut {
		limit = heldOutCount
	}
	if limit > 0 && list.Found > limit {
		list.PullRequests = list.PullRequests[:limit]
	}
	return list, nil
}

// pullNumber is the PR a first-parent commit merged, or 0.
func pullNumber(subject string) int {
	match := squashNumber.FindStringSubmatch(strings.TrimSpace(subject))
	if match == nil {
		match = mergeNumber.FindStringSubmatch(subject)
	}
	if match == nil {
		return 0
	}
	number, err := strconv.Atoi(match[1])
	if err != nil {
		return 0
	}
	return number
}

func decodeList(data []byte) (replayList, error) {
	var list replayList
	if err := decodeStrict(data, &list); err != nil {
		return list, refuse("replay-list-invalid", "%v", err)
	}
	if list.Profile != listProfile || !slices.Contains([]string{modeWindow, modeHeldOut}, list.Mode) {
		return list, refuse("replay-list-invalid", "profile %q, mode %q", list.Profile, list.Mode)
	}
	seen, heads := map[int]bool{}, map[string]int{}
	for _, pull := range list.PullRequests {
		if pull.Number <= 0 || seen[pull.Number] || !hexSHA1.MatchString(pull.BaseSHA) || !hexSHA1.MatchString(pull.HeadSHA) {
			return list, refuse("replay-list-invalid", "PR %d is malformed or listed twice", pull.Number)
		}
		// The runs are found by head: two PRs with one head are one measurement.
		if first, ok := heads[pull.HeadSHA]; ok {
			return list, refuse("replay-list-invalid", "PR %d and PR %d name one head commit", first, pull.Number)
		}
		seen[pull.Number], heads[pull.HeadSHA] = true, pull.Number
	}
	return list, nil
}

// requiredPulls is the number of PRs NMS-V1-005 and NMS-V1-010 ask of a list.
func requiredPulls(list replayList) int {
	switch {
	case list.Mode == modeHeldOut:
		return heldOutCount
	case path.Base(list.Repository) == "corvint":
		return corvintCount
	}
	return minimumWindow
}

// checkDrawn refuses a repository the committed held-out draw did not name
// (NMS-V1-010). It reads the record `proof-repositories draw` writes
// (PRR-V1-004) and only the drawn names of it: `proof-repositories verify-draw`
// owns the proof that the draw is right.
func checkDrawn(ctx context.Context, name, repository string) error {
	data, err := readInput(name)
	if err != nil {
		return refuse("held-out-not-drawn", "%v", err)
	}
	if err := committed(ctx, name, data); err != nil {
		return refuse("held-out-not-drawn", "%v", err)
	}
	var draw struct {
		Profile  string `json:"profile"`
		Fixture  bool   `json:"fixture"`
		Families []struct {
			Slug string `json:"slug"`
		} `json:"families"`
	}
	if err := json.Unmarshal(data, &draw); err != nil {
		return refuse("held-out-not-drawn", "%s: %v", name, err)
	}
	if draw.Profile != drawProfile || draw.Fixture {
		return refuse("held-out-not-drawn", "%s is not a real draw record: profile %q, fixture %t", name, draw.Profile, draw.Fixture)
	}
	named := false
	for _, f := range draw.Families {
		named = named || f.Slug == repository
	}
	if len(draw.Families) != 4 || !named {
		return refuse("held-out-not-drawn", "%s is not one of the four repositories %s names", repository, name)
	}
	return nil
}
