package e2e_test

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/openhealthsuite/diary/pkg/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func Test_ApiKeys_DisabledInSingleUserMode(t *testing.T) {
	sharedDb := filepath.Join(t.TempDir(), "ofd-e2e-apikeys.sqlite")
	startServer(t, 8939, "e2e-apikeys-user", sharedDb)

	hc := http.Client{}
	clnt, err := client.NewClientWithResponses("http://localhost:8939", client.WithHTTPClient(&hc))
	require.NoError(t, err)

	list, err := clnt.ListUserApiKeysWithResponse(t.Context())
	require.NoError(t, err)
	require.NotNil(t, list.JSON400)
	assert.Equal(t, int32(400), list.JSON400.Code)

	created, err := clnt.CreateUserApiKeyWithResponse(t.Context(), client.NewApiKey{Label: "e2e key"})
	require.NoError(t, err)
	require.NotNil(t, created.JSON400)
	assert.Equal(t, int32(400), created.JSON400.Code)

	deleted, err := clnt.DeleteUserApiKeyWithResponse(t.Context(), uuid.NewString())
	require.NoError(t, err)
	require.NotNil(t, deleted.JSON400)
	assert.Equal(t, int32(400), deleted.JSON400.Code)
}
