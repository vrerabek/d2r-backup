package main

import (
	"context"
	"crypto/md5"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

var ignoredExtensions = map[string]bool{
	".ctlo": true,
	".map":  true,
	".ma0":  true,
}

// Logger receives human-readable progress lines. The CLI prints them to
// stdout; the GUI streams them to the browser.
type Logger func(format string, args ...any)

// Result summarizes a completed backup or restore.
type Result struct {
	Changed   int      `json:"changed"` // uploaded or downloaded
	Unchanged int      `json:"unchanged"`
	Errors    []string `json:"errors"`
}

func backup(ctx context.Context, client *s3.Client, bucket, prefix, saveDir string, log Logger) (Result, error) {
	var res Result

	files, err := collectFiles(saveDir)
	if err != nil {
		return res, fmt.Errorf("reading save directory: %w", err)
	}
	if len(files) == 0 {
		log("No files to back up.")
		return res, nil
	}

	existing, err := listExistingObjects(ctx, client, bucket, prefix)
	if err != nil {
		return res, fmt.Errorf("listing existing objects: %w", err)
	}

	for _, path := range files {
		name := filepath.Base(path)
		key := prefix + "/" + name

		skip, err := shouldSkip(path, existing[key])
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		if skip {
			res.Unchanged++
			continue
		}

		if err := uploadFile(ctx, client, bucket, key, path); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		log("  uploaded: %s", name)
		res.Changed++
	}

	log("Done: %d uploaded, %d unchanged, %d errors", res.Changed, res.Unchanged, len(res.Errors))
	for _, e := range res.Errors {
		log("  error: %s", e)
	}
	if len(res.Errors) > 0 {
		return res, fmt.Errorf("%d file(s) failed to upload", len(res.Errors))
	}
	return res, nil
}

func restore(ctx context.Context, client *s3.Client, bucket, prefix, saveDir string, log Logger) (Result, error) {
	var res Result

	existing, err := listExistingObjects(ctx, client, bucket, prefix)
	if err != nil {
		return res, fmt.Errorf("listing S3 objects: %w", err)
	}
	if len(existing) == 0 {
		log("No files found in S3.")
		return res, nil
	}

	for key, etag := range existing {
		name := filepath.Base(key)
		localPath := filepath.Join(saveDir, name)

		localHash, _ := fileMD5(localPath)
		if localHash == etag {
			res.Unchanged++
			continue
		}

		if err := downloadFile(ctx, client, bucket, key, localPath); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		log("  restored: %s", name)
		res.Changed++
	}

	log("Done: %d restored, %d unchanged, %d errors", res.Changed, res.Unchanged, len(res.Errors))
	for _, e := range res.Errors {
		log("  error: %s", e)
	}
	if len(res.Errors) > 0 {
		return res, fmt.Errorf("%d file(s) failed to restore", len(res.Errors))
	}
	return res, nil
}

func collectFiles(dir string) ([]string, error) {
	var files []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ignoredExtensions[ext] {
			continue
		}
		files = append(files, filepath.Join(dir, e.Name()))
	}
	return files, nil
}

func newS3Client(ctx context.Context, region, accessKey, secretKey string) (*s3.Client, error) {
	cfg, err := config.LoadDefaultConfig(ctx,
		config.WithRegion(region),
		config.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(accessKey, secretKey, "")),
	)
	if err != nil {
		return nil, err
	}
	return s3.NewFromConfig(cfg), nil
}

func listExistingObjects(ctx context.Context, client *s3.Client, bucket, prefix string) (map[string]string, error) {
	etags := make(map[string]string)
	input := &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String(prefix + "/"),
	}
	paginator := s3.NewListObjectsV2Paginator(client, input)
	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, obj := range page.Contents {
			etags[*obj.Key] = strings.Trim(*obj.ETag, "\"")
		}
	}
	return etags, nil
}

func shouldSkip(localPath, remoteETag string) (bool, error) {
	if remoteETag == "" {
		return false, nil
	}
	localHash, err := fileMD5(localPath)
	if err != nil {
		return false, err
	}
	return localHash == remoteETag, nil
}

func fileMD5(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func uploadFile(ctx context.Context, client *s3.Client, bucket, key, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
		Body:   f,
	})
	return err
}

func downloadFile(ctx context.Context, client *s3.Client, bucket, key, localPath string) error {
	out, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return err
	}
	defer out.Body.Close()

	f, err := os.Create(localPath)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = io.Copy(f, out.Body)
	return err
}
