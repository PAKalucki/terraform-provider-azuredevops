package graph

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/graph"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestPrincipalLookupRequests(t *testing.T) {
	const name = "target@example.test"
	user := graph.GraphUser{
		Descriptor: converter.String("aad.subject"), Origin: converter.String("aad"), OriginId: converter.String(uuid.NewString()),
		SubjectKind: converter.String("user"), MetaType: converter.String("member"), DisplayName: converter.String("Example"),
		PrincipalName: converter.String(strings.ToUpper(name)), MailAddress: converter.String(name),
	}
	candidate := graph.GraphSubject{Descriptor: user.Descriptor, Origin: user.Origin, SubjectKind: user.SubjectKind}
	storage := uuid.New()
	for _, scenario := range []string{"exact", "miss", "duplicate", "truncated", "partial", "guest", "filtered", "unavailable", "access denied", "incomplete"} {
		t.Run(scenario, func(t *testing.T) {
			api := azdosdkmocks.NewMockGraphClient(gomock.NewController(t))
			clients := &client.AggregatedClient{Ctx: t.Context(), GraphClient: api}
			cfg := map[string]any{"principal_name": name}
			candidates := []graph.GraphSubject{candidate}
			fetched := user
			var queryErr error
			expected := 1
			types := []string{}
			switch scenario {
			case "miss":
				candidates = nil
				expected = 0
			case "duplicate":
				candidates = append(candidates, graph.GraphSubject{Descriptor: converter.String("aad.second")})
				expected = 2
			case "truncated":
				candidates = make([]graph.GraphSubject, 100)
			case "partial":
				fetched.PrincipalName = converter.String(name + ".extra")
				expected = 0
			case "guest":
				fetched.MetaType = converter.String("guest")
			case "filtered":
				types = []string{"aad"}
				cfg["subject_types"] = []any{"aad"}
			case "unavailable", "access denied":
				queryErr = errors.New("query unavailable")
			case "incomplete":
				candidates[0] = graph.GraphSubject{}
			}
			if scenario != "filtered" {
				api.EXPECT().QuerySubjects(t.Context(), graph.QuerySubjectsArgs{SubjectQuery: &graph.GraphSubjectQuery{
					Query: converter.String(name), SubjectKind: &[]string{"User"},
				}}).Return(&candidates, queryErr).Times(1)
			}
			if scenario == "exact" || scenario == "partial" || scenario == "guest" {
				api.EXPECT().GetUser(t.Context(), graph.GetUserArgs{UserDescriptor: user.Descriptor}).Return(&fetched, nil).Times(1)
			}
			switch scenario {
			case "exact":
				api.EXPECT().ListUsers(gomock.Any(), gomock.Any()).Times(0)
			case "access denied":
				api.EXPECT().ListUsers(t.Context(), gomock.Any()).Return(nil, errors.New("denied"))
			default:
				// Ten pages of 500 users. A prefix hit must never be treated as exact.
				for page := 0; page < 10; page++ {
					data := make([]graph.GraphUser, 500)
					for i := range data {
						data[i] = graph.GraphUser{Descriptor: converter.String(fmt.Sprintf("aad.%d-%d", page, i)), PrincipalName: converter.String(name + ".extra")}
					}
					if page == 9 && expected > 0 {
						data[478] = user
					}
					if page == 1 && expected == 2 {
						data[20] = user
						data[20].Descriptor = converter.String("aad.second")
					}
					args := graph.ListUsersArgs{SubjectTypes: &types}
					if page != 0 {
						args.ContinuationToken = converter.String(fmt.Sprint(page))
					}
					result := &graph.PagedGraphUsers{GraphUsers: &data}
					if page != 9 {
						result.ContinuationToken = &[]string{fmt.Sprint(page + 1)}
					}
					api.EXPECT().ListUsers(t.Context(), args).Return(result, nil).Times(1)
				}
			}
			if scenario != "access denied" {
				api.EXPECT().GetStorageKey(gomock.Any(), gomock.Any()).Return(&graph.GraphStorageKeyResult{Value: &storage}, nil).Times(expected)
			}
			r := DataUsers()
			d := schema.TestResourceDataRaw(t, r.Schema, cfg)
			diags := r.ReadContext(t.Context(), d, clients)
			if scenario == "access denied" {
				require.True(t, diags.HasError())
				require.Contains(t, diags[0].Summary, "denied")
				return
			}
			require.Empty(t, diags)
			got := d.Get("users").(*schema.Set)
			require.Equal(t, expected, got.Len())
			for _, v := range got.List() {
				fields := v.(map[string]any)
				require.Equal(t, storage.String(), fields["id"])
				require.Equal(t, *user.PrincipalName, fields["principal_name"])
				require.Equal(t, *user.MailAddress, fields["mail_address"])
				require.Equal(t, *user.OriginId, fields["origin_id"])
			}
		})
	}
}
