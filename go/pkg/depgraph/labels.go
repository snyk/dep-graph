package depgraph

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// Label values are strings in the dep-graph schema, but the TS library never
// checks them, so clients have stored graphs with numbers or objects as
// labels: CocoaPods branch names such as 2024, or npm aliases as objects.
// UnmarshalJSON reads such a graph with the wire types below, keeps each
// non-string value in Labels as canonical JSON text, and ContentHash marks it
// so it never hashes like a string. Graphs with only string labels never take
// this path, so their decoding, encoding and hash are unchanged.

// anyLabelValuesDepGraph is DepGraph's wire format with node labels of any JSON
// type. Its fields must match DepGraph's, which a test checks.
type anyLabelValuesDepGraph struct {
	SchemaVersion string              `json:"schemaVersion"`
	PkgManager    PkgManager          `json:"pkgManager"`
	Pkgs          []Pkg               `json:"pkgs"`
	Graph         anyLabelValuesGraph `json:"graph"`
	SyntheticRoot *bool               `json:"syntheticRoot,omitempty"`
}

type anyLabelValuesGraph struct {
	RootNodeID string               `json:"rootNodeId"`
	Nodes      []anyLabelValuesNode `json:"nodes"`
}

type anyLabelValuesNode struct {
	NodeID string                  `json:"nodeId"`
	PkgID  string                  `json:"pkgId"`
	Info   *anyLabelValuesNodeInfo `json:"info,omitempty"`
	Deps   []Dependency            `json:"deps"`
}

type anyLabelValuesNodeInfo struct {
	VersionProvenance *VersionProvenance         `json:"versionProvenance,omitempty"`
	Labels            map[string]json.RawMessage `json:"labels,omitempty"`
}

func decodeWithAnyLabelValues(data []byte) (*DepGraph, error) {
	var in anyLabelValuesDepGraph
	if err := decodeStrict(data, &in); err != nil {
		return nil, err
	}

	dg := &DepGraph{
		SchemaVersion: in.SchemaVersion,
		PkgManager:    in.PkgManager,
		Pkgs:          in.Pkgs,
		Graph:         Graph{RootNodeID: in.Graph.RootNodeID},
		SyntheticRoot: in.SyntheticRoot,
	}
	if in.Graph.Nodes != nil {
		dg.Graph.Nodes = make([]Node, len(in.Graph.Nodes))
	}
	for i, node := range in.Graph.Nodes {
		info, err := node.Info.toNodeInfo()
		if err != nil {
			return nil, fmt.Errorf("node %q: %w", node.NodeID, err)
		}
		dg.Graph.Nodes[i] = Node{NodeID: node.NodeID, PkgID: node.PkgID, Info: info, Deps: node.Deps}
	}
	return dg, nil
}

func (in *anyLabelValuesNodeInfo) toNodeInfo() (*NodeInfo, error) {
	if in == nil {
		return nil, nil
	}
	info := &NodeInfo{VersionProvenance: in.VersionProvenance}
	if in.Labels == nil {
		return info, nil
	}

	info.Labels = make(map[string]string, len(in.Labels))
	for key, value := range in.Labels {
		value = bytes.TrimSpace(value)
		if len(value) > 0 && value[0] != '"' && value[0] != 'n' {
			canonical, err := canonicalJSON(value)
			if err != nil {
				return nil, fmt.Errorf("label %q: %w", key, err)
			}
			info.Labels[key] = canonical
			if info.nonStringLabels == nil {
				info.nonStringLabels = make(map[string]string)
			}
			info.nonStringLabels[key] = canonical
			continue
		}

		// A string, or null, which decodes to "" as it always has.
		var s string
		if err := json.Unmarshal(value, &s); err != nil {
			return nil, fmt.Errorf("label %q: %w", key, err)
		}
		info.Labels[key] = s
	}
	return info, nil
}

// isNonStringLabel reports whether a label still holds the non-string value it
// was decoded with. Once a caller sets it to something else, it is a string.
func (ni *NodeInfo) isNonStringLabel(key string) bool {
	canonical, ok := ni.nonStringLabels[key]
	return ok && canonical == ni.Labels[key]
}

func (dg *DepGraph) hasNonStringLabels() bool {
	for i := range dg.Graph.Nodes {
		if info := dg.Graph.Nodes[i].Info; info != nil {
			for key := range info.nonStringLabels {
				if info.isNonStringLabel(key) {
					return true
				}
			}
		}
	}
	return false
}

// withRawLabelValues returns the graph's wire format with each non-string label
// written back with its JSON type, so the graph re-encodes to what was decoded.
func (dg *DepGraph) withRawLabelValues() anyLabelValuesDepGraph {
	out := anyLabelValuesDepGraph{
		SchemaVersion: dg.SchemaVersion,
		PkgManager:    dg.PkgManager,
		Pkgs:          dg.Pkgs,
		Graph:         anyLabelValuesGraph{RootNodeID: dg.Graph.RootNodeID},
		SyntheticRoot: dg.SyntheticRoot,
	}
	if dg.Graph.Nodes != nil {
		out.Graph.Nodes = make([]anyLabelValuesNode, len(dg.Graph.Nodes))
	}
	for i, node := range dg.Graph.Nodes {
		out.Graph.Nodes[i] = anyLabelValuesNode{NodeID: node.NodeID, PkgID: node.PkgID, Info: node.Info.withRawLabelValues(), Deps: node.Deps}
	}
	return out
}

func (ni *NodeInfo) withRawLabelValues() *anyLabelValuesNodeInfo {
	if ni == nil {
		return nil
	}
	out := &anyLabelValuesNodeInfo{VersionProvenance: ni.VersionProvenance}
	if ni.Labels == nil {
		return out
	}
	out.Labels = make(map[string]json.RawMessage, len(ni.Labels))
	for key, value := range ni.Labels {
		if ni.isNonStringLabel(key) {
			out.Labels[key] = json.RawMessage(value)
			continue
		}
		// Marshaling a string can't fail.
		s, _ := json.Marshal(value)
		out.Labels[key] = s
	}
	return out
}

// canonicalJSON re-encodes a JSON value so that equal values give equal text:
// object keys sorted and numbers in one form. TS equals() compares label
// values as JavaScript values, where 2024 and 2024.0, or the same object keys
// in another order, are equal too.
func canonicalJSON(value json.RawMessage) (string, error) {
	var v any
	if err := json.Unmarshal(value, &v); err != nil {
		return "", err
	}
	out, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(out), nil
}
