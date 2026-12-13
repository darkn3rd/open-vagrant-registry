// Package storage keeps box files in any gocloud.dev/blob bucket: local
// files, S3 and S3-compatible stores (RustFS, SeaweedFS, Garage, R2...),
// Azure Blob or GCS.
//
// Clients never get storage credentials. They get short-lived URLs: the
// backend's own signed URLs when it has them, otherwise URLs on this server,
// signed with HMAC, that stream to and from the bucket.
package storage

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gocloud.dev/blob"
	_ "gocloud.dev/blob/azureblob"
	"gocloud.dev/blob/fileblob"
	_ "gocloud.dev/blob/gcsblob"
	_ "gocloud.dev/blob/memblob"
	_ "gocloud.dev/blob/s3blob"
	"gocloud.dev/gcerrors"
)

// ProxyPrefix is where proxied storage URLs are served.
const ProxyPrefix = "/_storage/"

type Options struct {
	URL       string
	PublicURL string
	Secret    []byte
	// Proxy forces every transfer through this server.
	Proxy bool
	TTL   time.Duration
}

type Storage struct {
	bucket *blob.Bucket
	opts   Options
	// OnUploaded runs after a proxied upload tied to an architecture
	// finishes, with the object's key and size.
	OnUploaded func(ctx context.Context, archID, key string, size int64) error
}

func Open(ctx context.Context, o Options) (*Storage, error) {
	if len(o.Secret) == 0 {
		return nil, errors.New("storage: secret is required")
	}
	if o.TTL <= 0 {
		o.TTL = time.Hour
	}
	var (
		b   *blob.Bucket
		err error
	)
	if !strings.Contains(o.URL, "://") {
		// A plain directory. Temp files go next to the objects so the final
		// rename never crosses filesystems.
		var dir string
		if dir, err = filepath.Abs(o.URL); err == nil {
			b, err = fileblob.OpenBucket(dir, &fileblob.Options{CreateDir: true, NoTempDir: true})
		}
	} else {
		b, err = blob.OpenBucket(ctx, o.URL)
	}
	if err != nil {
		return nil, fmt.Errorf("storage: open %q: %w", redact(o.URL), err)
	}
	return &Storage{bucket: b, opts: o}, nil
}

func (s *Storage) Close() error { return s.bucket.Close() }

// Ready reports whether the bucket can be reached.
func (s *Storage) Ready(ctx context.Context) error {
	ok, err := s.bucket.IsAccessible(ctx)
	if err == nil && !ok {
		err = errors.New("bucket does not exist or is not accessible")
	}
	return err
}

// ObjectKey is the key for a new upload. The prefix mirrors the registry
// tree so that deleting any node can delete its files by prefix.
func ObjectKey(prefix, archID string) string {
	return path.Join(prefix, archID, strconv.FormatInt(time.Now().UnixNano(), 36)+".box")
}

// DownloadURL returns a URL for fetching key.
func (s *Storage) DownloadURL(ctx context.Context, key string) (string, error) {
	if !s.opts.Proxy {
		u, err := s.bucket.SignedURL(ctx, key, &blob.SignedURLOptions{Method: http.MethodGet, Expiry: s.opts.TTL})
		if err == nil {
			return u, nil
		}
		if gcerrors.Code(err) != gcerrors.Unimplemented {
			return "", err
		}
	}
	return s.proxyURL(http.MethodGet, key, ""), nil
}

// DirectUploadURL returns a URL the client PUTs the file to; completion is
// reported separately by the client.
func (s *Storage) DirectUploadURL(ctx context.Context, key string) (string, error) {
	if !s.opts.Proxy {
		u, err := s.bucket.SignedURL(ctx, key, &blob.SignedURLOptions{Method: http.MethodPut, Expiry: s.opts.TTL})
		if err == nil {
			return u, nil
		}
		if gcerrors.Code(err) != gcerrors.Unimplemented {
			return "", err
		}
	}
	return s.proxyURL(http.MethodPut, key, ""), nil
}

// UploadURL returns a URL on this server; when the PUT finishes,
// OnUploaded marks archID as hosted.
func (s *Storage) UploadURL(key, archID string) string {
	return s.proxyURL(http.MethodPut, key, archID)
}

// Size returns the size of a stored object, or ErrNotFound.
func (s *Storage) Size(ctx context.Context, key string) (int64, error) {
	a, err := s.bucket.Attributes(ctx, key)
	if gcerrors.Code(err) == gcerrors.NotFound {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return a.Size, nil
}

var ErrNotFound = errors.New("storage: object not found")

func (s *Storage) Delete(ctx context.Context, key string) error {
	err := s.bucket.Delete(ctx, key)
	if gcerrors.Code(err) == gcerrors.NotFound {
		return nil
	}
	return err
}

// DeletePrefix removes every object under prefix. Failures are logged and
// do not stop the rest, since the records pointing at them are already gone.
func (s *Storage) DeletePrefix(ctx context.Context, prefix string) {
	prefix = strings.TrimSuffix(prefix, "/") + "/"
	it := s.bucket.List(&blob.ListOptions{Prefix: prefix})
	for {
		obj, err := it.Next(ctx)
		if err == io.EOF {
			return
		}
		if err != nil {
			slog.Warn("storage: list for delete", "prefix", prefix, "err", err)
			return
		}
		if obj.IsDir {
			continue
		}
		if err := s.Delete(ctx, obj.Key); err != nil {
			slog.Warn("storage: delete", "key", obj.Key, "err", err)
		}
	}
}

func (s *Storage) proxyURL(method, key, archID string) string {
	exp := strconv.FormatInt(time.Now().Add(s.opts.TTL).Unix(), 10)
	q := url.Values{}
	q.Set("exp", exp)
	if archID != "" {
		q.Set("arch", archID)
	}
	q.Set("sig", s.sign(method, key, exp, archID))
	return s.opts.PublicURL + ProxyPrefix + escapeKey(key) + "?" + q.Encode()
}

func (s *Storage) sign(method, key, exp, archID string) string {
	m := hmac.New(sha256.New, s.opts.Secret)
	fmt.Fprintf(m, "%s\n%s\n%s\n%s", method, key, exp, archID)
	return hex.EncodeToString(m.Sum(nil))
}

func (s *Storage) verify(r *http.Request, key string) (archID string, ok bool) {
	q := r.URL.Query()
	exp, archID := q.Get("exp"), q.Get("arch")
	n, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || time.Now().Unix() > n {
		return "", false
	}
	method := r.Method
	if method == http.MethodHead {
		method = http.MethodGet
	}
	want := s.sign(method, key, exp, archID)
	return archID, hmac.Equal([]byte(want), []byte(q.Get("sig")))
}

// ServeHTTP serves proxied GET/HEAD downloads and PUT uploads under
// ProxyPrefix.
func (s *Storage) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key, err := url.PathUnescape(strings.TrimPrefix(r.URL.EscapedPath(), ProxyPrefix))
	if err != nil || key == "" {
		http.Error(w, "bad key", http.StatusBadRequest)
		return
	}
	archID, ok := s.verify(r, key)
	if !ok {
		http.Error(w, "invalid or expired signature", http.StatusForbidden)
		return
	}
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		s.serveDownload(w, r, key)
	case http.MethodPut:
		s.serveUpload(w, r, key, archID)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Storage) serveDownload(w http.ResponseWriter, r *http.Request, key string) {
	rd, err := s.bucket.NewReader(r.Context(), key, nil)
	if gcerrors.Code(err) == gcerrors.NotFound {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer rd.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+path.Base(key)+`"`)
	http.ServeContent(w, r, path.Base(key), rd.ModTime(), rd)
}

func (s *Storage) serveUpload(w http.ResponseWriter, r *http.Request, key, archID string) {
	ctx := r.Context()
	wr, err := s.bucket.NewWriter(ctx, key, &blob.WriterOptions{ContentType: "application/octet-stream"})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	n, err := io.Copy(wr, r.Body)
	if err != nil {
		wr.Close()
		s.Delete(ctx, key)
		http.Error(w, "upload failed: "+err.Error(), http.StatusBadRequest)
		return
	}
	if err := wr.Close(); err != nil {
		http.Error(w, "upload failed: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if archID != "" && s.OnUploaded != nil {
		if err := s.OnUploaded(ctx, archID, key, n); err != nil {
			s.Delete(ctx, key)
			http.Error(w, "upload not recorded: "+err.Error(), http.StatusConflict)
			return
		}
	}
	w.WriteHeader(http.StatusOK)
}

func escapeKey(key string) string {
	parts := strings.Split(key, "/")
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return strings.Join(parts, "/")
}

// redact hides credentials in a storage URL for error messages.
func redact(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<invalid url>"
	}
	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "secret") || strings.Contains(lk, "key") || strings.Contains(lk, "token") || strings.Contains(lk, "password") {
			q.Set(k, "REDACTED")
		}
	}
	u.RawQuery = q.Encode()
	u.User = nil
	return u.String()
}
