package funcy

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

func TestNilSafety(t *testing.T) {
	cases := []struct {
		name string
		cl   *Client
	}{
		{name: "nil client", cl: nil},
		{name: "empty client", cl: &Client{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cl.Close(); err != nil {
				t.Errorf("Close() = %v, want nil", err)
			}
			if _, err := tc.cl.Write("hello"); !errors.Is(err, ErrNoResponseWriter) {
				t.Errorf("Write() err = %v, want %v", err, ErrNoResponseWriter)
			}
			if got := tc.cl.GetConfig("k"); got != "" {
				t.Errorf("GetConfig() = %q, want empty", got)
			}
			if _, err := tc.cl.Query("select 1"); !errors.Is(err, ErrNoDatabase) {
				t.Errorf("Query() err = %v, want %v", err, ErrNoDatabase)
			}
			var v int
			if err := tc.cl.QueryRow("select 1").Scan(&v); !errors.Is(err, ErrNoDatabase) {
				t.Errorf("QueryRow().Scan() err = %v, want %v", err, ErrNoDatabase)
			}
			if _, err := tc.cl.GetFile("a.txt"); !errors.Is(err, ErrNoStorage) {
				t.Errorf("GetFile() err = %v, want %v", err, ErrNoStorage)
			}
			if err := tc.cl.PutFile("a.txt", []byte("hi")); !errors.Is(err, ErrNoStorage) {
				t.Errorf("PutFile() err = %v, want %v", err, ErrNoStorage)
			}
			if tc.cl.Authenticate("u", "p", false) {
				t.Error("Authenticate() = true, want false")
			}
			if tc.cl.IsAuthenticated(false) {
				t.Error("IsAuthenticated() = true, want false")
			}
			if tc.cl.IsAdmin() {
				t.Error("IsAdmin() = true, want false")
			}
			if tc.cl.CheckAdmin("admin") {
				t.Error("CheckAdmin() = true, want false")
			}
			tc.cl.InvalidateSessions("u")
			tc.cl.InvalidateAdminSessions("u")
			tc.cl.SetCookie("k", "v")
			tc.cl.ClearCookie("k")
			tc.cl.ClearSession()
			if got := tc.cl.GetCookie("k"); got != "" {
				t.Errorf("GetCookie() = %q, want empty", got)
			}
			tc.cl.SetHeader("X-Test", "1")
			tc.cl.Redirect("/", http.StatusFound)
			tc.cl.UpdateSession("u")
			tc.cl.UpdateAdminSession("u")
		})
	}
}

func TestHTTPHelpers(t *testing.T) {
	t.Setenv("DOMAIN", "example.com")

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.AddCookie(&http.Cookie{Name: "username", Value: "alice"})
	rec := httptest.NewRecorder()

	cl := &Client{W: rec, R: req}

	if got := cl.GetCookie("username"); got != "alice" {
		t.Fatalf("GetCookie(username) = %q, want alice", got)
	}
	if got := cl.GetCookie("missing"); got != "" {
		t.Fatalf("GetCookie(missing) = %q, want empty", got)
	}

	cl.SetHeader("X-Custom", "yes")
	cl.SetCookie("token", "tok123")
	cl.ClearSession()
	n, err := cl.Write("ok")
	if err != nil || n != 2 {
		t.Fatalf("Write() = (%d, %v), want (2, nil)", n, err)
	}

	res := rec.Result()
	defer res.Body.Close()

	if res.Header.Get("X-Custom") != "yes" {
		t.Errorf("X-Custom = %q, want yes", res.Header.Get("X-Custom"))
	}
	if rec.Body.String() != "ok" {
		t.Errorf("body = %q, want ok", rec.Body.String())
	}

	cookies := res.Cookies()
	if len(cookies) != 3 {
		t.Fatalf("expected 3 Set-Cookie headers, got %d", len(cookies))
	}
	if cookies[0].Name != "token" || cookies[0].Value != "tok123" || !cookies[0].Secure || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode || cookies[0].Domain != "example.com" {
		t.Errorf("unexpected SetCookie attributes: %+v", cookies[0])
	}
	if cookies[1].Name != "username" || cookies[1].MaxAge != -1 {
		t.Errorf("expected cleared username cookie, got %+v", cookies[1])
	}
	if cookies[2].Name != "token" || cookies[2].MaxAge != -1 {
		t.Errorf("expected cleared token cookie, got %+v", cookies[2])
	}
}

func TestRedirect(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/old", nil)
	rec := httptest.NewRecorder()
	cl := &Client{W: rec, R: req}

	cl.Redirect("/new", http.StatusSeeOther)
	if rec.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if loc := rec.Header().Get("Location"); loc != "/new" {
		t.Errorf("Location = %q, want /new", loc)
	}
}

func TestIsAdminRejectsSpoofedCookie(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin", nil)
	req.AddCookie(&http.Cookie{Name: "username", Value: "admin"})
	rec := httptest.NewRecorder()
	cl := &Client{W: rec, R: req}

	if cl.IsAdmin() {
		t.Fatal("IsAdmin() must return false without a valid authenticated session")
	}
}

func TestHashToken(t *testing.T) {
	tok := GenerateToken("alice")
	h1 := hashToken(tok)
	h2 := hashToken(tok)

	if h1 != h2 {
		t.Fatal("hashToken should be deterministic")
	}
	if len(h1) != 64 {
		t.Fatalf("expected 64-char hex SHA-256 hash, got %d", len(h1))
	}
	if h1 == tok {
		t.Fatal("hashed token must not equal plaintext token")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func newMockS3Client(t *testing.T, objects map[string][]byte) *Client {
	t.Helper()
	t.Setenv("BUCKET", "test-bucket")

	var mu sync.RWMutex
	store := make(map[string][]byte, len(objects))
	for k, v := range objects {
		store[k] = append([]byte(nil), v...)
	}

	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		rec := httptest.NewRecorder()
		key := strings.TrimPrefix(r.URL.Path, "/test-bucket/")
		switch r.Method {
		case http.MethodGet:
			mu.RLock()
			data, ok := store[key]
			mu.RUnlock()
			if !ok {
				rec.WriteHeader(http.StatusNotFound)
			} else {
				_, _ = rec.Write(data)
			}
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				rec.WriteHeader(http.StatusInternalServerError)
			} else {
				mu.Lock()
				store[key] = body
				mu.Unlock()
				rec.WriteHeader(http.StatusOK)
			}
		default:
			rec.WriteHeader(http.StatusMethodNotAllowed)
		}
		res := rec.Result()
		res.Request = r
		return res, nil
	})

	s3cl := s3.New(s3.Options{
		Region:       "us-east-1",
		BaseEndpoint: aws.String("http://mock-s3.local"),
		UsePathStyle: true,
		HTTPClient:   &http.Client{Transport: transport},
		Credentials:  credentials.NewStaticCredentialsProvider("test", "test", ""),
	})

	return &Client{Client: s3cl}
}

func TestS3PutAndGetFile(t *testing.T) {
	cl := newMockS3Client(t, nil)

	if err := cl.PutFile("dir/hello.txt", []byte("world")); err != nil {
		t.Fatalf("PutFile() error = %v", err)
	}
	got, err := cl.GetFile("dir/hello.txt")
	if err != nil {
		t.Fatalf("GetFile() error = %v", err)
	}
	if string(got) != "world" {
		t.Fatalf("GetFile() = %q, want world", string(got))
	}

	if _, err := cl.GetFile("missing.txt"); err == nil {
		t.Fatal("GetFile(missing) expected error, got nil")
	}

	origLimit := MaxFileSize
	MaxFileSize = 4
	t.Cleanup(func() { MaxFileSize = origLimit })
	if _, err := cl.GetFile("dir/hello.txt"); !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("GetFile() over limit err = %v, want %v", err, ErrFileTooLarge)
	}
}

func TestTemplates(t *testing.T) {
	cl := newMockS3Client(t, map[string][]byte{
		"pages/hello.html":    []byte("<p>Hello, {{.Name}}</p>"),
		"pages/bad.html":      []byte("<p>{{.Unclosed"),
		"partials/base.html":  []byte(`{{define "greet"}}Hi {{.Name}}{{end}}`),
		"partials/index.html": []byte(`<h1>{{template "greet" .}}</h1>`),
		"partials/foot.html":  []byte(`<footer>Bye</footer>`),
	})

	data := struct{ Name string }{Name: "Alice"}

	t.Run("LoadTemplate valid", func(t *testing.T) {
		got := string(cl.LoadTemplate("pages/hello.html", data))
		if got != "<p>Hello, Alice</p>" {
			t.Fatalf("got %q, want <p>Hello, Alice</p>", got)
		}
	})

	t.Run("LoadTemplate missing returns errorTemplate", func(t *testing.T) {
		got := string(cl.LoadTemplate("pages/nope.html", data))
		if got != errorTemplate {
			t.Fatalf("expected errorTemplate for missing file, got %q", got)
		}
	})

	t.Run("LoadTemplate invalid syntax returns errorTemplate", func(t *testing.T) {
		got := string(cl.LoadTemplate("pages/bad.html", data))
		if got != errorTemplate {
			t.Fatalf("expected errorTemplate for invalid template, got %q", got)
		}
	})

	t.Run("LoadTemplates shared definitions and order", func(t *testing.T) {
		got := string(cl.LoadTemplates([]string{"partials/base.html", "partials/index.html", "partials/foot.html"}, data))
		want := "<h1>Hi Alice</h1><footer>Bye</footer>"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})

	t.Run("LoadTemplates empty list returns errorTemplate", func(t *testing.T) {
		got := string(cl.LoadTemplates(nil, data))
		if got != errorTemplate {
			t.Fatalf("expected errorTemplate for empty list, got %q", got)
		}
	})

	t.Run("LoadTemplates missing file returns errorTemplate", func(t *testing.T) {
		got := string(cl.LoadTemplates([]string{"partials/base.html", "partials/missing.html"}, data))
		if got != errorTemplate {
			t.Fatalf("expected errorTemplate for missing file, got %q", got)
		}
	})
}
