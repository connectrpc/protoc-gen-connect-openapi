// Copyright 2023-2026 The Connect Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package googleapi

import (
	"testing"

	"connectrpc.com/protoc-gen-connect-openapi/internal/converter/options"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPartsToOpenAPIPath(t *testing.T) {
	t.Run("with annotation", func(t *testing.T) {
		v, err := RunPathPatternLexer("/pet/{pet_id}:addPet")
		require.NoError(t, err)
		path := partsToOpenAPIPath(v, nil, nil)
		assert.Equal(t, "/pet/{pet_id}:addPet", path)
	})

	t.Run("with renames", func(t *testing.T) {
		v, err := RunPathPatternLexer("/pet/{pet_id}:addPet")
		require.NoError(t, err)
		path := partsToOpenAPIPath(v, nil, map[string]string{"pet_id": "petId"})
		assert.Equal(t, "/pet/{petId}:addPet", path)
	})

	t.Run("with glob pattern", func(t *testing.T) {
		v, err := RunPathPatternLexer("/users/v1/{name=organizations/*/teams/*/members/*}:activate")
		require.NoError(t, err)
		path := partsToOpenAPIPath(v, nil, nil)
		assert.Equal(t, "/users/v1/organizations/{organization}/teams/{team}/members/{member}:activate", path)
	})

	t.Run("with glob pattern containing literal segment", func(t *testing.T) {
		v, err := RunPathPatternLexer("/users/v1/{name=organizations/*/teams/*/all/members/*}:activate")
		require.NoError(t, err)
		path := partsToOpenAPIPath(v, nil, nil)
		assert.Equal(t, "/users/v1/organizations/{organization}/teams/{team}/all/members/{member}:activate", path)
	})

	t.Run("with resource map", func(t *testing.T) {
		resMap := map[string]string{
			"timeseries": "timeseries",
		}
		v, err := RunPathPatternLexer("/v1/{name=organizations/*/timeseries/*}")
		require.NoError(t, err)
		path := partsToOpenAPIPath(v, resMap, nil)
		assert.Equal(t, "/v1/organizations/{organization}/timeseries/{timeseries}", path)
	})

	t.Run("without resource map", func(t *testing.T) {
		v, err := RunPathPatternLexer("/v1/{name=organizations/*/timeseries/*}")
		require.NoError(t, err)
		path := partsToOpenAPIPath(v, nil, nil)
		assert.Equal(t, "/v1/organizations/{organization}/timeseries/{timesery}", path)
	})
}

func TestRemoveNullType(t *testing.T) {
	nullBranch := func() *base.SchemaProxy {
		return base.CreateSchemaProxy(&base.Schema{Type: []string{"null"}})
	}
	const colorRef = "#/components/schemas/pkg.Color"

	t.Run("drops null from type list", func(t *testing.T) {
		s := &base.Schema{Type: []string{"string", "null"}}
		removeNullType(options.Options{}, s)
		assert.Equal(t, []string{"string"}, s.Type)
	})

	t.Run("clears type list when only null", func(t *testing.T) {
		s := &base.Schema{Type: []string{"null"}}
		removeNullType(options.Options{}, s)
		assert.Nil(t, s.Type)
	})

	t.Run("drops null branch from multi-branch oneOf", func(t *testing.T) {
		s := &base.Schema{
			OneOf: []*base.SchemaProxy{
				base.CreateSchemaProxy(&base.Schema{Type: []string{"string"}}),
				base.CreateSchemaProxy(&base.Schema{Type: []string{"number"}}),
				nullBranch(),
			},
		}
		removeNullType(options.Options{}, s)
		require.Len(t, s.OneOf, 2)
		assert.Equal(t, []string{"string"}, s.OneOf[0].Schema().Type)
		assert.Equal(t, []string{"number"}, s.OneOf[1].Schema().Type)
	})

	t.Run("collapses ref and null oneOf in OpenAPI 3.1", func(t *testing.T) {
		s := &base.Schema{
			Title: "color",
			OneOf: []*base.SchemaProxy{
				base.CreateSchemaProxyRef(colorRef),
				nullBranch(),
			},
		}
		removeNullType(options.Options{}, s)
		assert.Nil(t, s.OneOf)
		assert.Nil(t, s.AllOf)
		assert.Equal(t, "color", s.Title)
		require.NotNil(t, s.Extensions)
		refNode, ok := s.Extensions.Get("$ref")
		require.True(t, ok)
		assert.Equal(t, colorRef, refNode.Value)
	})

	t.Run("collapses ref and null oneOf in OpenAPI 3.0 compat", func(t *testing.T) {
		s := &base.Schema{
			Title: "color",
			OneOf: []*base.SchemaProxy{
				base.CreateSchemaProxyRef(colorRef),
				nullBranch(),
			},
		}
		removeNullType(options.Options{Compat: options.CompatOpenAPI30}, s)
		assert.Nil(t, s.OneOf)
		assert.Nil(t, s.Extensions)
		assert.Equal(t, "color", s.Title)
		require.Len(t, s.AllOf, 1)
		assert.Equal(t, colorRef, s.AllOf[0].GetReference())
	})

	t.Run("collapses null then ref oneOf", func(t *testing.T) {
		s := &base.Schema{
			Title: "color",
			OneOf: []*base.SchemaProxy{
				nullBranch(),
				base.CreateSchemaProxyRef(colorRef),
			},
		}
		removeNullType(options.Options{}, s)
		assert.Nil(t, s.OneOf)
		require.NotNil(t, s.Extensions)
		refNode, ok := s.Extensions.Get("$ref")
		require.True(t, ok)
		assert.Equal(t, colorRef, refNode.Value)
	})

	t.Run("clears oneOf when all branches are null", func(t *testing.T) {
		s := &base.Schema{
			OneOf: []*base.SchemaProxy{nullBranch()},
		}
		removeNullType(options.Options{}, s)
		assert.Nil(t, s.OneOf)
	})

	t.Run("handles nil branch and nil schema without panicking", func(t *testing.T) {
		nilSchemaProxy := base.CreateSchemaProxy(nil)
		s := &base.Schema{
			OneOf: []*base.SchemaProxy{nil, nilSchemaProxy, nullBranch()},
		}
		removeNullType(options.Options{}, s)
		require.Len(t, s.OneOf, 2)
		assert.Nil(t, s.OneOf[0])
		assert.Equal(t, nilSchemaProxy, s.OneOf[1])
	})

	t.Run("keeps single-ref oneOf untouched when no null branch is present", func(t *testing.T) {
		s := &base.Schema{
			OneOf: []*base.SchemaProxy{base.CreateSchemaProxyRef(colorRef)},
		}
		removeNullType(options.Options{}, s)
		require.Len(t, s.OneOf, 1)
		assert.Equal(t, colorRef, s.OneOf[0].GetReference())
		assert.Nil(t, s.Extensions)
		assert.Nil(t, s.AllOf)
	})
}
