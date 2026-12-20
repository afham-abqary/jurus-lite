# JURUS-lite

[![ci](https://github.com/afham-abqary/jurus-lite/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/afham-abqary/jurus-lite/actions/workflows/ci.yml) [![deploy](https://github.com/afham-abqary/jurus-lite/actions/workflows/deploy.yml/badge.svg?branch=main)](https://github.com/afham-abqary/jurus-lite/actions/workflows/deploy.yml)

A small clinic appointment and assistance API on Azure that I built to learn cloud deployment, Terraform, Go and secure architecture. Synthetic data only.

**Go · Terraform · Azure · GitHub Actions · Cloudflare Zero Trust · PostgreSQL**

## Architecture

![JURUS-lite architecture](docs/architecture.png)

Region: Korea Central. VM `Standard_B2ts_v2`, PostgreSQL 17 Flexible Server `B2ats_v2`, private networking and Entra-only authentication.

## API

| Endpoint | Who |
|---|---|
| `GET /health`, `GET /notices` | anyone |
| `GET /me` | logged-in user |
| `GET, POST /appointments`, `POST /appointments/{id}/cancel` | logged-in user, own records only |
| `GET, POST /assistance` | logged-in user, own records only |
| `GET /staff/appointments`, `GET /staff/assistance`, `POST /staff/assistance/{id}/resolve` | staff |

Another user's record returns **404**, not 403, so the API doesn't reveal that it exists.

## Results

| Measure | Target | Measured |
|---|---|---|
| Test coverage (CI, real PostgreSQL) | ≥ 80% | **97.1%** |
| Error rate, 50 users for 30 s | < 1% | **0.04%** |
| Throughput, same test | — | **265 req/s** |
| p95 latency, same test from Malaysia | < 300 ms | **423 ms** (didn't pass) |
| Server-side time (p99) | — | **1 ms** |
| Rollback to previous image | — | **3.4 min** (incl. approval) |
| Database restore, app running on the copy (RTO) | 60 min | **15 min** |
| Real outage → alert fired | — | **3 min** |

**About the missed p95:** the app's own logs show 1 ms at p99, so nearly all of the time is network distance from Malaysia to Korea Central through Cloudflare and the tunnel. The fix would be a region closer to users, not code changes.

## Security tests

Each test's output is in [evidence/](evidence/).

| # | Test | Result |
|---|---|---|
| T1 | Ports 22/80/443/8080 on the VM's public IP | all closed |
| T2 | Reach PostgreSQL from the internet | name doesn't resolve publicly |
| T3 | Bypass Cloudflare and call the VM directly | timed out; through Cloudflare 200 |
| T4 | What the VM's identity can do | read its secret 200, write 403, read Azure resources 403 |
| T5 | Container hardening | non-root (65532), read-only filesystem, all capabilities dropped, no shell |
| T6 | Commit a (fake) token | gitleaks failed the PR |
| T7 | Deploy an unsigned image | refused by the VM; app stayed up |
| T8 | Deploy without approval | waits for a reviewer |
| T9 | Stop the database | clean 500s, alert email |
| T10 | Malicious PR tries to read the secret and become the deploy identity | Key Vault 403, Azure login refused (AADSTS700213) |

Restore drill: restored the database to a chosen second on a new private server, pointed the app at it, then switched back. Rows written after the restore point were correctly absent.

## Trade-offs

| Choice | Why | Cost |
|---|---|---|
| One VM, no high availability | one-week student budget | a VM failure means downtime |
| Cloudflare Access for user login | the university tenant doesn't allow app registrations | user login isn't Azure-native |
| Public IP on the VM, outbound only | new Azure networks have no default outbound access, and a NAT Gateway costs far more | safety rests on the firewall rule (T1) |
| Terraform state storage has a public endpoint | GitHub runners have no fixed address | protected by Entra login only, shared keys disabled |
| Pull-request plans can read Terraform state | needed for a useful plan | so no secret is ever stored in state |
| Repository is public | required-reviewer approvals need a public repo on this plan | history was scanned for secrets first |

## Weak spots

- The deploy identity can run commands on the VM, so approving a deploy is a powerful act.
- The rate limit is per process and resets when the container restarts.
- One person writes and approves deploys. A real team would require a second reviewer.

## What I learned

- **Terraform:** describing infrastructure as code, reading a plan vs. applying it, what state is and why secrets stay out of it, and separating bootstrap from app.
- **Azure:** resource groups, virtual networks and subnets, network security groups, managed identities, role assignments (RBAC), Key Vault, PostgreSQL Flexible Server with private networking, Log Analytics and alert rules.
- **Go:** verifying JWTs with OIDC, writing an HTTP API with the standard library, middleware for logins and roles, structured JSON logs with request IDs, timeouts, graceful shutdown, and tests that run against a real database.
- **CI/CD:** GitHub Actions workflows, environments with required reviewers, branch rules, pinning actions by commit, building, scanning and signing container images, and taking a change from dev to prod.
- **Security in practice:** least privilege, defence in depth, threat modelling (STRIDE), and testing my own controls instead of assuming they work.
- **Debugging in the cloud:** learning how to read logs and errors from Azure, Terraform, Go and GitHub Actions.

## Things I found interesting

- Learning the "key cards" for plan and apply (two separate CI identities) was confusing, but it also felt important for me to get through.
- Learning how JWT and OIDC work in Go was really interesting. I got to see what happens behind the scenes, which I never really paid attention to before. Learning the structure, the flow, and the info passed along was fun!
- Learning the structure of Azure felt satisfying. Now that I know it, it doesn't feel that intimidating anymore. My next plan is to target GCP!
- Learning Terraform reinforced what I had previously learnt about infrastructure and security architecture from Kubernetes. I also started spotting patterns that pop up everywhere (e.g. Cloudflare Tunnel as the gate, internal DNS, namespaces).
- Testing my server reinforced that **running isn't the same as verified**. Terraform said my setup was valid while every login from GitHub failed, and my alert fired while no email ever arrived. I only found out by testing the whole chain.

Overall, it was a fun project that exposed me to a lot of things I was scared to approach before! I feel more motivated now to learn more about cloud security engineering and DevSecOps.

## Concepts I learnt and used

| Concept | In one line | Where it's used here |
|---|---|---|
| Infrastructure as code | infrastructure written as files, reviewed and versioned like code | Terraform in `bootstrap/` and `app/` |
| Least privilege | every identity gets only what its job needs | VM reads one secret; PR identity is read-only |
| Defence in depth | several independent layers, so one failure isn't fatal | Cloudflare + Go both check logins; gitleaks + push protection |
| Zero Trust access | check every request's identity, never trust the network | Cloudflare Access in front of every private endpoint |
| OIDC federation | trade a short-lived signed token for cloud access, no stored keys | GitHub Actions → Azure |
| Managed identity | Azure gives a resource its own login, no password | VM → Key Vault and PostgreSQL |
| Supply-chain security | prove the software you run is the software you built | cosign signatures, deploy by digest |
| Private networking | services with no public address | PostgreSQL in a private subnet |
| Observability | logs and alerts that tell you something broke | JSON logs → Log Analytics → email alert |
| SLO, RTO, RPO | targets for speed, recovery time and acceptable data loss | stress test and restore drill |
| STRIDE | a checklist of threat types for a design | threat model behind T1–T10 |

## Run it yourself

1. `terraform -chdir=bootstrap apply`: state storage and the two CI identities. Change the repository name and IDs in `bootstrap/main.tf` first.
2. `terraform -chdir=app apply`: network, VM, PostgreSQL, Key Vault, logging and alert.
3. Create the Cloudflare Tunnel and Access applications, then store the tunnel token in Key Vault.
4. Run `api/migrations/` as the database admin.
5. Merge to `main` and approve the deployment.

Tests: `cd api && go test ./internal/...` with `TEST_DATABASE_URL` pointing at an empty PostgreSQL database.

Owner: [@afham-abqary](https://github.com/afham-abqary)
