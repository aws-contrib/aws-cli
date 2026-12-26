package awssmp

import (
	"context"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	awsssm "github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/urfave/cli/v3"
)

var _ cli.ValueSource = (*ValueSource)(nil)

// ValueSource retrieves values from AWS Systems Manager (SSM) Parameter Store.
// It implements the cli.ValueSource interface.
type ValueSource struct {
	Name    string
	Options []func(*config.LoadOptions) error
}

// Parameter creates a new ValueSource for the given parameter name.
// Optional AWS SDK configuration options can be provided.
func Parameter(name string, opts ...func(*config.LoadOptions) error) *ValueSource {
	return &ValueSource{
		Name:    name,
		Options: opts,
	}
}

// Parameters is a helper function to encapsulate a number of ValueSource
// together as a ValueSourceChain.
func Parameters(names ...string) cli.ValueSourceChain {
	sources := make([]cli.ValueSource, len(names))
	for i, name := range names {
		sources[i] = Parameter(name)
	}
	return cli.NewValueSourceChain(sources...)
}

// Lookup retrieves the parameter value from the SSM Parameter Store.
// It returns the parameter value and a boolean indicating whether the retrieval was successful.
func (f *ValueSource) Lookup() (string, bool) {
	if f == nil {
		return "", false
	}
	ctx := context.Background()

	cfg, err := config.LoadDefaultConfig(ctx, f.Options...)
	if err != nil {
		return "", false
	}

	output, err := awsssm.NewFromConfig(cfg).GetParameter(ctx, &awsssm.GetParameterInput{
		Name:           aws.String(f.Name),
		WithDecryption: aws.Bool(true),
	})
	if err != nil || output == nil || output.Parameter == nil {
		return "", false
	}

	return aws.ToString(output.Parameter.Value), true
}

// String returns a string representation of the ValueSource.
func (f *ValueSource) String() string {
	return fmt.Sprintf("name %[1]q", f.Name)
}

// GoString returns a Go-syntax representation of the ValueSource.
func (f *ValueSource) GoString() string {
	return fmt.Sprintf("&ValueSource{Name:%[1]q}", f.Name)
}
