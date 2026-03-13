# Developer Access

Service account for developers with read-only cluster access and Telepresence support.

## Permissions

- **Read-only**: `get`, `list`, `watch` on namespaces, pods, deployments, services, configmaps, secrets, and related resources
- **Telepresence**: `create` on `pods/portforward` and `services` (required for network routing probe)

## Prerequisites

1. Telepresence traffic-manager installed in the `ambassador` namespace (install via `telepresence helm install` or equivalent)
2. Cluster admin has applied the developer RBAC manifests

## Apply RBAC (cluster admin)

```bash
make developer-rbac ENV=dev
# or
make developer-rbac ENV=prod
```

## Obtain token (cluster admin)

The `developer` ServiceAccount lives in the `ambassador` namespace. To create a token for a developer:

```bash
# Default: 24h (ensure kubectl context is set to target cluster)
make developer-token

# Custom duration (e.g. 1 year)
make developer-token DURATION=8760h
```

Provide the output token to the developer securely (e.g. via a secrets manager or secure channel).

## Create developer kubeconfig (cluster admin)

Generate a ready-to-use kubeconfig file with an embedded token:

```bash
# Default: developer-kubeconfig.yaml, token valid 8h
make developer-kubeconfig

# Custom duration (e.g. 24h, 8760h)
make developer-kubeconfig KUBECONFIG_DURATION=24h

# Custom output path
make developer-kubeconfig KUBECONFIG_OUTPUT=/path/to/dev-kubeconfig.yaml
```

Share the generated file securely. It is gitignored.

## Configure kubeconfig (developer)

1. Obtain `developer-kubeconfig.yaml` from your cluster admin (or generate via `make developer-kubeconfig` if you have admin access).

2. Use the context:

```bash
export KUBECONFIG=$(pwd)/developer-kubeconfig.yaml
kubectl config use-context developer
```

## Verify access

```bash
kubectl get pods -A
kubectl get deployments -A
```

## Telepresence usage

Once the traffic-manager is installed and the developer has the token configured:

```bash
telepresence connect
telepresence list
telepresence intercept <deployment-name> -n <namespace>
```

## Security notes

- The developer account cannot create, update, or delete workloads, secrets, or configmaps
- `create` on services is limited to Telepresence's network routing probe
- Rotate tokens periodically; use short-lived tokens when possible
