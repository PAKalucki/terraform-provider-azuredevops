package azuredevops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/entrauth/aztfauth"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/client"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/approvalsandchecks"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/build"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/core"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/dashboard"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/extension"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/feed"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/git"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/graph"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/identity"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/memberentitlementmanagement"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/permissions"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/policy/branch"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/policy/repository"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/release"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/security"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/securityroles"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/serviceendpoint"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/servicehook"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/taskagent"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/wiki"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/workitemtracking"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/service/workitemtrackingprocess"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils"
	"github.com/PAKalucki/terraform-provider-azuredevops/azuredevops/internal/utils/writeonly"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/validation"
	"github.com/microsoft/azure-devops-go-api/azuredevops/v7"
)

const patDeprecation = "Use workload identity federation (use_oidc), a managed identity (use_msi), or an Azure CLI user signed in with az login (use_cli)."

// Provider - The top level Azure DevOps Provider definition.
func Provider() *schema.Provider {
	p := &schema.Provider{
		ResourcesMap: map[string]*schema.Resource{
			"azuredevops_agent_pool":                                  taskagent.ResourceAgentPool(),
			"azuredevops_agent_queue":                                 taskagent.ResourceAgentQueue(),
			"azuredevops_analytics_permissions":                       permissions.ResourceAnalyticsPermissions(),
			"azuredevops_analytics_views_permissions":                 permissions.ResourceAnalyticsViewsPermissions(),
			"azuredevops_area":                                        workitemtracking.ResourceArea(),
			"azuredevops_area_permissions":                            permissions.ResourceAreaPermissions(),
			"azuredevops_branch_policy_auto_reviewers":                branch.ResourceBranchPolicyAutoReviewers(),
			"azuredevops_branch_policy_build_validation":              branch.ResourceBranchPolicyBuildValidation(),
			"azuredevops_branch_policy_comment_resolution":            branch.ResourceBranchPolicyCommentResolution(),
			"azuredevops_branch_policy_merge_types":                   branch.ResourceBranchPolicyMergeTypes(),
			"azuredevops_branch_policy_min_reviewers":                 branch.ResourceBranchPolicyMinReviewers(),
			"azuredevops_branch_policy_status_check":                  branch.ResourceBranchPolicyStatusCheck(),
			"azuredevops_branch_policy_work_item_linking":             branch.ResourceBranchPolicyWorkItemLinking(),
			"azuredevops_build_definition":                            build.ResourceBuildDefinition(),
			"azuredevops_build_definition_permissions":                permissions.ResourceBuildDefinitionPermissions(),
			"azuredevops_build_folder":                                build.ResourceBuildFolder(),
			"azuredevops_build_folder_permissions":                    permissions.ResourceBuildFolderPermissions(),
			"azuredevops_check_approval":                              approvalsandchecks.ResourceCheckApproval(),
			"azuredevops_check_branch_control":                        approvalsandchecks.ResourceCheckBranchControl(),
			"azuredevops_check_business_hours":                        approvalsandchecks.ResourceCheckBusinessHours(),
			"azuredevops_check_exclusive_lock":                        approvalsandchecks.ResourceCheckExclusiveLock(),
			"azuredevops_check_required_template":                     approvalsandchecks.ResourceCheckRequiredTemplate(),
			"azuredevops_check_rest_api":                              approvalsandchecks.ResourceCheckRestAPI(),
			"azuredevops_dashboard":                                   dashboard.ResourceDashboard(),
			"azuredevops_dashboard_widget":                            dashboard.ResourceDashboardWidget(),
			"azuredevops_deployment_group":                            taskagent.ResourceDeploymentGroup(),
			"azuredevops_elastic_pool":                                taskagent.ResourceAgentPoolVMSS(),
			"azuredevops_environment":                                 taskagent.ResourceEnvironment(),
			"azuredevops_environment_resource_kubernetes":             taskagent.ResourceEnvironmentKubernetes(),
			"azuredevops_extension":                                   extension.ResourceExtension(),
			"azuredevops_feed":                                        feed.ResourceFeed(),
			"azuredevops_feed_permission":                             feed.ResourceFeedPermission(),
			"azuredevops_feed_retention_policy":                       feed.ResourceFeedRetentionPolicy(),
			"azuredevops_feed_upstream_sources":                       feed.ResourceFeedUpstreamSources(),
			"azuredevops_git_permissions":                             permissions.ResourceGitPermissions(),
			"azuredevops_git_repository":                              git.ResourceGitRepository(),
			"azuredevops_git_repository_branch_lock":                  git.ResourceGitRepositoryBranchLock(),
			"azuredevops_git_repository_branch":                       git.ResourceGitRepositoryBranch(),
			"azuredevops_git_repository_files":                        git.ResourceGitRepositoryFiles(),
			"azuredevops_git_repository_file":                         git.ResourceGitRepositoryFile(),
			"azuredevops_group":                                       graph.ResourceGroup(),
			"azuredevops_group_entitlement":                           memberentitlementmanagement.ResourceGroupEntitlement(),
			"azuredevops_group_membership":                            graph.ResourceGroupMembership(),
			"azuredevops_iteration":                                   workitemtracking.ResourceIteration(),
			"azuredevops_iteration_permissions":                       permissions.ResourceIterationPermissions(),
			"azuredevops_library_permissions":                         permissions.ResourceLibraryPermissions(),
			"azuredevops_pipeline_authorization":                      build.ResourcePipelineAuthorization(),
			"azuredevops_project":                                     core.ResourceProject(),
			"azuredevops_project_features":                            core.ResourceProjectFeatures(),
			"azuredevops_project_permissions":                         permissions.ResourceProjectPermissions(),
			"azuredevops_project_pipeline_retention_settings":         core.ResourceProjectPipelineRetentionSettings(),
			"azuredevops_project_pipeline_settings":                   core.ResourceProjectPipelineSettings(),
			"azuredevops_project_tags":                                core.ResourceProjectTag(),
			"azuredevops_release_folder":                              release.ResourceReleaseFolder(),
			"azuredevops_repository_policy_author_email_pattern":      repository.ResourceRepositoryPolicyAuthorEmailPatterns(),
			"azuredevops_repository_policy_case_enforcement":          repository.ResourceRepositoryEnforceConsistentCase(),
			"azuredevops_repository_policy_check_credentials":         repository.ResourceRepositoryPolicyCheckCredentials(),
			"azuredevops_repository_policy_file_path_pattern":         repository.ResourceRepositoryFilePathPatterns(),
			"azuredevops_repository_policy_max_file_size":             repository.ResourceRepositoryMaxFileSize(),
			"azuredevops_repository_policy_max_path_length":           repository.ResourceRepositoryMaxPathLength(),
			"azuredevops_repository_policy_reserved_names":            repository.ResourceRepositoryReservedNames(),
			"azuredevops_repository_policy_searchable_branches":       repository.ResourceRepositoryPolicySearchableBranches(),
			"azuredevops_resource_authorization":                      build.ResourceResourceAuthorization(),
			"azuredevops_security_permissions":                        security.ResourceGenericPermissions(),
			"azuredevops_securityrole_assignment":                     securityroles.ResourceSecurityRoleAssignment(),
			"azuredevops_serviceendpoint_generic_v2":                  serviceendpoint.ResourceServiceEndpointGenericV2(),
			"azuredevops_serviceendpoint_argocd":                      serviceendpoint.ResourceServiceEndpointArgoCD(),
			"azuredevops_serviceendpoint_artifactory":                 serviceendpoint.ResourceServiceEndpointArtifactory(),
			"azuredevops_serviceendpoint_aws":                         serviceendpoint.ResourceServiceEndpointAws(),
			"azuredevops_serviceendpoint_azure_service_bus":           serviceendpoint.ResourceServiceEndpointAzureServiceBus(),
			"azuredevops_serviceendpoint_azurecr":                     serviceendpoint.ResourceServiceEndpointAzureCR(),
			"azuredevops_serviceendpoint_azuredevops":                 serviceendpoint.ResourceServiceEndpointAzureDevOps(),
			"azuredevops_serviceendpoint_azurerm":                     serviceendpoint.ResourceServiceEndpointAzureRM(),
			"azuredevops_serviceendpoint_bitbucket":                   serviceendpoint.ResourceServiceEndpointBitBucket(),
			"azuredevops_serviceendpoint_black_duck":                  serviceendpoint.ResourceServiceEndpointBlackDuck(),
			"azuredevops_serviceendpoint_checkmarx_one":               serviceendpoint.ResourceServiceEndpointCheckMarxOneService(),
			"azuredevops_serviceendpoint_checkmarx_sca":               serviceendpoint.ResourceServiceEndpointCheckMarxSCA(),
			"azuredevops_serviceendpoint_checkmarx_sast":              serviceendpoint.ResourceServiceEndpointCheckMarxSAST(),
			"azuredevops_serviceendpoint_dockerregistry":              serviceendpoint.ResourceServiceEndpointDockerRegistry(),
			"azuredevops_serviceendpoint_dynamics_lifecycle_services": serviceendpoint.ResourceServiceEndpointDynamicsLifecycleServices(),
			"azuredevops_serviceendpoint_externaltfs":                 serviceendpoint.ResourceServiceEndpointExternalTFS(),
			"azuredevops_serviceendpoint_gcp_terraform":               serviceendpoint.ResourceServiceEndpointGcp(),
			"azuredevops_serviceendpoint_generic":                     serviceendpoint.ResourceServiceEndpointGeneric(),
			"azuredevops_serviceendpoint_generic_git":                 serviceendpoint.ResourceServiceEndpointGenericGit(),
			"azuredevops_serviceendpoint_github":                      serviceendpoint.ResourceServiceEndpointGitHub(),
			"azuredevops_serviceendpoint_github_enterprise":           serviceendpoint.ResourceServiceEndpointGitHubEnterprise(),
			"azuredevops_serviceendpoint_gitlab":                      serviceendpoint.ResourceServiceEndpointGitLab(),
			"azuredevops_serviceendpoint_incomingwebhook":             serviceendpoint.ResourceServiceEndpointIncomingWebhook(),
			"azuredevops_serviceendpoint_jenkins":                     serviceendpoint.ResourceServiceEndpointJenkins(),
			"azuredevops_serviceendpoint_jfrog_artifactory_v2":        serviceendpoint.ResourceServiceEndpointJFrogArtifactoryV2(),
			"azuredevops_serviceendpoint_jfrog_distribution_v2":       serviceendpoint.ResourceServiceEndpointJFrogDistributionV2(),
			"azuredevops_serviceendpoint_jfrog_platform_v2":           serviceendpoint.ResourceServiceEndpointJFrogPlatformV2(),
			"azuredevops_serviceendpoint_jfrog_xray_v2":               serviceendpoint.ResourceServiceEndpointJFrogXRayV2(),
			"azuredevops_serviceendpoint_kubernetes":                  serviceendpoint.ResourceServiceEndpointKubernetes(),
			"azuredevops_serviceendpoint_maven":                       serviceendpoint.ResourceServiceEndpointMaven(),
			"azuredevops_serviceendpoint_nexus":                       serviceendpoint.ResourceServiceEndpointNexus(),
			"azuredevops_serviceendpoint_npm":                         serviceendpoint.ResourceServiceEndpointNpm(),
			"azuredevops_serviceendpoint_nuget":                       serviceendpoint.ResourceServiceEndpointNuGet(),
			"azuredevops_serviceendpoint_octopusdeploy":               serviceendpoint.ResourceServiceEndpointOctopusDeploy(),
			"azuredevops_serviceendpoint_openshift":                   serviceendpoint.ResourceServiceEndpointOpenshift(),
			"azuredevops_serviceendpoint_permissions":                 permissions.ResourceServiceEndpointPermissions(),
			"azuredevops_serviceendpoint_runpipeline":                 serviceendpoint.ResourceServiceEndpointRunPipeline(),
			"azuredevops_serviceendpoint_servicefabric":               serviceendpoint.ResourceServiceEndpointServiceFabric(),
			"azuredevops_serviceendpoint_snyk":                        serviceendpoint.ResourceServiceEndpointSnyk(),
			"azuredevops_serviceendpoint_sonarcloud":                  serviceendpoint.ResourceServiceEndpointSonarCloud(),
			"azuredevops_serviceendpoint_sonarqube":                   serviceendpoint.ResourceServiceEndpointSonarQube(),
			"azuredevops_serviceendpoint_ssh":                         serviceendpoint.ResourceServiceEndpointSSH(),
			"azuredevops_serviceendpoint_visualstudiomarketplace":     serviceendpoint.ResourceServiceEndpointMarketplace(),
			"azuredevops_serviceendpoint_workload_identity":           serviceendpoint.ResourceServiceEndpointWorkloadIdentity(),
			"azuredevops_serviceendpoint_project_permissions":         serviceendpoint.ResourceServiceEndpointProjectPermissions(),
			"azuredevops_servicehook_permissions":                     permissions.ResourceServiceHookPermissions(),
			"azuredevops_servicehook_storage_queue_pipelines":         servicehook.ResourceServicehookStorageQueuePipelines(),
			"azuredevops_servicehook_webhook_pipelines":               servicehook.ResourceServicehookWebhookPipelines(),
			"azuredevops_servicehook_webhook_tfs":                     servicehook.ResourceServicehookWebhookTfs(),
			"azuredevops_service_principal_entitlement":               memberentitlementmanagement.ResourceServicePrincipalEntitlement(),
			"azuredevops_tagging_permissions":                         permissions.ResourceTaggingPermissions(),
			"azuredevops_team":                                        core.ResourceTeam(),
			"azuredevops_team_administrators":                         core.ResourceTeamAdministrators(),
			"azuredevops_team_members":                                core.ResourceTeamMembers(),
			"azuredevops_notification_subscription":                   core.ResourceNotificationSubscription(),
			"azuredevops_team_notification_delivery":                  core.ResourceTeamNotificationDelivery(),
			"azuredevops_user_entitlement":                            memberentitlementmanagement.ResourceUserEntitlement(),
			"azuredevops_variable_group":                              taskagent.ResourceVariableGroup(),
			"azuredevops_variable_group_permissions":                  permissions.ResourceVariableGroupPermissions(),
			"azuredevops_variable_group_variable":                     taskagent.ResourceVariableGroupVariable(),
			"azuredevops_wiki":                                        wiki.ResourceWiki(),
			"azuredevops_wiki_page":                                   wiki.ResourceWikiPage(),
			"azuredevops_work_team_settings":                          core.ResourceWorkTeamSettings(),
			"azuredevops_workitem":                                    workitemtracking.ResourceWorkItem(),
			"azuredevops_workitem_relation":                           workitemtracking.ResourceWorkItemRelation(),
			"azuredevops_workitemtracking_field":                      workitemtracking.ResourceField(),
			"azuredevops_workitemquery_permissions":                   permissions.ResourceWorkItemQueryPermissions(),
			"azuredevops_workitemquery":                               workitemtracking.ResourceQuery(),
			"azuredevops_workitemquery_folder":                        workitemtracking.ResourceQueryFolder(),
			"azuredevops_workitemtrackingprocess_control":             workitemtrackingprocess.ResourceControl(),
			"azuredevops_workitemtrackingprocess_group":               workitemtrackingprocess.ResourceGroup(),
			"azuredevops_workitemtrackingprocess_inherited_control":   workitemtrackingprocess.ResourceInheritedControl(),
			"azuredevops_workitemtrackingprocess_inherited_page":      workitemtrackingprocess.ResourceInheritedPage(),
			"azuredevops_workitemtrackingprocess_inherited_state":     workitemtrackingprocess.ResourceInheritedState(),
			"azuredevops_workitemtrackingprocess_list":                workitemtrackingprocess.ResourceList(),
			"azuredevops_workitemtrackingprocess_page":                workitemtrackingprocess.ResourcePage(),
			"azuredevops_workitemtrackingprocess_process":             workitemtrackingprocess.ResourceProcess(),
			"azuredevops_workitemtrackingprocess_process_permissions": permissions.ResourceWorkItemTrackingProcessPermissions(),
			"azuredevops_workitemtrackingprocess_state":               workitemtrackingprocess.ResourceState(),
			"azuredevops_workitemtrackingprocess_system_control":      workitemtrackingprocess.ResourceSystemControl(),
			"azuredevops_workitemtrackingprocess_workitemtype":        workitemtrackingprocess.ResourceWorkItemType(),
			"azuredevops_workitemtrackingprocess_field":               workitemtrackingprocess.ResourceField(),
			"azuredevops_workitemtrackingprocess_rule":                workitemtrackingprocess.ResourceRule(),
		},
		DataSourcesMap: map[string]*schema.Resource{
			"azuredevops_agent_pool":                            taskagent.DataAgentPool(),
			"azuredevops_agent_pools":                           taskagent.DataAgentPools(),
			"azuredevops_agent_queue":                           taskagent.DataAgentQueue(),
			"azuredevops_area":                                  workitemtracking.DataArea(),
			"azuredevops_build_definition":                      build.DataBuildDefinition(),
			"azuredevops_client_config":                         service.DataClientConfig(),
			"azuredevops_descriptor":                            graph.DataDescriptor(),
			"azuredevops_environment":                           taskagent.DataEnvironment(),
			"azuredevops_feed_packages":                         feed.DataFeedPackages(),
			"azuredevops_feed":                                  feed.DataFeed(),
			"azuredevops_git_repositories":                      git.DataGitRepositories(),
			"azuredevops_git_repository":                        git.DataGitRepository(),
			"azuredevops_git_repository_file":                   git.DataGitRepositoryFile(),
			"azuredevops_group":                                 graph.DataGroup(),
			"azuredevops_group_membership":                      graph.DataGroupMembership(),
			"azuredevops_groups":                                graph.DataGroups(),
			"azuredevops_identity_group":                        identity.DataIdentityGroup(),
			"azuredevops_identity_groups":                       identity.DataIdentityGroups(),
			"azuredevops_identity_user":                         identity.DataIdentityUser(),
			"azuredevops_iteration":                             workitemtracking.DataIteration(),
			"azuredevops_pipeline_preview":                      build.DataPipelinePreview(),
			"azuredevops_release_definition":                    release.DataReleaseDefinition(),
			"azuredevops_project":                               core.DataProject(),
			"azuredevops_projects":                              core.DataProjects(),
			"azuredevops_security_namespace":                    security.DataSecurityNamespace(),
			"azuredevops_security_namespace_token":              security.DataSecurityNamespaceToken(),
			"azuredevops_security_namespaces":                   security.DataSecurityNamespaces(),
			"azuredevops_securityrole_definitions":              securityroles.DataSecurityRoleDefinitions(),
			"azuredevops_serviceendpoint_generic_v2":            serviceendpoint.DataServiceEndpointGenericV2(),
			"azuredevops_serviceendpoint_type":                  serviceendpoint.DataServiceEndpointType(),
			"azuredevops_serviceendpoint_types":                 serviceendpoint.DataServiceEndpointTypes(),
			"azuredevops_serviceendpoint_azurecr":               serviceendpoint.DataResourceServiceEndpointAzureCR(),
			"azuredevops_serviceendpoint_azurerm":               serviceendpoint.DataServiceEndpointAzureRM(),
			"azuredevops_serviceendpoint_bitbucket":             serviceendpoint.DataResourceServiceEndpointBitbucket(),
			"azuredevops_serviceendpoint_dockerregistry":        serviceendpoint.DataResourceServiceEndpointDockerRegistry(),
			"azuredevops_serviceendpoint_github":                serviceendpoint.DataServiceEndpointGithub(),
			"azuredevops_serviceendpoint_npm":                   serviceendpoint.DataResourceServiceEndpointNpm(),
			"azuredevops_serviceendpoint_sonarcloud":            serviceendpoint.DataResourceServiceEndpointSonarCloud(),
			"azuredevops_service_principal":                     graph.DataServicePrincipal(),
			"azuredevops_storage_key":                           graph.DataStorageKey(),
			"azuredevops_team":                                  core.DataTeam(),
			"azuredevops_teams":                                 core.DataTeams(),
			"azuredevops_user":                                  graph.DataUser(),
			"azuredevops_users":                                 graph.DataUsers(),
			"azuredevops_variable_group":                        taskagent.DataVariableGroup(),
			"azuredevops_workitem":                              workitemtracking.DataWorkItem(),
			"azuredevops_workitems":                             workitemtracking.DataWorkItems(),
			"azuredevops_workitemtrackingprocess_process":       workitemtrackingprocess.DataProcess(),
			"azuredevops_workitemtrackingprocess_processes":     workitemtrackingprocess.DataProcesses(),
			"azuredevops_workitemtrackingprocess_workitemtype":  workitemtrackingprocess.DataWorkItemType(),
			"azuredevops_workitemtrackingprocess_workitemtypes": workitemtrackingprocess.DataWorkItemTypes(),
		},
		Schema: map[string]*schema.Schema{
			"org_service_url": {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("AZDO_ORG_SERVICE_URL", nil),
				Description: "The Azure DevOps Services organization URL, e.g. https://dev.azure.com/my-org.",
			},
			"personal_access_token": {
				Type:        schema.TypeString,
				Optional:    true,
				Deprecated:  patDeprecation,
				Description: "Deprecated personal access token for provider authentication.",
				Sensitive:   true,
			},
			"client_id": {
				Type:         schema.TypeString,
				Optional:     true,
				DefaultFunc:  schema.MultiEnvDefaultFunc([]string{"ARM_CLIENT_ID", "AZURE_CLIENT_ID"}, nil),
				Description:  "Client ID of the user-assigned managed identity or service principal.",
				ValidateFunc: validation.IsUUID,
			},
			"client_id_file_path": {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("ARM_CLIENT_ID_FILE_PATH", nil),
				Description: "The path to a file containing the Client ID which should be used.",
			},
			"tenant_id": {
				Type:         schema.TypeString,
				Optional:     true,
				DefaultFunc:  schema.MultiEnvDefaultFunc([]string{"ARM_TENANT_ID", "AZURE_TENANT_ID"}, nil),
				Description:  "The service principal tenant id which should be used for AAD auth.",
				ValidateFunc: validation.IsUUID,
			},
			"auxiliary_tenant_ids": {
				Type:        schema.TypeList,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("ARM_AUXILIARY_TENANT_IDS", nil),
				Description: "List of auxiliary Tenant IDs required for multi-tenancy and cross-tenant scenarios.",
				Elem: &schema.Schema{
					Type:         schema.TypeString,
					ValidateFunc: validation.IsUUID,
				},
			},
			"client_certificate_path": {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("ARM_CLIENT_CERTIFICATE_PATH", nil),
				Description: "Path to a certificate to use to authenticate to the service principal.",
			},
			"client_certificate": {
				Type:        schema.TypeString,
				Optional:    true,
				Sensitive:   true,
				DefaultFunc: schema.EnvDefaultFunc("ARM_CLIENT_CERTIFICATE", nil),
				Description: "Base64 encoded certificate to use to authenticate to the service principal.",
			},
			"client_certificate_password": {
				Type:        schema.TypeString,
				Optional:    true,
				Sensitive:   true,
				DefaultFunc: schema.EnvDefaultFunc("ARM_CLIENT_CERTIFICATE_PASSWORD", nil),
				Description: "Password for a client certificate password.",
			},
			"client_secret": {
				Type:        schema.TypeString,
				Optional:    true,
				Sensitive:   true,
				DefaultFunc: schema.MultiEnvDefaultFunc([]string{"ARM_CLIENT_SECRET", "AZURE_CLIENT_SECRET"}, nil),
				Description: "Client secret for authenticating to  a service principal.",
			},
			"client_secret_path": {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.MultiEnvDefaultFunc([]string{"ARM_CLIENT_SECRET_PATH", "ARM_CLIENT_SECRET_FILE_PATH"}, nil),
				Description: "Path to a file containing a client secret for authenticating to  a service principal.",
			},
			"oidc_request_token": {
				Sensitive:   true,
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.MultiEnvDefaultFunc([]string{"ARM_OIDC_REQUEST_TOKEN", "ACTIONS_ID_TOKEN_REQUEST_TOKEN", "SYSTEM_ACCESSTOKEN"}, nil),
				Description: "The bearer token for the request to the OIDC provider. For use when authenticating as a Service Principal using OpenID Connect.",
			},
			"oidc_request_url": {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.MultiEnvDefaultFunc([]string{"ARM_OIDC_REQUEST_URL", "ACTIONS_ID_TOKEN_REQUEST_URL", "SYSTEM_OIDCREQUESTURI"}, nil),
				Description: "The URL for the OIDC provider from which to request an ID token. For use when authenticating as a Service Principal using OpenID Connect.",
			},
			"oidc_token": {
				Type:        schema.TypeString,
				Optional:    true,
				Sensitive:   true,
				DefaultFunc: schema.EnvDefaultFunc("ARM_OIDC_TOKEN", nil),
				Description: "OIDC token to authenticate as a service principal.",
			},
			"oidc_token_file_path": {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.MultiEnvDefaultFunc([]string{"ARM_OIDC_TOKEN_FILE_PATH", "AZURE_FEDERATED_TOKEN_FILE"}, nil),
				Description: "OIDC token from file to authenticate as a service principal.",
			},
			"oidc_azure_service_connection_id": {
				Type:        schema.TypeString,
				Optional:    true,
				DefaultFunc: schema.MultiEnvDefaultFunc([]string{"ARM_ADO_PIPELINE_SERVICE_CONNECTION_ID", "ARM_OIDC_AZURE_SERVICE_CONNECTION_ID", "AZURESUBSCRIPTION_SERVICE_CONNECTION_ID"}, nil),
				Description: "The Azure Pipelines Service Connection ID to use for authentication.",
			},
			"use_oidc": {
				Type:        schema.TypeBool,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("ARM_USE_OIDC", nil),
				Description: "Use OIDC federation with a managed identity or service principal. Defaults to `false`.",
			},
			"use_cli": {
				Type:        schema.TypeBool,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("ARM_USE_CLI", nil),
				Description: "Use the signed-in Azure CLI identity. Enabled by default when no other credential is configured.",
			},
			"use_msi": {
				Type:        schema.TypeBool,
				Optional:    true,
				DefaultFunc: schema.EnvDefaultFunc("ARM_USE_MSI", nil),
				Description: "Use the Azure host's managed identity. Set client_id for a user-assigned identity. Defaults to `false`.",
			},
		},
	}

	for name, resource := range p.ResourcesMap {
		p.ResourcesMap[name] = writeonly.Resource(resource)
	}
	p.ConfigureContextFunc = providerConfigure()

	return p
}

func providerConfigure() schema.ConfigureContextFunc {
	return func(ctx context.Context, d *schema.ResourceData) (interface{}, diag.Diagnostics) {
		authProvider, err := GetAuthProvider(ctx, d)
		if err != nil {
			return nil, diag.FromErr(err)
		}

		// Terraform warns during validation for the deprecated argument. An
		// environment-only PAT never appears in the configuration.
		var warnings diag.Diagnostics
		if os.Getenv("AZDO_PERSONAL_ACCESS_TOKEN") != "" && d.Get("personal_access_token") == "" {
			summary := "AZDO_PERSONAL_ACCESS_TOKEN is deprecated"
			if _, selected := authProvider.(azuredevops.AuthProviderPAT); !selected {
				summary = "Ignoring deprecated AZDO_PERSONAL_ACCESS_TOKEN because Azure authentication was selected"
			}
			warnings = append(warnings, diag.Diagnostic{Severity: diag.Warning, Summary: summary, Detail: patDeprecation})
		}
		organizationUrl := d.Get("org_service_url").(string)
		azdoClient, err := client.GetAzdoClient(ctx, authProvider, organizationUrl)
		if err != nil {
			return nil, append(diag.FromErr(clientErrorHandle(err)), warnings...)
		}

		return azdoClient, warnings
	}
}

func clientErrorHandle(err error) error {
	var syntax *json.SyntaxError
	var request *url.Error
	switch {
	case errors.As(err, &syntax):
		return errors.New("Azure DevOps discovery expected JSON but received an invalid response. Check org_service_url and any proxy or sign-in redirects")
	case errors.As(err, &request):
		return fmt.Errorf("cannot reach Azure DevOps during discovery. Check org_service_url and network connectivity: %w", request.Err)
	}
	sdkErr := utils.SDKError(err)
	if sdkErr == nil || sdkErr.StatusCode == nil {
		return err
	}
	switch *sdkErr.StatusCode {
	case http.StatusUnauthorized:
		return errors.New("Azure DevOps discovery returned HTTP 401. Check the credentials and the identity's access to the organization")
	case http.StatusForbidden:
		return errors.New("Azure DevOps discovery returned HTTP 403. Check the identity's organization permissions and token scopes")
	case http.StatusNotFound:
		return errors.New("Azure DevOps discovery returned HTTP 404. Check the organization URL in org_service_url")
	default:
		return fmt.Errorf("Azure DevOps discovery returned HTTP %d", *sdkErr.StatusCode)
	}
}

func GetAuthProvider(ctx context.Context, d *schema.ResourceData) (azuredevops.AuthProvider, error) {
	// Do not silently change the caller if two methods were explicitly selected.
	identity := d.Get("use_oidc").(bool) || d.Get("use_msi").(bool) || d.Get("use_cli").(bool)
	if token, ok := d.GetOk("personal_access_token"); ok {
		if identity {
			return nil, errors.New("personal_access_token conflicts with enabled use_oidc, use_msi or use_cli. Remove the deprecated personal_access_token argument")
		}
		return azuredevops.NewAuthProviderPAT(token.(string)), nil
	}

	opts, err := credentialOptions(d)
	if err != nil {
		return nil, err
	}
	if !identity && !opts.UseClientSecret && !opts.UseClientCert {
		if token := os.Getenv("AZDO_PERSONAL_ACCESS_TOKEN"); token != "" {
			return azuredevops.NewAuthProviderPAT(token), nil
		}
	}
	cred, err := aztfauth.NewCredential(opts)
	if err != nil {
		return nil, fmt.Errorf("cannot configure Azure credentials. Check the selected authentication method, client ID and tenant ID: %w", err)
	}

	if opts.UseAzureCLI {
		return &cliAuth{credential: cred, gate: make(chan struct{}, 1)}, nil
	}
	return azuredevops.NewAuthProviderAAD(cred, policy.TokenRequestOptions{Scopes: []string{devOpsScope}}), nil
}

func credentialOptions(d *schema.ResourceData) (aztfauth.Option, error) {
	// AAD Authentication
	var auxTenants []string
	for _, tid := range d.Get("auxiliary_tenant_ids").([]any) {
		auxTenants = append(auxTenants, tid.(string))
	}

	opts := aztfauth.Option{
		Logger:                     log.New(log.Default().Writer(), "[DEBUG] ", log.LstdFlags|log.Lmsgprefix),
		TenantId:                   d.Get("tenant_id").(string),
		ClientId:                   d.Get("client_id").(string),
		ClientIdFile:               d.Get("client_id_file_path").(string),
		ClientSecret:               d.Get("client_secret").(string),
		ClientSecretFile:           d.Get("client_secret_path").(string),
		ClientCertBase64:           d.Get("client_certificate").(string),
		ClientCertPfxFile:          d.Get("client_certificate_path").(string),
		ClientCertPassword:         []byte(d.Get("client_certificate_password").(string)),
		OIDCToken:                  d.Get("oidc_token").(string),
		OIDCTokenFile:              d.Get("oidc_token_file_path").(string),
		OIDCRequestToken:           d.Get("oidc_request_token").(string),
		OIDCRequestURL:             d.Get("oidc_request_url").(string),
		ADOServiceConnectionId:     d.Get("oidc_azure_service_connection_id").(string),
		AdditionallyAllowedTenants: auxTenants,
	}

	if !d.Get("use_oidc").(bool) {
		if d.Get("use_msi").(bool) {
			opts.UseMSI = true
			return opts, nil
		}
		cli, configured := d.GetOkExists("use_cli") //nolint:staticcheck // Distinguish an explicit false from an omitted optional bool.
		if configured && cli.(bool) {
			opts.UseAzureCLI = true
			return opts, nil
		}
		opts.UseClientSecret = opts.ClientSecret != "" || opts.ClientSecretFile != ""
		opts.UseClientCert = opts.ClientCertBase64 != "" || opts.ClientCertPfxFile != ""
		opts.UseAzureCLI = !configured && !opts.UseClientSecret && !opts.UseClientCert
		return opts, nil
	}

	// Select one assertion source. An unavailable OIDC credential must never
	// run the configuration under an unrelated CLI or managed identity.
	switch {
	case opts.OIDCToken != "":
		opts.UseOIDCToken = true
	case opts.OIDCTokenFile != "":
		opts.UseOIDCTokenFile = true
	case opts.OIDCRequestToken != "" && (opts.OIDCRequestURL != "" || opts.ADOServiceConnectionId != ""):
		opts.UseOIDCTokenRequest = true
	default:
		opts.OIDCToken = os.Getenv("TFC_WORKLOAD_IDENTITY_TOKEN")
		if opts.OIDCToken == "" {
			return aztfauth.Option{}, errors.New("use_oidc requires an OIDC token, token file, complete token request or TFC_WORKLOAD_IDENTITY_TOKEN")
		}
		opts.UseOIDCToken = true
	}
	return opts, nil
}
