package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Object là một file trên S3.
type Object struct {
	Key          string
	Size         int64
	LastModified time.Time
	Meta         map[string]string // khóa viết thường, không có tiền tố x-amz-meta-
}

// Store là phần S3 cần cho backup. Test dùng bản giả trong bộ nhớ.
type Store interface {
	Check(ctx context.Context) error
	Put(ctx context.Context, key string, r io.Reader, size int64, meta map[string]string) error
	Get(ctx context.Context, key string) (io.ReadCloser, Object, error)
	Stat(ctx context.Context, key string) (Object, error)
	List(ctx context.Context, prefix string) ([]Object, error)
	Delete(ctx context.Context, key string) error
}

// ErrNotFound: không có file trên S3.
var ErrNotFound = errors.New("không có file này trên S3")

// NewMinioStore tạo Store dùng minio-go (chạy với MinIO, Ceph RGW, AWS S3...).
func NewMinioStore(c Config) (Store, error) {
	if !c.ready() {
		return nil, ruleErr("Chưa cấu hình đủ S3 (endpoint, bucket, access key, secret key)")
	}
	cl, err := minio.New(c.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""),
		Secure: c.UseSSL,
		Region: c.Region,
	})
	if err != nil {
		return nil, ruleErr("Cấu hình S3 không hợp lệ: %v", err)
	}
	return &minioStore{cl: cl, bucket: c.Bucket}, nil
}

type minioStore struct {
	cl     *minio.Client
	bucket string
}

func (s *minioStore) Check(ctx context.Context) error {
	ok, err := s.cl.BucketExists(ctx, s.bucket)
	if err != nil {
		return ruleErr("Không kết nối được S3: %v", friendly(err))
	}
	if !ok {
		return ruleErr("Bucket %q chưa có trên S3 (tạo bucket trước trong MinIO)", s.bucket)
	}
	return nil
}

func (s *minioStore) Put(ctx context.Context, key string, r io.Reader, size int64, meta map[string]string) error {
	_, err := s.cl.PutObject(ctx, s.bucket, key, r, size, minio.PutObjectOptions{
		ContentType:  "application/octet-stream",
		UserMetadata: meta,
	})
	if err != nil {
		return ruleErr("Tải lên S3 lỗi: %v", friendly(err))
	}
	return nil
}

func (s *minioStore) Stat(ctx context.Context, key string) (Object, error) {
	info, err := s.cl.StatObject(ctx, s.bucket, key, minio.StatObjectOptions{})
	if err != nil {
		if minio.ToErrorResponse(err).Code == "NoSuchKey" {
			return Object{}, ErrNotFound
		}
		return Object{}, ruleErr("Đọc thông tin file trên S3 lỗi: %v", friendly(err))
	}
	return Object{Key: info.Key, Size: info.Size, LastModified: info.LastModified, Meta: lowerMeta(info.UserMetadata)}, nil
}

func (s *minioStore) Get(ctx context.Context, key string) (io.ReadCloser, Object, error) {
	obj, err := s.Stat(ctx, key)
	if err != nil {
		return nil, Object{}, err
	}
	rc, err := s.cl.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, Object{}, ruleErr("Tải file từ S3 lỗi: %v", friendly(err))
	}
	return rc, obj, nil
}

func (s *minioStore) List(ctx context.Context, prefix string) ([]Object, error) {
	var out []Object
	for o := range s.cl.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: prefix, Recursive: true}) {
		if o.Err != nil {
			return nil, ruleErr("Liệt kê file trên S3 lỗi: %v", friendly(o.Err))
		}
		out = append(out, Object{Key: o.Key, Size: o.Size, LastModified: o.LastModified})
	}
	return out, nil
}

func (s *minioStore) Delete(ctx context.Context, key string) error {
	if err := s.cl.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return ruleErr("Xóa file trên S3 lỗi: %v", friendly(err))
	}
	return nil
}

func lowerMeta(m map[string]string) map[string]string {
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[strings.ToLower(strings.TrimPrefix(strings.ToLower(k), "x-amz-meta-"))] = v
	}
	return out
}

// friendly rút gọn lỗi S3 thường gặp thành câu dễ hiểu.
func friendly(err error) string {
	resp := minio.ToErrorResponse(err)
	switch resp.Code {
	case "InvalidAccessKeyId":
		return "access key không đúng"
	case "SignatureDoesNotMatch":
		return "secret key không đúng"
	case "AccessDenied":
		return "không có quyền (kiểm tra policy của access key)"
	case "NoSuchBucket":
		return "bucket không tồn tại"
	}
	msg := err.Error()
	if len(msg) > 200 {
		msg = msg[:200] + "…"
	}
	return fmt.Sprint(msg)
}
