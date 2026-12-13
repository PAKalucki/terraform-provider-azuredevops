"""Exercise the local provider with Terraform. Live mode requires the protected CI environment."""
import argparse
import json
import os
from pathlib import Path
import re
import secrets
import shutil
import subprocess
import tempfile
import time
from uuid import UUID
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
SOURCE = "registry.terraform.io/pakalucki/azuredevops"
SHARE = "azuredevops_serviceendpoint_project_permissions.test"
ROTATE = {
    "azuredevops_serviceendpoint_generic.test",
    "azuredevops_serviceendpoint_generic_v2.test",
    "azuredevops_variable_group.test",
    "azuredevops_variable_group_variable.test",
    "azuredevops_build_definition.test",
}
CREATE = ROTATE | {"azuredevops_variable_group.individual", "azuredevops_build_definition.preview"}


def require(condition, message):
    if not condition:
        raise RuntimeError(message)


def secret_paths(block, prefix=""):
    for name, attr in block.get("attributes", {}).items():
        if attr.get("write_only") and attr.get("sensitive"):
            yield prefix + name
    for name, item in block.get("block_types", {}).items():
        yield from secret_paths(item["block"], prefix + name + ".")


def check_schema(schema):
    pat = schema["provider"]["block"]["attributes"]["personal_access_token"]
    require(pat.get("deprecated") and pat.get("sensitive"), "Provider PAT must be deprecated and sensitive")
    expected = set()
    for line in (ROOT / "docs/write-only-secrets.md").read_text().splitlines():
        if line.startswith("| `azuredevops_"):
            name, *fields = re.findall(r"`([^`]+)`", line)
            expected.update((name, field) for field in fields)
    actual = {(name, path) for name, resource in schema["resource_schemas"].items()
              for path in secret_paths(resource["block"])}
    require(actual == expected and len(actual) >= 72,
            f"Missing {sorted(expected - actual)}, unexpected {sorted(actual - expected)}")
    print(f"PASS fixture validation and {len(actual)} sensitive write-only fields")


def expected_child_change(entry, resources):
    # The group is read before its separately managed variable is created.
    # Until the next apply records that refresh, only this addition is expected.
    if entry["address"] != "azuredevops_variable_group.individual":
        return False
    change = entry["change"]
    if change["actions"] != ["update"]:
        return False
    before, after = change["before"].copy(), change["after"].copy()
    old, new = before.pop("variable"), after.pop("variable")
    if (before != after or len(old) != 1 or len(new) != 2 or old[0] not in new
            or old[0]["name"] != "anchor" or old[0]["value"] != "retained"):
        return False
    added = next((v for v in new if v["name"] == "individual_secret"), None)
    if not added or not added["is_secret"] or added.get("value") or added.get("secret_value"):
        return False
    for resource in resources:
        if resource["address"] == "azuredevops_variable_group_variable.test":
            child = resource["change"]["after"]
            return (child["name"] == added["name"] and child["variable_group_id"] == after["id"]
                    and child["secret_value_wo_version"] == 1)
    return False


def check_plan(data, name, action=None, expected=()):
    # A refresh can report remote drift even if Terraform proposes no writes.
    # Keep before/after values and provider diagnostics out of CI logs.
    require(data.get("complete") is True and not data.get("errored") and not data.get("deferred_changes"),
            f"Incomplete plan in {name}")
    resources = data.get("resource_changes", [])
    changes = {r["address"]: r["change"]["actions"] for r in resources
               if r["mode"] == "managed" and r["change"]["actions"] != ["no-op"]}
    require(changes == {addr: [action] for addr in expected},
            f"Unexpected changes in {name} during {action or 'no-op'} {changes}")
    if action is None:
        drift = []
        for entry in data.get("resource_drift", []):
            if entry["change"]["actions"] == ["no-op"]:
                continue
            if name == "owner" and expected_child_change(entry, resources):
                print("PASS parent group reflects the new masked child variable")
                continue
            drift.append(entry["address"])
        require(not drift, f"Unexpected refresh drift in {name} {drift}")
        outputs = [key for key, change in data.get("output_changes", {}).items()
                   if change["actions"] != ["no-op"]]
        require(not outputs, f"Unexpected output changes in {name} {outputs}")
    print(f"PASS {name} {action or 'no-op'} plan ({len(changes)} changes)")


class Terraform:
    def __init__(self, path, fixture, env, canaries):
        path.mkdir()
        shutil.copyfile(fixture / "main.tf", path / "main.tf")
        self.path = path
        self.env = env.copy()
        self.canaries = canaries
        self.leaked = False

    def scan(self, data):
        # Record failures without breaking teardown, which also reads the state.
        if any(value.encode() in data for value in self.canaries):
            self.leaked = True

    def cli(self, *args):
        p = subprocess.run(["terraform", *args], cwd=self.path, env=self.env,
                           capture_output=True, timeout=360)
        self.scan(p.stdout)
        self.scan(p.stderr)
        for state in self.path.glob("*.tfstate*"):
            self.scan(state.read_bytes())
        if p.returncode:
            # Never stream plans, provider diagnostics or API responses to public logs.
            diagnostic = p.stderr.decode(errors="replace")
            errors = re.findall(r"\b(?:[A-Z]{2,6}\d{4,}|HTTP \d{3})\b", diagnostic)
            addresses = re.findall(r"with ((?:data\.)?azuredevops_[a-z0-9_]+\.\w+)", diagnostic)
            for label in ("inconsistent result", "inconsistent final plan", "non-null value",
                          "invalid plan", "permission", "access denied", "not authorized", "forbidden",
                          "creating variable group", "flattening variable group", "waiting for variable group",
                          "definitionResourceReference", "looking up variable group", "fail to get variable group",
                          "pipeline preview", "plugin did not respond", "provider produced", "not found", "timeout", "403", "401"):
                if label.lower() in diagnostic.lower():
                    errors.append(label)
            raise RuntimeError(f"{self.path.name} terraform {args[0]} failed {addresses} {errors}")
        return p.stdout

    def plan(self, action=None, expected=(), destroy=False):
        args = ["plan", "-refresh=true", "-input=false", "-no-color", "-out=checked.tfplan"]
        if destroy:
            args.append("-destroy")
        self.cli(*args)
        with zipfile.ZipFile(self.path / "checked.tfplan") as archive:
            require("tfplan" in archive.namelist(), "Missing serialized plan")
            for name in archive.namelist():
                self.scan(archive.read(name))
        data = json.loads(self.cli("show", "-json", "checked.tfplan"))
        check_plan(data, self.path.name, action, expected)

    def apply(self, *, destroy=False):
        self.cli("apply", "-input=false", "-no-color", "-parallelism=1", "checked.tfplan")
        # Check convergence before changing inputs or touching another fixture.
        # A normal plan after teardown would propose recreating the fixture.
        self.plan(destroy=destroy)

    def resources(self):
        if not (self.path / "terraform.tfstate").exists():
            return {}
        state = json.loads(self.cli("show", "-json"))
        return {r["address"]: r["values"] for r in state.get("values", {}).get("root_module", {}).get("resources", [])
                if r["mode"] == "managed"}

    def destroy(self):
        managed = self.resources()
        if managed:
            require(set(managed) <= CREATE | {SHARE}, "Unexpected object in disposable state")
            self.plan("delete", managed, destroy=True)
            self.apply(destroy=True)
            require(not self.resources(), "Nonempty state after destroy")
        require(not self.leaked, "A secret or expanded YAML appeared in Terraform output, state or saved plan")


def validate(tmp):
    binary = ROOT / "bin"
    require(any(binary.glob("terraform-provider-azuredevops*")), "Run make build first")
    config = tmp / "terraform.rc"
    config.write_text('provider_installation {\n dev_overrides {\n "pakalucki/azuredevops" = '
                      + json.dumps(str(binary)) + '\n }\n direct {}\n}\n')
    env = {k: v for k, v in os.environ.items()
           if not k.startswith(("TF_", "TFC_", "ARM_", "AZDO_", "AZURE_", "ACTIONS_ID_TOKEN_"))
           and k not in {"SYSTEM_ACCESSTOKEN", "SYSTEM_OIDCREQUESTURI"}}
    env.update(TF_CLI_CONFIG_FILE=str(config), TF_IN_AUTOMATION="1", CHECKPOINT_DISABLE="1")
    for fixture in (HERE, HERE / "share", HERE / "draft", HERE / "features", HERE / "setup", ROOT / "examples/fork-acceptance"):
        cli = Terraform(tmp / ("validate-" + fixture.name), fixture, env, [])
        cli.cli("validate", "-no-color")
    check_schema(json.loads(cli.cli("providers", "schema", "-json"))["provider_schemas"][SOURCE])
    # Terraform renders the source line selected by an SDK warning. Check the
    # actual CLI output, including stderr, using only a synthetic credential.
    canary = secrets.token_hex(32)
    legacy = Terraform(tmp / "legacy", HERE / "draft", env, [canary])
    (legacy.path / "provider.tf").write_text(
        'provider "azuredevops" {\n  personal_access_token = "' + canary + '"\n}\n')
    output = legacy.cli("validate", "-no-color")
    require(not legacy.leaked and b"personal_access_token is deprecated" in output,
            "Expected a provider PAT warning without the sensitive argument line")
    print("PASS provider PAT deprecation warning")
    return env


class DevOps:
    def __init__(self, org, projects, repo):
        require(re.fullmatch(r"https://dev\.azure\.com/[A-Za-z0-9-]+", org), "Unexpected organization URL")
        self.org = org
        self.projects = projects
        self.repo = repo
        require(set(projects) == {"owner", "target", "independent"}, "Invalid project map")
        for role, project in projects.items():
            obj = self.get(f"_apis/projects/{UUID(project)}")
            require(obj["name"] == "tf-azdo-e2e-" + role and obj["visibility"] == "private",
                    "Expected dedicated private project")
        self.base = projects["owner"] + "/_apis/"
        git = self.get(self.base + f"git/repositories/{UUID(repo)}")
        require(git["name"] == "tf-azdo-e2e" and git["project"]["id"] == projects["owner"],
                "Unexpected repository")

    def get(self, path):
        # The Azure CLI uses the independently established azure/login session.
        sep = "&" if "?" in path else "?"
        result = subprocess.run(["az", "rest", "--resource", "499b84ac-1321-427f-aa17-267ca6975798",
                                 "--method", "get", "--url", f"{self.org}/{path}{sep}api-version=7.1",
                                 "-o", "json", "--only-show-errors"], capture_output=True, timeout=45)
        require(result.returncode == 0, f"Azure DevOps GET failed for {path.split('/_apis/')[-1].split('/')[0]}")
        return json.loads(result.stdout)

    def verify_secrets(self, resources):
        for addr, key in [("variable_group.test", "private_value"),
                          ("variable_group.individual", "individual_secret"),
                          ("build_definition.test", "pipeline_secret")]:
            ident = int(resources["azuredevops_" + addr]["id"])
            build = addr.startswith("build")
            route = "build/definitions" if build else "distributedtask/variablegroups"
            obj = self.get(f"{self.base}{route}/{ident}")
            variable = obj["variables"][key]
            require(variable.get("isSecret") and not variable.get("value"), "Expected masked secret")
            if build:
                require(obj["queueStatus"] == "disabled", "Build must be disabled")
                require(not self.get(f"{self.base}build/builds?definitions={ident}")["value"], "Unexpected build")
        print("PASS remote secret flags and disabled pipeline with zero builds")

    def verify_preview(self, resources):
        preview = int(resources["azuredevops_build_definition.preview"]["id"])
        definition = self.get(f"{self.base}build/definitions/{preview}")
        require(definition["queueStatus"] == "paused", "Preview definition must stay paused")
        require(not self.get(f"{self.base}build/builds?definitions={preview}")["value"],
                "Preview unexpectedly queued a build")
        print("PASS YAML preview on paused pipeline with zero builds")

    def shares(self, endpoint, expected):
        refs = self.get(self.base + f"serviceendpoint/endpoints/{UUID(endpoint)}")["serviceEndpointProjectReferences"]
        require({r["projectReference"]["id"] for r in refs} == {self.projects[k] for k in expected},
                "Unexpected project shares")

    def recover_groups(self, prefix):
        # A failed Create can leave an object outside state. Only remove this
        # identity's exact run-scoped groups in the already verified owner project.
        path = self.base + "distributedtask/variablegroups"
        names = {prefix + "-write-only-variable-group", prefix + "-individual-variable-test"}
        for item in self.get(path)["value"]:
            if item["name"] not in names:
                continue
            ident = int(item["id"])
            group = self.get(f"{path}/{ident}")
            require(group["name"] == item["name"] and group["createdBy"]["id"] == self.identity,
                    "Refusing to remove a group with unexpected ownership")
            print("Recovering run-scoped group outside Terraform state", ident)
            result = subprocess.run(["az", "rest", "--resource", "499b84ac-1321-427f-aa17-267ca6975798",
                                     "--method", "delete", "--url",
                                     f"{self.org}/_apis/distributedtask/variablegroups/{ident}"
                                     f"?projectIds={self.projects['owner']}&api-version=7.1",
                                     "--only-show-errors"], capture_output=True, timeout=45)
            require(result.returncode == 0, "Group recovery failed")

    def clean(self, prefix):
        for attempt in range(4):
            remaining = []
            for path in ("serviceendpoint/endpoints", "distributedtask/variablegroups", "build/definitions"):
                remaining.extend(obj["id"] for obj in self.get(self.base + path)["value"]
                                 if obj["name"].startswith(prefix + "-"))
            if not remaining:
                print("PASS empty remote inventory for", prefix)
                return
            time.sleep(3)
        raise RuntimeError(f"Run objects remain for {prefix} {remaining}")


class CleanupCheck(Exception):
    """Simulated exception to prove that failure cleanup runs."""


def identity_reads(env, project):
    # The Git permissions resource has no importer. Exercise both Read callbacks
    # directly, without adopting or changing the project's shared settings.
    test = "TestAccProviderIdentityReads"
    result = subprocess.run(
        ["go", "test", "-json", "-count=1", "-run", f"^{test}$", "./azuredevops/internal/acceptancetests"],
        cwd=ROOT, env=dict(env, TF_ACC="1", AZDO_E2E_READ_PROJECT_ID=str(UUID(project))),
        capture_output=True, timeout=240)
    # Check explicit pass events so a skipped or renamed test cannot pass CI.
    # Keep SDK errors, identifiers and assertion values out of the public log.
    passed = {event.get("Test") for event in map(json.loads, result.stdout.splitlines())
              if event.get("Action") == "pass"}
    for check in ("GitPermissions", "ProjectFeatures"):
        require(f"{test}/{check}" in passed, f"Missing successful identity read for {check}")
        print(f"PASS managed identity read for {check}")
    require(result.returncode == 0 and test in passed, "Identity read suite failed")


def lifecycle(tmp, env):
    require(os.getenv("GITHUB_REF") == "refs/heads/main" and os.getenv("ARM_USE_OIDC") == "true"
            and os.getenv("ARM_USE_CLI") == "false", "Live checks require main and OIDC")
    for key in ("ARM_CLIENT_ID", "ARM_TENANT_ID", "ARM_USE_OIDC", "ARM_USE_CLI", "AZDO_ORG_SERVICE_URL",
                "ACTIONS_ID_TOKEN_REQUEST_TOKEN", "ACTIONS_ID_TOKEN_REQUEST_URL"):
        require(os.getenv(key), f"Missing {key}")
        env[key] = os.environ[key]
    prefix = f"tf-e2e-{int(os.environ['GITHUB_RUN_ID'])}-{int(os.environ['GITHUB_RUN_ATTEMPT'])}"
    print("Run prefix", prefix)
    projects = os.environ["E2E_PROJECTS"]
    api = DevOps(env["AZDO_ORG_SERVICE_URL"], json.loads(projects), os.environ["E2E_REPOSITORY"])
    api.identity = str(UUID(os.environ["E2E_IDENTITY"]))
    api.clean(prefix)
    identity_reads(env, api.projects["owner"])
    hook_secrets = [secrets.token_hex(32) for _ in range(2)]
    draft = Terraform(tmp / "draft", HERE / "draft", env, hook_secrets)
    draft.env.update(TF_VAR_org=api.org, TF_VAR_owner=api.projects["owner"],
                     TF_VAR_hook_password=hook_secrets[0], TF_VAR_hook_key=hook_secrets[1])
    drafts = {f'azuredevops_serviceendpoint_workload_identity.smoke["{kind}"]'
              for kind in ("Application", "ManagedIdentity")}
    drafts.update(f"azuredevops_servicehook_webhook_pipelines.{event}" for event in ("failed", "deployed"))
    drafts.update({"azuredevops_notification_subscription.work", "azuredevops_pipeline_authorization.file",
                   "azuredevops_serviceendpoint_jfrog_platform_v2.oidc", "azuredevops_git_repository_files.batch"})
    draft.plan("create", drafts)
    print("PASS plans for notification, secure file grant, JFrog OIDC and atomic Git files")
    require(not draft.leaked, "A webhook credential appeared in the plan or Terraform output")
    print("PASS run and stage webhook plans with no password or header disclosure")

    canaries = [secrets.token_hex(32) for _ in range(2)]
    env.update(TF_VAR_projects=projects, TF_VAR_prefix=prefix)
    # The task name in setup/main.tf would appear if preview persisted the expanded YAML.
    owner = Terraform(tmp / "owner", HERE, env, [*canaries, "ManualValidation"])
    owner.env.update(TF_VAR_repository=api.repo, TF_VAR_secret=canaries[0], TF_VAR_revision="1")
    try:
        owner.plan("create", CREATE)
        owner.apply()
        resources = owner.resources()
        require(set(resources) == CREATE, "Incomplete owner state")
        print("Created run IDs", {k: v["id"] for k, v in resources.items()})
        api.verify_secrets(resources)
        api.verify_preview(resources)
        if os.getenv("E2E_CLEANUP_CHECK") == "true":
            # Deliberately leave a known group for the orphan recovery check.
            owner.cli("state", "rm", "azuredevops_variable_group.test")
            raise CleanupCheck()
        owner.env["TF_VAR_secret"] = canaries[1]
        owner.plan()
        owner.env["TF_VAR_revision"] = "2"
        owner.plan("update", ROTATE)
        owner.apply()
        rotated = owner.resources()
        api.verify_secrets(rotated)
        api.verify_preview(rotated)
        endpoint = resources["azuredevops_serviceendpoint_generic.test"]["id"]
        env.update(TF_VAR_endpoint=endpoint, TF_VAR_suffix="initial", TF_VAR_target="target")
        target = Terraform(tmp / "target", HERE / "share", env, canaries)
        independent = Terraform(tmp / "independent", HERE / "share", env, canaries)
        independent.env["TF_VAR_target"] = "independent"
        try:
            target.plan("create", {SHARE})
            target.apply()
            api.shares(endpoint, {"owner", "target"})
            # Import into isolated state and remove only this known share to simulate drift.
            imported = Terraform(tmp / "import", HERE / "share", env, canaries)
            imported.cli("import", "-input=false", "-no-color", SHARE, api.projects["owner"] + "/" + endpoint)
            imported.plan()
            imported.destroy()
            api.shares(endpoint, {"owner"})
            target.plan("update", {SHARE})
            target.apply()
            independent.plan("create", {SHARE})
            independent.apply()
            target.env["TF_VAR_suffix"] = "renamed"
            target.plan("update", {SHARE})
            target.apply()
            api.shares(endpoint, set(api.projects))
            target.destroy()
            independent.plan()
            api.shares(endpoint, {"owner", "independent"})
        finally:
            try:
                target.destroy()
            finally:
                independent.destroy()
        api.shares(endpoint, {"owner"})
    except CleanupCheck:
        print("Exercising cleanup after simulated failure")
    finally:
        try:
            owner.destroy()
        finally:
            try:
                api.recover_groups(prefix)
            finally:
                api.clean(prefix)
    print("PASS state, backup, console and decompressed plan secret checks")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--live", action="store_true", help="Run the protected lifecycle test")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="azdo-e2e-") as directory:
        root = Path(directory)
        environment = validate(root)
        if args.live:
            lifecycle(root, environment)
