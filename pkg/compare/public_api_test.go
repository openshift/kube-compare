package compare_test

import (
	"io"
	"io/fs"
	"testing"

	"github.com/openshift/kube-compare/pkg/compare"
	"github.com/stretchr/testify/require"
)

type publicGetRefFS func(*compare.Options) (fs.FS, io.Closer, error)

var _ publicGetRefFS = (*compare.Options).GetRefFS

func TestGetRefFSPublicSourceCompatibility(t *testing.T) {
	options := &compare.Options{ReferenceConfig: t.TempDir() + "/metadata.yaml"}
	_, closer, err := options.GetRefFS()
	require.NoError(t, err)
	require.NotNil(t, closer)
	require.NoError(t, closer.Close())
}
