package funcy

import (
	"bytes"
	"io"
	"os"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	ll "github.com/grimdork/loglines"
)

// MaxFileSize is the maximum number of bytes GetFile will read from an S3 object.
var MaxFileSize int64 = 64 << 20

// GetFile downloads and returns an object's contents from S3 storage.
func (cl *Client) GetFile(fn string) ([]byte, error) {
	if cl == nil || cl.Client == nil {
		return nil, ErrNoStorage
	}

	res, err := cl.GetObject(cl.ctx(), &s3.GetObjectInput{
		Bucket: aws.String(os.Getenv("BUCKET")),
		Key:    aws.String(fn),
	})
	if err != nil {
		ll.Err("Error loading '%s': %s", fn, err.Error())
		return nil, err
	}
	defer res.Body.Close()

	limit := MaxFileSize
	if limit <= 0 {
		limit = 64 << 20
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		ll.Err("Error loading '%s': %s", fn, err.Error())
		return nil, err
	}
	if int64(len(data)) > limit {
		ll.Err("Error loading '%s': %s", fn, ErrFileTooLarge.Error())
		return nil, ErrFileTooLarge
	}

	return data, nil
}

// PutFile uploads data to S3 storage under the given key.
func (cl *Client) PutFile(fn string, data []byte) error {
	if cl == nil || cl.Client == nil {
		return ErrNoStorage
	}

	_, err := cl.PutObject(cl.ctx(), &s3.PutObjectInput{
		Bucket: aws.String(os.Getenv("BUCKET")),
		Key:    aws.String(fn),
		Body:   bytes.NewReader(data),
	})
	if err != nil {
		ll.Err("Error saving '%s': %s", fn, err.Error())
		return err
	}
	return nil
}
