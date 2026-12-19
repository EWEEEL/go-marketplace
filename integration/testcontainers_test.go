//go:build testcontainers

package integration

import (
	"context"
	"crypto/rand"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestMarketplaceTestcontainers(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Minute)
	defer cancel()

	// Use the same pinned MinIO build as Compose, including its BuildKit cache mounts.
	const minioImage = "go-marketplace-test-minio:local"
	build := exec.CommandContext(ctx, "docker", "build", "--quiet", "--tag", minioImage, "../deploy/minio")
	output, err := build.CombinedOutput()
	require.NoError(t, err, "build MinIO image: %s", output)

	db, err := postgres.Run(ctx, "postgres:17",
		postgres.WithDatabase("market_test"),
		postgres.WithUsername("tester"),
		postgres.WithPassword(rand.Text()),
		postgres.BasicWaitStrategies(),
	)
	testcontainers.CleanupContainer(t, db)
	require.NoError(t, err)
	databaseURL, err := db.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	accessKey, secretKey := rand.Text(), rand.Text()
	minio, err := testcontainers.Run(ctx, minioImage,
		testcontainers.WithEnv(map[string]string{
			"MINIO_ROOT_USER":     accessKey,
			"MINIO_ROOT_PASSWORD": secretKey,
		}),
		testcontainers.WithExposedPorts("9000/tcp"),
		testcontainers.WithWaitStrategy(wait.ForHTTP("/minio/health/live").WithPort("9000/tcp")),
	)
	testcontainers.CleanupContainer(t, minio)
	require.NoError(t, err)
	endpoint, err := minio.PortEndpoint(ctx, "9000/tcp", "")
	require.NoError(t, err)

	runMarketplace(t, testServices{
		databaseURL:   databaseURL,
		minioEndpoint: endpoint,
		accessKey:     accessKey,
		secretKey:     secretKey,
	})
}
