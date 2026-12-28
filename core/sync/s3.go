package sync

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// S3Backend uses path-style addressing. For virtual hosting include the
// bucket in Endpoint's hostname and leave Bucket empty.
type S3Backend struct {
	Endpoint, Region, Bucket           string
	AccessKey, SecretKey, SessionToken string `json:"-"`
	Transport                          http.RoundTripper
}

func digest(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func mac(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

// Sign signs a request with a SHA-256 payload hash using AWS Signature V4.
// All values in a query are encoded before sorting.
func (b S3Backend) Sign(req *http.Request, data []byte, now time.Time) error {
	if b.AccessKey == "" || b.SecretKey == "" || b.Region == "" {
		return errors.New("missing S3 credentials or region")
	}
	stamp := now.UTC().Format("20060102T150405Z")
	date := stamp[:8]
	payload := digest(data)
	req.Header.Set("X-Amz-Date", stamp)
	req.Header.Set("X-Amz-Content-Sha256", payload)
	headers := "host:" + req.URL.Host + "\nx-amz-content-sha256:" + payload + "\nx-amz-date:" + stamp + "\n"
	signed := "host;x-amz-content-sha256;x-amz-date"
	if b.SessionToken != "" {
		req.Header.Set("X-Amz-Security-Token", b.SessionToken)
		headers += "x-amz-security-token:" + b.SessionToken + "\n"
		signed += ";x-amz-security-token"
	}
	encode := func(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "+", "%20") }
	uri := strings.ReplaceAll(encode(req.URL.Path), "%2F", "/")
	if uri == "" {
		uri = "/"
	}
	req.URL.RawPath = uri
	type pair struct{ key, value string }
	var pairs []pair
	query, err := url.ParseQuery(req.URL.RawQuery)
	if err != nil {
		return err
	}
	for k, values := range query {
		for _, v := range values {
			pairs = append(pairs, pair{encode(k), encode(v)})
		}
	}
	slices.SortFunc(pairs, func(a, b pair) int {
		return cmp.Or(cmp.Compare(a.key, b.key), cmp.Compare(a.value, b.value))
	})
	var raw strings.Builder
	for i, p := range pairs {
		if i > 0 {
			raw.WriteByte('&')
		}
		raw.WriteString(p.key + "=" + p.value)
	}
	req.URL.RawQuery = raw.String()
	canonical := strings.Join([]string{req.Method, uri, req.URL.RawQuery, headers, signed, payload}, "\n")
	scope := date + "/" + b.Region + "/s3/aws4_request"
	str := "AWS4-HMAC-SHA256\n" + stamp + "\n" + scope + "\n" + digest([]byte(canonical))
	key := mac(mac(mac(mac([]byte("AWS4"+b.SecretKey), date), b.Region), "s3"), "aws4_request")
	signature := hex.EncodeToString(mac(key, str))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+b.AccessKey+"/"+scope+", SignedHeaders="+signed+", Signature="+signature)
	return nil
}

func (b S3Backend) do(ctx context.Context, method, key string, q url.Values, data []byte) ([]byte, error) {
	if q == nil && !validKey(key) {
		return nil, fs.ErrInvalid
	}
	if b.Bucket != "" {
		if !validKey(b.Bucket) || strings.Contains(b.Bucket, "/") {
			return nil, fs.ErrInvalid
		}
		key = b.Bucket + "/" + key
	}
	req, err := request(ctx, method, b.Endpoint, key, data)
	if err != nil {
		return nil, err
	}
	req.URL.RawQuery = q.Encode()
	if err := b.Sign(req, data, time.Now()); err != nil {
		return nil, err
	}
	return send(req, b.Transport)
}

func (b S3Backend) Get(ctx context.Context, key string) ([]byte, error) {
	return b.do(ctx, "GET", key, nil, nil)
}

func (b S3Backend) Head(ctx context.Context, key string) error {
	_, err := b.do(ctx, "HEAD", key, nil, nil)
	return err
}

func (b S3Backend) Put(ctx context.Context, key string, data []byte) error {
	_, err := b.do(ctx, "PUT", key, nil, data)
	return err
}

func (b S3Backend) Delete(ctx context.Context, key string) error {
	_, err := b.do(ctx, "DELETE", key, nil, nil)
	return err
}

func (b S3Backend) List(ctx context.Context, prefix string) ([]string, error) {
	if !validPrefix(prefix) {
		return nil, fs.ErrInvalid
	}
	q := url.Values{"list-type": {"2"}, "prefix": {prefix}}
	var keys []string
	seen := map[string]bool{}
	for {
		data, err := b.do(ctx, "GET", "", q, nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			XMLName               xml.Name `xml:"ListBucketResult"`
			Keys                  []string `xml:"Contents>Key"`
			IsTruncated           bool
			NextContinuationToken string
		}
		if err := xml.Unmarshal(data, &page); err != nil {
			return nil, err
		}
		for _, key := range page.Keys {
			if validKey(key) && strings.HasPrefix(key, prefix) {
				keys = append(keys, key)
			}
		}
		if !page.IsTruncated {
			return keys, nil
		}
		token := page.NextContinuationToken
		if token == "" || seen[token] {
			return nil, errors.New("invalid S3 continuation token")
		}
		seen[token] = true
		q.Set("continuation-token", token)
	}
}
