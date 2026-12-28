package status

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/opencharly/plugin-status/params"
	"github.com/opencharly/sdk"
	"github.com/opencharly/sdk/plugintest"
	"github.com/opencharly/spec/callerror"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

// core is the host of these tests: its answers by the name of a deployment, its documents and its local document.
type core struct {
	pb.UnimplementedCharlyServer
	status, kind        map[string]string
	document, local     string
	refuseLocalDocument bool
	noBase64            bool
}

func (c core) Status(_ context.Context, in *pb.StatusInput) (*pb.StatusOutput, error) {
	var asked spec.NodeRequest
	if err := json.Unmarshal(in.GetStatus(), &asked); err != nil {
		return nil, err
	}
	var header spec.CallHeader
	if err := json.Unmarshal(in.GetHeaderJson(), &header); err != nil {
		return nil, err
	}
	answer, ok := c.status[string(header.Key)+" "+string(asked.Identity)]
	if !ok {
		return nil, callerror.Errorf("unmet", "no driver for %s as %s", asked.Identity, header.Key)
	}
	return &pb.StatusOutput{Status: []byte(answer)}, nil
}

func (c core) Project(_ context.Context, in *pb.ProjectInput) (*pb.ProjectOutput, error) {
	var asked spec.ProjectInput
	if err := json.Unmarshal(in.GetProject(), &asked); err != nil {
		return nil, err
	}
	kind, ok := c.kind[string(asked.Identity)]
	if kind == "unresolved" {
		return nil, callerror.Errorf("unmet", "project: %s has no value", asked.Identity)
	}
	if !ok {
		return nil, callerror.Errorf("denied", "project: %s is no node of the call", asked.Identity)
	}
	return &pb.ProjectOutput{Project: fmt.Appendf(nil, `{"kind":%q,"digest":"sha256:%064d","value":{}}`, kind, 0)}, nil
}

func (c core) Get(_ context.Context, in *pb.GetInput) (*pb.GetOutput, error) {
	switch key := string(in.GetGet()); {
	case strings.Contains(key, `"local_document"`) && c.noBase64:
		return &pb.GetOutput{Get: fmt.Appendf(nil, `{"local_document":{"content":"%%","read":"sha256:%064d"}}`, 0)}, nil
	case strings.Contains(key, `"local_document"`) && !c.refuseLocalDocument:
		return &pb.GetOutput{Get: fmt.Appendf(nil, `{"local_document":{"content":%q,"read":"sha256:%064d"}}`, base64.StdEncoding.EncodeToString([]byte(c.local)), 0)}, nil
	case strings.Contains(key, `"document"`) && c.document != "":
		return &pb.GetOutput{Get: []byte(`{"document":` + c.document + `}`)}, nil
	default:
		return nil, callerror.Errorf("unmet", "no answer to %s", key)
	}
}

// typed is what `charly status` prints and its exit status, when core sends this config.
func typed(t *testing.T, host core, input string) (stdout, stderr string, exit int) {
	t.Helper()
	stream, err := plugintest.Start(t, "./cmd/serve", host).Run(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("a", 32)
	if err := stream.Send(&pb.TerminalFrame{
		InputJson:  []byte(input),
		HeaderJson: []byte(`{"call_id":"` + id + `","key":"subcommand:status","project":"sha256:` + strings.Repeat("b", 64) + `","deadline":"1m"}`),
		CallId:     id,
	}); err != nil {
		t.Fatal(err)
	}
	if err := stream.CloseSend(); err != nil {
		t.Fatal(err)
	}
	exit = -1
	for {
		frame, err := stream.Recv()
		if err == io.EOF {
			return stdout, stderr, exit
		}
		if err != nil {
			t.Fatal(err)
		}
		var said struct {
			Chunk *struct {
				Stream string
				Data   []byte
			}
			Exit *struct {
				Status int `json:"exit_status"`
			}
		}
		if err := json.Unmarshal(frame.GetStreamJson(), &said); err != nil {
			t.Fatal(err)
		}
		switch {
		case said.Exit != nil:
			exit = said.Exit.Status
		case said.Chunk != nil && said.Chunk.Stream == "stdout":
			stdout += string(said.Chunk.Data)
		case said.Chunk != nil:
			stderr += string(said.Chunk.Data)
		}
	}
}

const outside, inside = `"directory":"/work"`, `"directory":"/work","repo_root":"/work"`

func input(at, format, config string) string {
	return fmt.Sprintf(`{"config":%s,"format":%q,%s}`, config, format, at)
}

// aHost has two deployments of a project, one of them inside the other, and four of its own. The deployment
// `web` is in both documents, and `tools` is a candy of the project and a deployment of the machine.
var aHost = core{
	document: `[{"file":"charly.yml","node":[
		{"name":"web","kind":"pod","line":1,"column":1},
		{"name":"web.db","kind":"pod","line":4,"column":9},
		{"name":"tools","kind":"candy","line":8,"column":1},
		{"name":"plain","line":9,"column":1}],"reference":[]}]`,
	local: `
driver: {pod: podman, vm: {}}
default: {vm: {need: {}}}
section: {pod: {vm: {}}}
resource: {agent: {volume: {}}}
plugin: {volume: {path: ../volume}}
box: {candy: {from: fedora}}
work:
    description: A machine.
    vm:
        create: {from: box}
        config: {pod: {}}
        mount: {volume: {path: /data}}
        app: {pod: {create: {from: box}}}
    proxy: {pod: {create: {from: box}}}
data: {volume: {host: ~/data}}
web: {vm: {create: {from: box}}}
tools: {pod: {create: {from: box}}}
`,
	kind: map[string]string{"web": "pod", "work": "vm", "work.app": "pod", "work.proxy": "pod", "data": "volume", "tools": "candy"},
	status: map[string]string{
		"kind:pod web":        `{"state":"running","revision":"sha256:` + strings.Repeat("1", 64) + `","message":"up 3 minutes\nsince noon"}`,
		"kind:pod web.db":     `{"state":"stopped"}`,
		"kind:vm work":        `{"state":"running","revision":"sha256:` + strings.Repeat("2", 64) + `","admitted":"sha256:` + strings.Repeat("3", 64) + `"}`,
		"kind:pod work.app":   `{"state":"failed","admitted":"sha256:` + strings.Repeat("4", 64) + `"}`,
		"kind:pod work.proxy": `{"state":"running","revision":"sha256:` + strings.Repeat("5", 64) + `","admitted":"sha256:` + strings.Repeat("5", 64) + `"}`,
		"kind:volume data":    `{"state":"running"}`,
	},
}

func TestEveryDeploymentIsShown(t *testing.T) {
	stdout, stderr, exit := typed(t, aHost, input(inside, "text", `{}`))
	want := `NAME        KIND    STATE    REVISION                              MESSAGE
data        volume  running  -                                     
web         pod     running  111111111111                          up 3 minutes
web.db      pod     stopped  -                                     
work        vm      running  222222222222 (admitted 333333333333)  
work.app    pod     failed   - (admitted 444444444444)             
work.proxy  pod     running  555555555555                          
`
	if stdout != want || stderr != "" || exit != 0 {
		t.Errorf("printed\n%s\nwant\n%s\nstderr %q, exit status %d", stdout, want, stderr, exit)
	}
}

func TestOutsideAProjectTheDeploymentsAreThoseOfTheMachine(t *testing.T) {
	host := core{local: "data: {volume: {}}\n", kind: aHost.kind, status: aHost.status}
	stdout, stderr, exit := typed(t, host, input(outside, "json", `{}`))
	want := `[
  {
    "name": "data",
    "kind": "volume",
    "status": {
      "state": "running"
    }
  }
]
`
	if stdout != want || stderr != "" || exit != 0 {
		t.Errorf("printed\n%s\nwant\n%s\nstderr %q, exit status %d", stdout, want, stderr, exit)
	}
}

func TestAMachineWithoutDeployments(t *testing.T) {
	stdout, stderr, exit := typed(t, core{}, input(outside, "json", `{}`))
	if stdout != "[]\n" || stderr != "" || exit != 0 {
		t.Errorf("printed %q, stderr %q, exit status %d", stdout, stderr, exit)
	}
}

func TestTheDeploymentsAskedForAreShownInTheirOrder(t *testing.T) {
	host := aHost
	host.refuseLocalDocument = true // core finds a deployment by its name
	stdout, stderr, exit := typed(t, host, input(outside, "text", `{"deployment":["work.app","web"]}`))
	want := `NAME      KIND  STATE    REVISION                   MESSAGE
work.app  pod   failed   - (admitted 444444444444)  
web       pod   running  111111111111               up 3 minutes
`
	if stdout != want || stderr != "" || exit != 0 {
		t.Errorf("printed\n%s\nwant\n%s\nstderr %q, exit status %d", stdout, want, stderr, exit)
	}
}

func TestOneWithoutAnAnswerDoesNotHideTheOthers(t *testing.T) {
	host := core{kind: map[string]string{"web": "pod", "lost": "vm"}, status: aHost.status}
	stdout, stderr, exit := typed(t, host, input(outside, "text", `{"deployment":["nobody","lost","web"]}`))
	want := `NAME    KIND  STATE    REVISION      MESSAGE
nobody  -     -        -             
lost    vm    -        -             
web     pod   running  111111111111  up 3 minutes
`
	if stdout != want || exit != 1 {
		t.Errorf("printed\n%s\nwant\n%s\nexit status %d", stdout, want, exit)
	}
	for _, reason := range []string{"nobody is no node of the call", "no driver for lost as kind:vm"} {
		if !strings.Contains(stderr, reason) {
			t.Errorf("stderr %q does not say %q", stderr, reason)
		}
	}
	stdout, _, exit = typed(t, host, input(outside, "json", `{"deployment":["lost"]}`))
	var said []struct{ Name, Kind, Error string }
	if err := json.Unmarshal([]byte(stdout), &said); err != nil {
		t.Fatal(err)
	}
	if exit != 1 || len(said) != 1 || said[0].Kind != "vm" || !strings.Contains(said[0].Error, "no driver for lost") || strings.Contains(stdout, `"status"`) {
		t.Errorf("printed %s, exit status %d", stdout, exit)
	}
}

func TestADeploymentWithoutAValueIsNotLeftOut(t *testing.T) {
	host := core{local: aHost.local, kind: map[string]string{"data": "unresolved", "web": "pod"}, status: aHost.status}
	stdout, stderr, exit := typed(t, host, input(outside, "text", `{}`))
	want := `NAME  KIND  STATE    REVISION      MESSAGE
data  -     -        -             
web   pod   running  111111111111  up 3 minutes
`
	if stdout != want || !strings.Contains(stderr, "data has no value") || exit != 1 {
		t.Errorf("printed\n%s\nwant\n%s\nstderr %q, exit status %d", stdout, want, stderr, exit)
	}
}

func TestDeploymentsThatCannotBeReadAreAnError(t *testing.T) {
	for name, c := range map[string]struct {
		host core
		at   string
		says string
	}{
		"a document that is refused":       {core{document: `[{"file":"charly.yml","node":[],"error":{"code":"invalid","message":"not YAML"}}]`}, inside, "charly.yml: not YAML"},
		"no answer about the documents":    {core{}, inside, "no answer to"},
		"no answer for the local document": {core{refuseLocalDocument: true}, outside, "no answer to"},
		"a local document in no base64":    {core{noBase64: true}, outside, "the local document: "},
		"a local document that is no YAML": {core{local: "{"}, outside, "the local document: "},
	} {
		t.Run(name, func(t *testing.T) {
			stdout, stderr, exit := typed(t, c.host, input(c.at, "text", `{}`))
			if stdout != "" || !strings.Contains(stderr, c.says) || exit != 1 {
				t.Errorf("printed %q, stderr %q, exit status %d", stdout, stderr, exit)
			}
		})
	}
}

// TestADeploymentWordWithAPlainValueNamesNoDeployment: `driver: {pod: podman}` selects a driver, and core is not asked
// about a deployment of that name.
func TestADeploymentWordWithAPlainValueNamesNoDeployment(t *testing.T) {
	entries := map[string]any{"driver": map[string]any{"pod": "podman"}, "web": map[string]any{"pod": map[string]any{}}}
	if names := written("", entries); !slices.Equal(names, []spec.Ref{"web"}) {
		t.Errorf("got %q, want only web", names)
	}
}

// TestWithoutAWayToCoreNothingIsShown: the command ends with the reason, and prints no table.
func TestWithoutAWayToCoreNothingIsShown(t *testing.T) {
	var out strings.Builder
	err := show(t.Context(), sdk.Command{Stdout: &out}, params.StatusArgument{Deployment: []spec.Ref{"web"}})
	if err == nil || out.Len() != 0 {
		t.Errorf("got %v and %q, want an error alone", err, &out)
	}
}
