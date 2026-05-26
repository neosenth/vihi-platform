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

Create network routes in `https://vpn.xsenth.com/`:

- `10.43.0.0/16` via peer `vihi-dev-k8s-router`, masquerade enabled
- `10.42.0.0/16` via peer `vihi-dev-k8s-router`, masquerade enabled
- `10.56.0.0/20` via peer `vihi-prod-k8s-router`, masquerade enabled
- `10.52.0.0/14` via peer `vihi-prod-k8s-router`, masquerade enabled

Distribute routes and DNS nameservers to the `Developers` group.

For GKE, TCP traffic is redirected on the route peer to a local Envoy
original-destination proxy before it reaches kube-proxy. This keeps service
access working even when the cloud dataplane does not support forwarding
external ClusterIP traffic directly.

## Operations

Apply or repair one environment:

```bash
make secrets ENV=dev
make upgrade ENV=dev COMPONENT=netbird
make verify ENV=dev
```

The setup key lives in `environments/<env>/secrets/netbird-secrets.enc.yaml`.
Do not store or print the plaintext key.
