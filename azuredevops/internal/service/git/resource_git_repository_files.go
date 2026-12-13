package git

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/url"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/validate"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/git"
)

func ResourceGitRepositoryFiles() *schema.Resource {
	return &schema.Resource{
		CreateContext: writeFiles, UpdateContext: writeFiles, ReadContext: readFiles,
		DeleteContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
			return pushFiles(ctx, d, m.(*client.AggregatedClient).GitReposClient, d.Get("file").([]interface{}), nil)
		},
		Importer: &schema.ResourceImporter{StateContext: importFiles},
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
			if d.NewValueKnown("file") {
				return validateFiles(d.Get("file").([]interface{}))
			}
			return nil
		},
		Schema: map[string]*schema.Schema{
			"repository_id": {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"branch": {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validate.BranchName, DiffSuppressFunc: func(_ string, old, next string, _ *schema.ResourceData) bool {
				return shortBranchName(old) == shortBranchName(next)
			}},
			"commit_message":        {Type: schema.TypeString, Optional: true, Default: "Update managed files", ValidateFunc: validation.StringIsNotWhiteSpace},
			"delete_commit_message": {Type: schema.TypeString, Optional: true, Default: "Delete managed files", ValidateFunc: validation.StringIsNotWhiteSpace},
			"file": {Type: schema.TypeList, Required: true, MinItems: 1, Elem: &schema.Resource{Schema: map[string]*schema.Schema{
				"path":             {Type: schema.TypeString, Required: true, ValidateFunc: validation.StringIsNotWhiteSpace},
				"content":          {Type: schema.TypeString, Required: true},
				"content_encoding": {Type: schema.TypeString, Optional: true, Default: "text", ValidateFunc: validation.StringInSlice([]string{"text", "base64"}, false)},
			}}},
		},
	}
}

func validateFiles(files []interface{}) error {
	seen := map[string]bool{}
	for _, v := range files {
		f := v.(map[string]interface{})
		p := f["path"].(string)
		if p == "" || p == "." || p == ".." || strings.HasPrefix(p, "../") || path.IsAbs(p) || path.Clean(p) != p || strings.TrimSpace(p) != p || strings.ContainsAny(p, "\\\x00\r\n") || seen[p] {
			return fmt.Errorf("each file must have a unique canonical relative Git path, invalid path %q", p)
		}
		seen[p] = true
		if err := validateFileEncoding(f["content_encoding"].(string), f["content"].(string)); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
	}
	return nil
}

func importFiles(_ context.Context, d *schema.ResourceData, _ interface{}) ([]*schema.ResourceData, error) {
	id, query, _ := strings.Cut(d.Id(), "?")
	repo, branch, _ := strings.Cut(id, "/")
	q, err := url.ParseQuery(query)
	if uuid.Validate(repo) != nil || err != nil || len(q) != 1 || len(q["file"]) == 0 {
		return nil, fmt.Errorf("expected repository_id/branch?file=text:path&file=base64:path")
	}
	if _, errs := validate.BranchName(branch, "branch"); len(errs) != 0 {
		return nil, errs[0]
	}
	var files []interface{}
	for _, entry := range q["file"] {
		enc, p, _ := strings.Cut(entry, ":")
		files = append(files, map[string]interface{}{"path": p, "content": "", "content_encoding": enc})
	}
	if err := validateFiles(files); err != nil {
		return nil, err
	}
	d.Set("repository_id", repo)
	d.Set("branch", branch)
	d.Set("commit_message", "Update managed files")
	d.Set("delete_commit_message", "Delete managed files")
	if err := d.Set("file", files); err != nil {
		return nil, err
	}
	d.SetId(repo + "/" + shortBranchName(branch))
	return []*schema.ResourceData{d}, nil
}

// Read all paths at one immutable snapshot, even if another writer moves the branch.
func snapshotFile(ctx context.Context, api git.Client, repo string, tip *string, p string) ([]byte, bool, error) {
	stream, err := api.GetItemContent(ctx, git.GetItemContentArgs{
		RepositoryId: &repo, Path: &p, VersionDescriptor: &git.GitVersionDescriptor{Version: tip, VersionType: &git.GitVersionTypeValues.Commit},
	})
	if utils.ResponseWasNotFound(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if stream == nil {
		return nil, false, fmt.Errorf("empty file response for %q", p)
	}
	defer stream.Close()
	data, err := io.ReadAll(stream)
	return data, true, err
}

func readFiles(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).GitReposClient
	ref, err := branchRef(ctx, d, api, "")
	if err != nil {
		return diag.FromErr(err)
	}
	if ref == nil {
		d.SetId("")
		return nil
	}
	var result []interface{}
	for _, v := range d.Get("file").([]interface{}) {
		f := v.(map[string]interface{})
		p := f["path"].(string)
		raw, exists, err := snapshotFile(ctx, api, d.Get("repository_id").(string), ref.ObjectId, p)
		if err != nil {
			return diag.FromErr(err)
		}
		if !exists {
			continue
		}
		switch {
		case f["content_encoding"] == "base64":
			f["content"] = base64.StdEncoding.EncodeToString(raw)
		case utf8.Valid(raw):
			f["content"] = string(raw)
		default:
			return diag.Errorf("non-UTF-8 data at %q, use base64 encoding", p)
		}
		result = append(result, f)
	}
	if len(result) == 0 {
		d.SetId("")
		return nil
	}
	return diag.FromErr(d.Set("file", result))
}

func writeFiles(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	old, _ := d.GetChange("file")
	prior, _ := old.([]interface{})
	if d.Id() == "" {
		prior = nil
	}
	return pushFiles(ctx, d, m.(*client.AggregatedClient).GitReposClient, prior, d.Get("file").([]interface{}))
}

func matchesFile(raw []byte, f map[string]interface{}) bool {
	if f["content_encoding"] == "base64" {
		return base64.StdEncoding.EncodeToString(raw) == f["content"]
	}
	return string(raw) == f["content"]
}

func pushFiles(ctx context.Context, d *schema.ResourceData, api git.Client, prior, next []interface{}) diag.Diagnostics {
	if err := validateFiles(prior); err != nil {
		return diag.FromErr(err)
	}
	if err := validateFiles(next); err != nil {
		return diag.FromErr(err)
	}
	ref, err := branchRef(ctx, d, api, "")
	if err != nil {
		return diag.FromErr(err)
	}
	if ref == nil {
		if next == nil {
			return nil
		}
		return diag.Errorf("target branch must exist")
	}
	repo := d.Get("repository_id").(string)
	before := map[string]map[string]interface{}{}
	after := map[string]map[string]interface{}{}
	var paths []string
	for _, v := range prior {
		f := v.(map[string]interface{})
		p := f["path"].(string)
		before[p] = f
		paths = append(paths, p)
	}
	for _, v := range next {
		f := v.(map[string]interface{})
		p := f["path"].(string)
		after[p] = f
		if _, known := before[p]; !known {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	var changes []interface{}
	for _, p := range paths {
		raw, exists, err := snapshotFile(ctx, api, repo, ref.ObjectId, p)
		if err != nil {
			return diag.FromErr(err)
		}
		previous, owned := before[p]
		f, wanted := after[p]
		if !exists && !wanted {
			continue
		}
		if exists && !owned {
			return diag.Errorf("file %q already exists, import it before managing it", p)
		}
		if exists != owned || owned && !matchesFile(raw, previous) {
			return diag.Errorf("file %q changed since planning, refresh and re-plan", p)
		}
		if wanted && exists && matchesFile(raw, f) {
			continue
		}
		change := git.GitChange{Item: git.GitItem{Path: converter.String(p)}, ChangeType: &git.VersionControlChangeTypeValues.Delete}
		if wanted {
			change.ChangeType = &git.VersionControlChangeTypeValues.Add
			if exists {
				change.ChangeType = &git.VersionControlChangeTypeValues.Edit
			}
			kind := git.ItemContentTypeValues.RawText
			if f["content_encoding"] == "base64" {
				kind = git.ItemContentTypeValues.Base64Encoded
			}
			change.NewContent = &git.ItemContent{Content: converter.String(f["content"].(string)), ContentType: &kind}
		}
		changes = append(changes, change)
	}
	if len(changes) > 0 {
		key := "commit_message"
		if next == nil {
			key = "delete_commit_message"
		}
		_, err = api.CreatePush(ctx, git.CreatePushArgs{RepositoryId: &repo, Push: &git.GitPush{
			RefUpdates: &[]git.GitRefUpdate{{Name: ref.Name, OldObjectId: ref.ObjectId}},
			Commits:    &[]git.GitCommitRef{{Comment: converter.String(d.Get(key).(string)), Changes: &changes}},
		}})
		if err != nil {
			return diag.Errorf("atomic Git push failed, refresh and re-plan if the branch moved: %s", err)
		}
	}
	if next != nil {
		d.SetId(repo + "/" + shortBranchName(*ref.Name))
	}
	return nil
}
