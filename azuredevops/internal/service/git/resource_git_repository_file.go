package git

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/git"
)

func ResourceGitRepositoryFile() *schema.Resource {
	return &schema.Resource{
		Create: resourceGitRepositoryFileCreate,
		Read:   resourceGitRepositoryFileRead,
		Update: resourceGitRepositoryFileUpdate,
		Delete: resourceGitRepositoryFileDelete,
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(10 * time.Minute),
			Read:   schema.DefaultTimeout(5 * time.Minute),
			Update: schema.DefaultTimeout(10 * time.Minute),
			Delete: schema.DefaultTimeout(10 * time.Minute),
		},
		CustomizeDiff: func(_ context.Context, d *schema.ResourceDiff, _ interface{}) error {
			if d.NewValueKnown("content") && d.NewValueKnown("content_encoding") {
				return validateFileEncoding(d.Get("content_encoding").(string), d.Get("content").(string))
			}
			return nil
		},
		Importer: &schema.ResourceImporter{
			State: func(d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
				id, binary := strings.CutPrefix(d.Id(), "base64:")
				encoding := "text"
				if binary {
					encoding = "base64"
				}
				parts := strings.Split(id, ":")
				branch := "refs/heads/master"

				if len(parts) > 2 {
					return nil, fmt.Errorf("Invalid ID specified. Supplied ID must be written as <repository>/<file path> (when branch is \"master\") or <repository>/<file path>:<branch>")
				}

				if len(parts) == 2 {
					branch = parts[1]
				}

				clients := m.(*client.AggregatedClient)
				repoID, file := splitRepoFilePath(parts[0])
				if err := checkRepositoryFileExists(clients, repoID, file, branch); err != nil {
					return nil, fmt.Errorf("Repository not found, repository ID: %s, branch: %s, file: %s. Error:  %+v", repoID, branch, file, err)
				}

				d.SetId(fmt.Sprintf("%s/%s", repoID, file))
				d.Set("branch", branch)
				d.Set("content_encoding", encoding)
				d.Set("overwrite_on_create", false)

				return []*schema.ResourceData{d}, nil
			},
		},

		Schema: map[string]*schema.Schema{
			"repository_id": {
				Type:         schema.TypeString,
				Required:     true,
				ForceNew:     true,
				Description:  "The repository ID",
				ValidateFunc: validation.IsUUID,
			},
			"file": {
				Type:        schema.TypeString,
				Required:    true,
				ForceNew:    true,
				Description: "The file path to manage",
			},
			"content_encoding": {
				Type: schema.TypeString, Optional: true, Default: "text",
				ValidateFunc: validation.StringInSlice([]string{"text", "base64"}, false),
				Description:  "Interpret content as plain text or standard padded base64.",
			},
			"content": {
				Type:        schema.TypeString,
				Required:    true,
				Description: "The file's content",
			},
			"branch": {
				Type:        schema.TypeString,
				Optional:    true,
				ForceNew:    true,
				Description: "The branch name, defaults to \"refs/heads/master\"",
				Default:     "refs/heads/master",
			},
			"delete_commit_message": {
				Type: schema.TypeString, Optional: true, ValidateFunc: validation.StringIsNotWhiteSpace,
				Description: "Commit message used only when deleting this file.",
			},
			"commit_message": {
				Type:        schema.TypeString,
				Optional:    true,
				Computed:    true,
				Description: "The commit message when creating or updating the file",
			},
			"committer_name": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringIsNotEmpty,
			},
			"committer_email": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringIsNotEmpty,
			},
			"author_name": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringIsNotEmpty,
			},
			"author_email": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.StringIsNotEmpty,
			},
			"overwrite_on_create": {
				Type:        schema.TypeBool,
				Optional:    true,
				Description: "Enable overwriting existing files, defaults to \"false\"",
				Default:     false,
			},
		},
	}
}

func validateFileEncoding(encoding, content string) error {
	switch encoding {
	case "text":
		return nil
	case "base64":
		if _, err := base64.StdEncoding.Strict().DecodeString(content); err != nil || strings.ContainsAny(content, "\r\n") {
			return fmt.Errorf("content must use canonical standard base64 with padding and no line breaks")
		}
		return nil
	default:
		return fmt.Errorf("unsupported content_encoding")
	}
}

func resourceGitRepositoryFileCreate(d *schema.ResourceData, m interface{}) error {
	if err := validateFileEncoding(d.Get("content_encoding").(string), d.Get("content").(string)); err != nil {
		return err
	}
	ctx := context.Background()
	clients := m.(*client.AggregatedClient)

	repoId := d.Get("repository_id").(string)
	file := d.Get("file").(string)
	branch := d.Get("branch").(string)
	overwriteOnCreate := d.Get("overwrite_on_create").(bool)

	// Resolve the file and the push base at the same commit. A competing push
	// can change both the branch tip and whether this path already exists.
	err := retry.RetryContext(ctx, d.Timeout(schema.TimeoutCreate), func() *retry.RetryError {
		ref, err := checkRepositoryBranchExists(clients, repoId, branch)
		if err != nil {
			return retry.NonRetryableError(err)
		}
		if ref == nil || ref.ObjectId == nil || *ref.ObjectId == "" {
			return retry.NonRetryableError(fmt.Errorf("Creating Git file. Branch not found. Name: %s.", branch))
		}

		objectID := *ref.ObjectId
		repoItem, err := clients.GitReposClient.GetItem(ctx, git.GetItemArgs{
			RepositoryId: &repoId,
			Path:         &file,
			VersionDescriptor: &git.GitVersionDescriptor{
				Version:     &objectID,
				VersionType: &git.GitVersionTypeValues.Commit,
			},
		})
		var changeType git.VersionControlChangeType
		switch {
		case utils.ResponseWasNotFound(err):
			changeType = git.VersionControlChangeTypeValues.Add
		case err != nil:
			return retry.NonRetryableError(fmt.Errorf("checking repository file: %w", err))
		case repoItem == nil:
			return retry.NonRetryableError(fmt.Errorf("empty repository item response for %q", file))
		case !overwriteOnCreate:
			return retry.NonRetryableError(fmt.Errorf("Refusing to overwrite existing file. Configure `overwrite_on_create` to `true` to override."))
		default:
			changeType = git.VersionControlChangeTypeValues.Edit
		}
		args := gitRepositoryPushArgs(d, objectID, changeType)
		if (*args.Push.Commits)[0].Comment == nil {
			m := fmt.Sprintf("Add %s", file)
			(*args.Push.Commits)[0].Comment = &m
		}

		_, err = clients.GitReposClient.CreatePush(ctx, *args)
		if err != nil {
			if utils.ResponseContainsStatusMessage(err, "has already been updated by another client") {
				return retry.RetryableError(err)
			}
			return retry.NonRetryableError(err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("Create repository file failed, repositoryID: %s, branch: %s, file: %s. Error:  %+v", repoId, branch, file, err)
	}

	d.SetId(fmt.Sprintf("%s/%s", repoId, file))
	return resourceGitRepositoryFileRead(d, m)
}

func resourceGitRepositoryFileRead(d *schema.ResourceData, m interface{}) error {
	ctx := context.Background()
	clients := m.(*client.AggregatedClient)

	repoId, file := splitRepoFilePath(d.Id())
	branch := d.Get("branch").(string)

	_, err := clients.GitReposClient.GetRepository(ctx, git.GetRepositoryArgs{
		RepositoryId: &repoId,
	})
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			d.SetId("")
			return nil
		}
		return fmt.Errorf("Get Git file. Repository not found, repositoryID: %s. Error:  %+v", repoId, err)
	}

	ref, err := checkRepositoryBranchExists(clients, repoId, branch)
	if err != nil {
		return fmt.Errorf("Get Git file. Failed to get repository branch. Repository ID: %s. Branch Name: %s. Error:  %+v", repoId, branch, err)
	}

	if ref == nil {
		d.SetId("")
		return nil
	}

	binary := d.Get("content_encoding").(string) == "base64"
	repoItem, err := clients.GitReposClient.GetItem(ctx, git.GetItemArgs{
		RepositoryId:   &repoId,
		Path:           &file,
		IncludeContent: converter.Bool(!binary),
		VersionDescriptor: &git.GitVersionDescriptor{
			Version:     converter.String(shortBranchName(branch)),
			VersionType: &git.GitVersionTypeValues.Branch,
		},
	})
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			d.SetId("")
			return nil
		}
		return fmt.Errorf("Query repository item failed, repositoryID: %s, branch: %s, file: %s . Error:  %+v", repoId, branch, file, err)
	}

	commit, err := getRepositoryFileCommit(clients, repoId, file, repoItem)
	if err != nil {
		return fmt.Errorf("reading commit for file %q in repository %s on branch %q: %w", file, repoId, branch, err)
	}

	if binary {
		// Resolve bytes at the metadata commit, even if the branch advanced.
		stream, err := clients.GitReposClient.GetItemContent(ctx, git.GetItemContentArgs{
			RepositoryId: &repoId, Path: &file,
			VersionDescriptor: &git.GitVersionDescriptor{Version: repoItem.CommitId, VersionType: &git.GitVersionTypeValues.Commit},
		})
		if err != nil {
			return fmt.Errorf("reading binary repository file %q: %w", file, err)
		}
		if stream == nil {
			return fmt.Errorf("missing binary content stream for %q", file)
		}
		defer stream.Close()
		data, err := io.ReadAll(stream)
		if err != nil {
			return fmt.Errorf("reading binary repository file %q: %w", file, err)
		}
		d.Set("content", base64.StdEncoding.EncodeToString(data))
	} else {
		d.Set("content", repoItem.Content)
		d.Set("content_encoding", "text")
	}
	d.Set("repository_id", repoId)
	d.Set("file", file)

	if commit.Committer != nil {
		if commit.Committer.Name != nil {
			d.Set("committer_name", *commit.Committer.Name)
		}

		if commit.Committer.Email != nil {
			d.Set("committer_email", *commit.Committer.Email)
		}
	}

	if commit.Author != nil {
		if commit.Author.Name != nil {
			d.Set("author_name", *commit.Author.Name)
		}

		if commit.Author.Email != nil {
			d.Set("author_email", *commit.Author.Email)
		}
	}

	d.Set("commit_message", commit.Comment)

	return nil
}

func resourceGitRepositoryFileUpdate(d *schema.ResourceData, m interface{}) error {
	if d.HasChange("delete_commit_message") && !d.HasChanges("content", "content_encoding", "commit_message", "committer_name", "committer_email", "author_name", "author_email") {
		return nil
	}
	if err := validateFileEncoding(d.Get("content_encoding").(string), d.Get("content").(string)); err != nil {
		return err
	}
	clients := m.(*client.AggregatedClient)
	ctx := context.Background()

	repoId := d.Get("repository_id").(string)
	file := d.Get("file").(string)
	branch := d.Get("branch").(string)

	_, err := checkRepositoryBranchExists(clients, repoId, branch)
	if err != nil {
		return fmt.Errorf("Updating Git file. Failed to get repository branch. Repository ID: %s. Branch Name: %s. Error:  %+v", repoId, branch, err)
	}

	// Need to retry creating the file as multiple updates could happen at the same time
	err = retry.RetryContext(clients.Ctx, d.Timeout(schema.TimeoutUpdate), func() *retry.RetryError {
		objectID, err := getLastCommitId(clients, repoId, branch)
		if err != nil {
			return retry.NonRetryableError(err)
		}
		args := gitRepositoryPushArgs(d, objectID, git.VersionControlChangeTypeValues.Edit)
		commits := *args.Push.Commits
		if commits[0].Comment == nil || *commits[0].Comment == fmt.Sprintf("Add %s", file) {
			commits[0].Comment = converter.String(fmt.Sprintf("Update %s", file))
		}

		_, err = clients.GitReposClient.CreatePush(ctx, *args)
		if err != nil {
			if utils.ResponseContainsStatusMessage(err, "has already been updated by another client") {
				return retry.RetryableError(err)
			}
			return retry.NonRetryableError(err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("Update repository file failed, repositoryID: %s, branch: %s, file: %s . Error:  %+v", repoId, branch, file, err)
	}

	return resourceGitRepositoryFileRead(d, m)
}

func resourceGitRepositoryFileDelete(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	ctx := context.Background()

	repoId := d.Get("repository_id").(string)
	file := d.Get("file").(string)
	branch := d.Get("branch").(string)
	message, configured := d.GetOk("delete_commit_message")
	deleteMessage := fmt.Sprintf("Delete %s", file)
	if configured {
		deleteMessage = message.(string)
	}

	err := retry.RetryContext(clients.Ctx, d.Timeout(schema.TimeoutCreate), func() *retry.RetryError {
		objectID, err := getLastCommitId(clients, repoId, branch)
		if err != nil {
			return retry.NonRetryableError(err)
		}

		change := &git.GitChange{
			ChangeType: &git.VersionControlChangeTypeValues.Delete,
			Item: git.GitItem{
				Path: &file,
			},
		}
		_, err = clients.GitReposClient.CreatePush(ctx, git.CreatePushArgs{
			RepositoryId: &repoId,
			Push: &git.GitPush{
				RefUpdates: &[]git.GitRefUpdate{
					{
						Name:        &branch,
						OldObjectId: &objectID,
					},
				},
				Commits: &[]git.GitCommitRef{
					{
						Author: &git.GitUserDate{
							Name:  converter.String(d.Get("author_name").(string)),
							Email: converter.String(d.Get("author_email").(string)),
						},
						Comment: &deleteMessage,
						Changes: &[]interface{}{change},
					},
				},
			},
		})
		if err != nil {
			if utils.ResponseContainsStatusMessage(err, "has already been updated by another client") {
				return retry.RetryableError(err)
			}
			return retry.NonRetryableError(err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("Failed to destroy the repository file, repository ID: %s, branch: %s. file %s. Error %+v ", repoId, branch, file, err)
	}
	return nil
}

func checkRepositoryBranchExists(c *client.AggregatedClient, repoId, branch string) (*git.GitRef, error) {
	ctx := context.Background()
	branchName := shortBranchName(branch)
	resp, err := c.GitReposClient.GetRefs(ctx, git.GetRefsArgs{
		RepositoryId: &repoId,
		Filter:       converter.String("heads/" + branchName),
	})
	if err != nil {
		return nil, fmt.Errorf("Failed to get  the repository branch: %s. Error: %+v", branch, err)
	}
	if resp != nil {
		for _, ref := range resp.Value {
			if strings.EqualFold(branchName, shortBranchName(*ref.Name)) {
				return &ref, nil
			}
		}
	}
	return nil, nil
}

// checkRepositoryFileExists tests if a file exists in a repository.
func checkRepositoryFileExists(c *client.AggregatedClient, repoId, file, branch string) error {
	ctx := context.Background()
	_, err := c.GitReposClient.GetItem(ctx, git.GetItemArgs{
		RepositoryId: &repoId,
		Path:         &file,
		VersionDescriptor: &git.GitVersionDescriptor{
			Version: converter.String(shortBranchName(branch)),
		},
	})
	if err != nil {
		return err
	}
	return nil
}

// GitItem.CommitId is the snapshot at which the item was fetched. Query that
// exact history for the most recent change to this path, even if the ref moves.
func getRepositoryFileCommit(c *client.AggregatedClient, repoID, file string, item *git.GitItem) (*git.GitCommitRef, error) {
	if item == nil || item.CommitId == nil || *item.CommitId == "" {
		return nil, fmt.Errorf("missing repository item commit ID")
	}
	history, err := c.GitReposClient.GetCommits(c.Ctx, git.GetCommitsArgs{
		RepositoryId: &repoID,
		Top:          converter.Int(1),
		SearchCriteria: &git.GitQueryCommitsCriteria{
			ItemPath: converter.String("/" + strings.TrimLeft(file, "/")),
			ItemVersion: &git.GitVersionDescriptor{
				Version:     item.CommitId,
				VersionType: &git.GitVersionTypeValues.Commit,
			},
		},
	})
	if err != nil {
		return nil, err
	}
	if history == nil || len(*history) == 0 {
		return nil, fmt.Errorf("no commit for path %q at %s", file, *item.CommitId)
	}
	commit := (*history)[0]
	if commit.CommitId == nil || *commit.CommitId == "" {
		return nil, fmt.Errorf("missing commit ID in file history")
	}
	if converter.ToBool(commit.CommentTruncated, false) {
		full, err := c.GitReposClient.GetCommit(c.Ctx, git.GetCommitArgs{
			RepositoryId: &repoID,
			CommitId:     commit.CommitId,
		})
		if err != nil {
			return nil, err
		}
		if full == nil || full.Comment == nil {
			return nil, fmt.Errorf("missing full message for commit %s", *commit.CommitId)
		}
		commit.Comment = full.Comment
	}
	return &commit, nil
}

// getLastCommitId returns the last commit ID in the given branch and repository.
func getLastCommitId(c *client.AggregatedClient, repoId, branch string) (string, error) {
	ctx := context.Background()
	commits, err := c.GitReposClient.GetCommits(ctx, git.GetCommitsArgs{
		RepositoryId: &repoId,
		Top:          converter.Int(1),
		SearchCriteria: &git.GitQueryCommitsCriteria{
			ItemVersion: &git.GitVersionDescriptor{
				Version: converter.String(shortBranchName(branch)),
			},
		},
	})
	if err != nil {
		return "", err
	}
	if commits == nil || len(*commits) == 0 || (*commits)[0].CommitId == nil || *(*commits)[0].CommitId == "" {
		return "", fmt.Errorf("missing branch tip for %s", branch)
	}
	return *(*commits)[0].CommitId, nil
}

// gitRepositoryPushArgs returns args used to commit and push changes.
func gitRepositoryPushArgs(d *schema.ResourceData, objectID string, changeType git.VersionControlChangeType) *git.CreatePushArgs {
	var message *string
	if commitMessage, hasCommitMessage := d.GetOk("commit_message"); hasCommitMessage {
		cm := commitMessage.(string)
		message = &cm
	}

	repo := d.Get("repository_id").(string)
	content := d.Get("content").(string)
	file := d.Get("file").(string)
	branch := d.Get("branch").(string)

	contentType := git.ItemContentTypeValues.RawText
	if d.Get("content_encoding").(string) == "base64" {
		contentType = git.ItemContentTypeValues.Base64Encoded
	}
	change := git.GitChange{
		ChangeType: &changeType,
		Item: git.GitItem{
			Path: &file,
		},
		NewContent: &git.ItemContent{
			Content:     &content,
			ContentType: &contentType,
		},
	}
	args := &git.CreatePushArgs{
		RepositoryId: &repo,
		Push: &git.GitPush{
			RefUpdates: &[]git.GitRefUpdate{
				{
					Name:        &branch,
					OldObjectId: &objectID,
				},
			},
			Commits: &[]git.GitCommitRef{
				{
					Author: &git.GitUserDate{
						Name:  converter.String(d.Get("author_name").(string)),
						Email: converter.String(d.Get("author_email").(string)),
					},
					Committer: &git.GitUserDate{
						Name:  converter.String(d.Get("committer_name").(string)),
						Email: converter.String(d.Get("committer_email").(string)),
					},
					Comment: message,
					Changes: &[]interface{}{change},
				},
			},
		},
	}
	return args
}

// shortBranchName removes the branch prefix which some API endpoints require.
func shortBranchName(branch string) string {
	return strings.TrimPrefix(branch, "refs/heads/")
}

// splitRepoFilePath splits the resource ID into separate repository id and file path components.
func splitRepoFilePath(path string) (string, string) {
	parts := strings.Split(path, "/")
	return parts[0], strings.Join(parts[1:], "/")
}
