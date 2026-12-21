package request

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateTLDRequest_Type(t *testing.T) {
	var req CreateTLDRequest
	require.NoError(t, json.Unmarshal([]byte(`{"Name":"xn--p1ai","RyID":"ry","Type":" country-code "}`), &req))
	cmd, err := req.ToCreateTLDCommand()
	require.NoError(t, err)
	assert.Equal(t, "country-code", cmd.Type, "the type reaches the command, trimmed")
	assert.True(t, cmd.CreateOperatorRegistrars)
	assert.True(t, cmd.AllowEscrowImport)

	req = CreateTLDRequest{}
	require.NoError(t, json.Unmarshal([]byte(`{"Name":"xn--p1ai","RyID":"ry"}`), &req))
	cmd, err = req.ToCreateTLDCommand()
	require.NoError(t, err)
	assert.Empty(t, cmd.Type, "absent: the service falls back to the guess")
}
