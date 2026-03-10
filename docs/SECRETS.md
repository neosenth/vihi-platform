# Secrets Runbook

## Managed secret files

- `environments/dev/secrets/platform-secrets.enc.yaml`
- `environments/prod/secrets/platform-secrets.enc.yaml`

Each environment keeps a single encrypted file. These files are encrypted with SOPS using AGE, and contain:

- `valkey-auth` in namespace `cache`
- `cloudflare-api-token` in namespace `networking`
- `cnpg-superuser` in namespace `data`
- `cnpg-app` in namespace `data`
- `cnpg-backup-r2` in namespace `data`

## Edit secrets safely

```bash
sops environments/prod/secrets/platform-secrets.enc.yaml
```

## Apply secrets

```bash
make secrets ENV=prod
```

## PostgreSQL admin enablement

CNPG uses:

- `cnpg-superuser` for `postgres` admin user
- `cnpg-app` for application owner (`vihi`)
- `cnpg-backup-r2` for ObjectStore backup credentials
