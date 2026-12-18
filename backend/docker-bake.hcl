variable "REGISTRY" { default = "registry.localhost:5000/simc" }
variable "TAG" { default = "dev" }
# The commit images are built from, which their license notices point to. Bake can't run git, so Task supplies it.
variable "REVISION" { default = "unknown" }

variable "SIMC_COMMIT" { default = "c8b6462c3660d3589c35a23a5f351b8c47df0294" }
# The simc branch SIMC_COMMIT is taken from; simc reports it in its JSON output.
variable "SIMC_BRANCH" { default = "midnight" }
variable "SIMC_IMAGE" { default = "ghcr.io/robertsmj/simc/simc" }
variable "SIMC_BUILD_LOCAL" { default = false }
# A non-PGO build is tagged -nopgo so it can never shadow a published tag.
variable "SIMC_PGO" { default = true }

# Hash of simc.Dockerfile, so a recipe change publishes a new tag. Bake can't read files, so Task supplies it.
# "unset" rather than a validation block: editors that evaluate bake files would show a permanent error.
variable "SIMC_RECIPE" { default = "unset" }

variable "SIMC_TAG" { default = "${SIMC_COMMIT}-${SIMC_RECIPE}" }

group "default" {
  targets = ["app"]
}

target "app" {
  name   = "${SERVICE}"
  matrix = { SERVICE = ["api", "farseer", "target-dummy", "blacksmith", "migrate"] }
  args   = { SERVICE = "${SERVICE}", REVISION = REVISION }
  target = "prod"
  tags   = ["${REGISTRY}/${SERVICE}:${TAG}"]
  labels = {
    "org.opencontainers.image.source"   = "https://github.com/RobertsMJ/simc-cloud"
    "org.opencontainers.image.revision" = REVISION
  }
}

target "target-dummy" {
  target   = "prod-simc"
  contexts = { simc = SIMC_BUILD_LOCAL ? "target:simc" : "docker-image://${SIMC_IMAGE}:${SIMC_TAG}" }
  # Built FROM the simc image, so it would otherwise inherit simc's GPL-only label.
  labels = {
    "org.opencontainers.image.licenses" = "MIT AND GPL-3.0-only"
  }
}

target "simc" {
  dockerfile = "simc.Dockerfile"
  args       = { SIMC_COMMIT = SIMC_COMMIT, SIMC_BRANCH = SIMC_BRANCH, SIMC_PGO = SIMC_PGO }
  tags       = ["${SIMC_IMAGE}:${SIMC_TAG}${SIMC_PGO ? "" : "-nopgo"}"]
  labels = {
    "org.opencontainers.image.source"   = "https://github.com/RobertsMJ/simc-cloud"
    "org.opencontainers.image.licenses" = "GPL-3.0-only"
  }
}
