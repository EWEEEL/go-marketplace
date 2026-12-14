package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

type Bucket struct {
	client *minio.Client
	name   string
}

func Open(ctx context.Context, endpoint, key, secret, name string, tls bool) (*Bucket, error) {
	c, err := minio.New(endpoint, &minio.Options{Creds: credentials.NewStaticV4(key, secret, ""), Secure: tls})
	if err != nil {
		return nil, err
	}
	exists, err := c.BucketExists(ctx, name)
	if err != nil {
		return nil, err
	}
	if !exists {
		if err := c.MakeBucket(ctx, name, minio.MakeBucketOptions{}); err != nil {
			return nil, err
		}
	}
	return &Bucket{c, name}, nil
}

func (b *Bucket) Ping(ctx context.Context) error {
	ok, err := b.client.BucketExists(ctx, b.name)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("missing bucket %s", b.name)
	}
	return nil
}

func (b *Bucket) Put(ctx context.Context, key, mime string, data []byte) error {
	_, err := b.client.PutObject(ctx, b.name, key, bytes.NewReader(data), int64(len(data)), minio.PutObjectOptions{ContentType: mime})
	return err
}

func (b *Bucket) Read(ctx context.Context, key string, size int64) ([]byte, error) {
	obj, err := b.client.GetObject(ctx, b.name, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	defer obj.Close()
	data, err := io.ReadAll(io.LimitReader(obj, size+1))
	if err == nil && int64(len(data)) != size {
		return nil, io.ErrUnexpectedEOF
	}
	return data, err
}

func (b *Bucket) Remove(ctx context.Context, key string) error {
	return b.client.RemoveObject(ctx, b.name, key, minio.RemoveObjectOptions{})
}
