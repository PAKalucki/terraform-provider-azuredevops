package graph

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/tfhelper"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/graph"
)

// DataUsers schema and implementation for users data source
func DataUsers() *schema.Resource {
	return &schema.Resource{
		ReadContext: dataUsersReadContext,
		Timeouts: &schema.ResourceTimeout{
			Read: schema.DefaultTimeout(5 * time.Minute),
		},
		Schema: map[string]*schema.Schema{
			"principal_name": {
				Type:          schema.TypeString,
				Optional:      true,
				ValidateFunc:  validation.StringIsNotWhiteSpace,
				ConflictsWith: []string{"origin", "origin_id"},
			},
			"subject_types": {
				Type:     schema.TypeSet,
				Optional: true,
				Set:      schema.HashString,
				Elem: &schema.Schema{
					Type: schema.TypeString,
				},
			},
			"origin": {
				Type:          schema.TypeString,
				Optional:      true,
				ValidateFunc:  validation.StringIsNotWhiteSpace,
				ConflictsWith: []string{"principal_name"},
			},
			"origin_id": {
				Type:          schema.TypeString,
				Optional:      true,
				ValidateFunc:  validation.StringIsNotWhiteSpace,
				ConflictsWith: []string{"principal_name"},
			},
			"features": {
				Type:     schema.TypeSet,
				Optional: true,
				MaxItems: 1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"concurrent_workers": {
							Type:         schema.TypeInt,
							Optional:     true,
							ValidateFunc: validation.IntAtLeast(1),
						},
					},
				},
			},
			"users": {
				Type:     schema.TypeSet,
				Computed: true,
				Set:      getUserHash,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"id": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"descriptor": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"principal_name": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"origin": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"origin_id": {
							Type:     schema.TypeString,
							Optional: true,
						},
						"display_name": {
							Type:     schema.TypeString,
							Computed: true,
						},
						"mail_address": {
							Type:     schema.TypeString,
							Computed: true,
						},
					},
				},
			},
		},
	}
}

func dataUsersReadContext(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	clients := m.(*client.AggregatedClient)
	users := make([]interface{}, 0)
	subjectTypes := []string{}
	for _, subjectType := range d.Get("subject_types").(*schema.Set).List() {
		subjectTypes = append(subjectTypes, subjectType.(string))
	}
	principalName := d.Get("principal_name").(string)
	origin := d.Get("origin").(string)
	originID := d.Get("origin_id").(string)

	// Subject queries cannot express the list endpoint's subject-type
	// filters. Keep those, origin queries and unfiltered reads paginated.
	var exact *graph.GraphUser
	if principalName != "" && len(subjectTypes) == 0 && origin == "" && originID == "" {
		exact = exactPrincipal(ctx, clients.GraphClient, principalName)
	}
	if exact != nil {
		users = append(users, flattenUser(exact))
	} else {
		var currentToken string
		for {
			if err := ctx.Err(); err != nil {
				return diag.FromErr(err)
			}
			page, next, err := getUsersWithContinuationToken(ctx, clients, &subjectTypes, currentToken)
			if err != nil {
				return diag.FromErr(err)
			}
			for i := range page {
				user := &page[i]
				if matchesUserField(principalName, user.PrincipalName) && matchesUserField(origin, user.Origin) && matchesUserField(originID, user.OriginId) {
					users = append(users, flattenUser(user))
				}
			}
			if next == "" {
				break
			}
			if currentToken == next {
				return diag.Errorf("listing users returned a repeated continuation token")
			}
			currentToken = next
		}
	}

	features := d.Get("features").(*schema.Set)
	numWorkers := 1
	if features.Len() > 0 {
		if v, ok := features.List()[0].(map[string]interface{})["concurrent_workers"]; ok {
			numWorkers = v.(int)
		}
	}
	err := addStorageKeyAsId(ctx, clients, users, numWorkers)
	if err != nil {
		return diag.FromErr(err)
	}

	var diags diag.Diagnostics
	descriptors := make([]string, 0, len(users))
	for _, item := range users {
		user := item.(map[string]interface{})
		descriptor := user["descriptor"].(string)
		descriptors = append(descriptors, descriptor)
		if user["id"] == nil {
			diags = append(diags, diag.Diagnostic{
				Severity: diag.Warning,
				Summary:  fmt.Sprintf("No storage key for ACS service identity %s", descriptor),
				Detail:   "The user is included with an empty id. Use subject_types to restrict the query to the identity types you need.",
			})
		}
	}

	h := sha1.New()
	if _, err := h.Write([]byte(strings.Join(descriptors, "-"))); err != nil {
		return diag.FromErr(fmt.Errorf("Unable to compute hash for user descriptors: %v", err))
	}
	d.SetId("users#" + base64.URLEncoding.EncodeToString(h.Sum(nil)))
	if err := d.Set("users", users); err != nil {
		return diag.FromErr(fmt.Errorf("Error setting `users`: %+v", err))
	}

	return diags
}

func matchesUserField(filter string, value *string) bool {
	return filter == "" || value != nil && strings.EqualFold(*value, filter)
}

// QuerySubjects is a capped prefix search. The SDK's GraphSubject omits
// principalName, so verify a single candidate against the user endpoint.
// Keep ListUsers authoritative for ambiguous, missing or incomplete results.
func exactPrincipal(ctx context.Context, api graph.Client, name string) *graph.GraphUser {
	if !strings.Contains(name, "@") || strings.Contains(strings.ToLower(name), "#ext#") {
		return nil
	}
	candidates, err := api.QuerySubjects(ctx, graph.QuerySubjectsArgs{SubjectQuery: &graph.GraphSubjectQuery{
		Query: &name, SubjectKind: &[]string{"User"},
	}})
	if err != nil || candidates == nil || len(*candidates) != 1 {
		return nil
	}
	candidate := (*candidates)[0]
	if candidate.Descriptor == nil || !strings.HasPrefix(*candidate.Descriptor, "aad.") ||
		!matchesUserField("user", candidate.SubjectKind) || !matchesUserField("aad", candidate.Origin) {
		return nil
	}
	user, err := api.GetUser(ctx, graph.GetUserArgs{UserDescriptor: candidate.Descriptor})
	if err != nil || user == nil || user.Descriptor == nil || *user.Descriptor != *candidate.Descriptor ||
		!matchesUserField(name, user.PrincipalName) || !matchesUserField("aad", user.Origin) ||
		!matchesUserField("user", user.SubjectKind) || !matchesUserField("member", user.MetaType) ||
		converter.ToBool(user.IsDeletedInOrigin, false) {
		return nil
	}
	return user
}

func getUserHash(v interface{}) int {
	return tfhelper.HashString(v.(map[string]interface{})["descriptor"].(string))
}

func flattenUser(user *graph.GraphUser) map[string]interface{} {
	s := make(map[string]interface{})

	if v := user.Descriptor; v != nil {
		s["descriptor"] = *v
	}
	if v := user.PrincipalName; v != nil {
		s["principal_name"] = *v
	}
	if v := user.Origin; v != nil {
		s["origin"] = *v
	}
	if v := user.OriginId; v != nil {
		s["origin_id"] = *v
	}
	if v := user.DisplayName; v != nil {
		s["display_name"] = *v
	}
	if v := user.MailAddress; v != nil {
		s["mail_address"] = *v
	}

	return s
}

func getUsersWithContinuationToken(ctx context.Context, clients *client.AggregatedClient, subjectTypes *[]string, continuationToken string) ([]graph.GraphUser, string, error) {
	args := graph.ListUsersArgs{
		SubjectTypes: subjectTypes,
	}
	if continuationToken != "" {
		args.ContinuationToken = &continuationToken
	}
	response, err := clients.GraphClient.ListUsers(ctx, args)
	if err != nil {
		return nil, "", fmt.Errorf("Listing users: %q", err)
	}

	if response == nil || response.GraphUsers == nil {
		return nil, "", fmt.Errorf("listing users returned an incomplete response")
	}
	continuationToken = ""
	if response.ContinuationToken != nil && len(*response.ContinuationToken) > 0 {
		continuationToken = (*response.ContinuationToken)[0]
	}

	return *response.GraphUsers, continuationToken, nil
}

func addStorageKeyAsId(ctx context.Context, clients *client.AggregatedClient, users []interface{}, numWorkers int) error {
	userQueue := make(chan map[string]interface{}, len(users))
	for _, item := range users {
		user := item.(map[string]interface{})
		if descriptor, _ := user["descriptor"].(string); descriptor == "" {
			return fmt.Errorf("listing users: missing user descriptor")
		}
		userQueue <- user
	}
	close(userQueue)

	// Stop scheduling work on the first failure and join all workers before
	// reading the maps they populate or returning a diagnostic.
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	for range min(max(numWorkers, 1), len(users)) {
		wg.Go(func() {
			for user := range userQueue {
				if ctx.Err() != nil {
					return
				}
				descriptor := user["descriptor"].(string)
				key, err := clients.GraphClient.GetStorageKey(ctx, graph.GetStorageKeyArgs{
					SubjectDescriptor: converter.String(descriptor),
				})
				if err != nil {
					if strings.HasPrefix(descriptor, "acs.") && utils.ResponseWasStatusCode(err, http.StatusNotFound) {
						continue
					}
					cancel(fmt.Errorf("reading storage key for descriptor %s: %w", descriptor, err))
					return
				}
				if key == nil || key.Value == nil {
					cancel(fmt.Errorf("missing storage key for descriptor %s", descriptor))
					return
				}
				user["id"] = key.Value.String()
			}
		})
	}
	wg.Wait()
	return context.Cause(ctx)
}
