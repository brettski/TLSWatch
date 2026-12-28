# Cloud Run IPv6 test

Step 1 of the [build order](../../docs/design.md#build-order-and-acceptance): can a Cloud Run service reach IPv6 endpoints? Google's documentation conflicts. One page describes [subnets with external IPv6 for Cloud Run](https://docs.cloud.google.com/run/docs/configuring/vpc-dual-stack-subnet); the [IPv6 support table](https://docs.cloud.google.com/vpc/docs/ipv6-support) lists only internal IPv6.

## Run it

In [Google Cloud Shell](https://shell.cloud.google.com):

```sh
git clone https://github.com/brettski/tlswatch
cd tlswatch/experiments/cloud-run-ipv6
./run.sh
```

Do not create a project first, and do not edit the project ID: the script always creates its own. It shows what it will create and waits for `yes`. Keep the window open until it finishes. The account must be able to create projects and link billing. If it has several billing accounts, the script lists them and asks for one.

Afterwards, share the text between the `copy` markers, also saved in `results.txt`. After a setup failure it can include Google Cloud error text, which may name the account, so read it before posting it publicly.

## What it does

1. Creates a new project and, inside it, a network with an external IPv6 subnet, a NAT gateway with one reserved IPv4 address, and a private Cloud Run service. The container's identity has no permissions.
2. Tests from seven instances in turn. Each replacement is a new revision, so both the restart and redeployment cases of the plan are covered by redeployments. It stops after two instances if IPv6 fails on both.
3. Removes billing from the project and deletes it, also after an error or Ctrl-C. Google erases a deleted project [after 30 days](https://docs.cloud.google.com/resource-manager/docs/delete-restore-projects). It deletes only a project that carries the label this run set at creation, so existing projects are not touched.

If Cloud Shell itself is lost, cleanup may not run. Use the `gcloud projects delete` command shown after the project is created.

## Reading the summary

| Line | Passes when | If it fails |
| --- | --- | --- |
| 1, IPv6 TLS | Handshakes complete with Cloudflare and one other network, on every instance | Assess a Google Cloud VM |
| 2+3, IPv6 source | Every address seen by outside services is in the subnet's /64 | IPv6 works but cannot be allowlisted |
| 4, IPv4 source | Every address seen is the reserved one | Correct the NAT setup and repeat |
| Control, IPv4 TLS | As line 1, over IPv4 | The setup is broken; the IPv6 result means nothing |

`UNKNOWN` means that no outside service answered. Each instance also reports the time from process start to its first IPv4 and IPv6 connection (test 5).
