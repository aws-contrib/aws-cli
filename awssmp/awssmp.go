package awssmp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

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
// An error is logged as a warning, unless the name is empty.
func (f *ValueSource) Lookup() (string, bool) {
	value, err := f.Fetch(context.Background())
	if err != nil && f != nil && f.Name != "" {
		slog.Warn("awssmp: the parameter has not been read", slog.Any("error", err))
	}

	return value, err == nil
}

// Fetch retrieves the parameter value from the SSM Parameter Store, as Lookup
// does, within the context, and returns the error when retrieval fails.
func (f *ValueSource) Fetch(ctx context.Context) (string, error) {
	if f == nil {
		return "", errors.New("awssmp: nil value source")
	}
	if f.Name == "" {
		return "", errors.New("awssmp: empty parameter name")
	}

	cfg, err := config.LoadDefaultConfig(ctx, f.Options...)
	if err != nil {
		return "", fmt.Errorf("awssmp: load config: %w", err)
	}

	output, err := awsssm.NewFromConfig(cfg).GetParameter(ctx, &awsssm.GetParameterInput{
		Name:           aws.String(f.Name),
		WithDecryption: aws.Bool(true),
	})
	if err != nil {
		return "", fmt.Errorf("awssmp: get %q: %w", f.Name, err)
	}
	if output == nil || output.Parameter == nil {
		return "", fmt.Errorf("awssmp: get %q: no parameter", f.Name)
	}

	return aws.ToString(output.Parameter.Value), nil
}

// String returns a string representation of the ValueSource.
func (f *ValueSource) String() string {
	return fmt.Sprintf("name %[1]q", f.Name)
}

// GoString returns a Go-syntax representation of the ValueSource.
func (f *ValueSource) GoString() string {
	return fmt.Sprintf("&ValueSource{Name:%[1]q}", f.Name)
}
