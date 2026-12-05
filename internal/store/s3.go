package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/feature/s3/transfermanager"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// s3Location is a parsed s3://bucket[/prefix][?options] location.
type s3Location struct {
	bucket   string
	prefix   string // empty or ending in "/"
	endpoint string
	region   string
	profile  string
	// pathStyle is nil when the location does not choose an addressing
	// style.
	pathStyle *bool
}

func parseS3Location(loc string) (*s3Location, error) {
	u, err := url.Parse(loc)
	if err != nil {
		return nil, fmt.Errorf("store location %q: %w", loc, err)
	}
	bad := func(format string, args ...any) error {
		return fmt.Errorf("store location %s: %s", u.Redacted(), fmt.Sprintf(format, args...))
	}
	switch {
	case u.User != nil:
		return nil, bad("credentials do not belong in the location; use the AWS environment variables or shared files")
	case u.Host == "":
		return nil, bad("no bucket")
	case u.Fragment != "":
		return nil, bad("unexpected fragment")
	}
	l := &s3Location{bucket: u.Host, prefix: strings.Trim(u.Path, "/")}
	if l.prefix != "" {
		l.prefix += "/"
	}
	for k, vs := range u.Query() {
		if len(vs) != 1 {
			return nil, bad("option %s given %d times", k, len(vs))
		}
		v := vs[0]
		switch k {
		case "endpoint":
			e, err := url.Parse(v)
			if err != nil || (e.Scheme != "http" && e.Scheme != "https") || e.Host == "" {
				return nil, bad("endpoint %q is not an http or https URL", v)
			}
			if e.User != nil {
				return nil, bad("credentials do not belong in the endpoint")
			}
			l.endpoint = v
		case "region":
			l.region = v
		case "profile":
			l.profile = v
		case "path_style":
			b, err := strconv.ParseBool(v)
			if err != nil {
				return nil, bad("path_style %q is not true or false", v)
			}
			l.pathStyle = &b
		default:
			return nil, bad("unknown option %q; known are endpoint, region, path_style and profile", k)
		}
	}
	return l, nil
}

// s3Backend keeps objects in a bucket under a key prefix. Objects below
// transfermanager's multipart threshold (16 MiB) go up in one PUT, larger
// ones in parts.
type s3Backend struct {
	client *s3.Client
	tm     *transfermanager.Client
	bucket string
	prefix string
	desc   string
}

// newS3Backend connects to the bucket of l with credentials and settings
// from the standard AWS chain: environment, shared config and credentials
// files, SSO, container and instance roles, web identity. Options in l
// override the environment.
func newS3Backend(ctx context.Context, l *s3Location) (*s3Backend, error) {
	opts := []func(*config.LoadOptions) error{
		// Several S3-compatible services reject the CRC32 trailers the SDK
		// sends by default.
		config.WithRequestChecksumCalculation(aws.RequestChecksumCalculationWhenRequired),
		config.WithResponseChecksumValidation(aws.ResponseChecksumValidationWhenRequired),
	}
	if l.profile != "" {
		opts = append(opts, config.WithSharedConfigProfile(l.profile))
	}
	if l.region != "" {
		opts = append(opts, config.WithRegion(l.region))
	}
	cfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("s3://%s: load AWS configuration: %w", l.bucket, err)
	}
	var endpoint, region string
	client := s3.NewFromConfig(cfg, func(o *s3.Options) {
		// o.BaseEndpoint holds AWS_ENDPOINT_URL_S3, AWS_ENDPOINT_URL or
		// endpoint_url of the shared config here.
		if l.endpoint != "" {
			o.BaseEndpoint = aws.String(l.endpoint)
		}
		custom := o.BaseEndpoint != nil
		o.UsePathStyle = custom
		if l.pathStyle != nil {
			o.UsePathStyle = *l.pathStyle
		}
		if o.Region == "" && custom {
			o.Region = "us-east-1"
		}
		endpoint, region = aws.ToString(o.BaseEndpoint), o.Region
	})
	if region == "" {
		return nil, fmt.Errorf("s3://%s: no region: set AWS_REGION or add ?region= to the location", l.bucket)
	}
	host := "AWS"
	if u, err := url.Parse(endpoint); err == nil && u.Host != "" {
		host = u.Host
	}
	b := &s3Backend{
		client: client,
		tm: transfermanager.New(client, func(o *transfermanager.Options) {
			o.RequestChecksumCalculation = aws.RequestChecksumCalculationWhenRequired
		}),
		bucket: l.bucket,
		prefix: l.prefix,
		desc:   fmt.Sprintf("s3://%s/%s (endpoint %s, region %s)", l.bucket, l.prefix, host, region),
	}
	return b, nil
}

func (b *s3Backend) String() string { return b.desc }

func (b *s3Backend) Get(ctx context.Context, key string) (io.ReadCloser, error) {
	out, err := b.client.GetObject(ctx, &s3.GetObjectInput{Bucket: &b.bucket, Key: aws.String(b.prefix + key)})
	if err != nil {
		return nil, b.err("get", key, err)
	}
	return out.Body, nil
}

func (b *s3Backend) Stat(ctx context.Context, key string) (Info, error) {
	out, err := b.client.HeadObject(ctx, &s3.HeadObjectInput{Bucket: &b.bucket, Key: aws.String(b.prefix + key)})
	if err != nil {
		return Info{}, b.err("stat", key, err)
	}
	return objectInfo(aws.ToInt64(out.ContentLength), aws.ToString(out.ETag)), nil
}

func objectInfo(size int64, etag string) Info {
	etag = strings.Trim(etag, `"`)
	info := Info{Size: size, Version: etag}
	// A single-part upload without KMS encryption has the MD5 as ETag.
	// Other ETags of 32 hex digits are possible, but they never equal
	// the MD5 of other content, so a comparison stays safe.
	if md5Pattern.MatchString(etag) {
		info.MD5 = etag
	}
	return info
}

func (b *s3Backend) Put(ctx context.Context, key string, r io.Reader) error {
	_, err := b.tm.UploadObject(ctx, &transfermanager.UploadObjectInput{
		Bucket: &b.bucket, Key: aws.String(b.prefix + key), Body: r,
	})
	if err != nil {
		return b.err("put", key, err)
	}
	return nil
}

func (b *s3Backend) Delete(ctx context.Context, key string) error {
	_, err := b.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: &b.bucket, Key: aws.String(b.prefix + key)})
	if err != nil {
		if err = b.err("delete", key, err); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (b *s3Backend) List(ctx context.Context, prefix string, delimited bool, fn func(Entry) error) error {
	in := &s3.ListObjectsV2Input{Bucket: &b.bucket, Prefix: aws.String(b.prefix + prefix)}
	if delimited {
		in.Delimiter = aws.String("/")
	}
	pages := s3.NewListObjectsV2Paginator(b.client, in)
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return b.err("list", prefix, err)
		}
		for _, p := range page.CommonPrefixes {
			if err := fn(Entry{Key: strings.TrimPrefix(aws.ToString(p.Prefix), b.prefix), Dir: true}); err != nil {
				return err
			}
		}
		for _, o := range page.Contents {
			key := strings.TrimPrefix(aws.ToString(o.Key), b.prefix)
			if strings.HasSuffix(key, "/") {
				continue // a folder marker some consoles create
			}
			if err := fn(Entry{Key: key, Info: objectInfo(aws.ToInt64(o.Size), aws.ToString(o.ETag))}); err != nil {
				return err
			}
		}
	}
	return nil
}

// err wraps an S3 error with the operation and the full key, and makes a
// missing object match fs.ErrNotExist.
func (b *s3Backend) err(op, key string, err error) error {
	where := fmt.Sprintf("%s s3://%s/%s%s", op, b.bucket, b.prefix, key)
	var api smithy.APIError
	var resp *smithyhttp.ResponseError
	if errors.As(err, &resp) && resp.HTTPStatusCode() == 404 &&
		!(errors.As(err, &api) && api.ErrorCode() == "NoSuchBucket") {
		return fmt.Errorf("%s: %w", where, fs.ErrNotExist)
	}
	return fmt.Errorf("%s: %w", where, err)
}
