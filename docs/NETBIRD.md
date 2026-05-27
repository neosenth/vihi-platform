# NetBird Cluster Access

NetBird provides private developer access to Kubernetes service and pod CIDRs without
exposing cluster services publicly.

## Scope

- dev service CIDR: `10.43.0.0/16`
- dev pod CIDR: `10.42.0.0/16`
- prod service CIDR: `10.56.0.0/20`
- prod pod CIDR: `10.52.0.0/14`
- dev DNS suffix: `dev.k8s`
- prod DNS suffix: `prod.k8s`

## DNS

Each cluster runs a small CoreDNS bridge in `netbird-system`.

- dev bridge IP: `10.43.250.53`
- prod bridge IP: `10.56.15.53`

NetBird DNS nameserver settings should map to the router overlay IP on port
`5353`:

- `dev.k8s` to `100.68.246.209:5353`
- `prod.k8s` to `100.68.72.128:5353`

These private suffixes must be distributed to `Admins` and `Developers`.
Do not publish or hijack the public `xsenth.com` zone through NetBird DNS;
that breaks access to public services such as `vpn.xsenth.com` when the client
is connected. Use the private zone `xsenth.internal` for infrastructure aliases:

- `router.xsenth.internal` to `100.68.66.121`
- `logger.xsenth.internal` to `100.68.66.121`

The DNS bridge rewrites:

- `*.dev.k8s` to `*.cluster.local`
- `*.prod.k8s` to `*.cluster.local`

Example names:

- `gateway.vihi.svc.dev.k8s`
- `admin.dev.k8s`
- `nats.messaging.svc.dev.k8s`
- `vihi-postgres-rw.data.svc.dev.k8s`
- `gateway.vihi.svc.prod.k8s`
- `admin.prod.k8s`

## NetBird Dashboard

Create these groups in `https://vpn.xsenth.com/`:

- `Admins`: organization owners and operators who can access admin and
  observability services.
- `Developers`: engineers who need cluster service/pod access.
- `Cluster Routers`: `vihi-dev-k8s-router`, `vihi-prod-k8s-router`.
- `Core Infra`: persistent infrastructure peers such as `neosenth-core-infra`.

Create network routes:

- `10.43.0.0/16` via peer `vihi-dev-k8s-router`, masquerade enabled
- `10.42.0.0/16` via peer `vihi-dev-k8s-router`, masquerade enabled
- `10.56.0.0/20` via peer `vihi-prod-k8s-router`, masquerade enabled
- `10.52.0.0/14` via peer `vihi-prod-k8s-router`, masquerade enabled

Distribute routes and DNS nameservers to `Admins` and `Developers`; avoid
distribution to broad catch-all groups.

Create bidirectional access policies:

- `Devs to Servers`: source `Developers`, destination `Cluster Routers`,
  protocol `ALL`, ports `ALL`.
- `Admins to Infrastructure`: source `Admins`, destination `Cluster Routers`
  and `Core Infra`, protocol `ALL`, ports `ALL`.

NetBird policies must be bidirectional for this setup because DNS and TCP
responses from the router peers otherwise get dropped by peer ACLs.

For GKE, TCP traffic is redirected on the route peer to a local Envoy
original-destination proxy before it reaches kube-proxy. This keeps service
access working even when the cloud dataplane does not support forwarding
external ClusterIP traffic directly.

The cluster router peers run with NetBird's local firewall disabled. Access is
controlled by NetBird route/name-server distribution, dashboard policies, and
Kubernetes network boundaries. Keeping the router peer firewall enabled caused
router-side ACL application failures in containerized Linux peers and blocked
NetBird DNS replies.

## Operations

Apply or repair one environment:

```bash
make secrets ENV=dev
make upgrade ENV=dev COMPONENT=netbird
make verify ENV=dev
```

The setup key lives in `environments/<env>/secrets/netbird-secrets.enc.yaml`.
Do not store or print the plaintext key.

Quick client checks:

```bash
netbird status --detail
netbird networks list
dscacheutil -q host -a name vpn.xsenth.com
dig -p 5353 @100.68.72.128 admin.prod.k8s A +short +time=3 +tries=1
dig -p 5353 @100.68.246.209 admin.dev.k8s A +short +time=3 +tries=1
```

Expected private URLs:

- Admin dev: `http://admin.dev.k8s/`
- Admin prod: `http://admin.prod.k8s/`
- Grafana dev: `http://victoria-metrics-grafana.observability.svc.dev.k8s/`
- Grafana prod: `http://victoria-metrics-grafana.observability.svc.prod.k8s/`
- Alertmanager dev: `http://vmalertmanager-vmstack.observability.svc.dev.k8s:9093/`
- Alertmanager prod: `http://vmalertmanager-vmstack.observability.svc.prod.k8s:9093/`
