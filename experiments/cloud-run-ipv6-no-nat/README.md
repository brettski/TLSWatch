# Cloud Run IPv6 test without Cloud NAT

Can the free checker reach both IPv4 and IPv6 hosts from Cloud Run without paying for Cloud NAT? The [earlier test](../../docs/ipv6-test.md) passed with NAT. Google documents that `private-ranges-only` sends ["only traffic to internal addresses through the VPC network"](https://docs.cloud.google.com/run/docs/configuring/vpc-dual-stack-subnet), but not what happens to public IPv6.

This branch is a record and is not merged.

## Run it

In [Google Cloud Shell](https://shell.cloud.google.com), on this branch:

```sh
experiments/cloud-run-ipv6-no-nat/run.sh
```

It shows what it will create and waits for `yes`. With several billing accounts, it lists them and asks for one. Afterwards, share the text between the `copy` markers, also saved in `results.txt`. After a setup failure it can include Google Cloud error text, which may name the account, so read it before posting it publicly.

- **Cost:** expected $0. It uses about an hour of one vCPU at most, inside the [Cloud Run free tier](https://cloud.google.com/run/pricing), and [external IPv6 addresses are free](https://cloud.google.com/vpc/pricing). Without the free tier, under $0.25.
- **Container:** Cloud Build builds and stores it, inside [its free tier](https://cloud.google.com/build/pricing). The first run failed because pushing the image from Cloud Shell was refused.
- **Cleanup:** it creates its own project, and removes billing from it and deletes it at the end, also after an error or Ctrl-C. It deletes only a project that carries this run's label. If Cloud Shell itself is lost, use the `gcloud projects delete` command it printed.

## What it tests

| Setup | Instances | Purpose |
| --- | --- | --- |
| `none` | 1 | No network. Start-up time without one |
| `private` | 7, or 2 if IPv6 fails on both | Only private ranges go through a subnet with external IPv6. The setup the checker would use |
| `all` | 4, or 2 if IPv6 fails on both | All traffic goes through the subnet. Runs only if IPv6 did not pass everywhere in `private`. IPv4 should fail |

Each instance makes TLS connections to Cloudflare, Wikipedia and Debian over each family, and reports its source address and the time from process start to its first connection. A family passes when Cloudflare and one other host answer. Each attempt waits up to 5 seconds, as in the earlier test, so the times are comparable but approximate.

It also connects to the two public resolvers that the probe uses to check its own IPv6.

## Reading the verdict

| Verdict | Meaning for the checker |
| --- | --- |
| `PASS` | One service without NAT covers IPv4 and IPv6 |
| `FAIL for one service` | IPv6 works without NAT in a second service with all traffic through the network. Choose between two services, NAT, and no IPv6 |
| `FAIL` | Choose between NAT and no IPv6 |
| `UNRELIABLE` | Some instances failed. Read the details before deciding |
| `INVALID` | IPv4 never worked, so the setup is suspect. Fix it and repeat |
