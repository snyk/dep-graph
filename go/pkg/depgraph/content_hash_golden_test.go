package depgraph

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//go:embed testdata
var testdataFS embed.FS

// Content hashes recorded before UnmarshalJSON accepted non-string label
// values. dep-graph-store mints dep-graph URIs from these hashes, so a graph
// that already decoded must keep its hash, or every stored URI would churn.
var goldenContentHashes = map[string]string{
	"equals/cycles/one-node-cycle-a.json":        "fedecb2c70ce5c1f48611606dff8db6f78e96da47e719412c98f2f257846b1f9",
	"equals/cycles/one-node-cycle-b.json":        "8710423a51fb8c0e2b987fb732507423c68408c64693789da643b1916f7dcd17",
	"equals/cycles/simple-a.json":                "9a9de4b66f8fc812eeda8fbcb4847ed28582cd629e8eb6185f3d577221aeba0a",
	"equals/cycles/simple-b.json":                "43b9f1238caad2a3fe034b4035656865b3e4977e1e5b7c3d2dffef593e8c14a8",
	"equals/different-node-id-a.json":            "85c769d25141939eeb8d038f028f2792204058ca702a2c36601523982ca47e6f",
	"equals/different-node-id-b.json":            "85c769d25141939eeb8d038f028f2792204058ca702a2c36601523982ca47e6f",
	"equals/pnpm-root-version-a.json":            "cd88ad1c597cdc7a38a196d1489d7490817d39da2168c212c0bddb8ee03f125a",
	"equals/pnpm-root-version-b.json":            "b321b80667b769df9509736187720ce39c0f525e9ba69eaef0b768e68eb23c12",
	"equals/simple-different-minor-version.json": "2b4b1e92929dd4bfae883f2206ac7b009fcd8a4bc9dd024df478e64476e23941",
	"equals/simple-different-root.json":          "d2e60847a210ab9293eac3c1ce0277ad9237935adb972e8ecacef628b53806fa",
	"equals/simple-one-more-child.json":          "e203ca419901d0bb96e0e96f00e89a4a6c841c29cd3c38703e139b0a71b22ae0",
	"equals/simple-with-label.json":              "1a05f263eee0978cbcd7d4533ce12885c5cc40699a058d546ac93613cfb44f2f",
	"equals/simple-wrong-nodes-order-a.json":     "909f5d746582ee6368f02c8acd2bc91e843f585cbb129b9e3c5d44cbfc618777",
	"equals/simple-wrong-nodes-order-b.json":     "4425ee8a66c28ef821607bd71c66027819456e0208235dc96e5b2a78b2569ed3",
	"equals/simple.json":                         "ed9c1519e9c2d559724d8d168787bd906ed287c037104a343bb05d5db65a0cea",
	"labels/cocoapods-null-branch.json":          "a68b1e1a01ec5d9e3f28f27b8ae551684975d4325fe05c2e9ad7ade4f4968084",
	"labels/cocoapods-string-branch.json":        "4b625ac45c7702cdafb39bdd17eb2bcf3dc7f927130daeed68630f202c8348a4",
	"labels/npm-alias-string.json":               "6123dfd8fad91988bb2a6f8949d852c74ce93efc17d799ba136dd4beaae5445f",
	"snyk_dep_graph.json":                        "4c2e65aae24c9fee7e915a16d18426f45f7e4d7b025bd3607b18b1362be00f3d",
	"snyk_dep_graph_cyclic.json":                 "2f6fc16d1cc65edf618008f435c7a32ffa9a1ad3fea47003bbd73e6f89de60e8",
	"snyk_dep_graph_shared_dep.json":             "da9fb6da566f512585311e3f2973d68fb8b1e6196050404eb66a1a329845779a",
}

// SHA-256 of MarshalJSON's output for the same graphs, recorded at the same
// time, so Go consumers that re-encode a decoded graph see no change either.
var goldenMarshalJSONSHA256 = map[string]string{
	"equals/cycles/one-node-cycle-a.json":        "d62032caa84655f43c6f5e52892a2c72eebd3ae52e57eb7a599d980e26792808",
	"equals/cycles/one-node-cycle-b.json":        "51829e799140164be09f24cfd440148d6b165ee8b919f245b6ca233cabc11a68",
	"equals/cycles/simple-a.json":                "4ce4d9e1e073fb85b7ecc1b057a41f7dc82d242c665693e48fb94d6cdfe094cf",
	"equals/cycles/simple-b.json":                "55119518956a1ef2c56c2c0a4779b978b1ae9e842a28a0f213a4de1804e3ae81",
	"equals/different-node-id-a.json":            "96d5ac2b8b883b9f98e13db2f056d4ba8f13cb5161495b179b503dd5cfcd7c97",
	"equals/different-node-id-b.json":            "635825209d7874b85dd33f9e7b4f01945297f2ecc7970b6f1f94c5e7e05e1ae8",
	"equals/pnpm-root-version-a.json":            "1e7f2928c1e3a4525bd835c0f52f9c6fa59eb9f02a5d79c92efb0beed1f8ceeb",
	"equals/pnpm-root-version-b.json":            "e18f87d62a98343292589e051388a1d5466ef0081087608e46bb02be38156690",
	"equals/simple-different-minor-version.json": "e3e147bfef2dbcb593162a3afb8e8a282ecbec712fc1a414a5974d9aa28caf99",
	"equals/simple-different-root.json":          "40f9d4bb9c53fc64082d2d5366c3d58cc1256638becc1c06ab6372d88b68781c",
	"equals/simple-one-more-child.json":          "6da493c250d9b9a9c7cadcc21b45cde6dd3f56f300e88221e090fa83f584ced0",
	"equals/simple-with-label.json":              "804bac707df2af1b425e9eb4d3052e64b96e086c0d50025eca05460aa9fce83e",
	"equals/simple-wrong-nodes-order-a.json":     "c5cffc5bb438aa806b8122c6ee10ba5afdb58279b08664d5bbd482962ff6a1e5",
	"equals/simple-wrong-nodes-order-b.json":     "920e6ea4ee3f662efac333faf4ae5a8c35d5413b97313f47cd7fb5ec027400c0",
	"equals/simple.json":                         "f8765dac2d0ee8f8130a31b7b6b7121b372c492f11292cd53e695a4c16464170",
	"labels/cocoapods-null-branch.json":          "05f5d6bf97fc4d1d1c991df187e2d9de4fa14501f0506de8b277768ca807258e",
	"labels/cocoapods-string-branch.json":        "b7ee8a8175d3c906b8f6e7e8d6fb56d606f316b4ef9f34182c79049a9cd65612",
	"labels/npm-alias-string.json":               "b1a6a3ee14dd7e9bf03498bd7ac672f530c76cc4e238985fbd91f4b7f4642a60",
	"snyk_dep_graph.json":                        "bd7077e41228b146f22409edf8532cd5655771988457ea2a497d445046b5e89e",
	"snyk_dep_graph_cyclic.json":                 "dbe0c4813bc3bb381bf5ac8e6865cd32c537e7ea9444d8abfc218325ec2f9878",
	"snyk_dep_graph_shared_dep.json":             "21f669a3cab425929e3525923b9dbfac88bc9e6ce21c68f37b75100013bbd875",
}

func TestContentHashIsUnchangedForGraphsThatAlreadyDecoded(t *testing.T) {
	for path, want := range goldenContentHashes {
		t.Run(path, func(t *testing.T) {
			data, err := testdataFS.ReadFile("testdata/" + path)
			require.NoError(t, err)

			dg, err := UnmarshalJSON(data)

			require.NoError(t, err)
			assert.Equal(t, want, hex.EncodeToString(dg.ContentHash()))
		})
	}
}

func TestMarshalJSONIsUnchangedForGraphsThatAlreadyDecoded(t *testing.T) {
	for path, want := range goldenMarshalJSONSHA256 {
		t.Run(path, func(t *testing.T) {
			data, err := testdataFS.ReadFile("testdata/" + path)
			require.NoError(t, err)
			dg, err := UnmarshalJSON(data)
			require.NoError(t, err)

			out, err := dg.MarshalJSON()

			require.NoError(t, err)
			sum := sha256.Sum256(out)
			assert.Equal(t, want, hex.EncodeToString(sum[:]))
		})
	}
}
