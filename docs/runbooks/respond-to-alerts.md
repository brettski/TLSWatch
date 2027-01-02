# Respond to alerts

Each step starts with where to do it. **Computer** is a terminal in your clone of `main`, with `gh` signed in. **Cloud Shell** is the terminal in the Google Cloud console, with the project of the probe selected.

| What you get | What to do |
| --- | --- |
| Email from GitHub: `Probe deploy` or `Web deploy` failed | [Deploy](deploy.md), "A deploy failed" |
| Email from GitHub: `Vulnerabilities` failed | [A known vulnerability](#a-known-vulnerability) |
| Email from Google about abuse, or a complaint from a site owner | [Abuse notice or complaint](#abuse-notice-or-complaint) |
| A report that checks fail | [The probe fails](#the-probe-fails) |
| A valid site shows "Untrusted" | [Monthly update](monthly-update.md), then deploy |

GitHub [emails](https://docs.github.com/en/actions/concepts/workflows-and-actions/notifications-for-workflow-runs) the person who started the run, and for the Monday scan the person who last changed its schedule. **Nothing watches the running probe yet:** which alerts to add is an [open decision](../plan.md#open-decisions).

## A known vulnerability

1. **Computer:** `gh run list --workflow vulnerabilities.yml --limit 3`, then `gh run view RUN_ID --log-failed`. It names the package and the version that fixes it.
2. Fix it in a pull request:
   - **A Go module. Computer, in `probe/`:** `go get MODULE@VERSION`, then `go mod tidy`.
   - **An npm package. Computer, in `web/`:** `npm update PACKAGE`, then `npm audit`.
   - **Go itself (`stdlib`):** no pull request. **Computer:** `gh workflow run probe-deploy.yml`, which builds with the newest Go 1.27. The scan uses the newest Go too, so it can pass while the running probe is still old.
3. No fixed version yet: if it can be used against the running probe, [stop the probe](#stop-the-probe). Keep the details out of issues and pull requests, because the repository is public.

## The probe fails

1. **Cloud Shell:** show the errors of the last day.

   ```sh
   gcloud logging read --freshness 1d --limit 50 \
     'resource.type="cloud_run_revision" resource.labels.service_name="probe" (jsonPayload.level="ERROR" OR severity>=ERROR)' \
     --format 'table(timestamp, resource.labels.revision_name, httpRequest.status, jsonPayload.msg, jsonPayload.error, textPayload)'
   ```

2. Find the line:

   | Log | Meaning | Do |
   | --- | --- | --- |
   | `check failed` | A fault in the probe. `error` gives the cause and can hold a visitor's hostname, so never copy it to GitHub | Roll back if it began with a deploy, then fix |
   | `write response` | Usually the caller stopped waiting | Nothing, unless there are many |
   | `probe stopped` | The program could not start or stop cleanly | Roll back if it began with a deploy |
   | A memory limit was exceeded | The instance was restarted, and its checks were lost | If it repeats, [stop the probe](#stop-the-probe) and look for the cause |
   | Status 403, a warning, so not in this list | The caller has no access | Step 5 of [Set up the deploys](deploy-setup.md) |
   | Status 429 or 503 | All instances were busy or none could start | If it lasts, look for one visitor or hostname that causes it |

3. Roll back: [Roll back](roll-back.md).

## Abuse notice or complaint

Google can [suspend the project](https://docs.cloud.google.com/docs/security/respond-to-abuse-misuse) if a notice is not handled, so act the same day.

1. If checks are still hitting the site, [stop the probe](#stop-the-probe).
2. **Cloud Shell:** find out how much was sent at that time. The log has one line for each check, without its hostname. Put the times of the notice, in UTC, in place of the two below.

   ```sh
   gcloud logging read --limit 1000 \
     'resource.type="cloud_run_revision" resource.labels.service_name="probe" jsonPayload.msg="check completed" timestamp>="2027-01-15T10:00:00Z" timestamp<"2027-01-15T11:00:00Z"' \
     --format 'value(timestamp, jsonPayload.request_id, jsonPayload.endpoints)'
   ```

3. Once the web keeps request records, look up the hostname and the visitor there by `request_id`.
4. **Google Cloud console:** answer a notice from Google on the Appeals page of the project: the cause, what was done, and that a check is one or a few TLS handshakes for each public address, started by a visitor. Answer a site owner by email.

## Stop the probe

It stops checks within minutes. The page stays online, and its checks fail.

- **Stop. Cloud Shell:**

  ```sh
  gcloud run services remove-iam-policy-binding probe --region us-central1 \
    --member "serviceAccount:web-caller@$GOOGLE_CLOUD_PROJECT.iam.gserviceaccount.com" --role roles/run.invoker
  ```

- **Start again. Cloud Shell, in a clone of `main`:** `infra/setup-google.sh "$GOOGLE_CLOUD_PROJECT"`

A deploy does not start it again, because the deploy may not change who calls the probe.
