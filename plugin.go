// Package status is the command `charly status`: it asks core for the state of each deployment and prints it.
//
// One server serves it in both places a plugin runs: a core whose binary carries it calls NewServer in its own process,
// and cmd/serve starts the same server as a process of its own (D-CORE-4, D-PROTO-3).
package status

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"

	"go.yaml.in/yaml/v4"

	"github.com/opencharly/plugin-status/params"
	"github.com/opencharly/sdk"
	"github.com/opencharly/spec/callerror"
	pb "github.com/opencharly/spec/proto"
	"github.com/opencharly/spec/spec"
)

const module = "github.com/opencharly/plugin-status"

type server struct{ *sdk.Meta }

// NewServer is the plugin's method-table server.
func NewServer() pb.CharlyServer {
	describe := spec.DescribeOutput{Module: module}
	describe.Method.Subcommand = map[string][]spec.Word{"status": {"run"}}
	return server{sdk.NewMeta(describe)}
}

func (server) Run(stream pb.Charly_RunServer) error {
	return sdk.ServeCommandOf(stream, "status", show)
}

// show prints the deployments that are asked for, or all of them. One whose driver gives no answer does not hide the
// others: it is printed with the reason, and the command fails.
func show(ctx context.Context, c sdk.Command, asked params.StatusArgument) error {
	core, err := sdk.ExecutorForInvoke(ctx, module)
	if err != nil {
		return err
	}
	reports := []params.StatusReport{}
	for _, name := range asked.Deployment {
		reports = append(reports, params.StatusReport{Name: name})
	}
	if len(reports) == 0 {
		if reports, err = deployments(ctx, core, c.RepoRoot != ""); err != nil {
			return err
		}
	}
	var failed []error
	for i := range reports {
		if err := look(ctx, core, &reports[i]); err != nil {
			reports[i].Error = spec.Text(err.Error())
			failed = append(failed, fmt.Errorf("%s: %w", reports[i].Name, err))
		}
	}
	write := table
	if c.Format == "json" {
		write = list
	}
	return errors.Join(append([]error{write(c.Stdout, reports)}, failed...)...)
}

// look asks the driver of a deployment for its state, through core (D-ROLE-7).
func look(ctx context.Context, core *sdk.Executor, r *params.StatusReport) error {
	if r.Kind == "" {
		node, err := core.Project(ctx, string(r.Name))
		if err != nil {
			return err
		}
		r.Kind = node.Kind
	}
	seen, err := core.Status(ctx, "kind:"+string(r.Kind), spec.NodeRequest{Identity: r.Name})
	if err != nil {
		return err
	}
	r.Status = seen
	return nil
}

// deploymentKind has the deployment kinds of DESIGN's §2.
var deploymentKind = map[string]bool{"pod": true, "vm": true, "kubernetes": true, "local": true, "agent": true, "volume": true}

// deployments are those of the project, when there is one, and those of the local document, by name. Of two with one
// name the project's is meant (D-ROLE-7).
func deployments(ctx context.Context, core *sdk.Executor, project bool) ([]params.StatusReport, error) {
	found := []params.StatusReport{}
	if project {
		of, err := core.Get(ctx, spec.StoreKeyWire{Document: &struct{}{}})
		if err != nil {
			return nil, err
		}
		for _, document := range *of.Document {
			if document.Error != nil {
				return nil, fmt.Errorf("%s: %s", document.File, document.Error.Message)
			}
			for _, node := range document.Node {
				if deploymentKind[string(node.Kind)] {
					found = append(found, params.StatusReport{Name: node.Name, Kind: node.Kind})
				}
			}
		}
	}
	of, err := core.Get(ctx, spec.StoreKeyWire{LocalDocument: &struct{}{}})
	if err != nil {
		return nil, err
	}
	content, err := base64.StdEncoding.DecodeString(string(of.LocalDocument.Content))
	if err != nil {
		return nil, fmt.Errorf("the local document: %w", err)
	}
	var local map[string]any
	if err := yaml.Unmarshal(content, &local); err != nil {
		return nil, fmt.Errorf("the local document: %w", err)
	}
	for _, name := range written("", local) {
		if slices.ContainsFunc(found, func(r params.StatusReport) bool { return r.Name == name }) {
			continue
		}
		node, err := core.Project(ctx, string(name))
		var said *callerror.Error
		if errors.As(err, &said) && said.Said.Code == "denied" {
			continue // a field that looks like a node: core knows no node of that name
		}
		if err == nil && !deploymentKind[string(node.Kind)] {
			continue // the project has something else of that name
		}
		found = append(found, params.StatusReport{Name: name, Kind: node.Kind}) // without a kind, look says why
	}
	slices.SortFunc(found, func(a, b params.StatusReport) int { return cmp.Compare(a.Name, b.Name) })
	return found, nil
}

// written are the names of all that looks like a deployment among these entries of a document, with what is inside and
// beside each. A field whose value has a key that is a deployment kind, such as `plugin`, looks like one too.
func written(within string, entries map[string]any) (names []spec.Ref) {
	for name, value := range entries {
		node, _ := value.(map[string]any)
		for kind := range deploymentKind {
			body, is := node[kind].(map[string]any)
			if !is {
				continue
			}
			names = append(names, spec.Ref(within+name))
			names = append(names, written(within+name+".", body)...)
			names = append(names, written(within+name+".", node)...)
		}
	}
	return names
}

func table(to io.Writer, reports []params.StatusReport) error {
	rows := tabwriter.NewWriter(to, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(rows, "NAME\tKIND\tSTATE\tREVISION\tMESSAGE")
	for _, r := range reports {
		message, _, _ := strings.Cut(string(r.Status.Message), "\n")
		_, _ = fmt.Fprintf(rows, "%s\t%s\t%s\t%s\t%s\n", r.Name, or(r.Kind), or(r.Status.State), revision(r.Status), message)
	}
	return rows.Flush()
}

func or[S ~string](value S) string { return cmp.Or(string(value), "-") }

// revision is the active one, short enough for a table, and the admitted one that is not yet active.
func revision(of spec.StatusOutput) string {
	short := func(d spec.Digest) string {
		_, hash, _ := strings.Cut(string(d), ":")
		return or(hash[:min(12, len(hash))])
	}
	if of.Admitted == "" || of.Admitted == of.Revision {
		return short(of.Revision)
	}
	return short(of.Revision) + " (admitted " + short(of.Admitted) + ")"
}

func list(to io.Writer, reports []params.StatusReport) error {
	encoder := json.NewEncoder(to)
	encoder.SetIndent("", "  ")
	return encoder.Encode(reports)
}
