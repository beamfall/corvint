package verify

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"

	"github.com/Beamfall/corvint/internal/cem/wire"
)

// maxRunnerPlanBytes is the runner's own bound on a plan document.
const maxRunnerPlanBytes = 4 << 20

// runnerPlan is the closed corvint-test-runner-plan/0 document. The runner names
// a plan by the SHA-256 of this serialization, so the member names, their order
// and which of them are left out when empty are part of the format (CCP-V0-005).
// It is declared here and not imported, since the verifier depends on no runner;
// TestCCPV0005NativePlanMembersMatchTheRunner fails when the two part.
type runnerPlan struct {
	Profile    string           `json:"profile"`
	Request    runnerRequest    `json:"request"`
	Invocation runnerInvocation `json:"invocation"`
}

type runnerRequest struct {
	ExpectedTests     []string              `json:"expectedTests"`
	Target            string                `json:"target"`
	InputFiles        map[string]string     `json:"inputFiles"`
	Runner            string                `json:"runner"`
	Root              string                `json:"root"`
	Executable        string                `json:"executable"`
	ExecutableSHA256  string                `json:"executableSha256"`
	Selectors         []string              `json:"selectors"`
	Project           string                `json:"project"`
	Config            string                `json:"config"`
	ConfigSHA256      string                `json:"configSha256"`
	Reporter          string                `json:"reporter"`
	ReporterSHA256    string                `json:"reporterSha256"`
	ReportFiles       []string              `json:"reportFiles"`
	Tools             map[string]runnerTool `json:"tools"`
	ReportDir         string                `json:"reportDir"`
	TimeoutSeconds    int                   `json:"timeoutSeconds"`
	ExpectedSelection *runnerSelection      `json:"expectedSelection,omitempty"`
	ExecPrefix        []string              `json:"execPrefix,omitempty"`
	PathMap           []runnerPathMapping   `json:"pathMap,omitempty"`
	Formatter         string                `json:"formatter,omitempty"`
}

type runnerTool struct {
	Executable string `json:"executable"`
	SHA256     string `json:"sha256"`
}

type runnerSelection struct {
	Version string   `json:"version"`
	Matcher string   `json:"matcher"`
	Tests   []string `json:"tests"`
}

type runnerPathMapping struct {
	Host      string `json:"host"`
	Container string `json:"container"`
}

type runnerInvocation struct {
	OutcomeNeutralExitCodes   []int               `json:"outcomeNeutralExitCodes"`
	SuccessExitCodes          []int               `json:"successExitCodes"`
	FailureExitCodes          []int               `json:"failureExitCodes"`
	Argv                      []string            `json:"argv"`
	Phases                    []runnerPhase       `json:"phases"`
	Files                     map[string][]byte   `json:"files"`
	ReportPaths               []string            `json:"reportPaths"`
	ReportPatterns            []string            `json:"reportPatterns"`
	Environment               map[string]string   `json:"environment"`
	Format                    string              `json:"format"`
	GracefulInterrupt         bool                `json:"gracefulInterrupt,omitempty"`
	RetireDetachedDescendants bool                `json:"retireDetachedDescendants,omitempty"`
	DeviceCleanup             []runnerCleanupStep `json:"deviceCleanup,omitempty"`
}

type runnerPhase struct {
	StdoutReport string            `json:"stdoutReport"`
	Kind         string            `json:"kind"`
	Tool         string            `json:"tool"`
	Argv         []string          `json:"argv"`
	Environment  map[string]string `json:"environment"`
}

type runnerCleanupStep struct {
	Name        string   `json:"name"`
	Tool        string   `json:"tool,omitempty"`
	Argv        []string `json:"argv,omitempty"`
	Expect      string   `json:"expect,omitempty"`
	WebDriver   string   `json:"webDriver,omitempty"`
	SessionFile string   `json:"sessionFile,omitempty"`
}

func (p runnerPlan) identity() string {
	raw, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	return stableDigest(raw)
}

// decodeRunnerPlan reads a plan as the runner does: one bounded document with no
// repeated, unknown or differently cased member.
func decodeRunnerPlan(raw []byte) (runnerPlan, error) {
	var plan runnerPlan
	if len(raw) > maxRunnerPlanBytes {
		return plan, errors.New("plan bound")
	}
	if _, err := wire.Parse(raw); err != nil {
		return plan, err
	}
	if !closedMembers(raw, reflect.TypeFor[runnerPlan]()) {
		return plan, errors.New("plan member")
	}
	return plan, json.Unmarshal(raw, &plan)
}

// closedMembers reports whether every object in raw that t reads as a struct is
// one and has only the members of t, exactly as spelled. encoding/json alone
// also accepts another case and null.
func closedMembers(raw json.RawMessage, t reflect.Type) bool {
	raw = bytes.TrimSpace(raw)
	null := bytes.Equal(raw, []byte("null"))
	switch t.Kind() {
	case reflect.Pointer:
		return null || closedMembers(raw, t.Elem())
	case reflect.Struct:
		var members map[string]json.RawMessage
		if null || json.Unmarshal(raw, &members) != nil {
			return false
		}
		known := map[string]reflect.Type{}
		for i := range t.NumField() {
			name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
			known[name] = t.Field(i).Type
		}
		for name, value := range members {
			if known[name] == nil || !closedMembers(value, known[name]) {
				return false
			}
		}
	case reflect.Map, reflect.Slice:
		if null || t.Elem().Kind() != reflect.Struct {
			return true // the typed decode checks the rest
		}
		var values []json.RawMessage
		if t.Kind() == reflect.Slice {
			if json.Unmarshal(raw, &values) != nil {
				return false
			}
		} else {
			var members map[string]json.RawMessage
			if json.Unmarshal(raw, &members) != nil {
				return false
			}
			for _, value := range members {
				values = append(values, value)
			}
		}
		for _, value := range values {
			if !closedMembers(value, t.Elem()) {
				return false
			}
		}
	}
	return true
}
