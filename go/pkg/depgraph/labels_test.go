package depgraph

import (
	_ "embed"
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Some clients send label values that are not strings: CocoaPods parsers
// before cocoapods-lockfile-parser 3.10.1 turned YAML branch names such as
// 2024 into numbers, and nodejs-lockfile-parser's legacy dep-tree path stores
// the npm alias as an object. The TS library accepts and stores these graphs
// (see test/core/non-string-labels.test.ts, which reads the same fixtures), so
// UnmarshalJSON accepts them too, and ContentHash keeps their types apart the
// way TS equals() does.

//go:embed testdata/labels/cocoapods-numeric-branch.json
var cocoapodsNumericBranch []byte

//go:embed testdata/labels/cocoapods-string-branch.json
var cocoapodsStringBranch []byte

//go:embed testdata/labels/cocoapods-null-branch.json
var cocoapodsNullBranch []byte

//go:embed testdata/labels/npm-alias-object.json
var npmAliasObject []byte

//go:embed testdata/labels/npm-alias-string.json
var npmAliasString []byte

// The npm alias object from npm-alias-object.json as canonical JSON.
const npmAliasCanonical = `{"aliasName":"lodash-legacy","aliasTargetDepName":"lodash","semver":"^3.10.1","version":"3.10.1"}`

func TestUnmarshalJSONAcceptsNonStringLabelValues(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
		label string
		want  string
	}{
		{name: "number", input: cocoapodsNumericBranch, label: "externalSourceBranch", want: "2024"},
		{name: "object", input: npmAliasObject, label: "alias", want: npmAliasCanonical},
		{name: "boolean", input: withRawLabel(t, cocoapodsStringBranch, "externalSourceBranch", `true`), label: "externalSourceBranch", want: "true"},
		{name: "array", input: withRawLabel(t, cocoapodsStringBranch, "externalSourceBranch", `["main", 2]`), label: "externalSourceBranch", want: `["main",2]`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dg, err := UnmarshalJSON(tt.input)

			require.NoError(t, err)
			assert.Equal(t, tt.want, dg.Graph.Nodes[1].Info.Labels[tt.label])
		})
	}
}

func TestUnmarshalJSONAcceptsTheSameLabelsAsStrings(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
		label string
		want  string
	}{
		{name: "branch", input: cocoapodsStringBranch, label: "externalSourceBranch", want: "2024"},
		{name: "alias", input: npmAliasString, label: "alias", want: "lodash-legacy=>lodash@3.10.1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dg, err := UnmarshalJSON(tt.input)

			require.NoError(t, err)
			assert.Equal(t, tt.want, dg.Graph.Nodes[1].Info.Labels[tt.label])
		})
	}
}

func TestUnmarshalJSONReadsANullLabelAsAnEmptyString(t *testing.T) {
	dg, err := UnmarshalJSON(cocoapodsNullBranch)

	require.NoError(t, err)
	value, ok := dg.Graph.Nodes[1].Info.Labels["externalSourceBranch"]
	assert.True(t, ok)
	assert.Equal(t, "", value)
}

func TestUnmarshalJSONStillRejectsUnknownNodeInfoFields(t *testing.T) {
	input := strings.Replace(string(cocoapodsStringBranch), `"labels": {`, `"bogus": 1, "labels": {`, 1)

	_, err := UnmarshalJSON([]byte(input))

	assert.ErrorContains(t, err, `unknown field "bogus"`)
}

func TestUnmarshalJSONStillRejectsAMalformedVersionProvenance(t *testing.T) {
	input := strings.Replace(string(cocoapodsStringBranch), `"labels": {`, `"versionProvenance": {"type": 1}, "labels": {`, 1)

	_, err := UnmarshalJSON([]byte(input))

	assert.ErrorContains(t, err, "could not decode DepGraph")
}

func TestContentHashKeepsNonStringLabelValuesApartFromStrings(t *testing.T) {
	tests := []struct {
		name      string
		nonString []byte
		asString  []byte
	}{
		{name: "number", nonString: cocoapodsNumericBranch, asString: cocoapodsStringBranch},
		{name: "object", nonString: npmAliasObject, asString: withRawLabel(t, npmAliasObject, "alias", mustMarshal(t, npmAliasCanonical))},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			nonString := mustUnmarshal(t, tt.nonString)
			asString := mustUnmarshal(t, tt.asString)

			// Same text in Labels, different JSON types, so different hashes.
			assert.Equal(t, asString.Graph.Nodes[1].Info.Labels, nonString.Graph.Nodes[1].Info.Labels)
			assert.NotEqual(t, asString.ContentHash(), nonString.ContentHash())
		})
	}
}

func TestContentHashTreatsEqualNonStringValuesAsEqual(t *testing.T) {
	tests := []struct {
		name string
		a, b []byte
	}{
		{
			name: "object key order",
			a:    npmAliasObject,
			b:    withRawLabel(t, npmAliasObject, "alias", `{"version": "3.10.1", "semver": "^3.10.1", "aliasTargetDepName": "lodash", "aliasName": "lodash-legacy"}`),
		},
		{
			name: "same number written differently",
			a:    cocoapodsNumericBranch,
			b:    withRawLabel(t, cocoapodsNumericBranch, "externalSourceBranch", `2024.0`),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, mustUnmarshal(t, tt.a).ContentHash(), mustUnmarshal(t, tt.b).ContentHash())
		})
	}
}

func TestMarshalJSONWritesNonStringLabelValuesBack(t *testing.T) {
	tests := []struct {
		name  string
		input []byte
		label string
	}{
		{name: "number", input: cocoapodsNumericBranch, label: "externalSourceBranch"},
		{name: "object", input: npmAliasObject, label: "alias"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dg := mustUnmarshal(t, tt.input)

			out, err := dg.MarshalJSON()

			require.NoError(t, err)
			assert.Equal(t, labelOf(t, tt.input, tt.label), labelOf(t, out, tt.label))
			assert.Equal(t, dg.ContentHash(), mustUnmarshal(t, out).ContentHash())
		})
	}
}

func TestUnmarshalJSONKeepsTheFirstErrorWhenTheRetryFailsToo(t *testing.T) {
	// The unknown field comes after the numeric label, so the first decode
	// fails on the label and the retry fails on the field.
	doc := strings.TrimSpace(string(cocoapodsNumericBranch))
	input := strings.TrimSuffix(doc, "}") + `, "bogus": 1}`

	_, err := UnmarshalJSON([]byte(input))

	assert.ErrorContains(t, err, "could not decode DepGraph: json: cannot unmarshal number")
}

// The retry decodes into a copy of DepGraph's wire types. A field added to
// DepGraph, Graph, Node or NodeInfo must be added there too, or graphs with
// non-string labels that use it would be rejected.
func TestAnyLabelValuesWireTypesMatchDepGraph(t *testing.T) {
	pairs := []struct{ real, wire reflect.Type }{
		{reflect.TypeFor[DepGraph](), reflect.TypeFor[anyLabelValuesDepGraph]()},
		{reflect.TypeFor[Graph](), reflect.TypeFor[anyLabelValuesGraph]()},
		{reflect.TypeFor[Node](), reflect.TypeFor[anyLabelValuesNode]()},
		{reflect.TypeFor[NodeInfo](), reflect.TypeFor[anyLabelValuesNodeInfo]()},
	}

	for _, pair := range pairs {
		t.Run(pair.real.Name(), func(t *testing.T) {
			assert.Equal(t, jsonFields(pair.real), jsonFields(pair.wire))
		})
	}
}

// jsonFields lists a struct's exported fields as "name `tag`", in order.
func jsonFields(typ reflect.Type) []string {
	var fields []string
	for i := 0; i < typ.NumField(); i++ {
		if f := typ.Field(i); f.IsExported() {
			fields = append(fields, f.Name+" `"+f.Tag.Get("json")+"`")
		}
	}
	return fields
}

func mustUnmarshal(t *testing.T, data []byte) *DepGraph {
	t.Helper()
	dg, err := UnmarshalJSON(data)
	require.NoError(t, err)
	return dg
}

func mustMarshal(t *testing.T, v any) string {
	t.Helper()
	out, err := json.Marshal(v)
	require.NoError(t, err)
	return string(out)
}

// labelOf returns a label of the second node as generic JSON, keeping its type.
func labelOf(t *testing.T, data []byte, label string) any {
	t.Helper()
	var graph struct {
		Graph struct {
			Nodes []struct {
				Info struct {
					Labels map[string]any `json:"labels"`
				} `json:"info"`
			} `json:"nodes"`
		} `json:"graph"`
	}
	require.NoError(t, json.Unmarshal(data, &graph))
	return graph.Graph.Nodes[1].Info.Labels[label]
}

// withRawLabel replaces the value of a label in a fixture with raw JSON.
func withRawLabel(t *testing.T, fixture []byte, label, rawValue string) []byte {
	t.Helper()
	value := regexp.MustCompile(`"` + regexp.QuoteMeta(label) + `": (\{[^}]*\}|"[^"]*"|[^,\n}]+)`)
	require.True(t, value.Match(fixture), "fixture has no %q label", label)
	return value.ReplaceAll(fixture, []byte(`"`+label+`": `+rawValue))
}
