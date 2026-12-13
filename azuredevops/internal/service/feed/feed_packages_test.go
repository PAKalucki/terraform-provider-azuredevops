package feed

import (
	"context"
	"errors"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/feed"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestFeedPackages(t *testing.T) {
	for _, mode := range []string{"all", "latest", "protocol", "empty", "denied", "repeat"} {
		t.Run(mode, func(t *testing.T) {
			api := azdosdkmocks.NewMockFeedClient(gomock.NewController(t))
			c := &client.AggregatedClient{Ctx: t.Context(), FeedClient: api}
			cfg := map[string]interface{}{"feed_id": uuid.NewString(), "project_id": uuid.NewString(), "name": "Demo", "latest_only": mode == "latest"}
			if mode == "protocol" {
				cfg["protocol"] = "npm"
			}
			d := schema.TestResourceDataRaw(t, DataFeedPackages().Schema, cfg)
			pkg := func(protocol, name string) feed.Package {
				return feed.Package{Id: converter.ToPtr(uuid.New()), ProtocolType: &protocol, Name: &name, Url: converter.String("private"), Versions: &[]feed.MinimalPackageVersion{
					{Id: converter.ToPtr(uuid.New()), Version: converter.String("2"), IsLatest: converter.Bool(true)},
					{Id: converter.ToPtr(uuid.New()), Version: converter.String("10")},
					{Id: converter.ToPtr(uuid.New()), Version: converter.String("gone"), IsDeleted: converter.Bool(true)},
				}}
			}
			first := pkg("npm", "demo")
			calls := 0
			api.EXPECT().GetPackages(t.Context(), gomock.Any()).DoAndReturn(func(_ context.Context, a feed.GetPackagesArgs) (*[]feed.Package, error) {
				calls++
				require.Equal(t, cfg["project_id"], *a.Project)
				require.Equal(t, cfg["feed_id"], *a.FeedId)
				require.Equal(t, "Demo", *a.PackageNameQuery)
				require.False(t, *a.IncludeUrls)
				require.True(t, *a.IncludeAllVersions)
				if mode == "denied" {
					return nil, errors.New("403")
				}
				if mode == "protocol" {
					require.Equal(t, "npm", *a.ProtocolType)
				}
				if mode != "empty" {
					switch *a.Skip {
					case 0:
						return &[]feed.Package{first, pkg("npm", "demo-extra")}, nil
					case 2:
						if mode == "repeat" {
							return &[]feed.Package{first}, nil
						}
						return &[]feed.Package{pkg("NuGet", "Demo")}, nil
					case 3:
					default:
						t.Fatal("incorrect offset")
					}
				}
				return &[]feed.Package{}, nil
			}).MinTimes(1).MaxTimes(3)
			result := readFeedPackages(t.Context(), d, c)
			if mode == "denied" || mode == "repeat" {
				require.True(t, result.HasError())
				return
			}
			require.Empty(t, result)
			require.NotEmpty(t, d.Id())
			if mode == "empty" {
				require.Zero(t, d.Get("packages.#"))
				return
			}
			require.Equal(t, 3, calls)
			if mode == "protocol" {
				require.Equal(t, 1, d.Get("packages.#"))
			} else {
				require.Equal(t, 2, d.Get("packages.#"))
				require.Equal(t, "NuGet", d.Get("packages.0.protocol"))
			}
			if mode == "latest" {
				require.Equal(t, 1, d.Get("packages.0.versions.#"))
				require.Equal(t, "2", d.Get("packages.0.versions.0.version"))
			} else {
				require.Equal(t, 2, d.Get("packages.0.versions.#"))
				require.Equal(t, "10", d.Get("packages.0.versions.0.version"))
			}
		})
	}
}
