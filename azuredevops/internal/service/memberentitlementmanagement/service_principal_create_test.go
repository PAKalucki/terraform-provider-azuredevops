package memberentitlementmanagement

import (
	"testing"
	"testing/synctest"

	"github.com/PAKalucki/terraform-provider-azuredevops/azdosdkmocks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/licensing"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/memberentitlementmanagement"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestPrincipalLicenseBasic(t *testing.T) {
	d := schema.TestResourceDataRaw(t, ResourceServicePrincipalEntitlement().Schema, map[string]interface{}{"account_license_type": "basic"})
	entitlement, err := expandServicePrincipalEntitlement(d)
	require.NoError(t, err)
	require.Equal(t, licensing.AccountLicenseTypeValues.Express, *entitlement.AccessLevel.AccountLicenseType)
}

func TestPrincipalCreateReplication(t *testing.T) {
	for _, tc := range []struct {
		name  string
		codes []string
		retry bool
	}{
		{"replicating", []string{"VS403283"}, true},
		{"permanent", []string{"VS403284"}, false},
		{"mixed", []string{"VS403283", "VS403284"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				api := azdosdkmocks.NewMockMemberentitlementmanagementClient(gomock.NewController(t))
				clients := &client.AggregatedClient{Ctx: t.Context(), MemberEntitleManagementClient: api}
				d := schema.TestResourceDataRaw(t, ResourceServicePrincipalEntitlement().Schema, map[string]interface{}{"origin_id": uuid.NewString()})
				var failures []azuredevops.KeyValuePair
				for _, code := range tc.codes {
					var key, value interface{} = code, "test"
					failures = append(failures, azuredevops.KeyValuePair{Key: &key, Value: &value})
				}
				first := api.EXPECT().AddServicePrincipalEntitlement(clients.Ctx, gomock.Any()).Return(&memberentitlementmanagement.ServicePrincipalEntitlementsPostResponse{
					IsSuccess: converter.Bool(false), OperationResult: &memberentitlementmanagement.ServicePrincipalEntitlementOperationResult{IsSuccess: converter.Bool(false), Errors: &failures},
				}, nil)
				if tc.retry {
					id := uuid.New()
					entitlement := &memberentitlementmanagement.ServicePrincipalEntitlement{Id: &id}
					api.EXPECT().AddServicePrincipalEntitlement(clients.Ctx, gomock.Any()).After(first).Return(&memberentitlementmanagement.ServicePrincipalEntitlementsPostResponse{IsSuccess: converter.Bool(true), ServicePrincipalEntitlement: entitlement}, nil)
					api.EXPECT().GetServicePrincipalEntitlement(clients.Ctx, gomock.Any()).Return(entitlement, nil)
				}
				err := resourceServicePrincipalEntitlementCreate(d, clients)
				if tc.retry {
					require.NoError(t, err)
					require.NotEmpty(t, d.Id())
				} else {
					require.ErrorContains(t, err, "VS403284")
				}
			})
		})
	}
}
