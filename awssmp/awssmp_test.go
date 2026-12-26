package awssmp_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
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
})
