#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Tests outbound IPv6 from Google Cloud Run. Run it in Google Cloud Shell.
#
# The script creates a new project, does everything inside it, and deletes that
# project when it exits, including after an error or Ctrl-C. It does not change
# any existing project or the gcloud configuration. See README.md.
#
# Optional settings:
#   BILLING_ACCOUNT  billing account ID; needed only if you have several
#   REGION           Cloud Run region (default: us-central1)

set -euo pipefail

REGION="${REGION:-us-central1}"
BILLING_ACCOUNT="${BILLING_ACCOUNT:-}"
REPLACEMENTS=6 # new instances after the first, one per new revision

NAME=ipv6-test
SUBNET_RANGE=10.10.0.0/24
# Always a new project. An existing one cannot be used: creating it would fail.
PROJECT_ID="tlswatch-ipv6-$(od -An -N4 -tx4 /dev/urandom | tr -d ' ')"
# Set as a label when the project is created. Cleanup deletes the project only if
# it carries this value, so a project that this run did not create is never touched.
RUN_LABEL="$(od -An -N8 -tx8 /dev/urandom | tr -d ' ')"
IMAGE="$REGION-docker.pkg.dev/$PROJECT_ID/$NAME/$NAME:test"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RESULTS="$HERE/results.txt" # paste this
LOG="$HERE/setup.log"       # full gcloud and docker output
WORK="$(mktemp -d)"
PROJECT_REQUESTED=false

export CLOUDSDK_CORE_DISABLE_PROMPTS=1
export DOCKER_CONFIG="$WORK/docker" # keeps the registry token out of $HOME

say() { echo "$*" | tee -a "$RESULTS"; }

die() {
  say "ERROR: $*"
  exit 1
}

# step DESCRIPTION COMMAND...: runs a command, trying again on failure because
# new projects, APIs and permissions take time to become usable. TRIES sets how
# often; the wait between tries is 20 seconds.
step() {
  local description="$1" tries="${TRIES:-5}" try
  shift
  echo "$description ..."
  for ((try = 1; try <= tries; try++)); do
    echo "--- $description (try $try)" >>"$LOG"
    if "$@" >>"$LOG" 2>&1; then
      return 0
    fi
    if ((try < tries)); then
      echo "  not ready, trying again ($((try + 1)) of $tries)"
      sleep 20
    fi
  done
  say "Last output:"
  tail -n 15 "$LOG" | tee -a "$RESULTS"
  die "$description failed"
}

# created_by_this_run: true only if the project carries this run's label. It
# tries again because a project may not be readable just after its creation.
created_by_this_run() {
  local label try
  for try in 1 2 3; do
    if label="$(gcloud projects describe "$PROJECT_ID" \
      --format='value(labels.tlswatch_run)' 2>>"$LOG")"; then
      # In an exit trap, a bare "return" would return the script's exit status.
      if [[ "$label" == "$RUN_LABEL" ]]; then return 0; else return 1; fi
    fi
    if ((try < 3)); then sleep 10; fi
  done
  return 1
}

cleanup() {
  local state
  trap '' INT TERM HUP
  trap - EXIT
  set +e
  if [[ "$PROJECT_REQUESTED" == true ]]; then
    echo
    echo "Cleaning up ..."
    if created_by_this_run; then
      # Google advises removing billing first, so that charges stop at once.
      gcloud billing projects unlink "$PROJECT_ID" >>"$LOG" 2>&1
      gcloud projects delete "$PROJECT_ID" >>"$LOG" 2>&1
      state="$(gcloud projects describe "$PROJECT_ID" --format='value(lifecycleState)' 2>>"$LOG")"
      if [[ "$state" == DELETE_REQUESTED ]]; then
        say "Cleanup: project $PROJECT_ID is shut down; Google erases it after 30 days."
      else
        say "Cleanup: could NOT confirm that project $PROJECT_ID was deleted. Run:"
        say "  gcloud projects delete $PROJECT_ID"
      fi
    else
      say "Cleanup: nothing was deleted, because no project created by this run was found."
      say "Check for a project named \"TLSWatch IPv6 test\" at"
      say "https://console.cloud.google.com/cloud-resource-manager"
    fi
  fi
  rm -rf "$WORK"
  echo
  echo "======== copy from here ========"
  cat "$RESULTS"
  echo "========= copy to here ========="
}

registry_login() {
  gcloud auth print-access-token |
    docker login -u oauth2accesstoken --password-stdin "https://$REGION-docker.pkg.dev"
}

grant_service_agent() {
  gcloud projects add-iam-policy-binding "$PROJECT_ID" --condition=None \
    --member="serviceAccount:service-$PROJECT_NUMBER@serverless-robot-prod.iam.gserviceaccount.com" \
    --role="$1"
}

fetch_report() {
  local token
  token="$(gcloud auth print-identity-token)" || return 1
  # The header goes through stdin so that the token is not in the process list.
  curl --silent --show-error --fail --max-time 600 --output "$WORK/report" \
    --header @- "$URL/report" <<<"Authorization: Bearer $token" || return 1
  grep -q '^RESULT ' "$WORK/report"
}

# verdict KEY: pass only if every round passed; fail if any round failed.
verdict() {
  if grep -q "^RESULT .*$1=fail" "$WORK/reports"; then
    echo FAIL
  elif grep -q "^RESULT .*$1=unknown" "$WORK/reports"; then
    echo UNKNOWN
  else
    echo PASS
  fi
}

# --- Checks before anything is created ---------------------------------------

for tool in gcloud docker curl; do
  command -v "$tool" >/dev/null || { echo "$tool is required; use Cloud Shell." >&2; exit 1; }
done

if [[ -z "$BILLING_ACCOUNT" ]]; then
  accounts="$(gcloud billing accounts list --filter=open=true --format='value(name.basename())')"
  if [[ -z "$accounts" ]]; then
    echo "No open billing account found." >&2
    exit 1
  fi
  if [[ "$accounts" == *$'\n'* ]]; then
    echo "Several billing accounts found. Choose one and run:" >&2
    echo "  BILLING_ACCOUNT=<ACCOUNT_ID> ./run.sh" >&2
    gcloud billing accounts list --filter=open=true >&2
    exit 1
  fi
  BILLING_ACCOUNT="$accounts"
fi

cat <<EOF
This will:
  - create project $PROJECT_ID, billed to account $BILLING_ACCOUNT
  - create a network, a NAT gateway with one reserved IPv4 address, and a
    private Cloud Run service in $REGION
  - test it from $((REPLACEMENTS + 1)) instances in turn
  - delete the whole project at the end, or if anything fails

EOF
read -r -p "Type yes to continue: " answer
[[ "$answer" == yes ]] || { echo "Nothing was created."; exit 0; }

: >"$RESULTS"
: >"$LOG"
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

say "Cloud Run IPv6 test, $(date -u +%Y-%m-%dT%H:%MZ), region $REGION"

# --- Setup -------------------------------------------------------------------

# Creation is not retried: a second try would fail on the existing ID.
echo "Creating the project ..."
PROJECT_REQUESTED=true
gcloud projects create "$PROJECT_ID" --name="TLSWatch IPv6 test" \
  --labels="tlswatch_run=$RUN_LABEL" >>"$LOG" 2>&1 || {
  tail -n 15 "$LOG" | tee -a "$RESULTS"
  die "Creating the project failed"
}
export CLOUDSDK_CORE_PROJECT="$PROJECT_ID"
echo "Created $PROJECT_ID. If this window closes before the end, run:"
echo "  gcloud projects delete $PROJECT_ID"

step "Linking billing" \
  gcloud billing projects link "$PROJECT_ID" --billing-account="$BILLING_ACCOUNT"
step "Enabling APIs" \
  gcloud services enable run.googleapis.com compute.googleapis.com \
  artifactregistry.googleapis.com iam.googleapis.com cloudresourcemanager.googleapis.com
PROJECT_NUMBER="$(gcloud projects describe "$PROJECT_ID" --format='value(projectNumber)')"

step "Creating the network" \
  gcloud compute networks create "$NAME" --subnet-mode=custom
step "Creating the IPv6 subnet" \
  gcloud compute networks subnets create "$NAME" --network="$NAME" --region="$REGION" \
  --range="$SUBNET_RANGE" --stack-type=IPV4_IPV6 --ipv6-access-type=EXTERNAL
step "Reserving the IPv4 address" \
  gcloud compute addresses create "$NAME" --region="$REGION"
step "Creating the router" \
  gcloud compute routers create "$NAME" --network="$NAME" --region="$REGION"
step "Creating the NAT gateway" \
  gcloud compute routers nats create "$NAME" --router="$NAME" --region="$REGION" \
  --nat-custom-subnet-ip-ranges="$NAME" --nat-external-ip-pool="$NAME"

IPV6_RANGE="$(gcloud compute networks subnets describe "$NAME" --region="$REGION" \
  --format='value(externalIpv6Prefix)')"
IPV4_ADDRESS="$(gcloud compute addresses describe "$NAME" --region="$REGION" \
  --format='value(address)')"
[[ -n "$IPV6_RANGE" ]] || die "The subnet has no external IPv6 range"
say "Subnet IPv6 range: $IPV6_RANGE"
say "Reserved IPv4 address: $IPV4_ADDRESS"

step "Creating an identity without permissions for the container" \
  gcloud iam service-accounts create "$NAME"

step "Building the container" \
  docker build --platform=linux/amd64 --tag="$IMAGE" "$HERE"
step "Creating the image repository" \
  gcloud artifacts repositories create "$NAME" --repository-format=docker --location="$REGION"
step "Signing in to the image repository" registry_login
step "Uploading the container" docker push "$IMAGE"

# --- Deployment --------------------------------------------------------------

deploy() {
  # CPU stays on between requests, so that start-up timing is not distorted.
  gcloud run deploy "$NAME" --image="$IMAGE" --region="$REGION" \
    --no-allow-unauthenticated --service-account="$NAME@$PROJECT_ID.iam.gserviceaccount.com" \
    --execution-environment=gen2 --max-instances=1 --no-cpu-throttling --timeout=600 \
    --set-env-vars="EXPECTED_IPV4=$IPV4_ADDRESS/32,EXPECTED_IPV6=$IPV6_RANGE,ROUND=0" "$@"
}

# The first deployment makes Google create the Cloud Run service agent, which
# needs publicIpAdmin before the service can use an external IPv6 subnet:
# https://docs.cloud.google.com/run/docs/configuring/vpc-dual-stack-subnet
step "Deploying to Cloud Run without the network" deploy
step "Granting the service agent its default role" \
  grant_service_agent roles/run.serviceAgent
step "Granting the service agent the IPv6 role" \
  grant_service_agent roles/compute.publicIpAdmin
step "Allowing your account to call the service" \
  gcloud run services add-iam-policy-binding "$NAME" --region="$REGION" \
  --member="user:$(gcloud config get-value account 2>/dev/null)" --role=roles/run.invoker

# New permissions typically take 2 minutes and can take 7 or longer:
# https://docs.cloud.google.com/iam/docs/access-change-propagation
TRIES=30 step "Deploying to Cloud Run with the IPv6 network" \
  deploy --network="$NAME" --subnet="$NAME" --vpc-egress=all-traffic
URL="$(gcloud run services describe "$NAME" --region="$REGION" --format='value(status.url)')"

# --- Test --------------------------------------------------------------------

: >"$WORK/reports"
for ((round = 0; round <= REPLACEMENTS; round++)); do
  if ((round > 0)); then
    step "Replacing the instance ($round of $REPLACEMENTS)" \
      gcloud run services update "$NAME" --region="$REGION" --update-env-vars="ROUND=$round"
  fi
  TRIES=15 step "Testing (this can take several minutes)" fetch_report
  cat "$WORK/report" >>"$WORK/reports"
  say ""
  say "Round $round, $(<"$WORK/report")"
  if ((round == 1)) && [[ "$(grep -c '^RESULT .*tls6=fail' "$WORK/reports")" == 2 ]]; then
    say ""
    say "Stopping early: IPv6 failed on two separate instances."
    break
  fi
done

say ""
say "SUMMARY"
say "  Instances tested:                      $(grep '^instance ' "$WORK/reports" | sort -u | wc -l)"
say "  1  IPv6 TLS connections:               $(verdict tls6)"
say "  2+3  IPv6 source inside subnet range:  $(verdict source6)"
say "  4  IPv4 source is reserved address:    $(verdict source4)"
say "  Control, IPv4 TLS connections:         $(verdict tls4)"
