package awssmp_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/aws-contrib/aws-cli/awssmp"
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
	var source *awssmp.ValueSource

	BeforeEach(func() {
		source = awssmp.Parameter("test-parameter")
	})

	Context("Initialization", func() {
		It("should set the Name correctly", func() {
			Expect(source.Name).To(Equal("test-parameter"))
		})
	})

	Context("String representation", func() {
		It("should return a correctly formatted String", func() {
			Expect(source.String()).To(Equal("name \"test-parameter\""))
		})

		It("should return a correctly formatted GoString", func() {
			Expect(source.GoString()).To(Equal("&ValueSource{Name:\"test-parameter\"}"))
		})
	})

	Context("Parameters helper", func() {
		It("should create a ValueSourceChain with multiple parameters", func() {
			chain := awssmp.Parameters("param1", "param2")
			Expect(chain).NotTo(BeNil())
		})
	})

	Context("Lookup", func() {
		It("returns parameter value on success", func() {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"Parameter": map[string]any{
						"Name":  "/prod/db/password",
						"Value": "s3cr3t",
					},
				})
			}))
			defer srv.Close()

			src := awssmp.Parameter("/prod/db/password", testOpts(srv)...)
			val, ok := src.Lookup()
			Expect(ok).To(BeTrue())
			Expect(val).To(Equal("s3cr3t"))
		})

		It("does not panic and returns false on SSM API error or nil Parameter", func() {
			errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")
				w.WriteHeader(http.StatusBadRequest)
				_ = json.NewEncoder(w).Encode(map[string]any{
					"__type":  "ParameterNotFound",
					"message": "not found",
				})
			}))
			defer errSrv.Close()

			val, ok := awssmp.Parameter("/missing", testOpts(errSrv)...).Lookup()
			Expect(ok).To(BeFalse())
			Expect(val).To(BeEmpty())

			nilParamSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/x-amz-json-1.1")
				_ = json.NewEncoder(w).Encode(map[string]any{})
			}))
			defer nilParamSrv.Close()

			val, ok = awssmp.Parameter("/empty", testOpts(nilParamSrv)...).Lookup()
			Expect(ok).To(BeFalse())
			Expect(val).To(BeEmpty())

			val, ok = awssmp.Parameter("/p", func(*config.LoadOptions) error {
				return errors.New("load failed")
			}).Lookup()
			Expect(ok).To(BeFalse())
			Expect(val).To(BeEmpty())

			var nilSrc *awssmp.ValueSource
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
			opts := serve(http.StatusOK, `{"Parameter":{"Name":"/test/name","Value":"s3cr3t"}}`)
			val, err := awssmp.Parameter("/test/name", opts...).Fetch(ctx)
			Expect(err).NotTo(HaveOccurred())
			Expect(val).To(Equal("s3cr3t"))
		})

		It("returns the error of the API, with the name", func(ctx SpecContext) {
			opts := serve(http.StatusBadRequest, `{"__type":"ParameterNotFound","message":"not found"}`)
			val, err := awssmp.Parameter("/test/name", opts...).Fetch(ctx)
			var cause *types.ParameterNotFound
			Expect(errors.As(err, &cause)).To(BeTrue())
			Expect(err).To(MatchError(ContainSubstring("/test/name")))
			Expect(val).To(BeEmpty())
		})

		It("returns an error when there is no value", func(ctx SpecContext) {
			opts := serve(http.StatusOK, `{}`)
			_, err := awssmp.Parameter("/test/name", opts...).Fetch(ctx)
			Expect(err).To(MatchError(ContainSubstring("no parameter")))
		})

		It("returns the error of the configuration, or of a nil receiver", func(ctx SpecContext) {
			failed := errors.New("load failed")
			_, err := awssmp.Parameter("/test/name", func(*config.LoadOptions) error { return failed }).Fetch(ctx)
			Expect(err).To(MatchError(failed))

			var source *awssmp.ValueSource
			_, err = source.Fetch(ctx)
			Expect(err).To(HaveOccurred())
		})

		It("has no value for an empty name, and does not ask AWS", func(ctx SpecContext) {
			asked := false
			spy := func(*config.LoadOptions) error {
				asked = true
				return nil
			}

			for _, source := range []*awssmp.ValueSource{
				awssmp.Parameter("", spy),
			} {
				_, err := source.Fetch(ctx)
				Expect(err).To(MatchError("awssmp: empty parameter name"))

				val, ok := source.Lookup()
				Expect(ok).To(BeFalse())
				Expect(val).To(BeEmpty())
			}
			Expect(asked).To(BeFalse())
		})

		It("stops when the context is done", func(ctx SpecContext) {
			canceled, cancel := context.WithCancel(ctx)
			cancel()

			opts := serve(http.StatusOK, `{"Parameter":{"Name":"/test/name","Value":"s3cr3t"}}`)
			_, err := awssmp.Parameter("/test/name", opts...).Fetch(canceled)
			Expect(err).To(MatchError(context.Canceled))
		})
	})
})
