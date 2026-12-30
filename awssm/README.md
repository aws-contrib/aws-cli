# awssm

The `awssm` package provides `urfave/cli/v3` value sources backed by AWS Secrets Manager. It seamlessly handles both `SecretString` and `SecretBinary` return values.

## Usage

```go
import (
    "github.com/aws-contrib/aws-cli/awssm"
    "github.com/urfave/cli/v3"
)

// Fetch a single secret
&cli.StringFlag{
    Name: "api-key",
    Sources: cli.NewValueSourceChain(
        awssm.Secret("my-app-api-key"),
    ),
}
```

### Fallbacks (Multiple Secrets)

If you have multiple secrets you want to check as fallbacks, use the `awssm.Secrets` helper:

```go
&cli.StringFlag{
    Name: "api-key",
    Sources: awssm.Secrets("my-app-api-key", "legacy-app-api-key"),
}
```

### Fetching with an Error

`Lookup` only says whether the secret was read, and logs why a read failed as a warning, with `log/slog`. To set a timeout, or to get the error, call `Fetch`, for example to read the secret again while the application runs:

```go
ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
defer cancel()

value, err := awssm.Secret("my-app-api-key").Fetch(ctx)
```

### Custom AWS Configuration

You can pass standard AWS SDK functional options to the constructors to configure the underlying AWS client (e.g., setting a specific region or custom endpoint).

```go
import "github.com/aws/aws-sdk-go-v2/config"

awssm.Secret("my-secret", config.WithRegion("us-west-2"))
```
