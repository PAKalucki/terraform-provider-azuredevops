package git

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/converter"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/suppress"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/tfhelper"
	"github.com/google/uuid"
	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/retry"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/core"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/git"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7/serviceendpoint"
)

// RepoInitType strategy for initializing the repo
type RepoInitType string

type repoInitTypeValuesType struct {
	Uninitialized RepoInitType
	Clean         RepoInitType
	Fork          RepoInitType
	Import        RepoInitType
}

// RepoInitTypeValues enum of strategy for initializing the repo
var RepoInitTypeValues = repoInitTypeValuesType{
	Uninitialized: "Uninitialized",
	Clean:         "Clean",
	Fork:          "Fork",
	Import:        "Import",
}

// A helper type that is used for transient info only used during repo creation
type repoInitializationMeta struct {
	initType            string
	sourceType          string
	sourceURL           string
	serviceConnectionID string
	userName            string
	password            string
}

// ResourceGitRepository schema and implementation for git repo resource
func ResourceGitRepository() *schema.Resource {
	return &schema.Resource{
		Create: resourceGitRepositoryCreate,
		Read:   resourceGitRepositoryRead,
		Update: resourceGitRepositoryUpdate,
		Delete: resourceGitRepositoryDelete,
		Timeouts: &schema.ResourceTimeout{
			Create: schema.DefaultTimeout(10 * time.Minute),
			Read:   schema.DefaultTimeout(5 * time.Minute),
			Update: schema.DefaultTimeout(10 * time.Minute),
			Delete: schema.DefaultTimeout(10 * time.Minute),
		},
		Importer: tfhelper.ImportProjectQualifiedResource(),
		Schema: map[string]*schema.Schema{
			"project_id": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true, // repositories cannot be moved
				ValidateFunc:     validation.NoZeroValues,
				DiffSuppressFunc: suppress.CaseDifference,
			},
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ValidateFunc:     validation.NoZeroValues,
				DiffSuppressFunc: suppress.CaseDifference,
			},
			"initialization": {
				Type:     schema.TypeList,
				Required: true,
				MaxItems: 1,
				MinItems: 1,
				Elem: &schema.Resource{
					Schema: map[string]*schema.Schema{
						"init_type": {
							Type:     schema.TypeString,
							Required: true,
							ValidateFunc: validation.StringInSlice([]string{
								string(RepoInitTypeValues.Clean),
								string(RepoInitTypeValues.Fork),
								string(RepoInitTypeValues.Import),
								string(RepoInitTypeValues.Uninitialized),
							}, false),
						},
						"source_type": {
							Type:         schema.TypeString,
							Optional:     true,
							ValidateFunc: validation.StringInSlice([]string{"Git"}, false),
							RequiredWith: []string{"initialization.0.source_url"},
						},
						"source_url": {
							Type:         schema.TypeString,
							Optional:     true,
							Default:      "",
							RequiredWith: []string{"initialization.0.source_type"},
							ValidateFunc: validation.IsURLWithHTTPorHTTPS,
						},
						"service_connection_id": {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								"initialization.0.source_url",
								"initialization.0.source_type",
							},
							ConflictsWith: []string{
								"initialization.0.username",
								"initialization.0.password",
							},
							Default: "",
						},

						"username": {
							Type:     schema.TypeString,
							Optional: true,
							RequiredWith: []string{
								"initialization.0.source_url",
								"initialization.0.source_type",
							},
							ConflictsWith: []string{
								"initialization.0.service_connection_id",
							},
							Default: "",
						},

						"password": {
							Type:      schema.TypeString,
							Optional:  true,
							WriteOnly: true,
							Sensitive: true,
							RequiredWith: []string{
								"initialization.0.source_url",
								"initialization.0.source_type",
							},
							ConflictsWith: []string{
								"initialization.0.service_connection_id",
							},
						},
					},
				},
			},
			"parent_repository_id": {
				Type:             schema.TypeString,
				Optional:         true,
				ValidateFunc:     validation.IsUUID,
				DiffSuppressFunc: suppress.CaseDifference,
			},
			"default_branch": {
				Type:         schema.TypeString,
				Optional:     true,
				Computed:     true,
				ValidateFunc: validation.NoZeroValues,
			},
			"disable_on_destroy": {
				Type:        schema.TypeBool,
				Optional:    true,
				Default:     false,
				Description: "Disable and retain the repository when removing it from Terraform.",
			},
			"disabled": {
				Type:     schema.TypeBool,
				Optional: true,
				Default:  false,
			},
			"is_fork": {
				Type:     schema.TypeBool,
				Computed: true,
			},
			"remote_url": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"size": {
				Type:     schema.TypeInt,
				Computed: true,
			},
			"ssh_url": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"url": {
				Type:     schema.TypeString,
				Computed: true,
			},
			"web_url": {
				Type:     schema.TypeString,
				Computed: true,
			},
		},
		CustomizeDiff: func(ctx context.Context, d *schema.ResourceDiff, meta interface{}) error {
			initType, configured := d.GetOk("initialization.0.init_type")
			if configured && d.NewValueKnown("initialization.0.init_type") && d.NewValueKnown("parent_repository_id") {
				if _, err := repositoryInitType(initType.(string), d.Get("parent_repository_id").(string)); err != nil {
					return err
				}
			}
			initDataOld, initDataNew := d.GetChange("initialization")
			if len(initDataOld.([]interface{})) != 0 {
				initOldConfig := initDataOld.([]interface{})[0].(map[string]interface{})
				initOld := &repoInitializationMeta{
					initType:            initOldConfig["init_type"].(string),
					sourceType:          initOldConfig["source_type"].(string),
					sourceURL:           initOldConfig["source_url"].(string),
					serviceConnectionID: initOldConfig["service_connection_id"].(string),
				}

				initONewConfig := initDataNew.([]interface{})[0].(map[string]interface{})
				initNew := &repoInitializationMeta{
					initType:            initONewConfig["init_type"].(string),
					sourceType:          initONewConfig["source_type"].(string),
					sourceURL:           initONewConfig["source_url"].(string),
					serviceConnectionID: initONewConfig["service_connection_id"].(string),
				}

				if !strings.EqualFold(initOld.initType, string(RepoInitTypeValues.Uninitialized)) {
					if !strings.EqualFold(initOld.initType, initNew.initType) {
						d.ForceNew("initialization.0.init_type")
					}

					if !strings.EqualFold(initOld.sourceType, initNew.sourceType) {
						d.ForceNew("initialization.0.source_type")
					}
					if !strings.EqualFold(initOld.sourceURL, initNew.sourceURL) {
						d.ForceNew("initialization.0.source_url")
					}
				}
			}

			return nil
		},
	}
}

// Older configurations used Uninitialized with a parent to request a fork.
// Resolve this for creation without rewriting the configured value in state.
func repositoryInitType(initType, parentID string) (string, error) {
	if parentID == "" {
		if initType == string(RepoInitTypeValues.Fork) {
			return "", fmt.Errorf("parent_repository_id is required when initialization.init_type is Fork")
		}
		return initType, nil
	}
	switch RepoInitType(initType) {
	case RepoInitTypeValues.Fork, RepoInitTypeValues.Uninitialized:
		return string(RepoInitTypeValues.Fork), nil
	default:
		return "", fmt.Errorf("parent_repository_id cannot be used with initialization.init_type %q", initType)
	}
}

func resourceGitRepositoryCreate(d *schema.ResourceData, m interface{}) error {
	clients := m.(*client.AggregatedClient)
	repo, initialization, projectID, err := expandGitRepository(d)
	if err != nil {
		return fmt.Errorf("failed expanding repository resource data (ProjectID:  %s, Repository: %s) Error: %+v",
			d.Get("project_id").(string), d.Get("name").(string), err)
	}

	if initialization == nil {
		return fmt.Errorf("initialization is required to create a repository")
	}
	parentID := d.Get("parent_repository_id").(string)
	initialization.initType, err = repositoryInitType(initialization.initType, parentID)
	if err != nil {
		return err
	}
	if _, ok := d.GetOk("default_branch"); ok && initialization.initType == string(RepoInitTypeValues.Uninitialized) {
		return fmt.Errorf("default_branch cannot be set on an uninitialized repository without a parent")
	}

	args := git.CreateRepositoryArgs{
		GitRepositoryToCreate: &git.GitRepositoryCreateOptions{
			Name: repo.Name,
			Project: &core.TeamProjectReference{
				Id: projectID,
			},
		},
	}

	if initialization.initType == string(RepoInitTypeValues.Fork) {
		parent, err := gitRepositoryRead(clients, parentID, "", "")
		if err != nil {
			return fmt.Errorf("looking up parent repository %q: %w", parentID, err)
		}
		if parent == nil || parent.Id == nil || !strings.EqualFold(parent.Id.String(), parentID) || parent.Project == nil || parent.Project.Id == nil {
			return fmt.Errorf("could not resolve parent repository %q and its project", parentID)
		}
		args.GitRepositoryToCreate.ParentRepository = &git.GitRepositoryRef{
			Id:      parent.Id,
			Name:    parent.Name,
			Project: parent.Project,
		}
	}

	createdRepo, err := clients.GitReposClient.CreateRepository(clients.Ctx, args)
	if err != nil {
		return fmt.Errorf("Creating repository in Azure DevOps: %+v", err)
	}
	if createdRepo == nil || createdRepo.Id == nil {
		return fmt.Errorf("creating repository in Azure DevOps returned no repository ID")
	}

	d.SetId(createdRepo.Id.String())

	if repo.DefaultBranch != nil && *repo.DefaultBranch != "" {
		createdRepo.DefaultBranch = repo.DefaultBranch
	}
	if err = initializeRepository(clients, initialization, createdRepo, projectID.String()); err != nil {
		return err
	}

	if !strings.EqualFold(initialization.initType, string(RepoInitTypeValues.Uninitialized)) {
		err = waitForBranch(clients, repo.Name, projectID, d.Timeout(schema.TimeoutCreate))
		if err != nil {
			return err
		}
	}

	// update default_branch
	if v := d.Get("default_branch").(string); v != "" {
		createdRepo.DefaultBranch = converter.String(v)
		_, err = updateGitRepository(clients, createdRepo, projectID)
		if err != nil {
			return fmt.Errorf("updating repository : %+v", err)
		}
	}

	if v := d.Get("disabled").(bool); v {
		_, err = updateIsDisabledGitRepository(clients, createdRepo.Id.String(), projectID.String(), true)
		if err != nil {
			return fmt.Errorf("disabling created repository in Azure DevOps: %+v", err)
		}
	}

	return resourceGitRepositoryRead(d, m)
}

func resourceGitRepositoryRead(d *schema.ResourceData, m interface{}) error {
	repoID := d.Id()
	repoName := d.Get("name").(string)
	projectID := d.Get("project_id").(string)

	clients := m.(*client.AggregatedClient)
	repo, err := gitRepositoryRead(clients, repoID, repoName, projectID)
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			d.SetId("")
			return nil
		}
		return fmt.Errorf("Looking up repository with ID %s and Name %s. Error: %v", repoID, repoName, err)
	}

	if repo == nil {
		d.SetId("")
		return nil
	}

	// repository can be imported though the repository name, set the ID to UUID instead of the name
	d.SetId(repo.Id.String())

	err = flattenGitRepository(d, repo)
	if err != nil {
		return fmt.Errorf("Flatten Git repository: %w", err)
	}
	return nil
}

func resourceGitRepositoryUpdate(d *schema.ResourceData, m interface{}) error {
	// This policy is stored in Terraform only, even when the repo is disabled.
	if d.HasChange("disable_on_destroy") && !d.HasChangesExcept("disable_on_destroy") {
		return nil
	}
	clients := m.(*client.AggregatedClient)

	repo, initialization, projectID, err := expandGitRepository(d)
	if err != nil {
		return fmt.Errorf("Expanding Repository: %+v", err)
	}

	parsedID, err := uuid.Parse(d.Id())
	if err != nil {
		return err
	}
	repo.Id = &parsedID

	disabled := d.Get("disabled").(bool)

	// you cannot update a disabled repo
	repoExist, err := gitRepositoryRead(clients, repo.Id.String(), *repo.Name, projectID.String())
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			d.SetId("")
			return nil
		}
		return fmt.Errorf("Looking up repository with ID %s and Name %s. Error: %v", *repo.Id, *repo.Name, err)
	}

	if repoExist == nil {
		d.SetId("")
		return nil
	}
	if repoExist.IsDisabled == nil {
		return fmt.Errorf("missing disabled status for repository %s", repo.Id.String())
	}

	// Enable before update to match the config, disabled repository cannot be updated. Disabled -> Enabled
	if *repoExist.IsDisabled && !disabled {
		repoExist, err = updateIsDisabledGitRepository(clients, repo.Id.String(), projectID.String(), disabled)
		if err != nil {
			return fmt.Errorf("Enabling repository in Azure DevOps: %+v", err)
		}
	}

	if *repoExist.IsDisabled {
		// Import cannot recover the original initialization parameters. An
		// initialized repository only records these values in state.
		if d.HasChange("initialization") && !d.HasChangesExcept("initialization", "disable_on_destroy") &&
			(repoExist.DefaultBranch != nil && *repoExist.DefaultBranch != "" || repoExist.Size != nil && *repoExist.Size > 0) {
			return nil
		}
		return fmt.Errorf("A disabled repository cannot be updated, please enable the repository before attempting to update : %s", repo.Id.String())
	}

	// Initialize the repository if not initialized
	if (repoExist.DefaultBranch == nil || *repoExist.DefaultBranch == "") &&
		(repoExist.Size == nil || *repoExist.Size == 0) {
		if d.HasChange("initialization") {
			repo.Project = repoExist.Project
			if err = initializeRepository(clients, initialization, repo, projectID.String()); err != nil {
				return err
			}
		}
	}
	_, err = updateGitRepository(clients, repo, projectID)
	if err != nil {
		return fmt.Errorf("Updating repository in Azure DevOps: %+v", err)
	}

	// Disable after updating to match the config, disabled repository cannot be updated Enabled -> Disabled
	if !*repoExist.IsDisabled && disabled {
		_, err = updateIsDisabledGitRepository(clients, repo.Id.String(), projectID.String(), disabled)
		if err != nil {
			return fmt.Errorf("Disabling repository in Azure DevOps: %+v", err)
		}
	}

	return resourceGitRepositoryRead(d, m)
}

func resourceGitRepositoryDelete(d *schema.ResourceData, m interface{}) error {
	repoID := d.Id()
	repoName := d.Get("name").(string)
	projectID := d.Get("project_id").(string)
	clients := m.(*client.AggregatedClient)

	repoUUId, err := uuid.Parse(repoID)
	if err != nil {
		return fmt.Errorf("Invalid repository ID: %s", repoID)
	}

	repoActual, err := gitRepositoryRead(clients, repoID, repoName, projectID)
	if err != nil {
		if utils.ResponseWasNotFound(err) {
			d.SetId("")
			return nil
		}
		return fmt.Errorf("looking up repository with ID %s and Name %s. Error: %w", repoID, repoName, err)
	}
	if repoActual == nil {
		// The project listing, including disabled repositories, confirmed absence.
		d.SetId("")
		return nil
	}
	if repoActual.Id == nil || *repoActual.Id != repoUUId || repoActual.IsDisabled == nil {
		return fmt.Errorf("cannot verify repository %s or its disabled status", repoID)
	}

	if d.Get("disable_on_destroy").(bool) {
		if *repoActual.IsDisabled {
			return nil
		}
		if _, err := updateIsDisabledGitRepository(clients, repoID, projectID, true); err != nil {
			return fmt.Errorf("retaining repository %s: %w", repoID, err)
		}
		// A successful PATCH alone is insufficient to release ownership.
		retained, err := gitRepositoryRead(clients, repoID, repoName, projectID)
		if err != nil {
			return fmt.Errorf("verifying disabled repository %s: %w", repoID, err)
		}
		if retained == nil || retained.Id == nil || *retained.Id != repoUUId || retained.IsDisabled == nil || !*retained.IsDisabled {
			return fmt.Errorf("could not confirm repository %s was disabled", repoID)
		}
		return nil
	}

	if *repoActual.IsDisabled {
		return fmt.Errorf("A disabled repository cannot be deleted, please enable the repository before attempting to delete : %s", repoID)
	}

	err = clients.GitReposClient.DeleteRepository(clients.Ctx, git.DeleteRepositoryArgs{
		RepositoryId: &repoUUId,
	})
	if err != nil {
		return err
	}

	return nil
}

func waitForBranch(clients *client.AggregatedClient, repoName *string, projectID fmt.Stringer, timeout time.Duration) error {
	stateConf := &retry.StateChangeConf{
		Pending: []string{"Waiting"},
		Target:  []string{"Synched"},
		Refresh: func() (interface{}, string, error) {
			state := "Waiting"
			gitRepo, err := gitRepositoryRead(clients, "", *repoName, projectID.String())
			if err != nil {
				return nil, "", fmt.Errorf("Retrieving repository: %+v", err)
			}

			if gitRepo != nil && converter.ToString(gitRepo.DefaultBranch, "") != "" {
				state = "Synched"
			}

			return state, state, nil
		},
		Timeout:                   timeout,
		MinTimeout:                2 * time.Second,
		Delay:                     1 * time.Second,
		ContinuousTargetOccurence: 1,
	}
	if _, err := stateConf.WaitForStateContext(clients.Ctx); err != nil {
		return fmt.Errorf("Retrieving expected branch for repository [%s]: %+v", *repoName, err)
	}
	return nil
}

func initializeGitRepository(clients *client.AggregatedClient, repo *git.GitRepository, defaultBranch *string) error {
	branchName := converter.ToString(defaultBranch, "")
	if strings.EqualFold(branchName, "") {
		branchName = "refs/heads/master"
	}
	args := git.CreatePushArgs{
		RepositoryId: repo.Name,
		Project:      repo.Project.Name,
		Push: &git.GitPush{
			RefUpdates: &[]git.GitRefUpdate{
				{
					Name:        converter.String(branchName),
					OldObjectId: converter.String("0000000000000000000000000000000000000000"),
				},
			},
			Commits: &[]git.GitCommitRef{
				{
					Comment: converter.String("Initial commit."),
					Changes: &[]interface{}{
						git.Change{
							ChangeType: &git.VersionControlChangeTypeValues.Add,
							Item: git.GitItem{
								Path: converter.String("/README.md"),
							},
							NewContent: &git.ItemContent{
								ContentType: &git.ItemContentTypeValues.RawText,
								Content:     repo.Project.Name,
							},
						},
					},
				},
			},
		},
	}

	_, err := clients.GitReposClient.CreatePush(clients.Ctx, args)

	return err
}

func updateGitRepository(clients *client.AggregatedClient, repository *git.GitRepository, project fmt.Stringer) (*git.GitRepository, error) {
	return clients.GitReposClient.UpdateRepository(
		clients.Ctx,
		git.UpdateRepositoryArgs{
			NewRepositoryInfo: repository,
			RepositoryId:      repository.Id,
			Project:           converter.String(project.String()),
		})
}

// Lookup an Azure Git Repository using the ID, or name if the ID is not set.
func gitRepositoryRead(clients *client.AggregatedClient, repoID string, repoName string, projectID string) (*git.GitRepository, error) {
	identifier := repoID
	if strings.EqualFold(identifier, "") {
		identifier = repoName
	}

	repo, err := clients.GitReposClient.GetRepository(clients.Ctx, git.GetRepositoryArgs{
		RepositoryId: converter.String(identifier),
		Project:      converter.String(projectID),
	})

	if err == nil && repo == nil {
		return nil, fmt.Errorf("empty repository response for %q", identifier)
	}
	// If the repository is disabled, the repository cannot be obtained through the GET API
	if utils.ResponseWasNotFound(err) {
		var allRepo *[]git.GitRepository
		allRepo, err = clients.GitReposClient.GetRepositories(clients.Ctx, git.GetRepositoriesArgs{
			Project: converter.String(projectID),
			// This flag is used to include disabled repos
			IncludeHidden: converter.Bool(true),
		})
		if err != nil {
			return nil, err
		}
		if allRepo == nil {
			return nil, fmt.Errorf("listing repositories returned an empty response")
		}
		repo = nil
		_, idErr := uuid.Parse(repoID)
		for _, gitRepo := range *allRepo {
			if (gitRepo.Id != nil && strings.EqualFold(gitRepo.Id.String(), identifier)) ||
				(idErr != nil && gitRepo.Name != nil && strings.EqualFold(*gitRepo.Name, identifier)) {
				repo = &gitRepo
				break
			}
		}
	}
	if err != nil {
		return nil, err
	}

	return repo, nil
}

func flattenGitRepository(d *schema.ResourceData, repository *git.GitRepository) error {
	d.Set("name", repository.Name)
	if repository.Project == nil || repository.Project.Id == nil {
		return fmt.Errorf("Unable to flatten Git repository without a valid projectID")
	}
	d.Set("project_id", repository.Project.Id.String())
	d.Set("default_branch", repository.DefaultBranch)
	d.Set("is_fork", repository.IsFork)
	d.Set("remote_url", repository.RemoteUrl)
	d.Set("size", repository.Size)
	d.Set("ssh_url", repository.SshUrl)
	d.Set("url", repository.Url)
	d.Set("web_url", repository.WebUrl)
	d.Set("disabled", repository.IsDisabled)
	// Materialize the local default on import and preserve the applied policy on refresh.
	d.Set("disable_on_destroy", d.Get("disable_on_destroy"))
	return nil
}

func expandGitRepository(d *schema.ResourceData) (*git.GitRepository, *repoInitializationMeta, *uuid.UUID, error) {
	projectID, err := uuid.Parse(d.Get("project_id").(string))
	if err != nil {
		return nil, nil, nil, err
	}

	repo := &git.GitRepository{
		Name:          converter.String(d.Get("name").(string)),
		DefaultBranch: converter.String(d.Get("default_branch").(string)),
	}

	var initialization *repoInitializationMeta = nil
	initData := d.Get("initialization").([]interface{})
	// Note: If configured, this will be of length 1 based on the schema definition above.
	if len(initData) == 1 {
		initValues := initData[0].(map[string]interface{})

		password := ""
		if !d.GetRawConfig().IsNull() {
			p := cty.GetAttrPath("initialization").IndexInt(0).GetAttr("password")
			passwordRaw, errs := d.GetRawConfigAt(p)

			if errs != nil {
				return nil, nil, nil, fmt.Errorf("Error retrieving initialization.0.password %v", errs[0])
			}

			if !passwordRaw.IsNull() {
				password = passwordRaw.AsString()
			}
		}

		initialization = &repoInitializationMeta{
			initType:            initValues["init_type"].(string),
			sourceType:          initValues["source_type"].(string),
			sourceURL:           initValues["source_url"].(string),
			serviceConnectionID: initValues["service_connection_id"].(string),
			userName:            initValues["username"].(string),
			password:            password,
		}

		if strings.EqualFold(initialization.initType, "clean") {
			initialization.sourceType = ""
			initialization.sourceURL = ""
			initialization.serviceConnectionID = ""
			initialization.userName = ""
			initialization.password = ""
		}
	}
	return repo, initialization, &projectID, nil
}

// When enabling or disabling a repo, isDisabled must be the only data in the post body
func updateIsDisabledGitRepository(clients *client.AggregatedClient, repoID string, projectID string, isDisabled bool) (*git.GitRepository, error) {
	uuid, err := uuid.Parse(repoID)
	if err != nil {
		return nil, fmt.Errorf("invalid repositoryId UUID: %s", repoID)
	}
	repo, err := clients.GitReposClient.UpdateRepository(
		clients.Ctx,
		git.UpdateRepositoryArgs{
			NewRepositoryInfo: &git.GitRepository{IsDisabled: converter.Bool(isDisabled)},
			RepositoryId:      &uuid,
			Project:           converter.String(projectID),
		})
	if err != nil {
		return nil, fmt.Errorf("updating isDisabled on repository : %+v", err)
	}

	return repo, nil
}

func initializeRepository(clients *client.AggregatedClient, initialization *repoInitializationMeta, repository *git.GitRepository, projectId string) error {
	if initialization != nil {
		if strings.EqualFold(initialization.initType, string(RepoInitTypeValues.Import)) && strings.EqualFold(initialization.sourceType, "Git") {
			importRequest := git.GitImportRequest{
				Parameters: &git.GitImportRequestParameters{
					GitSource: &git.GitImportGitSource{
						Url: &initialization.sourceURL,
					},
				},
				Repository: repository,
			}

			if initialization.serviceConnectionID != "" {
				importRequest.Parameters.ServiceEndpointId = converter.UUID(initialization.serviceConnectionID)
				importRequest.Parameters.DeleteServiceEndpointAfterImportIsDone = converter.Bool(false)
			} else if initialization.userName != "" || initialization.password != "" {
				seName := fmt.Sprintf("Repository Import (%s)", uuid.New().String())
				se, err := clients.ServiceEndpointClient.CreateServiceEndpoint(
					clients.Ctx,
					serviceendpoint.CreateServiceEndpointArgs{
						Endpoint: &serviceendpoint.ServiceEndpoint{
							Authorization: &serviceendpoint.EndpointAuthorization{
								Parameters: &map[string]string{
									"username": initialization.userName,
									"password": initialization.password,
								},
								Scheme: converter.String("UsernamePassword"),
							},
							Name:  &seName,
							Type:  converter.String("git"),
							Url:   &initialization.sourceURL,
							Owner: converter.String("library"),
							ServiceEndpointProjectReferences: &[]serviceendpoint.ServiceEndpointProjectReference{
								{
									ProjectReference: &serviceendpoint.ProjectReference{
										Id: converter.ToPtr(uuid.MustParse(projectId)),
									},
									Name: &seName,
								},
							},
						},
					})
				if err != nil {
					return err
				}
				importRequest.Parameters.ServiceEndpointId = se.Id
				importRequest.Parameters.DeleteServiceEndpointAfterImportIsDone = converter.Bool(true)
			}

			// TODO validate the request before importing _apis/git/import/ImportRepositoryValidations
			_, importErr := clients.GitReposClient.CreateImportRequest(clients.Ctx, git.CreateImportRequestArgs{
				ImportRequest: &importRequest,
				Project:       &projectId,
				RepositoryId:  repository.Name,
			})

			if importErr != nil {
				var wrapperError *azuredevops.WrappedError
				if errors.As(importErr, &wrapperError) {
					if wrapperError.StatusCode != nil && *wrapperError.StatusCode == http.StatusBadRequest {
						return fmt.Errorf(""+
							"Import repository in Azure DevOps: %+v \n"+
							"Import request cannot be processed due to one of the following reasons:\n\n"+
							"	Clone URL is incorrect.\n"+
							"	Clone URL requires authorization.\n", importErr)
					}
				}

				err := clients.GitReposClient.DeleteRepository(clients.Ctx, git.DeleteRepositoryArgs{
					RepositoryId: repository.Id,
				})
				if err != nil {
					return fmt.Errorf("Creating repository in Azure DevOps: %+v", err)
				}

				return fmt.Errorf("Import repository in Azure DevOps: %+v ", importErr)
			}
		}

		if strings.EqualFold(initialization.initType, string(RepoInitTypeValues.Clean)) {
			err := initializeGitRepository(clients, repository, repository.DefaultBranch)
			if err != nil {
				return fmt.Errorf("initializing repository in Azure DevOps: %+v ", err)
			}
		}
	}
	return nil
}
