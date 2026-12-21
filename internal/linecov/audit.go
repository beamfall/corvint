// SPDX-License-Identifier: Apache-2.0
package linecov

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// collectorOverlay initializes runtime/coverage before test windows, observes
// every os/exec launch, including a prebuilt or GOFLAGS-cleared child, and
// reports every inherited environment read (GLS-V0-017). Unknown launchers
// fail closed: absence of child counters alone never proves completeness
// (LPCV-V0-954). The patches are scratch copies of the sources under goroot,
// the GOROOT of the go command that builds the tests (goCommandGOROOT).
func collectorOverlay(work, overlay, module, goroot string) (string, error) {
	// Only these targets compile the exact syscall implementation audited below.
	switch runtime.GOOS {
	case "linux", "darwin", "freebsd", "openbsd", "netbsd", "dragonfly", "solaris", "illumos", "aix":
	default:
		return "", fmt.Errorf("linecov: unsupported-collector-toolchain: %s", filepath.Join(goroot, "src", "syscall", "env_unix.go"))
	}
	var o struct{ Replace map[string]string }
	o.Replace = map[string]string{}
	collectorPath := filepath.Join(work, "collector-overlay.json")
	if overlay != "" {
		b, e := os.ReadFile(overlay)
		if e != nil {
			return "", e
		}
		if e = json.Unmarshal(b, &o); e != nil {
			return "", e
		}
	}
	edits := []struct {
		path    string
		replace [][2]string // each old occurs exactly once
		tail    string
	}{
		{path: "internal/coverage/cfile/hooks.go", replace: [][2]string{
			{"if istest {", "if istest && os.Getenv(\"CORVINT_LINECOV_WINDOWS\") == \"\" {"},
			{`import "internal/runtime/exithook"`, `import "internal/runtime/exithook"` + "\nimport \"os\""},
		}},
		{path: "os/exec/exec.go", replace: [][2]string{
			{"func (c *Cmd) Start() error {", "func (c *Cmd) Start() error {\ncorvintLinecovAudit(c)"},
			{"import (", "import (\ncorvintLCBuild \"debug/buildinfo\"\ncorvintLCFlag \"flag\"\ncorvintLCHash \"crypto/sha256\"\ncorvintLCHex \"encoding/hex\""},
			{"func (c *Cmd) Wait() error {", "func (c *Cmd) Wait() (corvintLinecovWaitErr error) {\ndefer func() { corvintLinecovBuilt(c, corvintLinecovWaitErr) }()"},
			{"type Cmd struct {", "type Cmd struct {\ncorvintLinecovProof func()\ncorvintLinecovReference bool"},
		}, tail: strings.NewReplacer("CORVINT_MODULE_PATTERN", strconv.Quote(module+"/..."), "CORVINT_COLLECTOR_OVERLAY", strconv.Quote(collectorPath)).Replace(auditHelper)},
		// The inherited environment each test reads (GLS-V0-017).
		{path: "os/env.go", replace: envEdits},
		{path: "syscall/env_unix.go", replace: [][2]string{
			{"func Getenv(key string) (value string, found bool) {", "func CorvintLinecovGetenvQuiet(key string) (value string, found bool) {"},
			{"func Environ() []string {", "func CorvintLinecovEnvironQuiet() []string {"},
		}, tail: syscallEnvHelper},
	}
	for i, e := range edits {
		p := filepath.Join(goroot, "src", e.path)
		src, err := os.ReadFile(p)
		if err != nil {
			return "", err
		}
		s := string(src)
		for _, r := range e.replace {
			if strings.Count(s, r[0]) != 1 {
				return "", fmt.Errorf("linecov: unsupported-collector-toolchain: %s", p)
			}
			s = strings.Replace(s, r[0], r[1], 1)
		}
		dst := filepath.Join(work, fmt.Sprintf("stdlib-%d.go", i))
		if err := os.WriteFile(dst, []byte(s+e.tail), 0600); err != nil {
			return "", err
		}
		o.Replace[p] = dst
	}
	// The env audit helper is a file added to package os.
	helper := filepath.Join(work, "stdlib-env.go")
	if err := os.WriteFile(helper, []byte(envHelper), 0600); err != nil {
		return "", err
	}
	o.Replace[filepath.Join(goroot, "src", "os", "corvint_linecov_env.go")] = helper
	b, _ := json.Marshal(o)
	p := filepath.Join(work, "collector-overlay.json")
	return p, os.WriteFile(p, b, 0600)
}

// goCommandGOROOT returns `go env GOROOT` of the go command Collect runs with
// env in root: the standard library its test builds compile, and so the
// overlay keys. runtime.GOROOT is no substitute: a -trimpath build of linecov
// (the Linecov index workflow) reports "" unless GOROOT is set, and a
// toolchain switch can build with another root (V1-5647).
func goCommandGOROOT(ctx context.Context, root string, env []string) (string, error) {
	cmd := exec.CommandContext(ctx, "go", "env", "GOROOT")
	cmd.Dir, cmd.Env = root, env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("linecov: GOROOT: go env GOROOT: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	goroot := strings.TrimSpace(string(out))
	if goroot == "" || !filepath.IsAbs(goroot) {
		return "", fmt.Errorf("linecov: GOROOT: go env GOROOT reported %q, not an absolute directory", goroot)
	}
	return goroot, nil
}

const auditHelper = `
// corvintLinecovAudit is present only in the collector's scratch overlay.
func corvintLinecovAudit(c *Cmd) {
 if c.corvintLinecovReference { return }
 p := os.Getenv("CORVINT_LINECOV_AUDIT")
 if p == "" { return }
 c.corvintLinecovProof = corvintLinecovBuildPlan(c)
 reason := "uninstrumented-child"
 info, err := corvintLCBuild.ReadFile(c.Path)
 if err == nil {
  // Go's own build tools are launchers, not repository test subjects. Their
  // descendants inherit this overlay unless the caller explicitly clears it.
  if info.Path=="cmd/go" {
   for _,arg:=range c.Args[1:] {if strings.HasPrefix(arg,"-"){continue};if arg=="build" || arg=="list" || arg=="env" || arg=="version"{return};break}
  }
  switch info.Path {case "cmd/compile","cmd/link","cmd/asm","cmd/cgo","cmd/vet":return}
  covered := false
  for _,s := range info.Settings {
   if s.Key == "-cover" && s.Value == "true" { covered = true }
  }
  env := c.Env
  if env == nil { env = os.CorvintLinecovEnvironQuiet() }
  cov := ""
  for _,kv := range env { if strings.HasPrefix(kv,"GOCOVERDIR=") { cov = strings.TrimPrefix(kv,"GOCOVERDIR=") } }
  digest := corvintLinecovDigest(c.Path)
  _, proofErr := os.Stat(filepath.Join(p+".module-builds", digest))
  if covered && digest != "" && proofErr == nil && cov == os.Getenv("GOCOVERDIR") && cov != "" {
   child,err:=os.MkdirTemp(cov,"child-")
   if err != nil { panic(err) }
   clean:=make([]string,0,len(env)+2)
   for _,kv:=range env{if !strings.HasPrefix(kv,"GOCOVERDIR=") && !strings.HasPrefix(kv,"CORVINT_LINECOV_ENVSELF="){clean=append(clean,kv)}}
   // The child's own-setting names: what this process changed for it (GLS-V0-017).
   c.Env=append(clean,"GOCOVERDIR="+child,"CORVINT_LINECOV_ENVSELF="+os.CorvintLinecovEnvSelfFor(env))
   reason="covered-child"
   // A private directory per launch makes a second child's missing counters
   // visible even when the first completed normally.
   cpath:=child
   f,err:=os.OpenFile(p,os.O_CREATE|os.O_APPEND|os.O_WRONLY,0600)
   if err!=nil{panic(err)};_,err=f.WriteString(reason+"\t"+cpath+"\n");_ = f.Close();if err!=nil{panic(err)};return
  }
 }
 f,err:=os.OpenFile(p,os.O_CREATE|os.O_APPEND|os.O_WRONLY,0600)
 if err != nil { panic(err) }
 _,err=f.WriteString(reason+"\t"+c.Path+"\n");_ = f.Close()
 if err != nil { panic(err) }
}

// BuildInfo omits -coverpkg. A successful, observed build must prove both the
// module-wide selector and the collector overlay; a digest binds that proof to
// the bytes later launched. Unknown build flags conservatively produce no proof.
func corvintLinecovBuilt(c *Cmd, waitErr error) {
 proof:=c.corvintLinecovProof
 c.corvintLinecovProof=nil
 // Consume even a failed wait. Neither a delayed first Wait nor a repeated
 // Wait may certify replacement bytes from the caller's output path.
 if waitErr==nil && c.ProcessState!=nil && c.ProcessState.Success() && proof!=nil {proof()}
}

func corvintLinecovBuildPlan(c *Cmd) func() {
 p := os.Getenv("CORVINT_LINECOV_AUDIT")
 if p=="" || len(c.Args)<3 || c.Args[1]!="build" { return nil }
 info,err:=corvintLCBuild.ReadFile(c.Path)
 if err!=nil || info.Path!="cmd/go" { return nil }
 env:=c.Env; if env==nil {env=os.CorvintLinecovEnvironQuiet()}
 goflags:=""
 for _,kv:=range env {if strings.HasPrefix(kv,"GOFLAGS="){goflags=strings.TrimPrefix(kv,"GOFLAGS=")}}
 // Go's quoted GOFLAGS grammar is deliberately outside this bounded proof.
 if strings.ContainsAny(goflags,"\"'"){return nil}
 flags:=corvintLCFlag.NewFlagSet("linecov-build",corvintLCFlag.ContinueOnError)
 flags.SetOutput(io.Discard)
 cover:=flags.Bool("cover",false,"")
 pkg:=flags.String("coverpkg","","")
 overlay:=flags.String("overlay","","")
 output:=flags.String("o","","")
 for _,name:=range []string{"covermode","p","tags","buildvcs"}{flags.String(name,"","")}
 for _,name:=range []string{"a","n","x","race","trimpath","v","work"}{flags.Bool(name,false,"")}
 args:=append(strings.Fields(goflags),c.Args[2:]...)
 if flags.Parse(args)!=nil || !*cover || *pkg!=CORVINT_MODULE_PATTERN || *overlay!=CORVINT_COLLECTOR_OVERLAY || *output=="" {return nil}
 // -n prints commands without building; no dry run can certify existing bytes.
 if flags.Lookup("n").Value.String()=="true" {return nil}
 path:=*output; if !filepath.IsAbs(path){path=filepath.Join(c.Dir,path)}
 path,err=filepath.Abs(path);if err!=nil{return nil}
 // Freeze the reference command before Start. BuildInfo cannot prove coverpkg,
 // and hashing the public output at Wait would certify a replacement if the
 // caller delayed even its first Wait. Only independently produced private
 // bytes may establish a digest; a different public executable gets no proof.
 goPath,buildDir,ctx:=c.Path,c.Dir,c.ctx
 env=append(append([]string(nil),env...),"GOFLAGS=")
 split:=len(args)-len(flags.Args())
 buildArgs:=append([]string(nil),args[:split]...)
 packages:=append([]string(nil),flags.Args()...)
 return func(){
 work,err:=os.MkdirTemp(filepath.Dir(p),"module-build-");if err!=nil{return};defer os.RemoveAll(work)
 output:=filepath.Join(work,filepath.Base(path))
 argv:=append([]string{"build"},buildArgs...)
 argv=append(argv,"-o",output);argv=append(argv,packages...)
 reference:=Command(goPath,argv...)
 if ctx!=nil{reference=CommandContext(ctx,goPath,argv...)}
 reference.Dir=buildDir;reference.Env=env
 reference.Stdout=io.Discard;reference.Stderr=io.Discard
 // This private build is checked here, rather than recursively making another
 // reference build. Its Go tool subprocesses keep the same collector overlay.
 reference.corvintLinecovReference=true
 if err:=reference.Run();err!=nil{return}
 digest:=corvintLinecovDigest(output);if digest==""{return}
 dir:=p+".module-builds"
 if err:=os.MkdirAll(dir,0700);err!=nil{panic(err)}
 if err:=os.WriteFile(filepath.Join(dir,digest),nil,0600);err!=nil{panic(err)}
 }
}

func corvintLinecovDigest(path string) string {
 f,err:=os.Open(path);if err!=nil{return ""};defer f.Close()
 h:=corvintLCHash.New();if _,err:=io.Copy(h,f);err!=nil{return ""}
 return corvintLCHex.EncodeToString(h.Sum(nil))
}
`
