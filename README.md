# Cloud Native Simulationcraft Execution

For-fun educational project to exercise skills in system design, cloud architecture, and devops.
A cloud native platform for executing simulationcraft gear comparisons.

Application Scope:
1. UI for copy-pasting World of Warcraft Simc addon output. Select from available gear options to create a comparison job
1. API to parse simc addon input into a workable format
1. API to accept a simulation job with gear options
1. Event-driven service to generate valid gearsets for the simulation run
1. Event-driven simulation runner to execute the simulations
1. Persist simulation results in a schemaless DB

Platform scope:
1. Deploy a local kubernetes cluster with k3d
1. Deploy Prometheus/Grafana for basic observability
1. Use Istio service mesh for mTLS w/ kiali for observability
1. NATS Jetstream message queue - easy enough to deploy and maintain
1. Postgres for job/results storage (cnpg)
1. Wrap application in a Helm chart for deployment
1. FluxCD + gitops for deployment management
1. native workflow for local development

Data model:
1. Job - parent entity to group sim results, counts, and statuses of simulations for the run
1. Sim Result - status, metadata, and results of a single gearset

## Development

Prerequisites:

- Install Homebrew (`/bin/bash -c "$(curl -fsSL https://raw.githubusercontent.com/Homebrew/install/HEAD/install.sh)"`)
- Install Docker (https://docs.docker.com/engine/install/ubuntu/#install-using-the-repository)
- Install dependencies (`task install-deps`)
- Create cluster (`task cluster:create`)
- Homelab repo at `../homelab`

### macOS (Colima)

The published simc image is amd64-only, so on Apple Silicon `task backend:build` compiles simc from source for arm64: slow after each simc bump, cached after that. Builds and pushes run inside the Colima VM, not on the Mac, which needs this in `~/.colima/default/colima.yaml`, followed by `colima stop && colima start`:

```yaml
cpu: 4
memory: 8 # the simc compile stalls at the 2 GiB default
network:
  dnsHosts:
    registry.localhost: 127.0.0.1 # the VM can't resolve the k3d registry's name otherwise
docker:
  insecure-registries:
    - registry.localhost:5000 # the k3d registry is HTTP-only
```

Local deployment

- `task cluster:create`
- `task backend:push`
- `task deploy`

## License

This repository's own code is MIT-licensed; see [LICENSE](LICENSE). Two parts are GPL-3.0, from [SimulationCraft](https://github.com/simulationcraft/simc):

- Everything in `backend/gamedata/data/`, vendored unmodified from simc, and every `*_gen.go` file under `backend/gamedata/`, generated from it. See [backend/gamedata/NOTICE](backend/gamedata/NOTICE).
- The simc binary in the `simc` and `target-dummy` images, built by `backend/simc.Dockerfile`.

A service binary that links `backend/gamedata`, or a package under it, is a combined work conveyed under the GPLv3; its image carries the license and a pointer to its corresponding source in `/usr/share/licenses/simc-cloud`.
