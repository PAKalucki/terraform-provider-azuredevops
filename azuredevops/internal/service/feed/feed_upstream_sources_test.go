package feed

import (
	"context"
	"encoding/json"
	"testing"
	"testing/synctest"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/validate"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/feed"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestFeedUpstreamRoundTrip(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		api := azdosdkmocks.NewMockFeedClient(gomock.NewController(t))
		c := &client.AggregatedClient{Ctx: ctx, FeedClient: api}
		id, publicID, internalID := uuid.New(), uuid.New(), uuid.New()
		collection, project, source, view, endpoint := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
		public := feed.UpstreamSource{
			Id: &publicID, Name: converter.String("Public"), Protocol: converter.String("NuGet"), UpstreamSourceType: &feed.UpstreamSourceTypeValues.Public,
			Location: converter.String("https://packages.example.invalid/index.json"), ServiceEndpointId: &endpoint, ServiceEndpointProjectId: &project,
		}
		internal := feed.UpstreamSource{
			Id: &internalID, Name: converter.String("Internal"), Protocol: converter.String("npm"), UpstreamSourceType: &feed.UpstreamSourceTypeValues.Internal,
			InternalUpstreamCollectionId: &collection, InternalUpstreamProjectId: &project, InternalUpstreamFeedId: &source, InternalUpstreamViewId: &view,
			Location: converter.String("azure-feed://server-generated"), DisplayLocation: converter.String("private-canary"),
		}
		before := []feed.UpstreamSource{public, internal}
		after := []feed.UpstreamSource{internal, public}
		args := feed.GetFeedArgs{FeedId: converter.String(id.String())}
		read := func(sources []feed.UpstreamSource) *gomock.Call {
			return api.EXPECT().GetFeed(gomock.Any(), args).Return(&feed.Feed{Id: &id, UpstreamSources: &sources, Description: converter.String("keep")}, nil)
		}
		r := ResourceFeedUpstreamSources()
		d := r.Data(nil)
		d.SetId(id.String())
		_, err := r.Importer.StateContext(ctx, d, c)
		require.NoError(t, err)
		read(before)
		require.Empty(t, r.ReadContext(ctx, d, c))
		serialized, err := json.Marshal(d.State())
		require.NoError(t, err)
		require.NotContains(t, string(serialized), "private-canary")
		require.NotContains(t, string(serialized), "server-generated")
		cfg := map[string]any{"feed_id": id.String()}
		internalBlock := map[string]any{"name": "Internal", "type": "internal", "protocol": "npm", "collection_id": collection.String(), "project_id": project.String(), "feed_id": source.String(), "view_id": view.String()}
		publicBlock := map[string]any{"name": "Public", "type": "public", "protocol": "nuget", "location": *public.Location, "service_endpoint_id": endpoint.String(), "service_endpoint_project_id": project.String()}
		cfg["source"] = []any{publicBlock, internalBlock}
		diff, err := r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), c)
		require.NoError(t, err)
		require.True(t, diff.Empty(), "%v", diff)
		cfg["source"] = []any{internalBlock, publicBlock}
		diff, err = r.Diff(ctx, d.State(), terraform.NewResourceConfigRaw(cfg), c)
		require.NoError(t, err)
		require.False(t, diff.Empty())
		require.False(t, diff.RequiresNew())
		patch := func(empty bool) *gomock.Call {
			return api.EXPECT().UpdateFeed(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, a feed.UpdateFeedArgs) (*feed.Feed, error) {
				require.Equal(t, args.FeedId, a.FeedId)
				require.Nil(t, a.Feed.Description)
				require.Nil(t, a.Feed.DefaultViewId)
				require.NotNil(t, a.Feed.UpstreamSources)
				s := *a.Feed.UpstreamSources
				if empty {
					require.NotNil(t, s)
					require.Empty(t, s)
					require.Nil(t, a.Feed.UpstreamEnabled)
				} else {
					require.True(t, *a.Feed.UpstreamEnabled)
					require.Len(t, s, 2)
					require.Equal(t, &internalID, s[0].Id)
					require.Equal(t, &publicID, s[1].Id)
					require.Equal(t, &view, s[0].InternalUpstreamViewId)
					require.Nil(t, s[0].Location)
					require.Equal(t, &endpoint, s[1].ServiceEndpointId)
				}
				return nil, nil
			})
		}
		gomock.InOrder(read(before), patch(false), read(before), read(after))
		next, diags := r.Apply(ctx, d.State(), diff, c)
		require.Empty(t, diags)
		diff, err = r.Diff(ctx, next, terraform.NewResourceConfigRaw(cfg), c)
		require.NoError(t, err)
		require.True(t, diff.Empty(), "%v", diff)
		drift := r.Data(next)
		read(before)
		require.Empty(t, r.ReadContext(ctx, drift, c))
		diff, err = r.Diff(ctx, drift.State(), terraform.NewResourceConfigRaw(cfg), c)
		require.NoError(t, err)
		require.False(t, diff.Empty())
		delete(cfg, "source")
		_, err = r.Diff(ctx, next, terraform.NewResourceConfigRaw(cfg), c)
		require.Error(t, err, "omission is not consent to clear")
		cfg["clear"] = true
		diff, err = r.Diff(ctx, next, terraform.NewResourceConfigRaw(cfg), c)
		require.NoError(t, err)
		gomock.InOrder(read(after), patch(true), read([]feed.UpstreamSource{}))
		cleared, diags := r.Apply(ctx, next, diff, c)
		require.Empty(t, diags)
		require.Empty(t, r.DeleteContext(ctx, r.Data(cleared), c))
	})
}

func TestFeedUpstreamValidation(t *testing.T) {
	for _, raw := range []string{"http://packages.test/", "https://secret@packages.test", "https://packages.test/?token=secret", "https://packages.test/#secret"} {
		require.False(t, validate.PublicHTTPSURL(raw))
		_, err := sourceValues(feed.UpstreamSource{Name: converter.String("name"), Protocol: converter.String("npm"), UpstreamSourceType: &feed.UpstreamSourceTypeValues.Public, Location: &raw})
		require.Error(t, err)
		require.NotContains(t, err.Error(), "secret")
	}
	r := ResourceFeedUpstreamSources()
	for _, extra := range []map[string]any{{"service_endpoint_id": uuid.NewString()}, {"feed_id": uuid.NewString()}, {"type": "internal"}} {
		row := map[string]any{"name": "test", "protocol": "npm", "location": "https://packages.test/", "type": "public"}
		for k, v := range extra {
			row[k] = v
		}
		d := schema.TestResourceDataRaw(t, r.Schema, map[string]any{"feed_id": uuid.NewString(), "source": []any{row}})
		_, err := desiredUpstreams(d, nil)
		require.Error(t, err)
	}
}
