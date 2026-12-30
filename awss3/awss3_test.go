package awss3_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"github.com/aws-contrib/aws-cli/awss3"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

type rewriteTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (t rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = t.target.Scheme
	clone.URL.Host = t.target.Host
	clone.Host = t.target.Host
	return t.base.RoundTrip(clone)
}

func testOpts(srv *httptest.Server) []func(*config.LoadOptions) error {
	target, _ := url.Parse(srv.URL)
	return []func(*config.LoadOptions) error{
		config.WithRegion("us-east-1"),
		config.WithCredentialsProvider(aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: "k", SecretAccessKey: "s"}, nil
		})),
		config.WithHTTPClient(&http.Client{
			Transport: rewriteTransport{target: target, base: srv.Client().Transport},
		}),
	}
}

var _ = Describe("ValueSource", func() {
	var source *awss3.ValueSource

	BeforeEach(func() {
		source = awss3.Object("test-bucket", "test-key")
	})

	Context("Initialization", func() {
		It("should set the Bucket and Key correctly", func() {
			Expect(source.Bucket).To(Equal("test-bucket"))
			Expect(source.Key).To(Equal("test-key"))
		})
	})

	Context("String representation", func() {
		It("should return a correctly formatted String", func() {
			Expect(source.String()).To(Equal("s3://test-bucket/test-key"))
		})

		It("should return a correctly formatted GoString", func() {
			Expect(source.GoString()).To(Equal("&ValueSource{Bucket:\"test-bucket\", Key:\"test-key\"}"))
		})
	})

	Context("Objects helper", func() {
		It("should create a ValueSourceChain from S3 URIs", func() {
			chain := awss3.Objects("s3://b1/k1", "s3://b2/k2")
			Expect(chain).NotTo(BeNil())
		})

		It("should skip invalid URIs", func() {
			chain := awss3.Objects("invalid-uri")
			Expect(chain).NotTo(BeNil())
		})
	})

	Context("Lookup", func() {
		It("returns object content on success", func() {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("hello-s3"))
			}))
			defer srv.Close()

			src := awss3.Object("test-bucket", "test-key", testOpts(srv)...)
			val, ok := src.Lookup()
			Expect(ok).To(BeTrue())
			Expect(val).To(Equal("hello-s3"))
		})

		It("returns false when S3 returns an error", func() {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/xml")
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>NoSuchKey</Code><Message>missing</Message></Error>`))
			}))
			defer srv.Close()

			src := awss3.Object("test-bucket", "missing", testOpts(srv)...)
			val, ok := src.Lookup()
			Expect(ok).To(BeFalse())
			Expect(val).To(BeEmpty())
		})

		It("returns false when config loading fails or receiver is nil", func() {
			src := awss3.Object("b", "k", func(*config.LoadOptions) error {
				return errors.New("load failed")
			})
			val, ok := src.Lookup()
			Expect(ok).To(BeFalse())
			Expect(val).To(BeEmpty())

			var nilSrc *awss3.ValueSource
			val, ok = nilSrc.Lookup()
			Expect(ok).To(BeFalse())
			Expect(val).To(BeEmpty())
		})
	})

	Context("Fetch", func() {
		serve := func(status int, body string) []func(*config.LoadOptions) error {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/xml")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(body))
			}))
			DeferCleanup(srv.Close)
			return testOpts(srv)
		}

		It("returns the value", func(ctx SpecContext) {
			opts := serve(http.StatusOK, `hello-s3`)
			val, err := awss3.Object("test-bucket", "test-key", opts...).Fetch(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(val).To(Equal("hello-s3"))
		})

		It("returns the error of the API, with the name", func(ctx SpecContext) {
			opts := serve(http.StatusBadRequest, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>NoSuchKey</Code><Message>missing</Message></Error>`)
			val, err := awss3.Object("test-bucket", "test-key", opts...).Fetch(ctx)
			var cause *types.NoSuchKey
			Expect(errors.As(err, &cause)).To(BeTrue())
			Expect(err).To(MatchError(ContainSubstring("s3://test-bucket/test-key")))
			Expect(val).To(BeEmpty())
		})

		It("returns the error of the configuration, or of a nil receiver", func(ctx SpecContext) {
			failed := errors.New("load failed")
			_, err := awss3.Object("test-bucket", "test-key", func(*config.LoadOptions) error { return failed }).Fetch(ctx)
			Expect(err).To(MatchError(failed))

			var source *awss3.ValueSource
			_, err = source.Fetch(ctx)
			Expect(err).To(HaveOccurred())
		})

		It("has no value for an empty name, and does not ask AWS", func(ctx SpecContext) {
			asked := false
			spy := func(*config.LoadOptions) error {
				asked = true
				return nil
			}

			for _, source := range []*awss3.ValueSource{
				awss3.Object("", "test-key", spy),
				awss3.Object("test-bucket", "", spy),
			} {
				_, err := source.Fetch(ctx)
				Expect(err).To(MatchError("awss3: empty bucket or key"))

				val, ok := source.Lookup()
				Expect(ok).To(BeFalse())
				Expect(val).To(BeEmpty())
			}
			Expect(asked).To(BeFalse())
		})

		It("stops when the context is done", func(ctx SpecContext) {
			canceled, cancel := context.WithCancel(ctx)
			cancel()

			opts := serve(http.StatusOK, `hello-s3`)
			_, err := awss3.Object("test-bucket", "test-key", opts...).Fetch(canceled)
			Expect(err).To(MatchError(context.Canceled))
		})
	})
})
