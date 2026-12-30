package awssm

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	awssecretsmanager "github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/urfave/cli/v3"
)

var _ cli.ValueSource = (*ValueSource)(nil)

// ValueSource retrieves values from AWS Secrets Manager.
// It implements the cli.ValueSource interface.
type ValueSource struct {
	SecretId string
	Options  []func(*config.LoadOptions) error
}

// Secret creates a new ValueSource for the given secret ID.
// Optional AWS SDK configuration options can be provided.
func Secret(secretId string, opts ...func(*config.LoadOptions) error) *ValueSource {
	return &ValueSource{
		SecretId: secretId,
		Options:  opts,
	}
}

// Secrets is a helper function to encapsulate a number of ValueSource
// together as a ValueSourceChain.
func Secrets(secretIds ...string) cli.ValueSourceChain {
	sources := make([]cli.ValueSource, len(secretIds))
	for i, secretId := range secretIds {
		sources[i] = Secret(secretId)
	}
	return cli.NewValueSourceChain(sources...)
}

// Lookup retrieves the secret value from AWS Secrets Manager.
// It returns the secret value and a boolean indicating whether the retrieval was successful.
// An error is logged as a warning, unless the name is empty.
func (f *ValueSource) Lookup() (string, bool) {
	value, err := f.Fetch(context.Background())
	if err != nil && f != nil && f.SecretId != "" {
		slog.Warn("awssm: the secret has not been read", slog.Any("error", err))
	}

	return value, err == nil
}

// Fetch retrieves the secret value from AWS Secrets Manager, as Lookup does,
// within the context, and returns the error when retrieval fails.
func (f *ValueSource) Fetch(ctx context.Context) (string, error) {
	if f == nil {
		return "", errors.New("awssm: nil value source")
	}
	if f.SecretId == "" {
		return "", errors.New("awssm: empty secret name")
	}

	cfg, err := config.LoadDefaultConfig(ctx, f.Options...)
	if err != nil {
		return "", fmt.Errorf("awssm: load config: %w", err)
	}

	output, err := awssecretsmanager.NewFromConfig(cfg).GetSecretValue(ctx, &awssecretsmanager.GetSecretValueInput{
		SecretId: aws.String(f.SecretId),
	})
	if err != nil {
		return "", fmt.Errorf("awssm: get %q: %w", f.SecretId, err)
	}

	if output.SecretString != nil {
		return aws.ToString(output.SecretString), nil
	} else if output.SecretBinary != nil {
		return string(output.SecretBinary), nil
	}

	return "", fmt.Errorf("awssm: get %q: no value", f.SecretId)
}

// String returns a string representation of the ValueSource.
func (f *ValueSource) String() string {
	return fmt.Sprintf("secret %[1]q", f.SecretId)
}

// GoString returns a Go-syntax representation of the ValueSource.
func (f *ValueSource) GoString() string {
	return fmt.Sprintf("&ValueSource{SecretId:%[1]q}", f.SecretId)
}
