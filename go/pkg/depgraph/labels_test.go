package depgraph

import (
	_ "embed"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Some clients send label values that are not strings: CocoaPods parsers
// before cocoapods-lockfile-parser 3.10.1 turned YAML branch names such as
// 2024 into numbers, and nodejs-lockfile-parser's legacy dep-tree path stores
// the npm alias as an object. The TS library accepts these graphs (see
// test/core/non-string-labels.test.ts, which reads the same fixtures), but
// NodeInfo.Labels is map[string]string, so UnmarshalJSON rejects them.
// dep-graph-store returns this error to its clients as a 400.

//go:embed testdata/labels/cocoapods-numeric-branch.json
var cocoapodsNumericBranch []byte

//go:embed testdata/labels/cocoapods-string-branch.json
var cocoapodsStringBranch []byte

//go:embed testdata/labels/npm-alias-object.json
var npmAliasObject []byte

//go:embed testdata/labels/npm-alias-string.json
var npmAliasString []byte

func TestUnmarshalJSONRejectsNonStringLabelValues(t *testing.T) {
	tests := []struct {
		name     string
		input    []byte
		jsonType string
	}{
		{name: "number", input: cocoapodsNumericBranch, jsonType: "number"},
		{name: "object", input: npmAliasObject, jsonType: "object"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := UnmarshalJSON(tt.input)

			// The field path in the message depends on the Go toolchain: some
			// builds include the node index and label key, others stop at labels.
			require.Error(t, err)
			assert.ErrorContains(t, err, "could not decode DepGraph: json: cannot unmarshal "+tt.jsonType+" into Go struct field")
			assert.ErrorContains(t, err, "info.labels")
			assert.ErrorContains(t, err, "of type string")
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
