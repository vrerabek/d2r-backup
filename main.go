package main

import (
	"context"
	"crypto/md5"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/joho/godotenv"
)

var ignoredExtensions = map[string]bool{
	".ctlo": true,
	".map":  true,
	".ma0":  true,
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil {
		return fmt.Errorf("loading .env: %w", err)
	}

	bucket := os.Getenv("S3_BUCKET")
	if bucket == "" {
		return fmt.Errorf("S3_BUCKET is required in .env")
	}
	region := os.Getenv("AWS_REGION")
	if region == "" {
		return fmt.Errorf("AWS_REGION is required in .env")
	}
	accessKey := os.Getenv("AWS_ACCESS_KEY_ID")
	secretKey := os.Getenv("AWS_SECRET_ACCESS_KEY")
	if accessKey == "" || secretKey == "" {
		return fmt.Errorf("AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY are required in .env")
	}
	prefix := os.Getenv("S3_PREFIX")
	if prefix == "" {
		prefix = "saves"
	}

	if isGameRunning() {
		return fmt.Errorf("D2R is currently running — close the game before backing up")
	}

	saveDir, err := findSaveDir()
	if err != nil {
		return err
	}
	fmt.Printf("Save directory: %s\n", saveDir)

	files, err := collectFiles(saveDir)
	if err != nil {
		return fmt.Errorf("reading save directory: %w", err)
	}
	if len(files) == 0 {
		fmt.Println("No files to back up.")
		return nil
	}

	ctx := context.Background()
	client, err := newS3Client(ctx, region, accessKey, secretKey)
	if err != nil {
		return fmt.Errorf("creating S3 client: %w", err)
	}

	existing, err := listExistingObjects(ctx, client, bucket, prefix)
	if err != nil {
		return fmt.Errorf("listing existing objects: %w", err)
	}

	var uploaded, skipped int
	var errors []string

	for _, path := range files {
		name := filepath.Base(path)
		key := prefix + "/" + name

		skip, err := shouldSkip(path, existing[key])
		if err != nil {
			errors = append(errors, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		if skip {
			skipped++
			continue
		}

		if err := uploadFile(ctx, client, bucket, key, path); err != nil {
			errors = append(errors, fmt.Sprintf("%s: %v", name, err))
			continue
		}
		fmt.Printf("  uploaded: %s\n", name)
		uploaded++
	}

	fmt.Printf("\nDone: %d uploaded, %d unchanged, %d errors\n", uploaded, skipped, len(errors))
	for _, e := range errors {
		fmt.Fprintf(os.Stderr, "  error: %s\n", e)
	}
	if len(errors) > 0 {
		return fmt.Errorf("%d file(s) failed to upload", len(errors))
	}
	return nil
}

func isGameRunning() bool {
	out, err := exec.Command("pgrep", "-fi", "d2r.exe").Output()
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(out)) != ""
}

func findSaveDir() (string, error) {
	if dir := os.Getenv("SAVE_DIR"); dir != "" {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir, nil
		}
		return "", fmt.Errorf("SAVE_DIR %q does not exist or is not a directory", dir)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("getting home directory: %w", err)
	}

	candidates := []string{
		filepath.Join(home, ".var/app/com.valvesoftware.Steam/.local/share/Steam/steamapps/compatdata/2536520/pfx/drive_c/users/steamuser/Saved Games/Diablo II Resurrected"),
		filepath.Join(home, ".local/share/Steam/steamapps/compatdata/2536520/pfx/drive_c/users/steamuser/Saved Games/Diablo II Resurrected"),
	}

	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir, nil
		}
	}

	return "", fmt.Errorf("D2R save directory not found — set SAVE_DIR in .env")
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
