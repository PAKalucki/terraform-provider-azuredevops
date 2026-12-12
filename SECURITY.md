# Security reports

For a vulnerability in this fork, use GitHub's private vulnerability reporting
feature under **Security → Report a vulnerability** in this repository. Do not
post credentials, tokens, private keys or exploitable details in public issues.

For an issue in Azure DevOps itself, use Microsoft's reporting process for that
service. This fork's maintainer cannot investigate Microsoft's hosted systems.

Write-only arguments prevent new secret values from entering Terraform plan and
state artifacts. They do not erase older state versions, protect external log
collectors, or prevent users from putting secrets in unrelated ordinary fields.
Use ephemeral variables and avoid verbose request logging with real credentials.
