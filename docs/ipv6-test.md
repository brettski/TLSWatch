# Cloud Run IPv6 test

Question: can a Cloud Run service reach IPv6 endpoints? Result: yes, with Cloud NAT. What this means for the design is in [Architecture](architecture.md#network).

Run on 2026-12-28 in `us-central1`, on seven new Cloud Run instances in turn. The service used a dual-stack subnet with external IPv6, sent all outbound traffic through the network, and used Cloud NAT with one reserved IPv4 address. The [test script](https://github.com/brettski/tlswatch/tree/0f9c4a4248e2091874ccdcecdbf86894b116170e/experiments/cloud-run-ipv6) is kept on an unmerged branch.

| Test | Result |
| --- | --- |
| IPv6 TLS connections to Cloudflare and two other networks | All 21 succeeded |
| IPv6 source address, as seen by two outside services | Always inside the subnet's /64 range, and different for each instance |
| IPv4 source address, as seen by the same services | Always the reserved address |
| IPv4 TLS connections to the same three hosts | 20 of 21 succeeded |
| Process start to first IPv6 connection | 7.3 to 13.6 seconds |
| Process start to first IPv4 connection | 10.5 to 36.8 seconds |

- **Applies to:** a network with Cloud NAT, which the checker will not use. IPv6 without it is untested.
- **Timing:** each connection attempt waited up to 5 seconds, so the times are approximate.
- **One IPv4 failure:** on one instance, three attempts to reach `www.debian.org` over IPv4 timed out, after other IPv4 connections had succeeded. The last address tried had worked on another instance. The cause is unknown.
