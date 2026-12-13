package release

import (
	"context"
	"fmt"
	"strings"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/validate"
	"github.com/google/uuid"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/release"
)

func ResourceReleaseFolder() *schema.Resource {
	return &schema.Resource{
		CreateContext: saveFolder,
		ReadContext:   readFolder,
		UpdateContext: saveFolder,
		DeleteContext: deleteFolder,
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
			if d.Id() != "" && d.HasChange("path") && d.NewValueKnown("path") {
				before, after := d.GetChange("path")
				return checkRename(normalizePath(before.(string)), normalizePath(after.(string)))
			}
			return nil
		},
		Importer: &schema.ResourceImporter{StateContext: schema.ImportStatePassthroughContext},
		Schema: map[string]*schema.Schema{
			"project_id": {Type: schema.TypeString, Required: true, ForceNew: true, ValidateFunc: validation.IsUUID},
			"path": {
				Type: schema.TypeString, Required: true,
				StateFunc: func(v interface{}) string { return normalizePath(v.(string)) },
				ValidateFunc: func(v interface{}, key string) ([]string, []error) {
					if err := checkPath(normalizePath(v.(string))); err != nil {
						return nil, []error{err}
					}
					return nil, nil
				},
			},
			"description":     {Type: schema.TypeString, Optional: true, Default: ""},
			"delete_if_empty": {Type: schema.TypeBool, Optional: true, Default: false},
		},
	}
}

func normalizePath(path string) string {
	return `\` + strings.Join(strings.FieldsFunc(path, func(c rune) bool { return c == '/' || c == '\\' }), `\`)
}

func checkPath(path string) error {
	if _, errs := validate.Path(path, "path"); len(errs) > 0 {
		return errs[0]
	}
	for _, part := range strings.Split(strings.TrimPrefix(path, `\`), `\`) {
		if part == "" || part == "." || part == ".." || strings.TrimSpace(part) != part || strings.ContainsAny(part, "\r\n\t#") {
			return fmt.Errorf("release folder must be a non-root path without relative or blank components")
		}
	}
	return nil
}

// UpdateFolder accepts a rename within the existing parent. The hosted
// API rejected moves even when both parents were present. Never emulate
// a move with a recursive delete and create.
func checkRename(before, after string) error {
	parent := func(path string) string { return path[:strings.LastIndex(path, `\`)] }
	if !strings.EqualFold(parent(before), parent(after)) {
		return fmt.Errorf("release folders can only be renamed within their existing parent")
	}
	return nil
}

func folderID(project, path string) string { return project + strings.ReplaceAll(path, `\`, "/") }

func splitFolderID(id string) (string, string, error) {
	project, raw, _ := strings.Cut(id, "/")
	if uuid.Validate(project) != nil || project == uuid.Nil.String() {
		return "", "", fmt.Errorf("expected project_id/folder/path")
	}
	path := normalizePath(raw)
	return project, path, checkPath(path)
}

// The service can return an entire subtree. Use full paths and component
// boundaries throughout, including the checks before moving or deleting.
type folderIndex map[string]release.Folder

func listFolders(ctx context.Context, api release.Client, project string) (folderIndex, error) {
	folders, err := api.GetFolders(ctx, release.GetFoldersArgs{Project: &project})
	if err != nil {
		return nil, err
	}
	if folders == nil {
		return nil, fmt.Errorf("missing release folder listing")
	}
	index := folderIndex{}
	for _, folder := range *folders {
		if folder.Path == nil || *folder.Path == "" {
			return nil, fmt.Errorf("incomplete release folder listing")
		}
		key := strings.ToLower(normalizePath(*folder.Path))
		if _, ok := index[key]; ok {
			return nil, fmt.Errorf("ambiguous release folder path")
		}
		index[key] = folder
	}
	return index, nil
}

func (index folderIndex) requireEmpty(ctx context.Context, api release.Client, project, path string) error {
	if err := checkPath(path); err != nil {
		return err
	}
	for p := range index {
		if strings.HasPrefix(p, strings.ToLower(path)+`\`) {
			return fmt.Errorf("release folder contains subfolders")
		}
	}
	// DeleteFolder recursively deletes definitions. Even an incomplete page
	// must block the operation. Only one match is needed to refuse it.
	defs, err := api.GetReleaseDefinitions(ctx, release.GetReleaseDefinitionsArgs{Project: &project, Path: &path, Top: converter.Int(1)})
	if err != nil {
		return err
	}
	if defs == nil || defs.ContinuationToken != "" || len(defs.Value) > 0 {
		return fmt.Errorf("cannot verify that the release folder is empty of definitions")
	}
	return nil
}

func readFolder(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	project, path, err := splitFolderID(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	index, err := listFolders(ctx, m.(*client.AggregatedClient).ReleaseClient, project)
	if utils.ResponseWasNotFound(err) {
		d.SetId("")
		return nil
	}
	if err != nil {
		return diag.FromErr(err)
	}
	entry, ok := index[strings.ToLower(path)]
	if !ok {
		d.SetId("")
		return nil
	}
	path = normalizePath(*entry.Path)
	d.SetId(folderID(project, path))
	d.Set("project_id", project)
	d.Set("path", path)
	d.Set("description", converter.ToString(entry.Description, ""))
	if !d.Get("delete_if_empty").(bool) {
		d.Set("delete_if_empty", false)
	}
	return nil
}

func saveFolder(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	api := m.(*client.AggregatedClient).ReleaseClient
	project := d.Get("project_id").(string)
	next := normalizePath(d.Get("path").(string))
	if err := checkPath(next); err != nil {
		return diag.FromErr(err)
	}
	index, err := listFolders(ctx, api, project)
	if err != nil {
		return diag.FromErr(err)
	}
	key := strings.ToLower(next)
	if parent := key[:strings.LastIndex(key, `\`)]; parent != "" {
		if _, ok := index[parent]; !ok {
			return diag.Errorf("parent release folder must already exist")
		}
	}
	request := &release.Folder{Path: &next, Description: converter.String(d.Get("description").(string))}
	_, exists := index[key]
	if d.Id() == "" {
		if exists {
			return diag.Errorf("release folder already exists, import it first")
		}
		_, err = api.CreateFolder(ctx, release.CreateFolderArgs{Project: &project, Folder: request})
	} else {
		p, previous, e := splitFolderID(d.Id())
		if e != nil || p != project {
			return diag.Errorf("invalid release folder identity")
		}
		if _, ok := index[strings.ToLower(previous)]; !ok {
			return diag.Errorf("release folder disappeared before update")
		}
		if previous != next {
			if exists && !strings.EqualFold(previous, next) {
				return diag.Errorf("destination release folder already exists")
			}
			if err := checkRename(previous, next); err != nil {
				return diag.FromErr(err)
			}
			if e := index.requireEmpty(ctx, api, project, previous); e != nil {
				return diag.FromErr(e)
			}
		} else if !d.HasChange("description") {
			return readFolder(ctx, d, m)
		}
		_, err = api.UpdateFolder(ctx, release.UpdateFolderArgs{Project: &project, Path: &previous, Folder: request})
	}
	if err != nil {
		return diag.FromErr(err)
	}
	d.SetId(folderID(project, next))
	diags := readFolder(ctx, d, m)
	if !diags.HasError() && d.Id() == "" {
		return diag.Errorf("release folder missing after write")
	}
	return diags
}

func deleteFolder(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	project, path, err := splitFolderID(d.Id())
	if err != nil {
		return diag.FromErr(err)
	}
	if !d.Get("delete_if_empty").(bool) {
		return nil
	}
	if d.Get("project_id") != project || !strings.EqualFold(normalizePath(d.Get("path").(string)), path) {
		return diag.Errorf("release folder identity changed")
	}
	api := m.(*client.AggregatedClient).ReleaseClient
	index, err := listFolders(ctx, api, project)
	if utils.ResponseWasNotFound(err) {
		return nil
	}
	if err != nil {
		return diag.FromErr(err)
	}
	if _, ok := index[strings.ToLower(path)]; !ok {
		return nil
	}
	if err := index.requireEmpty(ctx, api, project, path); err != nil {
		return diag.FromErr(err)
	}
	err = api.DeleteFolder(ctx, release.DeleteFolderArgs{Project: &project, Path: &path})
	if err != nil && !utils.ResponseWasNotFound(err) {
		return diag.FromErr(err)
	}
	return nil
}
