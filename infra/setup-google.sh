#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Prepares a Google Cloud project for .github/workflows/probe-deploy.yml.
# Run it in Google Cloud Shell, as an owner of the project. It can be run again:
# it keeps what exists, and sets the sign-in rules and roles again. Nobody but the
# accounts named here can then deploy or call the service through a role on it.
#
# It creates an image repository, a private Cloud Run service with a placeholder
# image, three service accounts, and the sign-in for GitHub Actions. With the two
# Cloudflare IDs, it also lets that one Worker sign in, and no other. Without them,
# the Worker's sign-in stays as it is. No key is created. Steps before and after
# it: docs/runbooks/deploy-setup.md.
#
# Usage: infra/setup-google.sh PROJECT_ID [CLOUDFLARE_ACCOUNT_ID WORKER_ID]

set -euo pipefail

# The numeric ID of brettski/tlswatch. Unlike the name, it can never be reused:
# gh api repos/brettski/tlswatch --jq .id
GITHUB_REPOSITORY_ID=54330965

# The same names are used in probe-deploy.yml.
REGION=us-central1
SERVICE=probe
REPOSITORY=probe
DEPLOYER=deployer

RUNTIME=probe-runtime
# web/wrangler.jsonc will use this name too, and the pool and provider "cloudflare".
WEB_CALLER=web-caller

usage="Usage: infra/setup-google.sh PROJECT_ID [CLOUDFLARE_ACCOUNT_ID WORKER_ID]"
if (($# != 1 && $# != 3)); then
  echo "$usage" >&2
  exit 2
fi
project="$1" account="${2:-}" worker="${3:-}"
for id in "${@:2}"; do
  if [[ ! "$id" =~ ^[0-9a-f]{32}$ ]]; then
    echo "Not a Cloudflare ID of 32 hexadecimal characters: $id" >&2
    exit 2
  fi
done
export CLOUDSDK_CORE_PROJECT="$project"
export CLOUDSDK_CORE_DISABLE_PROMPTS=1

step() { printf '\n== %s\n' "$*"; }

# retry COMMAND...: a new API, account or service can take minutes to become
# usable. A create can also work and still report an error, so each ensure_
# function looks again on every try.
retry() {
  local try
  for try in {1..18}; do
    if "$@" >/dev/null; then return 0; fi
    if ((try < 18)); then
      echo "Not ready, trying again."
      sleep "${WAIT:-10}"
    fi
  done
  echo "Failed: $*" >&2
  return 1
}

ensure_repository() {
  gcloud artifacts repositories describe "$REPOSITORY" --location "$REGION" >/dev/null 2>&1 ||
    gcloud artifacts repositories create "$REPOSITORY" --location "$REGION" \
      --repository-format docker
}

ensure_account() {
  gcloud iam service-accounts describe "$1@$project.iam.gserviceaccount.com" >/dev/null 2>&1 ||
    gcloud iam service-accounts create "$1" --display-name "$2"
}

ensure_pool() {
  gcloud iam workload-identity-pools describe "$1" --location global >/dev/null 2>&1 ||
    gcloud iam workload-identity-pools create "$1" --location global
}

# ensure_provider NAME ISSUER MAPPING CONDITION: the pool has the same name. Also
# sets the sign-in rules of an existing one.
ensure_provider() {
  local action=create-oidc
  if gcloud iam workload-identity-pools providers describe "$1" \
    --workload-identity-pool "$1" --location global >/dev/null 2>&1; then
    action=update-oidc
  fi
  gcloud iam workload-identity-pools providers "$action" "$1" \
    --workload-identity-pool "$1" --location global \
    --issuer-uri "$2" --attribute-mapping "$3" --attribute-condition "$4"
}

number="$(gcloud projects describe "$project" --format='value(projectNumber)')"
deployer="$DEPLOYER@$project.iam.gserviceaccount.com"
runtime="$RUNTIME@$project.iam.gserviceaccount.com"
web_caller="$WEB_CALLER@$project.iam.gserviceaccount.com"
pools="projects/$number/locations/global/workloadIdentityPools"

step "Turning on the APIs"
gcloud services enable run.googleapis.com artifactregistry.googleapis.com \
  iam.googleapis.com iamcredentials.googleapis.com sts.googleapis.com

step "Image repository"
retry ensure_repository
policy="$(mktemp)" access="$(mktemp)" sign_in="$(mktemp)"
trap 'rm -f "$policy" "$access" "$sign_in"' EXIT
# A rollback needs the image, so the newest ones are kept whatever their age.
cat >"$policy" <<'JSON'
[
  {
    "name": "delete-old",
    "action": { "type": "Delete" },
    "condition": { "tagState": "any", "olderThan": "30d" }
  },
  {
    "name": "keep-newest",
    "action": { "type": "Keep" },
    "mostRecentVersions": { "keepCount": 10 }
  }
]
JSON
retry gcloud artifacts repositories set-cleanup-policies "$REPOSITORY" \
  --location "$REGION" --policy "$policy" --no-dry-run

step "Service accounts"
retry ensure_account "$RUNTIME" "Probe, without any role"
retry ensure_account "$DEPLOYER" "Deploys the probe from GitHub Actions"
retry ensure_account "$WEB_CALLER" "Calls the probe for the web"

# Its other settings are in probe-deploy.yml, and come with the first deploy.
step "Cloud Run service"
if ! gcloud run services describe "$SERVICE" --region "$REGION" >/dev/null 2>&1; then
  retry gcloud run deploy "$SERVICE" --region "$REGION" \
    --image us-docker.pkg.dev/cloudrun/container/hello \
    --service-account "$runtime" --no-allow-unauthenticated
fi

# Replaces the whole list, so that public access given by hand is removed. Add
# every other caller here. The deployer calls the service in verify-probe.sh.
step "Access to the service"
cat >"$access" <<JSON
{
  "bindings": [
    { "role": "roles/run.developer", "members": ["serviceAccount:$deployer"] },
    {
      "role": "roles/run.invoker",
      "members": ["serviceAccount:$deployer", "serviceAccount:$web_caller"]
    }
  ]
}
JSON
retry gcloud run services set-iam-policy "$SERVICE" "$access" --region "$REGION"
# Without this check, the list of callers is ignored.
retry gcloud run services update "$SERVICE" --region "$REGION" --invoker-iam-check

step "Roles of the deployer"
retry gcloud artifacts repositories add-iam-policy-binding "$REPOSITORY" \
  --location "$REGION" \
  --member "serviceAccount:$deployer" --role roles/artifactregistry.writer
retry gcloud iam service-accounts add-iam-policy-binding "$runtime" \
  --member "serviceAccount:$deployer" --role roles/iam.serviceAccountUser

step "Sign-in for GitHub Actions"
retry ensure_pool github
# The event is checked too, because a pull_request_target run also has the ref
# of main, although a stranger can start it.
condition="assertion.repository_id == '$GITHUB_REPOSITORY_ID'"
condition+=" && assertion.ref == 'refs/heads/main'"
condition+=" && assertion.environment == 'production'"
condition+=" && assertion.event_name in ['push', 'workflow_dispatch']"
retry ensure_provider github https://token.actions.githubusercontent.com \
  "google.subject=assertion.sub,attribute.repository_id=assertion.repository_id" "$condition"
retry gcloud iam service-accounts add-iam-policy-binding "$deployer" \
  --member "principalSet://iam.googleapis.com/$pools/github/attribute.repository_id/$GITHUB_REPOSITORY_ID" \
  --role roles/iam.workloadIdentityUser

if [[ -n "$worker" ]]; then
  step "Sign-in for the Worker"
  retry ensure_pool cloudflare
  # Previews of the Worker have another subject and execution, and are refused.
  retry ensure_provider cloudflare "https://oidc.cloudflare.com/accounts/$account/federated" \
    "google.subject=assertion.sub" \
    "assertion.sub == 'worker:$worker' && assertion.execution == 'deployed'"
  # Replaces the whole list, so that a Worker named before loses its access.
  cat >"$sign_in" <<JSON
{
  "bindings": [
    {
      "role": "roles/iam.workloadIdentityUser",
      "members": ["principal://iam.googleapis.com/$pools/cloudflare/subject/worker:$worker"]
    }
  ]
}
JSON
  retry gcloud iam service-accounts set-iam-policy "$web_caller" "$sign_in"
fi

url="$(gcloud run services describe "$SERVICE" --region "$REGION" --format='value(status.url)')"
step "Done. Set these repository variables:"
cat <<EOF
gh variable set GCP_PROJECT_ID --repo brettski/tlswatch --body '$project'
gh variable set GCP_WORKLOAD_IDENTITY_PROVIDER --repo brettski/tlswatch --body '$pools/github/providers/github'
gh variable set PROBE_URL --repo brettski/tlswatch --body '$url'
EOF
