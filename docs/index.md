# objstore (tnoff fork)

Fork of [thanos-io/objstore](https://github.com/thanos-io/objstore). It exists so that Loki, Mimir and Tempo
can write to Oracle Object Storage with the pod's federated identity instead of through an `rclone serve s3`
sidecar. The work is tracked in [tnoff/docker-apps#1945](https://github.com/tnoff/docker-apps/issues/1945).

## What differs from upstream

- `thanos-io/objstore#267` (OCI conditional uploads and `HeadObject` for metadata calls), carried until it
  merges upstream.
- A `resource-principal` OCI provider: signs with the OCI resource principal named by the
  `OCI_RESOURCE_PRINCIPAL_*` environment variables, which the pod's `rpst` sidecar keeps fresh. The token file
  is re-read as it nears expiry. This is what a `BASIC_CLUSTER` needs: instance principal is per node and OKE
  workload identity needs an enhanced cluster.
- An optional `namespace` in the OCI config, which skips the namespace lookup a bucket-scoped policy cannot do.

Provider docs are the OCI section of the upstream README.

## Branches

`main` is upstream plus fork-only files (this site, `catalog-info.yaml`, the workflows). Code changes live on
feature branches and stay free of fork-only files so they can be offered upstream.

`loki-grafana-base` is a second line, not a feature branch: it is `grafana/objstore@b5d3b766` (the commit
Loki, and likely Mimir, pin with a `replace`, which diverged from thanos and adds `GetAndReplace`) plus the same
OCI changes without the conditional uploads, whose API differs there. The Loki fork's `go.mod` points at it by
commit. It has no fork-only files and no CI of its own; its OCI tests run on `main`'s CI only once copied, so run
`go test ./providers/oci/ .` on it by hand before moving the pin.

## CI

`ci.yml` builds, vets and tests the OCI provider and the root package. The cloud-provider tests in upstream
need credentials for each cloud and are not run. Upstream's own workflows and Dependabot config are removed.
There is no release job: consumers pin a commit until a tag is worth cutting.

## Taking upstream

Rebase our commits onto the upstream `main` (`git fetch upstream && git rebase upstream/main`), push, and
re-run the OCI tests.
