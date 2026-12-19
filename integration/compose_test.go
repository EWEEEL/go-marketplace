//go:build integration

package integration

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMarketplace(t *testing.T) {
	services := testServices{
		databaseURL:   os.Getenv("TEST_DATABASE_URL"),
		minioEndpoint: os.Getenv("TEST_MINIO_ENDPOINT"),
		accessKey:     "tester",
		secretKey:     "test-only",
	}
	require.NotEmpty(t, services.databaseURL, "set TEST_DATABASE_URL or run compose.test.yaml")
	require.NotEmpty(t, services.minioEndpoint, "set TEST_MINIO_ENDPOINT or run compose.test.yaml")
	runMarketplace(t, services)
}
