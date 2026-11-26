terraform {
  required_version = ">= 1.6.0"

  required_providers {
    kubectl = {
      source  = "gavinbunney/kubectl"
      version = "~> 1.14"
    }
  }
}

variable "manifest_path" {
  description = "Absolute path to the Kubernetes manifest this module owns."
  type        = string
}

variable "app_name" {
  description = "Name used for the Terraform resource keys."
  type        = string
  default     = "breno"
}

# The existing manifests are the source of truth during the migration; this
# module renders them through the kubectl provider so `terraform plan` can
# validate them without rewriting every resource at once.
data "kubectl_file_documents" "manifests" {
  content = file(var.manifest_path)
}

resource "kubectl_manifest" "this" {
  for_each = data.kubectl_file_documents.manifests.manifests

  yaml_body         = each.value
  server_side_apply = true
  wait              = true
}
