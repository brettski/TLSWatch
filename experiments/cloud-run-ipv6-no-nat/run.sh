#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Tests outbound IPv6 from Google Cloud Run without Cloud NAT. Run it in Google
# Cloud Shell.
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
PRIVATE_ROUNDS=7 # instances tested with only private ranges through the network
ALL_ROUNDS=4     # instances tested with all traffic through it, if needed

NAME=ipv6-no-nat
SUBNET_RANGE=10.10.0.0/24
# Always a new project. An existing one cannot be used: creating it would fail.
PROJECT_ID="tlswatch-nonat-$(od -An -N4 -tx4 /dev/urandom | tr -d ' ')"
# Set as a label when the project is created. Cleanup deletes the project only if
# it carries this value, so a project that this run did not create is never touched.
RUN_LABEL="$(od -An -N8 -tx8 /dev/urandom | tr -d ' ')"
IMAGE="$REGION-docker.pkg.dev/$PROJECT_ID/$NAME/$NAME:test"

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
RESULTS="$HERE/results.txt" # paste this
LOG="$HERE/setup.log"       # full gcloud output
WORK="$(mktemp -d)"
PROJECT_REQUESTED=false

export CLOUDSDK_CORE_DISABLE_PROMPTS=1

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
      say "Check for a project named \"TLSWatch no-NAT test\" at"
      say "https://console.cloud.google.com/cloud-resource-manager"
    fi
  fi
  rm -rf "$WORK"
  echo
  echo "======== copy from here ========"
  cat "$RESULTS"
  echo "========= copy to here ========="
}

# The account that runs builds depends on the project's organization policies.
find_build_account() {
  BUILD_ACCOUNT="$(gcloud builds get-default-service-account \
    --format='value(serviceAccountEmail)')" || return 1
  BUILD_ACCOUNT="${BUILD_ACCOUNT##*/}"
  echo "Build account: $BUILD_ACCOUNT"
  [[ "$BUILD_ACCOUNT" == *@* ]]
}

grant_build_account() {
  gcloud projects add-iam-policy-binding "$PROJECT_ID" --condition=None \
    --member="serviceAccount:$BUILD_ACCOUNT" --role=roles/cloudbuild.builds.builder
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
  # Also rejects an answer from the revision before this round.
  grep -q "^RESULT round=$1 " "$WORK/report"
}

# run_round CONFIG NUMBER: collects the report of the instance now deployed.
run_round() {
  # Permission to call the service can take minutes to apply.
  TRIES=30 step "Testing $1-$2 (can take several minutes)" fetch_report "$1-$2"
  cat "$WORK/report" >>"$WORK/reports"
  say ""
  say "$1-$2, $(<"$WORK/report")"
}

count() { grep -cE "^RESULT round=$1-[0-9]+ .*$2" "$WORK/reports" || true; }

# rounds CONFIG TOTAL: round 1 is already deployed; each later one replaces the
# instance. Stops after two rounds if IPv6 failed on both.
rounds() {
  local i
  for ((i = 1; i <= $2; i++)); do
    if ((i > 1)); then
      step "Replacing the instance ($1-$i of $2)" \
        gcloud run services update "$NAME" --region="$REGION" --update-env-vars="ROUND=$1-$i"
    fi
    run_round "$1" "$i"
    if ((i == 2)) && [[ "$(count "$1" tls6=fail)" == 2 ]]; then
      say ""
      say "Stopping $1 early: IPv6 failed on two separate instances."
      break
    fi
  done
}

# all_passed CONFIG KEY: true if the key passed in every round of the config.
all_passed() {
  local total
  total="$(count "$1" "")"
  ((total > 0)) && [[ "$(count "$1" "$2=pass")" == "$total" ]]
}

summary_line() {
  local total
  total="$(count "$1" "")"
  ((total > 0)) || return 0
  say "  $(printf '%-8s' "$1") IPv4 $(count "$1" tls4=pass)/$total   IPv6 $(count "$1" tls6=pass)/$total   IPv6 source in subnet $(count "$1" source6=pass)/$total"
}

# --- Checks before anything is created ---------------------------------------

for tool in gcloud curl; do
  command -v "$tool" >/dev/null || { echo "$tool is required; use Cloud Shell." >&2; exit 1; }
done

ACCOUNT="$(gcloud config get-value account 2>/dev/null)"
[[ -n "$ACCOUNT" ]] || { echo "gcloud is not signed in. Run: gcloud auth login" >&2; exit 1; }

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
  - create a network without Cloud NAT and a private Cloud Run service in $REGION
  - test it from up to $((1 + PRIVATE_ROUNDS + ALL_ROUNDS)) instances in turn, in up to three network setups
  - delete the whole project at the end, or if anything fails

Cost: expected \$0, inside Google's monthly free tiers. If those are used up, under \$0.25.
Time: 20 to 60 minutes. Keep this window open.

EOF
read -r -p "Type yes to continue: " answer
[[ "$answer" == yes ]] || { echo "Nothing was created."; exit 0; }

: >"$RESULTS"
: >"$LOG"
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

say "Cloud Run IPv6 test without NAT, $(date -u +%Y-%m-%dT%H:%MZ), region $REGION"

# --- Setup -------------------------------------------------------------------

# Creation is not retried: a second try would fail on the existing ID.
echo "Creating the project ..."
PROJECT_REQUESTED=true
gcloud projects create "$PROJECT_ID" --name="TLSWatch no-NAT test" \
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
  artifactregistry.googleapis.com iam.googleapis.com cloudresourcemanager.googleapis.com \
  cloudbuild.googleapis.com storage.googleapis.com
# An API can still refuse calls after it is reported as enabled.
step "Checking the Compute Engine API" gcloud compute networks list
step "Checking the Cloud Run API" gcloud run services list --region="$REGION"
step "Checking the Artifact Registry API" gcloud artifacts repositories list --location="$REGION"
step "Checking the IAM API" gcloud iam service-accounts list
step "Checking the Cloud Build API" gcloud builds list --limit=1
step "Checking the Cloud Storage API" gcloud storage buckets list
PROJECT_NUMBER="$(gcloud projects describe "$PROJECT_ID" --format='value(projectNumber)')"

# Google builds and stores the image. Pushing it from Cloud Shell failed with
# "connection refused" on 2027-01-01, as others report:
# https://discuss.google.dev/t/cloud-shell-docker-push-to-artifact-registry-fails-with-connection-refused/421575
step "Creating the image repository" \
  gcloud artifacts repositories create "$NAME" --repository-format=docker --location="$REGION"
step "Finding the account that runs builds" find_build_account
step "Allowing that account to build" grant_build_account
# New permissions can take several minutes to apply.
TRIES=15 step "Building the container in Cloud Build" \
  gcloud builds submit "$HERE" --tag="$IMAGE"

step "Creating the network" \
  gcloud compute networks create "$NAME" --subnet-mode=custom
step "Creating the IPv6 subnet" \
  gcloud compute networks subnets create "$NAME" --network="$NAME" --region="$REGION" \
  --range="$SUBNET_RANGE" --stack-type=IPV4_IPV6 --ipv6-access-type=EXTERNAL

IPV6_RANGE="$(gcloud compute networks subnets describe "$NAME" --region="$REGION" \
  --format='value(externalIpv6Prefix)')"
[[ -n "$IPV6_RANGE" ]] || die "The subnet has no external IPv6 range"
say "Subnet IPv6 range: $IPV6_RANGE"

step "Creating an identity without permissions for the container" \
  gcloud iam service-accounts create "$NAME"

# --- Deployment --------------------------------------------------------------

# deploy CONFIG [FLAG...]
deploy() {
  local config="$1"
  shift
  # CPU stays on between requests, so that start-up timing is not distorted.
  gcloud run deploy "$NAME" --image="$IMAGE" --region="$REGION" \
    --no-allow-unauthenticated --service-account="$NAME@$PROJECT_ID.iam.gserviceaccount.com" \
    --execution-environment=gen2 --cpu=1 --memory=512Mi --max-instances=1 \
    --no-cpu-throttling --timeout=600 \
    --set-env-vars="EXPECTED_IPV6=$IPV6_RANGE,ROUND=$config-1" "$@"
}

: >"$WORK/reports"

# Setup 1, "none": no network. It shows the start-up time without one. This
# first deployment also makes Google create the Cloud Run service agent, which
# needs publicIpAdmin before the service can use an external IPv6 subnet:
# https://docs.cloud.google.com/run/docs/configuring/vpc-dual-stack-subnet
step "Deploying without the network" deploy none
step "Granting the service agent its default role" \
  grant_service_agent roles/run.serviceAgent
step "Granting the service agent the IPv6 role" \
  grant_service_agent roles/compute.publicIpAdmin
step "Allowing your account to call the service" \
  gcloud run services add-iam-policy-binding "$NAME" --region="$REGION" \
  --member="user:$ACCOUNT" --role=roles/run.invoker
URL="$(gcloud run services describe "$NAME" --region="$REGION" --format='value(status.url)')"
run_round none 1

# Setup 2, "private": the one the checker would use. New permissions typically
# take 2 minutes and can take 7 or longer:
# https://docs.cloud.google.com/iam/docs/access-change-propagation
TRIES=30 step "Deploying with only private ranges through the network" \
  deploy private --network="$NAME" --subnet="$NAME" --vpc-egress=private-ranges-only
rounds private "$PRIVATE_ROUNDS"

# Setup 3, "all": only if setup 2 did not fully work. IPv4 should fail here. It
# shows whether IPv6 itself works without NAT, in a service of its own.
if ! all_passed private tls6; then
  step "Deploying with all traffic through the network" \
    deploy all --network="$NAME" --subnet="$NAME" --vpc-egress=all-traffic
  rounds all "$ALL_ROUNDS"
fi

# --- Summary -----------------------------------------------------------------

say ""
say "SUMMARY (instances that passed / tested)"
summary_line none
summary_line private
summary_line all
if all_passed private tls6 && all_passed private tls4; then
  say "VERDICT: PASS. One service reaches IPv4 and IPv6 without NAT."
elif [[ "$(count private tls4=pass)" == 0 ]]; then
  say "VERDICT: INVALID. IPv4 never worked in the private setup, so the setup is suspect."
elif [[ "$(count private tls6=pass)" != 0 ]]; then
  say "VERDICT: UNRELIABLE. The private setup worked on some instances only."
elif all_passed all tls6; then
  say "VERDICT: FAIL for one service. IPv6 works without NAT only with all traffic through the network."
elif [[ "$(count all tls6=pass)" != 0 ]]; then
  say "VERDICT: FAIL. IPv6 without NAT worked on some instances only, and only with all traffic through the network."
else
  say "VERDICT: FAIL. No setup reached IPv6 without NAT."
fi
