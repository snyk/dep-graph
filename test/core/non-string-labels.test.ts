import * as fs from 'fs';
import * as path from 'path';

import * as depGraphLib from '../../src';

// Label values are strings in the schema, but createFromJSON doesn't check
// them, so clients have stored numbers and objects. The Go library reads these
// same files (go/pkg/depgraph/labels_test.go) and keeps such values apart from
// strings in ContentHash, as equals() does here. Reading the Go testdata keeps
// both sides parsing identical bytes.
const goLabelFixtures = path.join(
  __dirname,
  '../../go/pkg/depgraph/testdata/labels',
);

function loadGoFixture(name: string) {
  return JSON.parse(fs.readFileSync(path.join(goLabelFixtures, name), 'utf8'));
}

describe('createFromJSON with non-string label values', () => {
  test.each([
    {
      fixture: 'cocoapods-numeric-branch.json',
      label: 'externalSourceBranch',
      type: 'number',
    },
    { fixture: 'npm-alias-object.json', label: 'alias', type: 'object' },
  ])(
    'accepts $fixture and keeps $label as a $type',
    ({ fixture, label, type }) => {
      const json = loadGoFixture(fixture);

      const graph = depGraphLib.createFromJSON(json);

      const labels = graph.toJSON().graph.nodes[1].info?.labels;
      expect(typeof labels?.[label]).toBe(type);
      expect(labels?.[label]).toEqual(json.graph.nodes[1].info.labels[label]);
    },
  );
});
