package depgraph

import (
	_ "embed"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed testdata/snyk_dep_graph.json
var fixedDepGraph []byte

//go:embed testdata/snyk_dep_graph_shared_dep.json
var fixedDepGraphWithSharedDep []byte

//go:embed testdata/snyk_dep_graph_cyclic.json
var fixedDepGraphWithCycles []byte

func TestUnmarshalJSON(t *testing.T) {
	depgraph, err := UnmarshalJSON(fixedDepGraph)
	require.NoError(t, err)

	assert.Equal(t, "1.1.0", depgraph.SchemaVersion)
	assert.Equal(t, PkgManager{Name: "npm"}, depgraph.PkgManager)

	assert.Len(t, depgraph.Pkgs, 3)
	assert.Equal(t, PkgInfo{Name: "demo-app-for-test", Version: "1.1.1"}, depgraph.Pkgs[0].Info)
	assert.Equal(t, PkgInfo{Name: "express", Version: "4.4.0"}, depgraph.Pkgs[1].Info)
	assert.Equal(t, PkgInfo{Name: "ws", Version: "1.0.0"}, depgraph.Pkgs[2].Info)

	assert.Equal(t, "root-node", depgraph.Graph.RootNodeID)
	assert.Len(t, depgraph.Graph.Nodes, 3)
	assert.Equal(t, "root-node", depgraph.Graph.Nodes[0].NodeID)
	assert.Equal(t, []Dependency{{"express@4.4.0"}, {"ws@1.0.0"}}, depgraph.Graph.Nodes[0].Deps)
	assert.Equal(t, "express@4.4.0", depgraph.Graph.Nodes[1].NodeID)
	assert.Equal(t, []Dependency{}, depgraph.Graph.Nodes[1].Deps)
	assert.Equal(t, "ws@1.0.0", depgraph.Graph.Nodes[2].NodeID)
	assert.Equal(t, []Dependency{}, depgraph.Graph.Nodes[2].Deps)
}

const (
	minimalDepGraph                     = `{"schemaVersion":"1.3.0","pkgManager":{"name":"npm"},"pkgs":[{"id":"app@1.0.0","info":{"name":"app","version":"1.0.0"}}],"graph":{"rootNodeId":"root-node","nodes":[{"nodeId":"root-node","pkgId":"app@1.0.0","deps":[]}]}}`
	minimalDepGraphWithSyntheticRoot    = `{"schemaVersion":"1.3.0","pkgManager":{"name":"npm"},"pkgs":[{"id":"app@1.0.0","info":{"name":"app","version":"1.0.0"}}],"graph":{"rootNodeId":"root-node","nodes":[{"nodeId":"root-node","pkgId":"app@1.0.0","deps":[]}]},"syntheticRoot":true}`
	minimalDepGraphWithoutSyntheticRoot = `{"schemaVersion":"1.3.0","pkgManager":{"name":"npm"},"pkgs":[{"id":"app@1.0.0","info":{"name":"app","version":"1.0.0"}}],"graph":{"rootNodeId":"root-node","nodes":[{"nodeId":"root-node","pkgId":"app@1.0.0","deps":[]}]},"syntheticRoot":false}`
)

func TestUnmarshalJSON_SyntheticRoot(t *testing.T) {
	tcs := map[string]struct {
		input    string
		expected *bool
	}{
		"absent is nil": {input: minimalDepGraph, expected: nil},
		"true is kept":  {input: minimalDepGraphWithSyntheticRoot, expected: boolPtr(true)},
		"false is kept": {input: minimalDepGraphWithoutSyntheticRoot, expected: boolPtr(false)},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			depGraph, err := UnmarshalJSON([]byte(tc.input))
			require.NoError(t, err)

			assert.Equal(t, tc.expected, depGraph.SyntheticRoot)
		})
	}
}

func TestMarshalJSON_SyntheticRoot(t *testing.T) {
	tcs := map[string]struct {
		syntheticRoot *bool
		expected      string
	}{
		"nil is omitted":   {syntheticRoot: nil, expected: minimalDepGraph},
		"true is written":  {syntheticRoot: boolPtr(true), expected: minimalDepGraphWithSyntheticRoot},
		"false is written": {syntheticRoot: boolPtr(false), expected: minimalDepGraphWithoutSyntheticRoot},
	}
	for name, tc := range tcs {
		t.Run(name, func(t *testing.T) {
			depGraph, err := UnmarshalJSON([]byte(minimalDepGraph))
			require.NoError(t, err)
			depGraph.SyntheticRoot = tc.syntheticRoot

			data, err := depGraph.MarshalJSON()
			require.NoError(t, err)

			assert.Equal(t, tc.expected, string(data))
		})
	}
}

func boolPtr(b bool) *bool {
	return &b
}

func TestNewDepGraph(t *testing.T) {
	depGraph := New()
	assert.NotNil(t, depGraph.Pkgs)
	assert.NotNil(t, depGraph.Graph.Nodes)
}

func TestUnmarshalInvalidJSON(t *testing.T) {
	_, err := UnmarshalJSON([]byte(`{"foo":true}`))
	require.Error(t, err)
	assert.Equal(t, `could not decode DepGraph: json: unknown field "foo"`, err.Error())
}

func TestMarshalJSON(t *testing.T) {
	depGraph, err := UnmarshalJSON(fixedDepGraph)
	require.NoError(t, err)

	data, err := depGraph.MarshalJSON()
	require.NoError(t, err)

	assert.JSONEq(t, string(fixedDepGraph), string(data))
}

func TestMarshalEmptyDepgraph(t *testing.T) {
	depGraph := New()

	data, err := depGraph.MarshalJSON()
	require.NoError(t, err)

	assert.Equal(
		t,
		[]byte(`{"schemaVersion":"","pkgManager":{"name":""},"pkgs":[],"graph":{"rootNodeId":"","nodes":[]}}`),
		data,
	)
}

func TestGetRootPkg_Lazy(t *testing.T) {
	depGraph, err := UnmarshalJSON(fixedDepGraph)
	require.NoError(t, err)

	rootPkg := depGraph.GetRootPkg()

	assert.NotNil(t, rootPkg)
	assert.Equal(t, "demo-app-for-test@1.1.1", rootPkg.ID)
	assert.Equal(t, PkgInfo{
		Name:    "demo-app-for-test",
		Version: "1.1.1",
	}, rootPkg.Info)
}

func TestGetRootPkg_WithRootSet(t *testing.T) {
	depGraph := New()
	depGraph.rootPkg = &Pkg{
		ID:   "some-pkg@0.0.0",
		Info: PkgInfo{Name: "some-pkg", Version: "0.0.0"},
	}

	rootPkg := depGraph.GetRootPkg()

	assert.NotNil(t, rootPkg)
	assert.Equal(t, &Pkg{
		ID: "some-pkg@0.0.0",
		Info: PkgInfo{
			Name:    "some-pkg",
			Version: "0.0.0",
		},
	}, rootPkg)
}

func TestGetPkg(t *testing.T) {
	depGraph, err := UnmarshalJSON(fixedDepGraph)
	require.NoError(t, err)

	pkg, ok := depGraph.GetPkg("ws@1.0.0")
	require.True(t, ok)
	require.NotNil(t, pkg)

	assert.Equal(t, "ws", pkg.Info.Name)
	assert.Equal(t, "1.0.0", pkg.Info.Version)
}

func TestGetPathsToPkg(t *testing.T) {
	depGraph, err := UnmarshalJSON(fixedDepGraphWithSharedDep)
	require.NoError(t, err)

	tc := map[string]struct {
		end      string
		expected [][]string
	}{
		"path to root": {
			end:      "goof@1.0.1",
			expected: [][]string{{"goof@1.0.1"}},
		},
		"path to direct dep": {
			end:      "tap@5.8.0",
			expected: [][]string{{"goof@1.0.1", "tap@5.8.0"}},
		},
		"path to transitive dep": {
			end:      "coveralls@2.13.3",
			expected: [][]string{{"goof@1.0.1", "tap@5.8.0", "coveralls@2.13.3"}},
		},
		"multiple paths to dep": {
			end: "js-yaml@3.6.1",
			expected: [][]string{
				{"goof@1.0.1", "tap@5.8.0", "coveralls@2.13.3", "js-yaml@3.6.1"},
				{"goof@1.0.1", "tap@5.8.0", "nyc@6.6.1", "istanbul@0.4.3", "js-yaml@3.6.1"},
			},
		},
	}

	for name, tt := range tc {
		t.Run(name, func(t *testing.T) {
			paths, err := depGraph.GetPathsToPkg(tt.end)
			require.NoError(t, err)

			require.Len(t, paths, len(tt.expected))
			assert.Equal(t, tt.expected, paths)
		})
	}
}

func TestGetPathsToPkg_Cycles(t *testing.T) {
	depGraph, err := UnmarshalJSON(fixedDepGraphWithCycles)
	require.NoError(t, err)

	paths, err := depGraph.GetPathsToPkg("yargs@17.7.2")
	require.NoError(t, err)

	assert.Equal(t, [][]string{{"simple-app@1.0.0", "trucolor@4.0.4", "term-ng@3.0.4", "yargs@17.7.2"}}, paths)
}

func TestValidateGraph_ValidGraph(t *testing.T) {
	depGraph, err := UnmarshalJSON(fixedDepGraph)
	require.NoError(t, err)

	err = depGraph.ValidateGraph()
	assert.NoError(t, err)
}

func TestValidateGraph_RootReferencedAsDependency(t *testing.T) {
	depGraph := &DepGraph{
		SchemaVersion: "1.1.0",
		PkgManager:    PkgManager{Name: "npm"},
		Pkgs: []Pkg{
			{ID: "root@1.0.0", Info: PkgInfo{Name: "root", Version: "1.0.0"}},
			{ID: "dep-a@1.0.0", Info: PkgInfo{Name: "dep-a", Version: "1.0.0"}},
		},
		Graph: Graph{
			RootNodeID: "root-node",
			Nodes: []Node{
				{NodeID: "root-node", PkgID: "root@1.0.0", Deps: []Dependency{{NodeID: "dep-a@1.0.0"}}},
				{NodeID: "dep-a@1.0.0", PkgID: "dep-a@1.0.0", Deps: []Dependency{{NodeID: "root-node"}}},
			},
		},
	}

	err := depGraph.ValidateGraph()
	require.Error(t, err)
	assert.Contains(t, err.Error(), `dependency graph root "root-node" is referenced as a dependency`)
}
