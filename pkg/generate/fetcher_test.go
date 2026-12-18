// SPDX-License-Identifier:Apache-2.0

package generate

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewMustGatherFetcher(t *testing.T) {
	t.Parallel()

	t.Run("non-existent directory", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		path := filepath.Join(dir, "missing-must-gather")
		_, err := NewMustGatherFetcher(path)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "does not exist")
	})

	t.Run("path is a file", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		filePath := filepath.Join(dir, "notadir")
		require.NoError(t, os.WriteFile(filePath, []byte("x"), 0o600))
		_, err := NewMustGatherFetcher(filePath)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "not a directory")
	})
}

func TestMustGatherFetcherFetchResources(t *testing.T) {
	t.Parallel()

	writeClusterScopedYAML := func(t *testing.T, root, relPath, content string) {
		t.Helper()
		full := filepath.Join(root, relPath)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}

	t.Run("single document matches spec", func(t *testing.T) {
		t.Parallel()
		mg := t.TempDir()
		// Parent of cluster-scoped-resources is the data root discovered by findDataRoots.
		writeClusterScopedYAML(t, mg, filepath.Join("bundle", "cluster-scoped-resources", "cm.yaml"), `apiVersion: v1
kind: ConfigMap
metadata:
  name: mycm
`)

		fetcher, err := NewMustGatherFetcher(mg)
		require.NoError(t, err)

		spec := &ResourceSpec{Kind: "ConfigMap", APIVersion: "v1", Required: false}
		objs, err := fetcher.FetchResources(context.Background(), spec)
		require.NoError(t, err)
		require.Len(t, objs, 1)
		assert.Equal(t, "mycm", objs[0].GetName())
		assert.Equal(t, "ConfigMap", objs[0].GetKind())
		assert.Equal(t, "v1", objs[0].GetAPIVersion())
	})

	t.Run("namespace filter", func(t *testing.T) {
		t.Parallel()
		mg := t.TempDir()
		nsDir := filepath.Join(mg, "bundle", "namespaces", "app-ns")
		require.NoError(t, os.MkdirAll(nsDir, 0o755))
		yamlContent := `apiVersion: v1
kind: Secret
metadata:
  name: s1
  namespace: app-ns
`
		require.NoError(t, os.WriteFile(filepath.Join(nsDir, "secret.yaml"), []byte(yamlContent), 0o600))

		fetcher, err := NewMustGatherFetcher(mg)
		require.NoError(t, err)

		match := &ResourceSpec{Kind: "Secret", APIVersion: "v1", Namespace: "app-ns"}
		objs, err := fetcher.FetchResources(context.Background(), match)
		require.NoError(t, err)
		require.Len(t, objs, 1)
		assert.Equal(t, "s1", objs[0].GetName())

		otherNS := &ResourceSpec{Kind: "Secret", APIVersion: "v1", Namespace: "other-ns"}
		objs, err = fetcher.FetchResources(context.Background(), otherNS)
		require.NoError(t, err)
		assert.Len(t, objs, 0)
	})

	t.Run("list document expands items", func(t *testing.T) {
		t.Parallel()
		mg := t.TempDir()
		writeClusterScopedYAML(t, mg, filepath.Join("q", "cluster-scoped-resources", "list.yaml"), `apiVersion: v1
kind: List
items:
  - apiVersion: v1
    kind: Namespace
    metadata:
      name: ns-from-list
`)

		fetcher, err := NewMustGatherFetcher(mg)
		require.NoError(t, err)

		spec := &ResourceSpec{Kind: "Namespace", APIVersion: "v1", Required: true}
		objs, err := fetcher.FetchResources(context.Background(), spec)
		require.NoError(t, err)
		require.Len(t, objs, 1)
		assert.Equal(t, "ns-from-list", objs[0].GetName())
	})

	t.Run("non-list kind with top-level items keeps outer object", func(t *testing.T) {
		t.Parallel()
		mg := t.TempDir()
		writeClusterScopedYAML(t, mg, filepath.Join("q", "cluster-scoped-resources", "cm-items.yaml"), `apiVersion: v1
kind: ConfigMap
metadata:
  name: cm-with-items
items:
  - not-a-full-kubernetes-object
`)

		fetcher, err := NewMustGatherFetcher(mg)
		require.NoError(t, err)

		spec := &ResourceSpec{Kind: "ConfigMap", APIVersion: "v1", Required: true}
		objs, err := fetcher.FetchResources(context.Background(), spec)
		require.NoError(t, err)
		require.Len(t, objs, 1)
		assert.Equal(t, "cm-with-items", objs[0].GetName())
		assert.Equal(t, "ConfigMap", objs[0].GetKind())
	})

	t.Run("typed list kind suffix expands items", func(t *testing.T) {
		t.Parallel()
		mg := t.TempDir()
		writeClusterScopedYAML(t, mg, filepath.Join("q", "cluster-scoped-resources", "podlist.yaml"), `apiVersion: v1
kind: PodList
items:
  - apiVersion: v1
    kind: Pod
    metadata:
      name: p-from-podlist
      namespace: default
`)

		fetcher, err := NewMustGatherFetcher(mg)
		require.NoError(t, err)

		spec := &ResourceSpec{Kind: "Pod", APIVersion: "v1", Namespace: "default", Required: true}
		objs, err := fetcher.FetchResources(context.Background(), spec)
		require.NoError(t, err)
		require.Len(t, objs, 1)
		assert.Equal(t, "p-from-podlist", objs[0].GetName())
	})

	t.Run("no must-gather data", func(t *testing.T) {
		t.Parallel()
		mg := t.TempDir()
		fetcher, err := NewMustGatherFetcher(mg)
		require.NoError(t, err)

		spec := &ResourceSpec{Kind: "ConfigMap", APIVersion: "v1"}
		_, err = fetcher.FetchResources(context.Background(), spec)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "no must-gather data found")
	})

	t.Run("integer scalars are JSON-compatible and deep-copyable", func(t *testing.T) {
		t.Parallel()
		mg := t.TempDir()
		// yaml.v3 decodes integers as Go-native int, which
		// unstructured.DeepCopy rejects ("cannot deep copy int"), so the
		// fetcher must normalize captured objects to JSON-compatible
		// types, matching how the rest of kube-compare parses YAML via
		// sigs.k8s.io/yaml.
		writeClusterScopedYAML(t, mg, filepath.Join("bundle", "cluster-scoped-resources", "example.yaml"), `apiVersion: example.io/v1
kind: Example
metadata:
  name: myexample
spec:
  replicas: 3
  values:
  - 42
`)

		fetcher, err := NewMustGatherFetcher(mg)
		require.NoError(t, err)

		spec := &ResourceSpec{Kind: "Example", APIVersion: "example.io/v1", Required: true}
		objs, err := fetcher.FetchResources(context.Background(), spec)
		require.NoError(t, err)
		require.Len(t, objs, 1)

		require.NotPanics(t, func() { objs[0].DeepCopy() },
			"captured object must survive unstructured.DeepCopy")
		specMap, ok := objs[0].Object["spec"].(map[string]any)
		require.True(t, ok)
		replicas, ok := specMap["replicas"]
		require.True(t, ok)
		// apimachinery's DeepCopyJSONValue accepts int64 (and the
		// sigs.k8s.io/yaml path used elsewhere in kube-compare yields
		// int64 for integral values), so normalization must produce
		// int64 rather than float64 to preserve integer fidelity.
		assert.Equal(t, int64(3), replicas)
		values, ok := specMap["values"].([]any)
		require.True(t, ok)
		require.Len(t, values, 1)
		assert.Equal(t, int64(42), values[0])
	})

	t.Run("integer scalars in List items are JSON-compatible and deep-copyable", func(t *testing.T) {
		t.Parallel()
		mg := t.TempDir()
		// Guards the normalization call placement: it must run before
		// the List-expansion branch so expanded items are normalized
		// too.
		writeClusterScopedYAML(t, mg, filepath.Join("bundle", "cluster-scoped-resources", "list.yaml"), `apiVersion: v1
kind: List
items:
  - apiVersion: example.io/v1
    kind: Example
    metadata:
      name: from-list
    spec:
      replicas: 3
`)

		fetcher, err := NewMustGatherFetcher(mg)
		require.NoError(t, err)

		spec := &ResourceSpec{Kind: "Example", APIVersion: "example.io/v1", Required: true}
		objs, err := fetcher.FetchResources(context.Background(), spec)
		require.NoError(t, err)
		require.Len(t, objs, 1)

		require.NotPanics(t, func() { objs[0].DeepCopy() },
			"expanded List item must survive unstructured.DeepCopy")
		specMap, ok := objs[0].Object["spec"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, int64(3), specMap["replicas"])
	})

	t.Run("timestamp scalars are strings and deep-copyable", func(t *testing.T) {
		t.Parallel()
		mg := t.TempDir()
		// yaml.v3 decodes unquoted timestamps as time.Time, which
		// unstructured.DeepCopy rejects. The fetcher must retain
		// the original timestamp scalar text as a string.
		writeClusterScopedYAML(t, mg, filepath.Join("bundle", "cluster-scoped-resources", "example.yaml"), `apiVersion: example.io/v1
kind: Example
metadata:
  name: myexample
spec:
  expires: 2026-01-02T15:04:05Z
  notAfter: 2026-01-02
  at: 2026-06-01 10:00:00
`)

		fetcher, err := NewMustGatherFetcher(mg)
		require.NoError(t, err)

		spec := &ResourceSpec{Kind: "Example", APIVersion: "example.io/v1", Required: true}
		objs, err := fetcher.FetchResources(context.Background(), spec)
		require.NoError(t, err)
		require.Len(t, objs, 1)

		require.NotPanics(t, func() { objs[0].DeepCopy() },
			"captured object must survive unstructured.DeepCopy")
		specMap, ok := objs[0].Object["spec"].(map[string]any)
		require.True(t, ok)
		// Original scalar text is preserved, matching the
		// sigs.k8s.io/yaml path, which retains timestamp text
		// instead of decoding it to time.Time.
		assert.Equal(t, "2026-01-02T15:04:05Z", specMap["expires"])
		assert.Equal(t, "2026-01-02", specMap["notAfter"])
		assert.Equal(t, "2026-06-01 10:00:00", specMap["at"])
	})

	t.Run("non-string-key mappings are converted and deep-copyable", func(t *testing.T) {
		t.Parallel()
		mg := t.TempDir()
		// yaml.v3 decodes nested mappings with non-string keys as
		// map[any]any, which unstructured.DeepCopy rejects.
		// Normalization must convert them to map[string]any.
		writeClusterScopedYAML(t, mg, filepath.Join("bundle", "cluster-scoped-resources", "example.yaml"), `apiVersion: example.io/v1
kind: Example
metadata:
  name: myexample
spec:
  thresholds:
    1: low
    2: high
`)

		fetcher, err := NewMustGatherFetcher(mg)
		require.NoError(t, err)

		spec := &ResourceSpec{Kind: "Example", APIVersion: "example.io/v1", Required: true}
		objs, err := fetcher.FetchResources(context.Background(), spec)
		require.NoError(t, err)
		require.Len(t, objs, 1)

		require.NotPanics(t, func() { objs[0].DeepCopy() },
			"captured object must survive unstructured.DeepCopy")
		specMap, ok := objs[0].Object["spec"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, map[string]any{"1": "low", "2": "high"}, specMap["thresholds"])
	})

	t.Run("integer exceeding int64 range is deep-copyable", func(t *testing.T) {
		t.Parallel()
		mg := t.TempDir()
		// yaml.v3 decodes integers above math.MaxInt64 as uint64,
		// which unstructured.DeepCopy also rejects. Such values do
		// not fit int64, so normalization falls back to float64
		// (DeepCopy-legal, at the cost of precision).
		writeClusterScopedYAML(t, mg, filepath.Join("bundle", "cluster-scoped-resources", "example.yaml"), `apiVersion: example.io/v1
kind: Example
metadata:
  name: myexample
spec:
  huge: 18446744073709551615
`)

		fetcher, err := NewMustGatherFetcher(mg)
		require.NoError(t, err)

		spec := &ResourceSpec{Kind: "Example", APIVersion: "example.io/v1", Required: true}
		objs, err := fetcher.FetchResources(context.Background(), spec)
		require.NoError(t, err)
		require.Len(t, objs, 1)

		require.NotPanics(t, func() { objs[0].DeepCopy() },
			"captured object must survive unstructured.DeepCopy")
		specMap, ok := objs[0].Object["spec"].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, float64(math.MaxUint64), specMap["huge"])
	})
}
