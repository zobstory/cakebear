package fourslash_test

import (
	"testing"

	"github.com/zobstory/cakebear/internal/fourslash"
	"github.com/zobstory/cakebear/internal/lsp/lsproto"
	"github.com/zobstory/cakebear/internal/testutil"
)

func TestGetOutliningSpansImplementationKindVS(t *testing.T) {
	t.Parallel()

	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	const content = `class Greeter {
    constructor()[| {
    }|]

    start()[| {
        setInterval(() => {
        }, 500);
    }|]

    get value()[| {
        return 1;
    }|]
}

function f()[| {
}|]

const g = function ()[| {
}|];

const h = () => {
};`
	f, done := fourslash.NewFourslash(t, &lsproto.ClientCapabilities{VSSupportsVisualStudioExtensions: new(true)}, content)
	defer done()
	f.VerifyOutliningSpans(t, "implementation")
}

func TestGetOutliningSpansNoImplementationKindWithoutVS(t *testing.T) {
	t.Parallel()

	defer testutil.RecoverAndFail(t, "Panic on fourslash test")
	const content = `class Greeter {
    start() {
    }
}

function f() {
}`
	f, done := fourslash.NewFourslash(t, nil /*capabilities*/, content)
	defer done()
	f.VerifyOutliningSpans(t, "implementation")
}
