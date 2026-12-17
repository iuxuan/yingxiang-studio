package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxS3AssetBytes = 20 << 20
	readyCacheTTL   = 30 * time.Second
)

// S3Config configures an S3-compatible object store (Cloudflare R2, AWS S3, Supabase S3, MinIO).
type S3Config struct {
	Endpoint        string
	Bucket          string
	Region          string
	AccessKeyID     string
	SecretAccessKey string
	KeyPrefix       string
	ForcePathStyle  bool
	HTTPClient      *http.Client
}

// S3Store implements BlobStore over HTTP/HTTPS using zero-dependency AWS Signature Version 4.
type S3Store struct {
	scheme         string
	host           string
	basePath       string
	bucket         string
	region         string
	accessKeyID    string
	secretKey      string
	keyPrefix      string
	forcePathStyle bool
	client         *http.Client
	now            func() time.Time

	readyMu   sync.Mutex
	lastReady time.Time
}

// FromEnv constructs an S3Store when S3_ENDPOINT/S3_BUCKET/S3_ACCESS_KEY_ID/S3_SECRET_ACCESS_KEY
// are configured, or falls back to LocalStore when all S3 variables are unset.
// Partial S3 configuration fails fast to avoid silently writing production assets to ephemeral disk.
func FromEnv(referenceRoot, panelImageRoot string) (BlobStore, error) {
	endpoint := strings.TrimSpace(os.Getenv("S3_ENDPOINT"))
	bucket := strings.TrimSpace(os.Getenv("S3_BUCKET"))
	accessKey := strings.TrimSpace(os.Getenv("S3_ACCESS_KEY_ID"))
	secretKey := strings.TrimSpace(os.Getenv("S3_SECRET_ACCESS_KEY"))

	if endpoint == "" && bucket == "" && accessKey == "" && secretKey == "" {
		return NewLocalStore(referenceRoot, panelImageRoot), nil
	}
	if endpoint == "" || bucket == "" || accessKey == "" || secretKey == "" {
		return nil, fmt.Errorf("incomplete S3 configuration: S3_ENDPOINT, S3_BUCKET, S3_ACCESS_KEY_ID, and S3_SECRET_ACCESS_KEY must all be set together")
	}

	region := inferS3Region(endpoint, os.Getenv("S3_REGION"))

	forcePathStyle := true
	switch strings.ToLower(strings.TrimSpace(os.Getenv("S3_FORCE_PATH_STYLE"))) {
	case "0", "false", "no", "off":
		forcePathStyle = false
	}

	return NewS3Store(S3Config{
		Endpoint:        endpoint,
		Bucket:          bucket,
		Region:          region,
		AccessKeyID:     accessKey,
		SecretAccessKey: secretKey,
		KeyPrefix:       strings.TrimSpace(os.Getenv("S3_KEY_PREFIX")),
		ForcePathStyle:  forcePathStyle,
	})
}

func NewS3Store(cfg S3Config) (*S3Store, error) {
	parsed, err := url.Parse(strings.TrimSpace(cfg.Endpoint))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return nil, fmt.Errorf("S3_ENDPOINT must be a valid http:// or https:// URL")
	}
	bucket := strings.Trim(strings.TrimSpace(cfg.Bucket), "/")
	if bucket == "" || strings.Contains(bucket, "/") {
		return nil, fmt.Errorf("S3_BUCKET must be a single non-empty bucket name")
	}
	if strings.TrimSpace(cfg.AccessKeyID) == "" || strings.TrimSpace(cfg.SecretAccessKey) == "" {
		return nil, fmt.Errorf("S3 credentials must not be empty")
	}
	region := inferS3Region(cfg.Endpoint, cfg.Region)
	basePath := strings.TrimRight(parsed.Path, "/")
	// Guard against users pasting https://<account>.r2.cloudflarestorage.com/<bucket> as S3_ENDPOINT.
	if basePath == "/"+bucket {
		basePath = ""
	}
	prefix := strings.Trim(strings.TrimSpace(cfg.KeyPrefix), "/")
	if prefix != "" {
		prefix += "/"
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Second}
	}
	return &S3Store{
		scheme:         parsed.Scheme,
		host:           parsed.Host,
		basePath:       basePath,
		bucket:         bucket,
		region:         region,
		accessKeyID:    strings.TrimSpace(cfg.AccessKeyID),
		secretKey:      strings.TrimSpace(cfg.SecretAccessKey),
		keyPrefix:      prefix,
		forcePathStyle: cfg.ForcePathStyle,
		client:         client,
		now:            time.Now,
	}, nil
}

func (s *S3Store) Backend() string { return "s3" }

func (s *S3Store) fullKey(rawKey string) (string, error) {
	cleaned, err := cleanKey(rawKey)
	if err != nil {
		return "", err
	}
	return s.keyPrefix + cleaned, nil
}

func (s *S3Store) fullPrefix(rawPrefix string) (string, error) {
	trimmed := strings.TrimSuffix(rawPrefix, "/")
	cleaned, err := cleanKey(trimmed)
	if err != nil {
		return "", err
	}
	return s.keyPrefix + cleaned + "/", nil
}

func (s *S3Store) Put(ctx context.Context, key, contentType string, data []byte) error {
	objKey, err := s.fullKey(key)
	if err != nil {
		return err
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	resp, err := s.doRequest(ctx, http.MethodPut, objKey, nil, contentType, data)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("s3 PUT %s returned HTTP %d", key, resp.StatusCode)
	}
	return nil
}

func (s *S3Store) Get(ctx context.Context, key string) ([]byte, error) {
	objKey, err := s.fullKey(key)
	if err != nil {
		return nil, err
	}
	resp, err := s.doRequest(ctx, http.MethodGet, objKey, nil, "", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, os.ErrNotExist
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("s3 GET %s returned HTTP %d", key, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxS3AssetBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxS3AssetBytes {
		return nil, fmt.Errorf("s3 object %s exceeds %d bytes safety ceiling", key, maxS3AssetBytes)
	}
	return data, nil
}

func (s *S3Store) Exists(ctx context.Context, key string) (bool, error) {
	objKey, err := s.fullKey(key)
	if err != nil {
		return false, err
	}
	resp, err := s.doRequest(ctx, http.MethodHead, objKey, nil, "", nil)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	default:
		return false, fmt.Errorf("s3 HEAD %s returned HTTP %d", key, resp.StatusCode)
	}
}

func (s *S3Store) Delete(ctx context.Context, key string) (bool, error) {
	exists, err := s.Exists(ctx, key)
	if err != nil || !exists {
		return false, err
	}
	objKey, err := s.fullKey(key)
	if err != nil {
		return false, err
	}
	resp, err := s.doRequest(ctx, http.MethodDelete, objKey, nil, "", nil)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNotFound {
		return false, fmt.Errorf("s3 DELETE %s returned HTTP %d", key, resp.StatusCode)
	}
	return true, nil
}

type listBucketResult struct {
	IsTruncated           bool   `xml:"IsTruncated"`
	NextContinuationToken string `xml:"NextContinuationToken"`
	Contents              []struct {
		Key string `xml:"Key"`
	} `xml:"Contents"`
}

func (s *S3Store) DeletePrefix(ctx context.Context, prefix string) (int, error) {
	objPrefix, err := s.fullPrefix(prefix)
	if err != nil {
		return 0, err
	}
	removed := 0
	token := ""
	for {
		query := url.Values{}
		query.Set("list-type", "2")
		query.Set("prefix", objPrefix)
		if token != "" {
			query.Set("continuation-token", token)
		}
		resp, err := s.doRequest(ctx, http.MethodGet, "", query, "", nil)
		if err != nil {
			return removed, err
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if readErr != nil {
			return removed, readErr
		}
		if resp.StatusCode != http.StatusOK {
			return removed, fmt.Errorf("s3 ListObjectsV2 returned HTTP %d", resp.StatusCode)
		}
		var parsed listBucketResult
		if err := xml.Unmarshal(body, &parsed); err != nil {
			return removed, fmt.Errorf("parse s3 ListObjectsV2 XML: %w", err)
		}
		for _, item := range parsed.Contents {
			if !strings.HasPrefix(item.Key, objPrefix) {
				continue
			}
			delResp, delErr := s.doRequest(ctx, http.MethodDelete, item.Key, nil, "", nil)
			if delErr != nil {
				return removed, delErr
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(delResp.Body, 4096))
			delResp.Body.Close()
			if delResp.StatusCode != http.StatusNoContent && delResp.StatusCode != http.StatusOK && delResp.StatusCode != http.StatusNotFound {
				return removed, fmt.Errorf("s3 DELETE %s returned HTTP %d", item.Key, delResp.StatusCode)
			}
			removed++
		}
		if !parsed.IsTruncated || parsed.NextContinuationToken == "" {
			break
		}
		token = parsed.NextContinuationToken
	}
	return removed, nil
}

func (s *S3Store) CheckReady(ctx context.Context) error {
	s.readyMu.Lock()
	if !s.lastReady.IsZero() && s.now().Sub(s.lastReady) < readyCacheTTL {
		s.readyMu.Unlock()
		return nil
	}
	s.readyMu.Unlock()

	query := url.Values{}
	query.Set("list-type", "2")
	query.Set("max-keys", "1")
	if s.keyPrefix != "" {
		query.Set("prefix", s.keyPrefix)
	}
	resp, err := s.doRequest(ctx, http.MethodGet, "", query, "", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("s3 readiness check returned HTTP %d", resp.StatusCode)
	}

	s.readyMu.Lock()
	s.lastReady = s.now()
	s.readyMu.Unlock()
	return nil
}

func (s *S3Store) doRequest(ctx context.Context, method, objectKey string, query url.Values, contentType string, payload []byte) (*http.Response, error) {
	host := s.host
	var rawPathBuilder strings.Builder
	rawPathBuilder.WriteString(s.basePath)
	if s.forcePathStyle {
		rawPathBuilder.WriteByte('/')
		rawPathBuilder.WriteString(awsURIEncode(s.bucket, true))
	} else {
		host = s.bucket + "." + s.host
	}
	if objectKey != "" {
		rawPathBuilder.WriteByte('/')
		rawPathBuilder.WriteString(awsURIEncode(objectKey, false))
	} else if rawPathBuilder.Len() == 0 {
		rawPathBuilder.WriteByte('/')
	}
	canonicalURI := rawPathBuilder.String()
	canonicalQuery := awsCanonicalQuery(query)

	fullURL := s.scheme + "://" + host + canonicalURI
	if canonicalQuery != "" {
		fullURL += "?" + canonicalQuery
	}

	sum := sha256.Sum256(payload)
	payloadHash := hex.EncodeToString(sum[:])
	nowUTC := s.now().UTC()
	amzDate := nowUTC.Format("20060102T150405Z")
	dateStamp := nowUTC.Format("20060102")

	var bodyReader io.Reader
	if len(payload) > 0 {
		bodyReader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, err
	}
	req.Host = host
	if len(payload) > 0 {
		req.ContentLength = int64(len(payload))
	}
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)

	var canonicalHeaders strings.Builder
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
		canonicalHeaders.WriteString("content-type:")
		canonicalHeaders.WriteString(strings.TrimSpace(contentType))
		canonicalHeaders.WriteByte('\n')
		signedHeaders = "content-type;" + signedHeaders
	}
	canonicalHeaders.WriteString("host:")
	canonicalHeaders.WriteString(host)
	canonicalHeaders.WriteByte('\n')
	canonicalHeaders.WriteString("x-amz-content-sha256:")
	canonicalHeaders.WriteString(payloadHash)
	canonicalHeaders.WriteByte('\n')
	canonicalHeaders.WriteString("x-amz-date:")
	canonicalHeaders.WriteString(amzDate)
	canonicalHeaders.WriteByte('\n')

	canonicalRequest := strings.Join([]string{
		method,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders.String(),
		signedHeaders,
		payloadHash,
	}, "\n")

	reqHash := sha256.Sum256([]byte(canonicalRequest))
	credentialScope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, s.region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		credentialScope,
		hex.EncodeToString(reqHash[:]),
	}, "\n")

	signingKey := deriveSigningKey(s.secretKey, dateStamp, s.region, "s3")
	signature := hex.EncodeToString(hmacSHA256(signingKey, []byte(stringToSign)))

	req.Header.Set("Authorization", fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		s.accessKeyID, credentialScope, signedHeaders, signature,
	))

	return s.client.Do(req)
}

func inferS3Region(endpoint, configured string) string {
	region := strings.TrimSpace(configured)
	if parsed, err := url.Parse(strings.TrimSpace(endpoint)); err == nil {
		host := strings.ToLower(parsed.Hostname())
		// Backblaze B2 S3 endpoints follow s3.<region>.backblazeb2.com and require matching SigV4 region.
		if strings.HasPrefix(host, "s3.") && strings.HasSuffix(host, ".backblazeb2.com") {
			b2Region := strings.TrimSuffix(strings.TrimPrefix(host, "s3."), ".backblazeb2.com")
			if b2Region != "" && (region == "" || strings.EqualFold(region, "auto")) {
				return b2Region
			}
		}
		if strings.HasSuffix(host, ".r2.cloudflarestorage.com") && region == "" {
			return "auto"
		}
	}
	if region == "" {
		return "us-east-1"
	}
	return region
}

func hmacSHA256(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(data)
	return mac.Sum(nil)
}

func deriveSigningKey(secret, dateStamp, region, service string) []byte {
	kDate := hmacSHA256([]byte("AWS4"+secret), []byte(dateStamp))
	kRegion := hmacSHA256(kDate, []byte(region))
	kService := hmacSHA256(kRegion, []byte(service))
	return hmacSHA256(kService, []byte("aws4_request"))
}

func awsURIEncode(input string, encodeSlash bool) string {
	var out strings.Builder
	out.Grow(len(input))
	for i := 0; i < len(input); i++ {
		ch := input[i]
		if (ch >= 'A' && ch <= 'Z') ||
			(ch >= 'a' && ch <= 'z') ||
			(ch >= '0' && ch <= '9') ||
			ch == '-' || ch == '_' || ch == '.' || ch == '~' ||
			(ch == '/' && !encodeSlash) {
			out.WriteByte(ch)
		} else {
			fmt.Fprintf(&out, "%%%02X", ch)
		}
	}
	return out.String()
}

func awsCanonicalQuery(query url.Values) string {
	if len(query) == 0 {
		return ""
	}
	type pair struct{ k, v string }
	pairs := make([]pair, 0, len(query))
	for k, vals := range query {
		ek := awsURIEncode(k, true)
		if len(vals) == 0 {
			pairs = append(pairs, pair{k: ek, v: ""})
			continue
		}
		for _, v := range vals {
			pairs = append(pairs, pair{k: ek, v: awsURIEncode(v, true)})
		}
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].k == pairs[j].k {
			return pairs[i].v < pairs[j].v
		}
		return pairs[i].k < pairs[j].k
	})
	var out strings.Builder
	for i, p := range pairs {
		if i > 0 {
			out.WriteByte('&')
		}
		out.WriteString(p.k)
		out.WriteByte('=')
		out.WriteString(p.v)
	}
	return out.String()
}
