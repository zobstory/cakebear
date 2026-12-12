package project

import (
	"testing"

	"github.com/zobstory/cakebear/internal/contentmapper"
	"github.com/zobstory/cakebear/internal/core"
	"github.com/zobstory/cakebear/internal/locale"
	"github.com/zobstory/cakebear/internal/tsoptions"
	"github.com/zobstory/cakebear/internal/tspath"
	"gotest.tools/v3/assert"
)

func TestContentMapperProjectsWithClosedHost(t *testing.T) {
	t.Parallel()
	host := contentmapper.NewHost(t.Context(), nil, locale.Default)
	assert.NilError(t, host.Close())

	config := tsoptions.NewParsedCommandLine(&core.CompilerOptions{}, nil, nil, "/project", tspath.CaseSensitive)
	config.ParsedConfig.ContentMappers = []*contentmapper.Mapper{{}}
	assert.Assert(t, newContentMapperProjects(host, config, nil) == nil)
}
