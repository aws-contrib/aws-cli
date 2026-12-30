package awss3_test

import (
	"bytes"
	"errors"
	"log/slog"

	"github.com/aws/aws-sdk-go-v2/config"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/aws-contrib/aws-cli/awss3"
)

var _ = Describe("Lookup", func() {
	It("logs why the object has not been read, unless its name is empty", func() {
		logs := &bytes.Buffer{}
		logger := slog.Default()
		slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
		DeferCleanup(slog.SetDefault, logger)

		fail := func(*config.LoadOptions) error { return errors.New("fake error") }
		lookup := func(name string) {
			_, ok := awss3.Object(name, "fake-key", fail).Lookup()
			Expect(ok).To(BeFalse())
		}

		lookup("")
		Expect(logs.String()).To(BeEmpty())

		lookup("fake-name")
		Expect(logs.String()).To(And(ContainSubstring("level=WARN"), ContainSubstring("awss3: the object has not been read"), ContainSubstring("fake error")))
	})
})
