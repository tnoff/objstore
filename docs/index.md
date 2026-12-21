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

Two more lines are not feature branches. Each is the exact commit a consumer pins, plus the same OCI changes
without the conditional uploads (whose API differs there). Neither has fork-only files or CI of its own, so run
`go test ./providers/oci/ .` on them by hand before moving a pin.

- `loki-grafana-base`: `grafana/objstore@b5d3b766`, which diverged from thanos and adds `GetAndReplace`. The Loki
  fork's `go.mod` points at it by commit.
- `mimir-base`: upstream `thanos-io/objstore@fb6fd3a5170a`, the commit Mimir 3.2.7 pins. The Mimir fork's `go.mod`
  points at it by commit.

These move only when the Loki or Mimir fork takes a new upstream release, which their own upstream watches report.

## CI

`ci.yml` builds, vets and tests the OCI provider and the root package. The cloud-provider tests in upstream
need credentials for each cloud and are not run. Upstream's own workflows and Dependabot config are removed.
There is no release job: consumers pin a commit until a tag is worth cutting.

## Upstream watch

Upstream cuts no releases, so `.fork-base` holds the full sha of the `thanos-io/objstore` commit `main` is built on.
The weekly `Scheduled` workflow compares it with upstream's `main`. If upstream is ahead the job fails, which pages
Discord, and its summary lists the files both sides changed (where the conflicts will be). A manual run does it
with the `upstream_watch` input. Only `main` is watched; see Branches for the other two lines.

## Taking upstream

Rebase our commits onto the upstream `main` (`git fetch upstream && git rebase upstream/main`), push, and
re-run the OCI tests. Then set `.fork-base` to the upstream commit you rebased onto, in the same PR, so the watch
goes quiet.

## Moving the consumer lines

`loki-grafana-base` and `mimir-base` are not kept current by the watch. Each is the commit a consumer pins plus our
OCI commits, so it moves when that consumer takes a new upstream release, and only then. The order is: the line
first, then the consumer fork. The overview, with the other repos, is in the monitoring TechDocs page "Keeping the
OCI forks current".

1. Find the objstore commit the new upstream release pins.
   - Loki: the `replace github.com/thanos-io/objstore => github.com/grafana/objstore <sha>` line in the new tag's
     `go.mod`. The line is `loki-grafana-base`.
   - Mimir: the `github.com/thanos-io/objstore` pseudo-version in the new tag's `go.mod` (the last 12 characters are
     the commit). The line is `mimir-base`.

   ```bash
   git show <tag>:go.mod | grep objstore      # run in the consumer's clone, with its upstream remote fetched
   ```

2. If it is the commit the line already sits on, stop: nothing to do here.
3. Otherwise, in this repo, rebase our commits (the ones on top of the old base) onto the new commit and push. These
   branches carry no fork-only files and no CI, so push with `--force-with-lease`.

   ```bash
   git remote add grafana https://github.com/grafana/objstore.git   # once, for Loki's line
   git fetch grafana && git fetch upstream                          # the remote the new base lives on
   git checkout loki-grafana-base                                   # or mimir-base
   git rebase --onto <new-base-sha> <old-base-sha> loki-grafana-base
   go test ./providers/oci/ .
   git push --force-with-lease origin loki-grafana-base
   ```

   The old base is `b5d3b766` for `loki-grafana-base` and `fb6fd3a5170a` for `mimir-base` until one moves; update the
   sha in the Branches section above in the same change.
4. In the consumer fork's rebase (its "Taking upstream" steps), set the `replace` to the new commit of this repo and
   re-vendor:

   ```bash
   go mod edit -replace github.com/thanos-io/objstore=github.com/tnoff/objstore@<commit-of-the-line>
   go mod tidy && go mod vendor
   ```

Nothing runs this for you, and it has not yet been done end to end: the first real Loki or Mimir release after this
is written is the test, so correct this section then.
