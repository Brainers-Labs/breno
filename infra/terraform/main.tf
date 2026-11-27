# Root module used by `terraform validate` and the migration plan.
#
# Each conversion wraps one existing manifest; this first module renders the
# API deployment without rewriting it. Add more module blocks one PR at a time.
module "api" {
  source = "./modules/k8s-app"

  app_name      = "api"
  manifest_path = "${path.module}/../k8s/deployment-api.yaml"
}
