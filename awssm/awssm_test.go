package awssm_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/aws-contrib/aws-cli/awssm"
)

func testOpts(srv *httptest.Server) []func(*config.LoadOptions) error {
	return []func(*config.LoadOptions) error{
		config.WithRegion("us-east-1"),
		config.WithBaseEndpoint(srv.URL),
		config.WithCredentialsProvider(aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{AccessKeyID: "k", SecretAccessKey: "s"}, nil
		})),
	}
}

var _ = Describe("ValueSource", func() {
	var source *awssm.ValueSource

	BeforeEach(func() {
		source = awssm.Secret("test-secret")
	})

	Context("Initialization", func() {
		It("should set the SecretId correctly", func() {
			Expect(source.SecretId).To(Equal("test-secret"))
		})
	})

	Context("String representation", func() {
		It("should return a correctly formatted String", func() {
			Expect(source.String()).To(Equal("secret \"test-secret\""))
		})

		It("should return a correctly formatted GoString", func() {
			Expect(source.GoString()).To(Equal("&ValueSource{SecretId:\"test-secret\"}"))
		})
	})

	Context("Secrets helper", func() {
		It("should create a ValueSourceChain with multiple secrets", func() {
			chain := awssm.Secrets("secret1", "secret2")
			Expect(chain).NotTo(BeNil())
		})
	})

	Context("Lookup", func() {
		It("returns SecretString on success", func() {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"SecretString": "top-secret",
				})
			}))
			defer srv.Close()

			src := awssm.Secret("test-secret", testOpts(srv)...)
			val, ok := src.Lookup()
			Expect(ok).To(BeTrue())
			Expect(val).To(Equal("top-secret"))
		})

		It("returns SecretBinary when SecretString is absent", func() {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"SecretBinary": base64.StdEncoding.EncodeToString([]byte("bin-secret")),
				})
			}))
			defer srv.Close()

			src := awssm.Secret("test-secret", testOpts(srv)...)
			val, ok := src.Lookup()
			Expect(ok).To(BeTrue())
			Expect(val).To(Equal("bin-secret"))
		})

		It("returns false on empty secret, API error, config error, or nil receiver", func() {
			emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")
				_ = json.NewEncoder(w).Encode(map[string]any{})
			}))
			defer emptySrv.Close()

			val, ok := awssm.Secret("empty", testOpts(emptySrv)...).Lookup()
			Expect(ok).To(BeFalse())
			Expect(val).To(BeEmpty())

			errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"__type":  "ResourceNotFoundException",
					"message": "not found",
				})
			}))
			defer errSrv.Close()

			val, ok = awssm.Secret("missing", testOpts(errSrv)...).Lookup()
			Expect(ok).To(BeFalse())
			Expect(val).To(BeEmpty())

			val, ok = awssm.Secret("s", func(*config.LoadOptions) error {
				return errors.New("load failed")
			}).Lookup()
			Expect(ok).To(BeFalse())
			Expect(val).To(BeEmpty())

			var nilSrc *awssm.ValueSource
			val, ok = nilSrc.Lookup()
			Expect(ok).To(BeFalse())
			Expect(val).To(BeEmpty())
		})
	})

	Context("Fetch", func() {
		serve := func(status int, body string) []func(*config.LoadOptions) error {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")
				w.WriteHeader(status)
				_, _ = w.Write([]byte(body))
			}))
			DeferCleanup(srv.Close)
			return testOpts(srv)
		}

		It("returns the value", func(ctx SpecContext) {
			opts := serve(http.StatusOK, `{"SecretString":"top-secret"}`)
			val, err := awssm.Secret("test-secret", opts...).Fetch(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(val).To(Equal("top-secret"))
		})

		It("returns the error of the API, with the name", func(ctx SpecContext) {
			opts := serve(http.StatusBadRequest, `{"__type":"ResourceNotFoundException","message":"not found"}`)
			val, err := awssm.Secret("test-secret", opts...).Fetch(ctx)
			var cause *types.ResourceNotFoundException
			Expect(errors.As(err, &cause)).To(BeTrue())
			Expect(err).To(MatchError(ContainSubstring("test-secret")))
			Expect(val).To(BeEmpty())
		})

		It("returns an error when there is no value", func(ctx SpecContext) {
			opts := serve(http.StatusOK, `{}`)
			_, err := awssm.Secret("test-secret", opts...).Fetch(ctx)
			Expect(err).To(MatchError(ContainSubstring("no value")))
		})

		It("returns the error of the configuration, or of a nil receiver", func(ctx SpecContext) {
			failed := errors.New("load failed")
			_, err := awssm.Secret("test-secret", func(*config.LoadOptions) error { return failed }).Fetch(ctx)
			Expect(err).To(MatchError(failed))

			var source *awssm.ValueSource
			_, err = source.Fetch(ctx)
			Expect(err).To(HaveOccurred())
		})

		It("has no value for an empty name, and does not ask AWS", func(ctx SpecContext) {
			asked := false
			spy := func(*config.LoadOptions) error {
				asked = true
				return nil
			}

			for _, source := range []*awssm.ValueSource{
				awssm.Secret("", spy),
			} {
				_, err := source.Fetch(ctx)
				Expect(err).To(MatchError("awssm: empty secret name"))

				val, ok := source.Lookup()
				Expect(ok).To(BeFalse())
				Expect(val).To(BeEmpty())
			}
			Expect(asked).To(BeFalse())
		})

		It("stops when the context is done", func(ctx SpecContext) {
			canceled, cancel := context.WithCancel(ctx)
			cancel()

			opts := serve(http.StatusOK, `{"SecretString":"top-secret"}`)
			_, err := awssm.Secret("test-secret", opts...).Fetch(canceled)
			Expect(err).To(MatchError(context.Canceled))
		})
	})
})
