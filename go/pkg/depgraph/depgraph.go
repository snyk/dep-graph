package depgraph

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
)

type (
	DepGraph struct {
		SchemaVersion string     `json:"schemaVersion"`
		PkgManager    PkgManager `json:"pkgManager"`
		Pkgs          []Pkg      `json:"pkgs"`
		Graph         Graph      `json:"graph"`

		// SyntheticRoot reports whether the root node is an artificial node standing for the scanned project
		// rather than a real package, such as an SBOM's subject component. Nil means the producer didn't say.
		SyntheticRoot *bool `json:"syntheticRoot,omitempty"`

		rootPkg  *Pkg             `json:"-"`
		rootNode *Node            `json:"-"`
		pkgIdx   map[string]*Pkg  `json:"-"`
		nodeIdx  map[string]*Node `json:"-"`
	}

	PkgManager struct {
		Name         string       `json:"name"`
		Version      string       `json:"version,omitempty"`
		Repositories []Repository `json:"repositories,omitempty"`
	}

	Repository struct {
		Alias string `json:"alias"`
	}

	Pkg struct {
		ID   string  `json:"id"`
		Info PkgInfo `json:"info"`

		nodes []*Node
	}

	PkgInfo struct {
		Name       string `json:"name"`
		Version    string `json:"version,omitempty"`
		PackageURL string `json:"purl,omitempty"`
	}

	Graph struct {
		RootNodeID string `json:"rootNodeId"`
		Nodes      []Node `json:"nodes"`
	}

	Node struct {
		NodeID string       `json:"nodeId"`
		PkgID  string       `json:"pkgId"`
		Info   *NodeInfo    `json:"info,omitempty"`
		Deps   []Dependency `json:"deps"`

		pkg  *Pkg
		deps []*Node
	}

	NodeInfo struct {
		VersionProvenance *VersionProvenance `json:"versionProvenance,omitempty"`
		Labels            map[string]string  `json:"labels,omitempty"`

		// nonStringLabels maps the labels whose decoded JSON value was not a
		// string or null to that value's canonical JSON, which is also what
		// Labels holds for them.
		nonStringLabels map[string]string
	}

	Dependency struct {
		NodeID string `json:"nodeId"`
	}

	VersionProvenance struct {
		Type     string    `json:"type"`
		Location string    `json:"location"`
		Property *Property `json:"property,omitempty"`
	}

	Property struct {
		Name string `json:"name"`
	}
)

func New() *DepGraph {
	return &DepGraph{
		Pkgs: make([]Pkg, 0),
		Graph: Graph{
			Nodes: make([]Node, 0),
		},
	}
}

func UnmarshalJSON(data []byte) (*DepGraph, error) {
	dg := new(DepGraph)
	if err := decodeStrict(data, &dg); err != nil {
		// The TS library doesn't check label value types, so stored graphs can
		// hold numbers or objects as labels. Only then is the graph decoded a
		// second time, accepting any label value; if that fails too, the first
		// error stands.
		var retryErr error
		if dg, retryErr = decodeWithAnyLabelValues(data); retryErr != nil {
			return nil, fmt.Errorf("could not decode DepGraph: %w", err)
		}
	}

	if err := dg.BuildGraph(); err != nil {
		return nil, fmt.Errorf("invalid graph: %w", err)
	}

	return dg, nil
}

func (dg *DepGraph) MarshalJSON() ([]byte, error) {
	var v any = *dg
	if dg.hasNonStringLabels() {
		v = dg.withRawLabelValues()
	}
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("could not encode DepGraph: %w", err)
	}
	return data, nil
}

// decodeStrict decodes JSON the way dep-graphs are read: unknown fields are an
// error.
func decodeStrict(data []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func (dg *DepGraph) GetRootPkg() *Pkg {
	if dg.rootPkg != nil {
		return dg.rootPkg
	}

	for _, dep := range dg.Graph.Nodes {
		if dep.NodeID != dg.Graph.RootNodeID {
			continue
		}

		for _, pkg := range dg.Pkgs {
			if pkg.ID != dep.PkgID {
				continue
			}

			dg.rootPkg = &pkg
			break
		}
	}

	return dg.rootPkg
}

func (dg *DepGraph) GetPkg(id string) (*Pkg, bool) {
	if dg.pkgIdx == nil {
		panic("prior call to DepGraph.BuildGraph required")
	}

	if pkg, ok := dg.pkgIdx[id]; ok {
		return pkg, ok
	}

	return nil, false
}

func (dg *DepGraph) BuildGraph() error {
	dg.indexPkgs()
	if err := dg.indexNodes(); err != nil {
		return fmt.Errorf("failed to build graph: %w", err)
	}
	return nil
}

func (dg *DepGraph) GetPathsToPkg(id string) ([][]string, error) {
	if dg.pkgIdx == nil || dg.nodeIdx == nil {
		panic("prior call to DepGraph.BuildGraph required")
	}

	pkg, ok := dg.pkgIdx[id]
	if !ok {
		return nil, fmt.Errorf("unknown package %q", id)
	}

	var paths [][]string
	for _, node := range pkg.nodes {
		path := dg.findPath(dg.rootNode, node, make(map[*Node]struct{}))
		if path != nil {
			var p []string
			for _, node := range path {
				p = append(p, node.PkgID)
			}
			paths = append(paths, p)
		}
	}

	return paths, nil
}

func (dg *DepGraph) findPath(start, end *Node, visited map[*Node]struct{}) []*Node {
	path := []*Node{start}

	// base case: if we reached end already, we can return it.
	if start == end {
		return path
	}

	// check for cycle
	if _, ok := visited[start]; ok {
		return nil
	}

	visited[start] = struct{}{}

	// recurse through dependencies
	for _, dep := range start.deps {
		p := dg.findPath(dep, end, visited)
		if p != nil {
			return append([]*Node{start}, p...)
		}
	}

	// reached the end without a match
	return nil
}

func (dg *DepGraph) indexPkgs() {
	if dg.pkgIdx != nil {
		return
	}

	dg.pkgIdx = make(map[string]*Pkg)
	for i := range dg.Pkgs {
		dg.pkgIdx[dg.Pkgs[i].ID] = &dg.Pkgs[i]
	}
}

func (dg *DepGraph) indexNodes() error {
	dg.nodeIdx = make(map[string]*Node)
	for i := range dg.Graph.Nodes {
		node := &dg.Graph.Nodes[i]

		// index node
		dg.nodeIdx[node.NodeID] = node

		// set root node
		if node.NodeID == dg.Graph.RootNodeID {
			dg.rootNode = node
		}

		// reference package
		pkg, ok := dg.GetPkg(node.PkgID)
		if !ok {
			return fmt.Errorf("node %q references unknown package %q", node.NodeID, node.PkgID)
		}

		node.pkg = pkg
		pkg.nodes = append(pkg.nodes, node)
	}

	for _, node := range dg.nodeIdx {
		for _, dep := range node.Deps {
			depNode, ok := dg.nodeIdx[dep.NodeID]
			if !ok {
				return fmt.Errorf("node %q depends on unknown node %q", node.NodeID, dep.NodeID)
			}
			node.deps = append(node.deps, depNode)
		}
	}

	return nil
}

func (dg *DepGraph) ValidateGraph() error {
	if err := dg.validateRootNotReferenced(); err != nil {
		return fmt.Errorf("failed to validate graph: %w", err)
	}
	return nil
}

func (dg *DepGraph) validateRootNotReferenced() error {
	rootNodeID := dg.Graph.RootNodeID
	for _, node := range dg.Graph.Nodes {
		for _, dep := range node.Deps {
			if dep.NodeID == rootNodeID {
				return fmt.Errorf("dependency graph root %q is referenced as a dependency", rootNodeID)
			}
		}
	}

	return nil
}

func (dg *DepGraph) ContentHash() []byte {
	if dg.pkgIdx == nil || dg.nodeIdx == nil {
		if err := dg.BuildGraph(); err != nil {
			return nil
		}
	}
	if dg.rootNode == nil {
		// Empty or invalid graph: still return a deterministic hash
		return hashOf([]byte("depgraph:empty"))
	}
	hash, _ := dg.hashGraphRecursively(dg.rootNode, make(map[*Node]int), make(map[*Node][]byte))
	return hash
}

// getPkgIDFromPkg returns a canonical package id (name@version) for sorting and hashing.
func getPkgIDFromPkg(pkg *Pkg) string {
	if pkg == nil {
		return ""
	}
	return getPkgIDFromPkgInfo(&pkg.Info)
}

func (dg *DepGraph) hashGraphRecursively(node *Node, path map[*Node]int, memo map[*Node][]byte) ([]byte, int) {
	depth := len(path)
	if cached, ok := memo[node]; ok {
		return cached, depth
	}

	path[node] = depth
	defer delete(path, node)

	buf := &bytes.Buffer{}
	writeNodeFields(node, buf)

	minDepthFromCurrentNode := depth
	currentNodeParticipatesInCycle := false
	for _, dep := range sortDepsByPkgIDThenNodeID(node.deps) {
		childBytes, minDepthFromChild := dg.childDigest(dep, path, memo)
		buf.Write(childBytes)
		if minDepthFromChild < minDepthFromCurrentNode {
			minDepthFromCurrentNode = minDepthFromChild
			currentNodeParticipatesInCycle = true
		}
	}

	hash := hashOf(buf.Bytes())
	if currentNodeParticipatesInCycle {
		return hash, minDepthFromCurrentNode
	}
	memo[node] = hash
	return hash, minDepthFromCurrentNode
}

func hashOf(buf []byte) []byte {
	sum := sha256.Sum256(buf)
	hash := sum[:]
	return hash
}

type depWithPkgID struct {
	pkgID string
	node  *Node
}

func sortDepsByPkgIDThenNodeID(deps []*Node) []*Node {
	keyed := make([]depWithPkgID, len(deps))
	for i, dep := range deps {
		keyed[i] = depWithPkgID{pkgID: getPkgIDFromPkg(dep.pkg), node: dep}
	}
	slices.SortFunc(keyed, func(a, b depWithPkgID) int {
		if byPkgID := strings.Compare(a.pkgID, b.pkgID); byPkgID != 0 {
			return byPkgID
		}
		return strings.Compare(a.node.NodeID, b.node.NodeID)
	})

	sorted := make([]*Node, len(deps))
	for i, dep := range keyed {
		sorted[i] = dep.node
	}
	return sorted
}

func (dg *DepGraph) childDigest(dep *Node, path map[*Node]int, memo map[*Node][]byte) ([]byte, int) {
	if d, ok := path[dep]; ok {
		return cycleMarker(dep), d
	}
	return dg.hashGraphRecursively(dep, path, memo)
}

func cycleMarker(dep *Node) []byte {
	buf := &bytes.Buffer{}
	buf.WriteString("cycle:")
	buf.WriteString(getPkgIDFromPkg(dep.pkg))
	buf.WriteByte(0)
	return buf.Bytes()
}

// nonStringLabelMarker precedes a non-string label value in the content hash.
// Strings decoded from JSON are valid UTF-8, which never contains 0xFF, so no
// string label can hash like a number or object, and string labels hash as
// they did before non-string values were accepted.
const nonStringLabelMarker = 0xFF

func writeNodeFields(node *Node, w *bytes.Buffer) {
	if node.pkg == nil {
		return
	}
	// PkgInfo: name, version, purl (canonical order).
	w.WriteString("pkg:")
	w.WriteString(node.pkg.Info.Name)
	w.WriteByte(0)
	w.WriteString(node.pkg.Info.Version)
	w.WriteByte(0)
	w.WriteString(node.pkg.Info.PackageURL)
	w.WriteByte(0)
	// NodeInfo
	if node.Info != nil {
		w.WriteString("info:")
		if node.Info.VersionProvenance != nil {
			w.WriteString(node.Info.VersionProvenance.Type)
			w.WriteByte(0)
			w.WriteString(node.Info.VersionProvenance.Location)
			w.WriteByte(0)
			if node.Info.VersionProvenance.Property != nil {
				w.WriteString(node.Info.VersionProvenance.Property.Name)
			}
			w.WriteByte(0)
		}
		if len(node.Info.Labels) > 0 {
			keys := make([]string, 0, len(node.Info.Labels))
			for k := range node.Info.Labels {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				w.WriteString(k)
				w.WriteByte(0)
				if node.Info.isNonStringLabel(k) {
					w.WriteByte(nonStringLabelMarker)
				}
				w.WriteString(node.Info.Labels[k])
				w.WriteByte(0)
			}
		}
	}
}
