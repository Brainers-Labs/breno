# Breno Kubernetes module

This module is the migration path from raw manifests to declarative,
validated infrastructure. It renders an existing manifest through the
`kubectl` provider so `terraform plan` can validate it before a resource is
rewritten.

## Usage

```hcl
module "api" {
  source        = "./modules/k8s-app"
  app_name      = "api"
  manifest_path = "${path.root}/../k8s/api-deployment.yaml"
}
```

## CI

`.github/workflows/infra-ci.yml` runs:

- `terraform fmt -check -recursive`
- `terraform init -backend=false`
- `terraform validate`
- `tfsec` (or `checkov`) for policy checks

State is intentionally not configured in this repository. A real environment
uses a remote backend (S3/R2 + lock table); see `backend.tf.example`.

## Why not rewrite every manifest yet

The 17 manifests are live deployment inputs. The module wraps one file at a
time; each conversion is a separate PR with a `terraform plan` in the body.
That keeps the migration reviewable and reversible.
