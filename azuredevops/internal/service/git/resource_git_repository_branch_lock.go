package git

import (
	"context"
	"fmt"
	"strings"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/git"
)

func ResourceGitRepositoryBranchLock() *schema.Resource {
	return &schema.Resource{
		CreateContext: createBranchLock,
		ReadContext:   readBranchLock,
		DeleteContext: deleteBranchLock,
		Importer:      &schema.ResourceImporter{StateContext: importBranchLock},
		Schema: map[string]*schema.Schema{
			"repository_id": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validation.IsUUID,
			},
			"branch": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				ValidateFunc: validateLockBranch,
				DiffSuppressFunc: func(_ string, old, next string, _ *schema.ResourceData) bool {
					return shortBranchName(old) == shortBranchName(next)
				},
			},
			"locked_by": {Type: schema.TypeString, Computed: true},
		},
	}
}

func validateLockBranch(v interface{}, key string) ([]string, []error) {
	name := v.(string)
	short := shortBranchName(name)
	if short == "" || (strings.HasPrefix(name, "refs/") && short == name) ||
		strings.ContainsAny(short, " ~^:?*[\\\t\n\r") || strings.Contains(short, "..") ||
		strings.Contains(short, "@{") || strings.HasSuffix(short, ".") {
		return nil, []error{fmt.Errorf("%s must be a branch name or refs/heads/<branch>", key)}
	}
	for _, part := range strings.Split(short, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return nil, []error{fmt.Errorf("invalid branch name in %s", key)}
		}
	}
	return nil, nil
}

func importBranchLock(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	id, name, ok := strings.Cut(d.Id(), "/")
	if !ok || uuid.Validate(id) != nil {
		return nil, fmt.Errorf("expected repository_id/branch")
	}
	if _, errs := validateLockBranch(name, "branch"); len(errs) > 0 {
		return nil, errs[0]
	}
	d.Set("repository_id", id)
	d.Set("branch", name)
	d.SetId(id + "/" + shortBranchName(name))
	return []*schema.ResourceData{d}, nil
}

// The filter is a prefix. Never act on a sibling or a differently cased ref.
func lockRef(ctx context.Context, d *schema.ResourceData, api git.Client) (*git.GitRef, error) {
	repo := d.Get("repository_id").(string)
	filter := "heads/" + shortBranchName(d.Get("branch").(string))
	args := git.GetRefsArgs{RepositoryId: &repo, Filter: &filter}
	for {
		refs, err := api.GetRefs(ctx, args)
		if utils.ResponseWasNotFound(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if refs == nil {
			return nil, fmt.Errorf("empty refs response for %s", filter)
		}
		for _, ref := range refs.Value {
			if ref.Name == nil {
				return nil, fmt.Errorf("missing ref name for %s", filter)
			}
			if *ref.Name != "refs/"+filter {
				continue
			}
			if ref.ObjectId == nil || *ref.ObjectId == "" {
				return nil, fmt.Errorf("missing object ID for %s", filter)
			}
			if ref.IsLocked != nil && *ref.IsLocked {
				if ref.IsLockedBy == nil || ref.IsLockedBy.Id == nil || *ref.IsLockedBy.Id == "" {
					return nil, fmt.Errorf("unknown lock owner for %s", filter)
				}
				if owner := d.Get("locked_by").(string); owner != "" && !strings.EqualFold(owner, *ref.IsLockedBy.Id) {
					return nil, fmt.Errorf("lock owner changed for %s, refusing to manage another identity's lock", filter)
				}
			} else if ref.IsLockedBy != nil {
				return nil, fmt.Errorf("inconsistent lock response for %s", filter)
			}
			return &ref, nil
		}
		if refs.ContinuationToken == "" {
			return nil, nil
		}
		if args.ContinuationToken != nil && *args.ContinuationToken == refs.ContinuationToken {
			return nil, fmt.Errorf("repeated continuation token for %s", filter)
		}
		args.ContinuationToken = &refs.ContinuationToken
	}
}

func isLocked(ref *git.GitRef) bool { return ref != nil && ref.IsLocked != nil && *ref.IsLocked }

func setBranchLock(ctx context.Context, d *schema.ResourceData, api git.Client, ref *git.GitRef, lock bool) error {
	repo := d.Get("repository_id").(string)
	filter := strings.TrimPrefix(*ref.Name, "refs/")
	// PATCH the lock bit only. Never write an object ID or create/delete a ref.
	result, err := api.UpdateRef(ctx, git.UpdateRefArgs{
		RepositoryId: &repo,
		Filter:       &filter,
		NewRefInfo:   &git.GitRefUpdate{IsLocked: &lock},
	})
	if err != nil {
		return err
	}
	if result == nil || result.Name == nil || *result.Name != *ref.Name ||
		result.ObjectId == nil || *result.ObjectId != *ref.ObjectId || isLocked(result) != lock {
		return fmt.Errorf("could not confirm lock change at the original commit of %s", filter)
	}
	if lock {
		if result.IsLockedBy == nil || result.IsLockedBy.Id == nil || *result.IsLockedBy.Id == "" {
			return fmt.Errorf("missing lock owner for %s", filter)
		}
		d.SetId(repo + "/" + shortBranchName(*ref.Name))
		d.Set("locked_by", *result.IsLockedBy.Id)
	}
	return nil
}

func createBranchLock(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).GitReposClient
	ref, err := lockRef(ctx, d, api)
	if err != nil {
		return diag.FromErr(err)
	}
	if ref == nil {
		return diag.Errorf("branch %s does not exist", d.Get("branch"))
	}
	if isLocked(ref) {
		return diag.Errorf("branch %s already has a lock, import it explicitly to manage it", *ref.Name)
	}
	if err := setBranchLock(ctx, d, api, ref, true); err != nil {
		return diag.FromErr(err)
	}
	return readBranchLock(ctx, d, m)
}

func readBranchLock(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	ref, err := lockRef(ctx, d, m.(*client.AggregatedClient).GitReposClient)
	if err != nil {
		return diag.FromErr(err)
	}
	if !isLocked(ref) {
		d.SetId("")
		return nil
	}
	d.Set("locked_by", *ref.IsLockedBy.Id)
	return nil
}

func deleteBranchLock(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).GitReposClient
	ref, err := lockRef(ctx, d, api)
	if err != nil {
		return diag.FromErr(err)
	}
	if !isLocked(ref) {
		return nil
	}
	if d.Get("locked_by").(string) == "" {
		return diag.Errorf("cannot unlock branch without a recorded lock owner")
	}
	if err := setBranchLock(ctx, d, api, ref, false); err != nil {
		return diag.FromErr(err)
	}
	return nil
}
