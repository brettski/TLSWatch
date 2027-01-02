# Cloud Run IPv6 tests

Question: can a Cloud Run service reach IPv6 endpoints? Result: yes, with and without Cloud NAT. The checker needs neither NAT nor a network of its own. What this means for the design is in [Architecture](architecture.md#network).

## Without Cloud NAT, 2027-01-01

Run in `us-central1` on eight new Cloud Run instances in turn, in the second generation execution environment. The first had no network. The other seven had a dual-stack subnet with external IPv6, and sent only private ranges through it (`private-ranges-only`). The [test script](https://github.com/brettski/tlswatch/tree/74b135e/experiments/cloud-run-ipv6-no-nat) is kept on an unmerged branch.

| Test | No network (1 instance) | Private ranges only (7 instances) |
| --- | --- | --- |
| IPv4 TLS connections to Cloudflare and two other networks | 3 of 3 succeeded | 21 of 21 succeeded |
| IPv6 TLS connections to the same three hosts | 3 of 3 succeeded | 21 of 21 succeeded |
| IPv6 connections to the two resolvers that the probe uses to check its own IPv6 | 2 of 2 succeeded | 14 of 14 succeeded |
| IPv6 source address, as seen by two outside services | A Google address | Google addresses, never in the subnet's /64 range |
| Process start to first connection, IPv4 and IPv6 | 0.1 seconds | 0.1 seconds |

- **The subnet was not used.** With the subnet attached, public IPv6 still left from the same internal address as without it, and outside services never saw the subnet's range. Cloud Run's own connection carried the IPv6 traffic on all eight instances.
- **Not documented.** No Google page was found that promises public IPv6 from Cloud Run without a network. Its [release notes](https://docs.cloud.google.com/run/docs/release-notes) and [IPv6 support table](https://docs.cloud.google.com/vpc/docs/ipv6-support) mention only internal IPv6, so this could change without notice.
- **Limits of the test:** one region, one day, and one instance without any network. The test kept the CPU on all the time. The checker has it only during start-up and requests.
- **Source addresses** differed between instances, for IPv4 and IPv6. A site owner cannot allow them by address.
- **What 0.1 seconds leaves out:** the time before the program starts, which is when Cloud Run creates the instance, loads the image and starts the container, and the time to pass on the waiting request. The instances were started by a deployment, not by a visitor after a quiet period. That wait was not measured.

## With Cloud NAT, 2026-12-28

Run in `us-central1`, on seven new Cloud Run instances in turn. The service used a dual-stack subnet with external IPv6, sent all outbound traffic through the network, and used Cloud NAT with one reserved IPv4 address. The [test script](https://github.com/brettski/tlswatch/tree/0f9c4a4248e2091874ccdcecdbf86894b116170e/experiments/cloud-run-ipv6) is kept on an unmerged branch.

| Test | Result |
| --- | --- |
| IPv6 TLS connections to Cloudflare and two other networks | All 21 succeeded |
| IPv6 source address, as seen by two outside services | Always inside the subnet's /64 range, and different for each instance |
| IPv4 source address, as seen by the same services | Always the reserved address |
| IPv4 TLS connections to the same three hosts | 20 of 21 succeeded |
| Process start to first IPv6 connection | 7.3 to 13.6 seconds |
| Process start to first IPv4 connection | 10.5 to 36.8 seconds |

- **Applies to:** a service that sends all traffic through a network with Cloud NAT, as planned for the later application. The checker does not.
- **Timing:** each connection attempt waited up to 5 seconds, so the times are approximate.
- **One IPv4 failure:** on one instance, three attempts to reach `www.debian.org` over IPv4 timed out, after other IPv4 connections had succeeded. The last address tried had worked on another instance. The cause is unknown.
