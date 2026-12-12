package funcy

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	ll "github.com/grimdork/loglines"
	"github.com/jackc/pgx/v5"
)

var (
	// ErrNoDatabase is returned when a database operation is attempted without an active connection.
	ErrNoDatabase = errors.New("database connection is not initialised")
	// ErrNoStorage is returned when an S3 operation is attempted without an S3 client.
	ErrNoStorage = errors.New("S3 client is not initialised")
	// ErrNoResponseWriter is returned when an HTTP write is attempted without a response writer.
	ErrNoResponseWriter = errors.New("HTTP response writer is nil")
	// ErrFileTooLarge is returned when an S3 object exceeds MaxFileSize.
	ErrFileTooLarge = errors.New("file exceeds maximum allowed size")
)

// Client is a wrapper around the S3 client, HTTP context, and PostgreSQL connection.
type Client struct {
	// Client for S3 operations.
	*s3.Client
	// W is the HTTP response writer.
	W http.ResponseWriter
	// R is the HTTP request.
	R *http.Request
	// Conn is the PostgreSQL connection.
	Conn *pgx.Conn
}

func (cl *Client) ctx() context.Context {
	if cl != nil && cl.R != nil {
		return cl.R.Context()
	}
	return context.Background()
}

// Close closes the underlying PostgreSQL connection if one is open.
func (cl *Client) Close() error {
	if cl == nil || cl.Conn == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := cl.Conn.Close(ctx)
	cl.Conn = nil
	return err
}

// Write writes a string to the HTTP response writer.
func (cl *Client) Write(s string) (int, error) {
	if cl == nil || cl.W == nil {
		return 0, ErrNoResponseWriter
	}
	return cl.W.Write([]byte(s))
}

// NewClient creates a Client with an optional PostgreSQL connection and an S3 client.
func NewClient(w http.ResponseWriter, r *http.Request) *Client {
	cl := &Client{
		W: w,
		R: r,
	}
	ctx := cl.ctx()

	conn, err := pgx.Connect(ctx, os.Getenv("DATABASE"))
	if err != nil {
		ll.Msg("Error connecting to database: %s", err.Error())
		// Allow continuing without a database connection.
	}
	cl.Conn = conn

	s3cfg, err := config.LoadDefaultConfig(
		ctx,
		config.WithRegion(os.Getenv("REGION")),
	)
	if err != nil {
		ll.Err("Error loading S3 config: %s", err.Error())
		_ = cl.Close()
		return nil
	}

	// Disable flexible checksum validation log spam for Scaleway and compatible S3 endpoints.
	cl.Client = s3.NewFromConfig(s3cfg, func(o *s3.Options) {
		o.DisableLogOutputChecksumValidationSkipped = true
	})
	return cl
}
